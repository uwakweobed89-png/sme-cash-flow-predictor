// internal/charts/accuracy_test.go
package charts_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authn"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/charts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecast"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
)

// stubForecaster predicts the same net flow every day, with no band.
type stubForecaster struct {
	name   string
	perDay int64
}

func (s stubForecaster) Name() string { return s.name }

func (s stubForecaster) Forecast(history []forecast.DailyFlow, horizon int) (forecast.Result, error) {
	last := history[len(history)-1].Date
	points := make([]forecast.Point, horizon)
	var cum int64
	for i := range points {
		cum += s.perDay
		points[i] = forecast.Point{Date: last.AddDate(0, 0, i+1), NetKobo: s.perDay, CumLower: cum, CumMedian: cum, CumUpper: cum}
	}
	return forecast.Result{Model: s.name, Points: points}, nil
}

func flatHistory(days int, perDay int64) []forecast.DailyFlow {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]forecast.DailyFlow, days)
	for i := range out {
		out[i] = forecast.DailyFlow{Date: start.AddDate(0, 0, i), NetKobo: perDay}
	}
	return out
}

// seedProfile loads a generated profile as one ledger transaction per day and returns a service whose
// clock makes the profile's last day the as_of day.
func (e *env) seedProfile(t *testing.T, biz uuid.UUID, series []forecast.DailyFlow) *charts.Service {
	t.Helper()
	account := e.account(t, biz, "Main", 0)
	days := make([]time.Time, len(series))
	amounts := make([]int64, len(series))
	for i, d := range series {
		days[i], amounts[i] = d.Date, d.NetKobo
	}
	if _, err := e.pool.Exec(e.ctx, `
		INSERT INTO transactions (business_id, account_id, source, external_id, posted_on, amount_kobo, narration, category, category_rule, categorizer_version)
		SELECT $1, $2, 'csv', 'p' || i, d, n, 'seed', 'uncategorized', 'none', 1
		FROM unnest($3::date[], $4::bigint[]) WITH ORDINALITY AS x(d, n, i)`, biz, account, days, amounts); err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return series[len(series)-1].Date.AddDate(0, 0, 1).Add(12 * time.Hour) }
	return charts.NewService(e.pool, forecastrun.NewService(e.pool).WithClock(clock)).WithClock(clock)
}

func TestAccuracyEmptyBusinessIsEmpty(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.Accuracy(e.ctx, e.biz)
	if err != nil || got.State != charts.StateEmpty || got.Models == nil || len(got.Models) != 0 || got.Origins != 0 || !got.Experimental {
		t.Fatalf("no transactions: %+v, %v; want empty state with a non-nil empty models list", got, err)
	}
}

func TestAccuracyInsufficientHistoryState(t *testing.T) {
	e := newEnv(t)
	short := flatHistory(forecast.MinHistoryDays+30-1, 1000)
	svc := e.seedProfile(t, e.biz, short)
	got, err := svc.Accuracy(e.ctx, e.biz)
	if err != nil || got.State != charts.StateInsufficientHistory || got.Models == nil || len(got.Models) != 0 || got.Origins != 0 || !got.Experimental {
		t.Fatalf("%d days: %+v, %v; want insufficient_history with models [] and 0 origins", len(short), got, err)
	}
	raw, err := json.Marshal(got)
	if err != nil || !strings.Contains(string(raw), `"models":[]`) {
		t.Fatalf("json %s, %v; want models as an empty array", raw, err)
	}
}

func TestAccuracyMatchesBacktestOnSeededProfile(t *testing.T) {
	e := newEnv(t)
	series := forecast.SteadyRetail.Generate()
	svc := e.seedProfile(t, e.biz, series)
	got, err := svc.Accuracy(e.ctx, e.biz)
	if err != nil || got.State != charts.StateOK || got.Currency != "NGN" {
		t.Fatalf("accuracy: %+v, %v", got, err)
	}
	want, err := forecast.Backtest("direct", series, []forecast.Forecaster{forecast.Baseline{}, forecast.Naive{}, forecast.Zero{}, forecast.TrailingMean{}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Origins != want.Origins || len(got.Models) != len(want.Models) {
		t.Fatalf("origins %d models %d, want %d and %d", got.Origins, len(got.Models), want.Origins, len(want.Models))
	}
	for i, model := range want.Models {
		have := got.Models[i]
		if have.Model != model.Model || have.HasBand != model.HasBand || have.OverallCumMAEKobo != int64(math.Round(model.OverallCumMAE)) || len(have.Horizons) != len(model.Horizons) {
			t.Fatalf("model %d = %+v, want %s overall %v", i, have, model.Model, model.OverallCumMAE)
		}
		for h, score := range model.Horizons {
			if have.Horizons[h].Horizon != score.Horizon || have.Horizons[h].CumMAEKobo != int64(math.Round(score.CumMAE)) ||
				have.Horizons[h].CoverageBPS != int(math.Round(score.Coverage*10000)) {
				t.Fatalf("model %s horizon %d = %+v, want %+v", model.Model, h+1, have.Horizons[h], score)
			}
		}
	}
	// docs/forecast-backtest.md: on this profile the baseline does not beat the zero benchmark.
	if got.BaselineBeatsZero {
		t.Fatal("baseline_beats_zero is true on steady retail, which the committed backtest says is false")
	}
	if got.Models[0].Model != (forecast.Baseline{}).Name() || !got.Models[0].HasBand {
		t.Fatalf("first model %+v, want the baseline with a band", got.Models[0])
	}
}

func TestAccuracyBaselineBeatsZeroFlagFollowsScores(t *testing.T) {
	history := flatHistory(120, 1000)
	zero := stubForecaster{name: forecast.Zero{}.Name(), perDay: 0}
	for _, tc := range []struct {
		name     string
		baseline int64
		want     bool
	}{
		{"baseline exact, zero wrong", 1000, true},
		{"baseline worse than zero", 9000, false},
	} {
		got, err := charts.ScoreAccuracy(history, []forecast.Forecaster{stubForecaster{name: forecast.Baseline{}.Name(), perDay: tc.baseline}, zero})
		if err != nil || got.State != charts.StateOK {
			t.Fatalf("%s: %+v, %v", tc.name, got, err)
		}
		if got.BaselineBeatsZero != tc.want {
			t.Errorf("%s: baseline_beats_zero = %v, want %v (%+v)", tc.name, got.BaselineBeatsZero, tc.want, got.Models)
		}
	}
	// A tie is not a win.
	tie, err := charts.ScoreAccuracy(history, []forecast.Forecaster{stubForecaster{name: forecast.Baseline{}.Name(), perDay: 0}, zero})
	if err != nil || tie.BaselineBeatsZero {
		t.Fatalf("tie: %+v, %v; want false", tie, err)
	}
}

func TestAccuracyAlwaysExperimental(t *testing.T) {
	e := newEnv(t)
	history := flatHistory(120, 1000)
	ok, err := charts.ScoreAccuracy(history, []forecast.Forecaster{stubForecaster{name: forecast.Baseline{}.Name(), perDay: 1000}})
	if err != nil || ok.State != charts.StateOK || !ok.Experimental || ok.Note != charts.AccuracyNote {
		t.Fatalf("ok state: %+v, %v", ok, err)
	}
	empty, err := e.svc.Accuracy(e.ctx, e.biz)
	if err != nil || !empty.Experimental || empty.Note != charts.AccuracyNote {
		t.Fatalf("empty state: %+v, %v", empty, err)
	}
	for _, dash := range []string{"—", "–", " - "} {
		if strings.Contains(charts.AccuracyNote, dash) {
			t.Errorf("note contains a dash used as punctuation: %q", charts.AccuracyNote)
		}
	}
}

// TestAccuracyCostOfOneYear measures one 365-day call. It asserts nothing about time: run it with -v and read
// the elapsed figure it logs.
func TestAccuracyCostOfOneYear(t *testing.T) {
	e := newEnv(t)
	svc := e.seedProfile(t, e.biz, forecast.SteadyRetail.Generate())
	start := time.Now()
	got, err := svc.Accuracy(e.ctx, e.biz)
	elapsed := time.Since(start)
	if err != nil || got.State != charts.StateOK {
		t.Fatalf("accuracy: %+v, %v", got, err)
	}
	t.Logf("one 365-day accuracy call (%d origins, 4 models): %s", got.Origins, elapsed)
}

// denyRole is a lookup for a caller with no membership in the business.
type denyRole struct{}

func (denyRole) RoleFor(context.Context, uuid.UUID, uuid.UUID) (authz.Role, error) {
	return "", authz.ErrNoMembership
}

// serveAccuracy sends GET /charts/forecast-accuracy<query> through the real route chain.
func (e *env) serveAccuracy(t *testing.T, svc *charts.Service, lookup authz.RoleLookup, query string) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithUserID(r.Context(), e.user)))
		})
	})
	router.Route("/businesses/{business_id}/charts", charts.Routes(svc, lookup, nopAudit{},
		slog.New(slog.NewTextHandler(io.Discard, nil)), nil))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/businesses/"+e.biz.String()+"/charts/forecast-accuracy"+query, nil))
	return rec
}

func TestAccuracyRouteRejectsUnknownAndRepeatedParameters(t *testing.T) {
	e := newEnv(t)
	for _, query := range []string{"?x=1", "?x=1&x=2"} {
		rec := e.serveAccuracy(t, e.svc, fixedRole{authz.RoleViewer}, query)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_request") {
			t.Errorf("GET forecast-accuracy%s = %d %s, want 400 invalid_request", query, rec.Code, rec.Body.String())
		}
	}
}

func TestAccuracyRouteEmptyBusinessIsEmptyWithNonNullModels(t *testing.T) {
	e := newEnv(t)
	rec := e.serveAccuracy(t, e.svc, fixedRole{authz.RoleViewer}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s, want 200", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			State        string            `json:"state"`
			Experimental bool              `json:"experimental"`
			Models       []json.RawMessage `json:"models"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Data.State != "empty" || !body.Data.Experimental || body.Data.Models == nil || len(body.Data.Models) != 0 {
		t.Fatalf("body %s, %v; want state empty, experimental true, models []", rec.Body.String(), err)
	}
}

func TestAccuracyRouteStrangerGets404AndViewerGets200(t *testing.T) {
	e := newEnv(t)
	if rec := e.serveAccuracy(t, e.svc, denyRole{}, ""); rec.Code != http.StatusNotFound {
		t.Errorf("stranger = %d %s, want 404", rec.Code, rec.Body.String())
	}
	if rec := e.serveAccuracy(t, e.svc, fixedRole{authz.RoleViewer}, ""); rec.Code != http.StatusOK {
		t.Errorf("viewer = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

func TestAccuracyRouteSeededHistoryReturnsBaselineFirst(t *testing.T) {
	e := newEnv(t)
	svc := e.seedProfile(t, e.biz, forecast.SteadyRetail.Generate())
	rec := e.serveAccuracy(t, svc, fixedRole{authz.RoleViewer}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s, want 200", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			State  string `json:"state"`
			Models []struct {
				Model string `json:"model"`
			} `json:"models"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Data.State != "ok" || len(body.Data.Models) == 0 || body.Data.Models[0].Model != (forecast.Baseline{}).Name() {
		t.Fatalf("body %s, %v; want state ok with the baseline first", rec.Body.String(), err)
	}
}
