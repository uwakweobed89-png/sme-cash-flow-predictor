// internal/server/forecast_pipeline_test.go
package server_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider/fake"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/providersync"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/server"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
)

const (
	pipelineRef     = "pipeline-account"
	pipelineDays    = 70
	pipelineReserve = int64(5_000_000_000) // far above any balance the seeded history reaches
)

// TestSyncThenForecastThenAlertThroughTheWorker runs the three real handlers through the real worker:
// a manual sync stores 70 days of rows, queues a forecast as the connection's creator, and the stored run
// queues the danger-zone evaluation that opens an alert.
func TestSyncThenForecastThenAlertThroughTheWorker(t *testing.T) {
	dsn := testdb.Start(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	// One fixed instant (noon UTC) feeds both the seeded rows and the forecast service, so a test that runs
	// across midnight sees the same "yesterday" in both.
	today := time.Now().UTC().Truncate(24 * time.Hour)
	fixedNow := today.Add(12 * time.Hour)
	rows := make([]provider.Transaction, 0, pipelineDays)
	for i := 1; i <= pipelineDays; i++ {
		rows = append(rows, provider.Transaction{
			ExternalID: fmt.Sprintf("pipe-%d", i), PostedOn: today.AddDate(0, 0, -i),
			AmountKobo: int64(100_000 + (i%7)*5_000), Narration: "POS SETTLEMENT",
		})
	}
	registry := provider.NewRegistry(fake.New(e2eSecret, map[string][]provider.Page{pipelineRef: {{Transactions: rows}}}))

	queue := jobs.NewQueue(pool)
	led := ledger.NewService(pool)
	forecasts := forecastrun.NewService(pool).WithClock(func() time.Time { return fixedNow }).WithOnCreate(alerts.OnRunCreated(queue))
	syncSpec := providersync.Spec
	syncSpec.Handler = providersync.EnqueueForecastAfter(providersync.NewHandler(pool, registry, led), pool, queue)
	forecastSpec := forecastrun.JobSpec
	forecastSpec.Handler = forecasts.NewJobHandler()
	alertSpec := alerts.JobSpec
	alertSpec.Handler = alerts.NewJobHandler(alerts.NewService(pool))

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := jobs.NewWorker(queue, map[string]jobs.Spec{
		providersync.JobType: syncSpec, forecastrun.JobType: forecastSpec, alerts.JobType: alertSpec,
	}, logger).WithTiming(10*time.Millisecond, time.Second, time.Second, 100*time.Millisecond)

	issuer := testutil.NewIssuer(t)
	api := server.New(server.Deps{
		Logger: logger, DB: pool, Verifier: issuer.Verifier(),
		Businesses: business.NewService(pool).WithOnReserveChange(alerts.OnReserveChanged(queue)),
		Ledger:     led, Forecasts: forecasts, Alerts: alerts.NewService(pool), Auditor: pool,
		Connections: connections.NewService(pool, queue, registry),
	})
	hn := &harness{t: t, pool: pool}
	ownerID := uuid.New()
	owner := &client{t: t, h: api, token: issuer.Token(ownerID), userID: ownerID}
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Pipeline Bank")
	conn := createConnection(t, owner, biz, acct, pipelineRef)
	if _, err := pool.Exec(ctx, `UPDATE businesses SET operating_reserve_kobo = $2 WHERE id = $1`, biz, pipelineReserve); err != nil {
		t.Fatal(err)
	}

	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); _ = worker.Run(workerCtx) }()
	t.Cleanup(func() { cancel(); <-done })

	if rec := owner.do("POST", apiBase+"/"+biz+"/connections/"+conn+"/sync", nil); rec.Code != http.StatusAccepted {
		t.Fatalf("manual sync = %d %s", rec.Code, rec.Body)
	}
	waitForJobs(t, hn, 3)

	for _, typ := range []string{providersync.JobType, forecastrun.JobType, alerts.JobType} {
		if n := hn.count(`SELECT count(*) FROM jobs WHERE type = $1 AND status = 'done'`, typ); n != 1 {
			t.Fatalf("%d done %s jobs, want 1", n, typ)
		}
	}
	if n := hn.count(`SELECT count(*) FROM forecast_runs WHERE business_id = $1 AND horizon_days = 30 AND requested_by = $2`, biz, owner.userID); n != 1 {
		t.Fatalf("%d 30 day runs by the connection creator, want 1", n)
	}
	if n := hn.count(`SELECT count(*) FROM alerts WHERE business_id = $1 AND status = 'open' AND kind = 'low_balance'`, biz); n != 1 {
		t.Fatalf("%d open low balance alerts, want 1", n)
	}
	if n := len(decodeAlertList(t, owner.do("GET", alertsPath(biz), nil))); n != 1 {
		t.Fatalf("GET alerts lists %d, want 1", n)
	}

	// Lowering the reserve to zero queues a re-evaluation of the same run: the alert resolves with no new run.
	if rec := owner.do("PATCH", apiBase+"/"+biz+"/", map[string]any{"operating_reserve_kobo": 0}); rec.Code != http.StatusOK {
		t.Fatalf("PATCH reserve = %d %s", rec.Code, rec.Body)
	}
	waitForJobs(t, hn, 4)
	if got := decodeAlertList(t, owner.do("GET", alertsPath(biz), nil)); len(got) != 0 {
		t.Fatalf("GET alerts after the reserve change lists %+v, want none", got)
	}
	if n := hn.count(`SELECT count(*) FROM forecast_runs WHERE business_id = $1`, biz); n != 1 {
		t.Fatalf("%d runs, want the reserve change to add none", n)
	}
	if n := hn.count(`SELECT count(*) FROM alerts WHERE business_id = $1 AND status = 'resolved'`, biz); n != 1 {
		t.Fatalf("%d resolved alerts, want 1", n)
	}
}
