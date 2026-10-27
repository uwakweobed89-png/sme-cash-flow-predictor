// internal/charts/forecast_test.go
package charts_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/alerts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/charts"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/forecastrun"
)

const testHorizon = 30

// seedRun stores a sealed forecast run for the env business: as_of asOf, one point per day with the given
// bands (index 0 is asOf+1). It returns the run's points the way the service reads them.
func (e *env) seedRun(t *testing.T, asOf string, horizon int, lowers, medians, uppers []int64) {
	t.Helper()
	var id string
	tx, err := e.pool.Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(e.ctx) //nolint:errcheck // rollback after commit is a no-op
	if err := tx.QueryRow(e.ctx, `
		INSERT INTO forecast_runs (business_id, requested_by, model, model_params, as_of, horizon_days, history_days, input_hash, opening_balance_kobo)
		VALUES ($1, $2, 'baseline', 'p=' || gen_random_uuid()::text, $3::date, $4, 60, repeat('a', 64), 0) RETURNING id::text`,
		e.biz, e.user, asOf, horizon).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(e.ctx, `
		INSERT INTO forecast_points (run_id, business_id, day, net_kobo, balance_lower_kobo, balance_median_kobo, balance_upper_kobo)
		SELECT $1::uuid, $2, $3::date + x.g::int, 0, x.l, x.m, x.u
		FROM unnest($4::bigint[], $5::bigint[], $6::bigint[]) WITH ORDINALITY AS x(l, m, u, g)`,
		id, e.biz, asOf, lowers, medians, uppers); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(e.ctx); err != nil {
		t.Fatal(err)
	}
}

func (e *env) caller() forecastrun.Caller {
	return forecastrun.Caller{UserID: e.user, RequestID: "test"}
}

func (e *env) setReserve(t *testing.T, reserve int64) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx, `UPDATE businesses SET operating_reserve_kobo = $2 WHERE id = $1`, e.biz, reserve); err != nil {
		t.Fatal(err)
	}
}

// ramp builds a 30 day band: lower falls 1000 a day from start, median is lower+500, upper is lower+1000.
func ramp(start int64) (lowers, medians, uppers []int64) {
	for i := 0; i < testHorizon; i++ {
		lower := start - int64(i)*1000
		lowers = append(lowers, lower)
		medians = append(medians, lower+500)
		uppers = append(uppers, lower+1000)
	}
	return lowers, medians, uppers
}

func TestForecastChartNeverReturnsAPointWithoutBand(t *testing.T) {
	e := newEnv(t)
	lowers, medians, uppers := ramp(50000)
	e.seedRun(t, "2026-10-27", testHorizon, lowers, medians, uppers)
	got, err := e.svc.Forecast(e.ctx, e.caller(), e.biz, testHorizon)
	if err != nil || got.State != charts.StateOK || len(got.Forecast) != testHorizon {
		t.Fatalf("forecast: %+v, %v", got, err)
	}
	for i, p := range got.Forecast {
		if p.LowerKobo > p.MedianKobo || p.MedianKobo > p.UpperKobo {
			t.Errorf("point %d band out of order: %+v", i, p)
		}
		if want := day("2026-10-28").AddDate(0, 0, i); !p.Day.Equal(want) {
			t.Errorf("point %d day %s, want %s", i, p.Day, want)
		}
	}
}

func TestForecastChartNoRunIsNoForecastStateWithEmptyArrays(t *testing.T) {
	e := newEnv(t)
	e.setReserve(t, 12345)
	got, err := e.svc.Forecast(e.ctx, e.caller(), e.biz, testHorizon)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != charts.StateNoForecast || !got.Experimental || got.Actual == nil || got.Forecast == nil ||
		len(got.Actual) != 0 || len(got.Forecast) != 0 || got.ReserveKobo != 12345 || got.FirstBreachDay != nil {
		t.Fatalf("no run: %+v; want no_forecast, experimental, empty non-nil arrays, reserve reported", got)
	}
	rec := e.get(t, "/forecast")
	var body struct {
		Data struct {
			State    string            `json:"state"`
			Actual   []json.RawMessage `json:"actual"`
			Forecast []json.RawMessage `json:"forecast"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK || body.Data.State != "no_forecast" ||
		body.Data.Actual == nil || body.Data.Forecast == nil {
		t.Fatalf("GET forecast = %d %s; want 200 no_forecast with [] arrays", rec.Code, rec.Body.String())
	}
}

func TestForecastChartCarriesReserveAndBreachDay(t *testing.T) {
	e := newEnv(t)
	lowers, medians, uppers := ramp(50000)
	e.seedRun(t, "2026-10-27", testHorizon, lowers, medians, uppers)

	// Reserve exactly equal to the day-3 lower bound (48000): equal is not a breach, so the first breach is day 4.
	e.setReserve(t, 48000)
	got, err := e.svc.Forecast(e.ctx, e.caller(), e.biz, testHorizon)
	if err != nil {
		t.Fatal(err)
	}
	run, err := forecastrun.NewService(e.pool).WithClock(func() time.Time { return today }).Latest(e.ctx, e.caller(), e.biz, testHorizon)
	if err != nil {
		t.Fatal(err)
	}
	breach, found := alerts.FindBreach(run.Points, 48000)
	if !found || got.FirstBreachDay == nil || !got.FirstBreachDay.Equal(breach.Day) || got.ReserveKobo != 48000 {
		t.Fatalf("chart %+v, alert rule %+v found=%v; must agree", got, breach, found)
	}
	if want := day("2026-10-31"); !got.FirstBreachDay.Equal(want) {
		t.Errorf("first breach %s, want %s", got.FirstBreachDay, want)
	}

	// Reserve below every lower bound: no breach day.
	e.setReserve(t, 0)
	got, err = e.svc.Forecast(e.ctx, e.caller(), e.biz, testHorizon)
	if err != nil || got.FirstBreachDay != nil {
		t.Fatalf("reserve 0: %+v, %v; want no breach day", got, err)
	}
}

func TestForecastChartActualEndsOnAsOf(t *testing.T) {
	e := newEnv(t)
	a := e.account(t, e.biz, "A", 100000)
	e.tx(t, e.biz, a, "2026-10-20", 5000)
	e.tx(t, e.biz, a, "2026-10-26", 700) // after the run's as_of
	lowers, medians, uppers := ramp(50000)
	e.seedRun(t, "2026-10-24", testHorizon, lowers, medians, uppers)

	got, err := e.svc.Forecast(e.ctx, e.caller(), e.biz, testHorizon)
	if err != nil || got.State != charts.StateOK || len(got.Actual) != 30 {
		t.Fatalf("forecast: %+v, %v", got, err)
	}
	last := got.Actual[len(got.Actual)-1]
	if !last.Day.Equal(day("2026-10-24")) || last.BalanceKobo != 105000 {
		t.Errorf("last actual %s %d, want 2026-10-24 105000 (the 26 Oct transaction is after as_of)", last.Day, last.BalanceKobo)
	}
	if first := got.Actual[0]; !first.Day.Equal(day("2026-09-25")) {
		t.Errorf("first actual %s, want 2026-09-25", first.Day)
	}
	if !got.AsOf.Equal(day("2026-10-24")) || got.StaleDays != 3 || got.HorizonDays != testHorizon {
		t.Errorf("as_of %s stale %d horizon %d, want 2026-10-24, 3, 30", got.AsOf, got.StaleDays, got.HorizonDays)
	}
}

func TestForecastChartAlwaysExperimental(t *testing.T) {
	e := newEnv(t)
	lowers, medians, uppers := ramp(50000)
	e.seedRun(t, "2026-10-27", testHorizon, lowers, medians, uppers)
	rec := e.get(t, "/forecast")
	var body struct {
		Data struct {
			Experimental bool `json:"experimental"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK || !body.Data.Experimental {
		t.Fatalf("GET forecast = %d %s; want experimental true", rec.Code, rec.Body.String())
	}
}

func TestForecastChartBadHorizon400(t *testing.T) {
	e := newEnv(t)
	for _, query := range []string{"?horizon_days=0", "?horizon_days=31", "?horizon_days=x", "?horizon_days=", "?horizon_days=7&horizon_days=14", "?bogus=1"} {
		if rec := e.get(t, "/forecast"+query); rec.Code != http.StatusBadRequest {
			t.Errorf("GET forecast%s = %d %s, want 400", query, rec.Code, rec.Body.String())
		}
	}
	for _, query := range []string{"", "?horizon_days=7", "?horizon_days=90"} {
		if rec := e.get(t, "/forecast"+query); rec.Code != http.StatusOK {
			t.Errorf("GET forecast%s = %d %s, want 200", query, rec.Code, rec.Body.String())
		}
	}
	if _, err := e.svc.Forecast(e.ctx, e.caller(), e.biz, 31); err == nil {
		t.Error("service accepted horizon 31")
	}
}
