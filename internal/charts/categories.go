// internal/charts/categories.go
package charts

import (
	"context"
	"fmt"
	"math/big"
	"sort"

	"github.com/google/uuid"
)

const (
	DirectionOut = "out"
	DirectionIn  = "in"

	MinCategoryDays    = 7
	MaxCategoryDays    = 365
	topCategories      = 6
	otherCategory      = "other"
	totalBasisPoints   = 10000
	categoriesCapacity = topCategories + 1
)

// CategoryShare is one category's total and its share in basis points of the chart total.
type CategoryShare struct {
	Category  string `json:"category"`
	TotalKobo int64  `json:"total_kobo"`
	ShareBPS  int    `json:"share_bps"`
}

// Categories is outflow (or inflow) by category over the last Days days ending on asOf. Totals are positive
// magnitudes. Shares are integer basis points that sum to exactly 10000.
type Categories struct {
	State     State           `json:"state"`
	Currency  string          `json:"currency"`
	Direction string          `json:"direction"`
	Days      int             `json:"days"`
	Items     []CategoryShare `json:"items"`
}

// categorySQL totals live-account transactions per category in the window. The sign filter is chosen by the
// $4 flag, never by text from the caller. Order is total descending then name, so ties are stable.
// The ledger categorizer has a small fixed set of categories, so no row limit is needed.
const categorySQL = `
	SELECT t.category, sum(abs(t.amount_kobo))::bigint AS total
	FROM transactions t
	JOIN financial_accounts a ON a.id = t.account_id AND a.business_id = t.business_id
	WHERE t.business_id = $1 AND a.deleted_at IS NULL
	  AND t.posted_on BETWEEN $2::date AND $3::date
	  AND (($4::boolean AND t.amount_kobo < 0) OR (NOT $4::boolean AND t.amount_kobo > 0))
	GROUP BY t.category
	ORDER BY total DESC, t.category ASC`

// Categories returns the category breakdown for the last days days up to yesterday UTC.
func (s *Service) Categories(ctx context.Context, businessID uuid.UUID, days int, direction string) (Categories, error) {
	if days < MinCategoryDays || days > MaxCategoryDays || (direction != DirectionOut && direction != DirectionIn) {
		return Categories{}, ErrInvalid
	}
	end := s.asOf()
	start := end.AddDate(0, 0, -(days - 1))
	rows, err := s.pool.Query(ctx, categorySQL, businessID, start, end, direction == DirectionOut)
	if err != nil {
		return Categories{}, fmt.Errorf("categories query: %w", err)
	}
	defer rows.Close()

	var all []CategoryShare
	for rows.Next() {
		var item CategoryShare
		if err := rows.Scan(&item.Category, &item.TotalKobo); err != nil {
			return Categories{}, fmt.Errorf("categories scan: %w", err)
		}
		all = append(all, item)
	}
	if err := rows.Err(); err != nil {
		return Categories{}, fmt.Errorf("categories rows: %w", err)
	}

	out := Categories{State: StateEmpty, Currency: currency, Direction: direction, Days: days, Items: []CategoryShare{}}
	if len(all) == 0 {
		return out, nil
	}
	items, err := topWithOther(all)
	if err != nil {
		return Categories{}, err
	}
	out.State, out.Items = StateOK, items
	return out, nil
}

// topWithOther keeps the first topCategories rows (already ordered) and folds the rest into one "other" row,
// then assigns shares.
func topWithOther(all []CategoryShare) ([]CategoryShare, error) {
	items := make([]CategoryShare, 0, categoriesCapacity)
	items = append(items, all[:min(len(all), topCategories)]...)
	if len(all) > topCategories {
		other := CategoryShare{Category: otherCategory}
		for _, rest := range all[topCategories:] {
			if rest.TotalKobo > 1<<63-1-other.TotalKobo {
				return nil, fmt.Errorf("categories total overflows int64")
			}
			other.TotalKobo += rest.TotalKobo
		}
		items = append(items, other)
	}
	if err := assignShares(items); err != nil {
		return nil, err
	}
	return items, nil
}

// assignShares sets ShareBPS by largest-remainder rounding so the shares sum to exactly 10000. Each share
// starts at floor(total*10000/sum); the leftover basis points go one each to the largest remainders, ties
// broken by position (the items are already ordered by total then name). big.Int keeps total*10000 from
// overflowing.
func assignShares(items []CategoryShare) error {
	sum := new(big.Int)
	for _, item := range items {
		sum.Add(sum, big.NewInt(item.TotalKobo))
	}
	if sum.Sign() <= 0 {
		return fmt.Errorf("categories total is not positive")
	}
	remainders := make([]*big.Int, len(items))
	assigned := 0
	for i, item := range items {
		scaled := new(big.Int).Mul(big.NewInt(item.TotalKobo), big.NewInt(totalBasisPoints))
		quotient, remainder := new(big.Int).QuoRem(scaled, sum, new(big.Int))
		items[i].ShareBPS = int(quotient.Int64())
		remainders[i] = remainder
		assigned += items[i].ShareBPS
	}
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return remainders[order[a]].Cmp(remainders[order[b]]) > 0 })
	for _, index := range order[:totalBasisPoints-assigned] {
		items[index].ShareBPS++
	}
	return nil
}
