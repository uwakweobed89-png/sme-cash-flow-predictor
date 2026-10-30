// cmd/api/main.go
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/business"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/config"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/connections"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/charts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/demo"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/jobs"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/ledger"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider/fake"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/providersync"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/server"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/webhook"
)

const (
	dbConnectTimeout = 5 * time.Second
	shutdownTimeout  = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, logger, os.Getenv)
	stop()
	if err != nil {
		logger.Error("api stopped", "error", err.Error())
		os.Exit(1)
	}
}

// newRegistry builds the provider registry. The fake provider is a MOCK, so it is registered only outside
// production, only when APP_ENV was set explicitly (it defaults to development) and only when its webhook
// secret is configured.
func newRegistry(cfg config.Config) *provider.Registry {
	if cfg.EnvSet && (cfg.Env == "development" || cfg.Env == "staging") && cfg.FakeProviderSecret != "" {
		return provider.NewRegistry(fake.New([]byte(cfg.FakeProviderSecret), fake.DemoFixtures()))
	}
	return provider.NewRegistry()
}

func run(ctx context.Context, logger *slog.Logger, getenv func(string) string) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	logger.Info("starting", "config", cfg)

	// Validate the database URL through the sanitised parser before any other code touches it.
	if err := db.ValidateURL(cfg.DatabaseURL); err != nil {
		return err
	}
	if err := db.ValidateURL(cfg.MigrateDatabaseURL); err != nil {
		return err
	}

	verifier, err := authn.NewJWKSVerifier(ctx, cfg.SupabaseURL)
	if err != nil {
		return fmt.Errorf("create token verifier: %w", err)
	}
	if err := db.Migrate(ctx, cfg.MigrateDatabaseURL); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	connectCtx, cancelConnect := context.WithTimeout(ctx, dbConnectTimeout)
	pool, err := db.Connect(connectCtx, cfg.DatabaseURL)
	cancelConnect()
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()

	registry := newRegistry(cfg)
	queue := jobs.NewQueue(pool)
	syncSpec := providersync.Spec
	ledgerSvc := ledger.NewService(pool)
	syncSpec.Handler = providersync.EnqueueForecastAfter(providersync.NewHandler(pool, registry, ledgerSvc), pool, queue)
	// One forecast service serves the worker and the HTTP server, so a manual run also queues its
	// danger-zone evaluation.
	forecastSvc := forecastrun.NewService(pool).WithOnCreate(alerts.OnRunCreated(queue))
	forecastSpec := forecastrun.JobSpec
	forecastSpec.Handler = forecastSvc.NewJobHandler()
	alertSpec := alerts.JobSpec
	alertSpec.Handler = alerts.NewJobHandler(alerts.NewService(pool))
	worker := jobs.NewWorker(queue, map[string]jobs.Spec{
		providersync.JobType: syncSpec, forecastrun.JobType: forecastSpec, alerts.JobType: alertSpec,
	}, logger)
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		if err := worker.Run(workerCtx); err != nil {
			logger.Error("job worker stopped", "error", err.Error())
		}
	}()
	// Runs before pool.Close: the worker may still be recording a result.
	defer func() {
		stopWorker()
		<-workerDone
	}()

	// A reserve change queues a re-evaluation of the open alert in the same transaction as the change.
	businessSvc := business.NewService(pool).WithOnReserveChange(alerts.OnReserveChanged(queue))
	alertsSvc := alerts.NewService(pool)
	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: server.New(server.Deps{
			Logger: logger, DB: pool, Verifier: verifier,
			Businesses: businessSvc, Ledger: ledgerSvc, Forecasts: forecastSvc, Alerts: alertsSvc, Charts: charts.NewService(pool, forecastSvc), Auditor: pool, TrustProxy: cfg.TrustProxy,
			Demo:        demo.NewService(pool, businessSvc, ledgerSvc, forecastSvc, alertsSvc),
			Connections: connections.NewService(pool, queue, registry),
			Webhooks:    &webhook.Deps{Registry: registry, Queue: queue, Pool: pool, Logger: logger},
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
