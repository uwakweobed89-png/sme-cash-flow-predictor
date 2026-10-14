// internal/ledger/transactions.go
package ledger

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const transactionColumns = `id, account_id, posted_on, amount_kobo, narration, category, created_at`

type scanner interface{ Scan(dest ...any) error }

func scanTransaction(row scanner) (Transaction, error) {
	var tx Transaction
	var day time.Time
	var kobo int64
	if err := row.Scan(&tx.ID, &tx.AccountID, &day, &kobo, &tx.Narration, &tx.Category, &tx.CreatedAt); err != nil {
		return Transaction{}, err
	}
	tx.PostedOn = day.Format("2006-01-02")
	tx.Amount = money.NGN(money.Kobo(kobo))
	return tx, nil
}

// ListTransactions pages through the business's transactions newest first by (posted_on, id).
// cursor is empty for the first page. Authorization is the route's job; business_id scoping here is
// defence in depth, so a foreign cursor or account id can only ever return this business's rows.
func (s *Service) ListTransactions(ctx context.Context, businessID uuid.UUID, accountID *uuid.UUID, limit int, cursorText string) (TransactionPage, error) {
	if limit < 1 || limit > MaxPageSize {
		return TransactionPage{}, ErrInvalidLimit
	}
	var afterDay *time.Time
	var afterID *uuid.UUID
	if cursorText != "" {
		day, id, err := decodeCursor(cursorText)
		if err != nil {
			return TransactionPage{}, err
		}
		afterDay, afterID = &day, &id
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+transactionColumns+`
		FROM transactions
		WHERE business_id = $1
		  AND ($2::uuid IS NULL OR account_id = $2::uuid)
		  AND ($3::date IS NULL OR (posted_on, id) < ($3::date, $4::uuid))
		ORDER BY posted_on DESC, id DESC
		LIMIT $5`, businessID, accountID, afterDay, afterID, limit+1)
	if err != nil {
		return TransactionPage{}, expose(err)
	}
	defer rows.Close()
	page := TransactionPage{Items: []Transaction{}}
	for rows.Next() {
		tx, err := scanTransaction(rows)
		if err != nil {
			return TransactionPage{}, expose(err)
		}
		page.Items = append(page.Items, tx)
	}
	if err := rows.Err(); err != nil {
		return TransactionPage{}, expose(err)
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		day, _ := time.Parse("2006-01-02", last.PostedOn) // formatted by scanTransaction
		next := encodeCursor(day, last.ID)
		page.NextCursor = &next
	}
	return page, nil
}

// GetTransaction returns one transaction of this business, or ErrNotFound for any other id.
func (s *Service) GetTransaction(ctx context.Context, businessID, id uuid.UUID) (Transaction, error) {
	tx, err := scanTransaction(s.pool.QueryRow(ctx,
		`SELECT `+transactionColumns+` FROM transactions WHERE id = $1 AND business_id = $2`, id, businessID))
	if err != nil {
		return Transaction{}, expose(notFoundOr(err))
	}
	return tx, nil
}
