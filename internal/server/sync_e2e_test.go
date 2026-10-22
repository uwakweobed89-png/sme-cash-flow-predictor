// internal/server/sync_e2e_test.go
package server_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider/fake"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/providersync"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/server"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testdb"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/testutil"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/webhook"
)

var e2eSecret = []byte("e2e-secret-not-real")

// setupSync is setup plus the webhook route and a running in-process worker, as cmd/api wires them.
func setupSync(t *testing.T) (*harness, http.Handler) {
	t.Helper()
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

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	registry := provider.NewRegistry(fake.New(e2eSecret, fake.DemoFixtures()))
	queue := jobs.NewQueue(pool)
	led := ledger.NewService(pool)
	spec := providersync.Spec
	spec.Handler = providersync.NewHandler(pool, registry, led)
	worker := jobs.NewWorker(queue, map[string]jobs.Spec{providersync.JobType: spec}, logger).
		WithTiming(10*time.Millisecond, time.Second, time.Second, 100*time.Millisecond)
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); _ = worker.Run(workerCtx) }()
	t.Cleanup(func() { cancel(); <-done })

	issuer := testutil.NewIssuer(t)
	handler := server.New(server.Deps{
		Logger: logger, DB: pool, Verifier: issuer.Verifier(),
		Businesses: business.NewService(pool), Ledger: led, Auditor: pool,
		Connections: connections.NewService(pool, queue, registry),
		Webhooks:    &webhook.Deps{Registry: registry, Queue: queue, Pool: pool},
	})
	return &harness{t: t, pool: pool, newClient: func() *client {
		id := uuid.New()
		return &client{t: t, h: handler, token: issuer.Token(id), userID: id}
	}}, handler
}

func sendWebhook(t *testing.T, h http.Handler, connectionID string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"connection_id":"` + connectionID + `","window_start":"2026-01-01T00:00:00Z","window_end":"2026-01-02T00:00:00Z","timestamp":"` + time.Now().UTC().Format(time.RFC3339) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/webhooks/fake", strings.NewReader(body))
	req.Header.Set(fake.SignatureHeader, fake.Sign(e2eSecret, []byte(body)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func waitForJobs(t *testing.T, hn *harness, want int) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for hn.count(`SELECT count(*) FROM jobs WHERE status = 'done'`) < want {
		if time.Now().After(deadline) {
			t.Fatalf("jobs never finished: %d done, want %d", hn.count(`SELECT count(*) FROM jobs WHERE status = 'done'`), want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestWebhookSyncEndToEndAndReplay(t *testing.T) {
	hn, handler := setupSync(t)
	owner := hn.newClient()
	biz := createBusiness(t, owner)
	acct := createAccount(t, owner, biz, "Fake Bank Main")
	conn := createConnection(t, owner, biz, acct, "demo-account")

	if rec := sendWebhook(t, handler, conn); rec.Code != http.StatusAccepted {
		t.Fatalf("webhook = %d %s", rec.Code, rec.Body)
	}
	waitForJobs(t, hn, 1)

	rec := owner.do("GET", apiBase+"/"+biz+"/transactions?limit=10", nil)
	var page struct {
		Items []struct {
			Amount struct {
				Amount int64 `json:"amount"`
			} `json:"amount"`
			Narration string `json:"narration"`
		} `json:"items"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(decodeEnvelope(t, rec).Data, &page) != nil || len(page.Items) != 3 {
		t.Fatalf("transactions = %d %s", rec.Code, rec.Body.String())
	}
	var total int64
	for _, item := range page.Items {
		total += item.Amount.Amount
	}
	if want := int64(125000050 - 45000000 - 50000); total != want {
		t.Fatalf("synced total %d, want %d", total, want)
	}

	// Replays, and a manual sync for the same day's window, add no rows.
	for i := 0; i < 2; i++ {
		if rec := sendWebhook(t, handler, conn); rec.Code != http.StatusAccepted {
			t.Fatalf("replay %d = %d", i, rec.Code)
		}
	}
	if rec := owner.do("POST", apiBase+"/"+biz+"/connections/"+conn+"/sync", nil); rec.Code != http.StatusAccepted {
		t.Fatalf("manual sync = %d %s", rec.Code, rec.Body)
	}
	waitForJobs(t, hn, 2) // the manual sync uses today's window, a different key from the webhook's January window
	if n := hn.count(`SELECT count(*) FROM transactions WHERE business_id = $1`, biz); n != 3 {
		t.Fatalf("rows after replays = %d, want 3", n)
	}
	if n := hn.count(`SELECT count(*) FROM jobs`); n != 2 {
		t.Fatalf("jobs = %d, want 2 (one per window)", n)
	}
	if n := hn.count(`SELECT count(*) FROM audit_events WHERE business_id = $1 AND action = 'sync_provider'`, biz); n != 3 {
		t.Fatalf("sync audit rows = %d, want 3 (two pages in the first job, one page in the second, which resumes from the stored cursor)", n)
	}
}
