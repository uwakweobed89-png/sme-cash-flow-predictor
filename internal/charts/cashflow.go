// internal/charts/cashflow.go
package charts

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	PeriodWeek  = "week"
	PeriodMonth = "month"

	MinFlowPeriods = 1
	MaxFlowPeriods = 24
)

// periodStep maps each allowed period to the interval between bucket starts. date_trunc('week') starts on
// Monday UTC. The map is also the whitelist: nothing else reaches the query.
var periodStep = map[string]string{PeriodWeek: "1 week", PeriodMonth: "1 month"}

// FlowPeriod is one bucket. OutflowKobo is a positive magnitude; NetKobo is signed (inflow minus outflow).
type FlowPeriod struct {
	Start       time.Time `json:"start"`
	InflowKobo  int64     `json:"inflow_kobo"`
	OutflowKobo int64     `json:"outflow_kobo"`
	NetKobo     int64     `json:"net_kobo"`
}

// CashFlow is inflow and outflow per week or month, ending with the period that contains asOf.
type CashFlow struct {
	State    State        `json:"state"`
	Currency string       `json:"currency"`
	Period   string       `json:"period"`
	Periods  []FlowPeriod `json:"periods"`
}

// flowSQL buckets live-account transactions into periods in one statement. The last bucket is the period
// containing asOf and holds only days up to asOf. Periods with no transactions appear with zeros; has_history
// is true when any live account has a transaction up to asOf, so a business with none is reported empty.
const flowSQL = `
	WITH flows AS (
		SELECT t.posted_on, t.amount_kobo FROM transactions t
		JOIN financial_accounts a ON a.id = t.account_id AND a.business_id = t.business_id
		WHERE t.business_id = $1 AND a.deleted_at IS NULL AND t.posted_on <= $2::date
	), bounds AS (
		SELECT date_trunc($3, $2::date) - (($5::int - 1) * $4::interval) AS first_start
	), bucketed AS (
		SELECT date_trunc($3, f.posted_on)::date AS start,
		       COALESCE(sum(f.amount_kobo) FILTER (WHERE f.amount_kobo > 0), 0)::bigint AS inflow,
		       COALESCE(-sum(f.amount_kobo) FILTER (WHERE f.amount_kobo < 0), 0)::bigint AS outflow
		FROM flows f, bounds b
		WHERE f.posted_on >= b.first_start::date
		GROUP BY 1
	)
	SELECT p.start::date, COALESCE(k.inflow, 0), COALESCE(k.outflow, 0), EXISTS (SELECT 1 FROM flows)
	FROM bounds b,
	     generate_series(b.first_start, date_trunc($3, $2::date), $4::interval) AS p(start)
	LEFT JOIN bucketed k ON k.start = p.start::date
	ORDER BY p.start`

// CashFlow returns the last periods weeks or months of inflow and outflow up to yesterday UTC.
func (s *Service) CashFlow(ctx context.Context, businessID uuid.UUID, period string, periods int) (CashFlow, error) {
	step, ok := periodStep[period]
	if !ok || periods < MinFlowPeriods || periods > MaxFlowPeriods {
		return CashFlow{}, ErrInvalid
	}
	rows, err := s.pool.Query(ctx, flowSQL, businessID, s.asOf(), period, step, periods)
	if err != nil {
		return CashFlow{}, fmt.Errorf("cash flow query: %w", err)
	}
	defer rows.Close()

	out := CashFlow{State: StateEmpty, Currency: currency, Period: period, Periods: []FlowPeriod{}}
	buckets := make([]FlowPeriod, 0, periods)
	hasHistory := false
	for rows.Next() {
		var bucket FlowPeriod
		var history bool
		if err := rows.Scan(&bucket.Start, &bucket.InflowKobo, &bucket.OutflowKobo, &history); err != nil {
			return CashFlow{}, fmt.Errorf("cash flow scan: %w", err)
		}
		bucket.NetKobo = bucket.InflowKobo - bucket.OutflowKobo
		hasHistory = history
		buckets = append(buckets, bucket)
	}
	if err := rows.Err(); err != nil {
		return CashFlow{}, fmt.Errorf("cash flow rows: %w", err)
	}
	if hasHistory {
		out.State, out.Periods = StateOK, buckets
	}
	return out, nil
}
