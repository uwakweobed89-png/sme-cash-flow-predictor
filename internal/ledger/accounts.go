// internal/ledger/accounts.go
package ledger

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/money"
)

const (
	uniqueViolation = "23505"
	maxAccountName  = 80

	lineSeparator      = 0x2028
	paragraphSeparator = 0x2029
)

type accountState struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Kind    string    `json:"kind"`
	Opening int64     `json:"opening_balance_kobo"`
}

func cleanAccountName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxAccountName {
		return "", ErrInvalidAccount
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == lineSeparator || r == paragraphSeparator {
			return "", ErrInvalidAccount
		}
	}
	return name, nil
}

func validKind(kind string) bool { return kind == "bank" || kind == "cash" || kind == "wallet" }

// CreateAccount adds a financial account. The business row is locked FOR UPDATE so two concurrent
// creations cannot both pass the per-business cap, and the role is re-read under lock.
func (s *Service) CreateAccount(ctx context.Context, c Caller, businessID uuid.UUID, name, kind string, opening money.Kobo) (Account, error) {
	clean, err := cleanAccountName(name)
	if err != nil {
		return Account{}, err
	}
	if !validKind(kind) || opening > money.MaxKobo || opening < -money.MaxKobo {
		return Account{}, ErrInvalidAccount
	}
	var acct Account
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var live int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, businessID).Scan(&live); err != nil {
			return notFoundOr(err)
		}
		if err := requireRole(ctx, tx, c, businessID, authz.CreateFinancialAccount); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM financial_accounts WHERE business_id = $1 AND deleted_at IS NULL`, businessID).Scan(&count); err != nil {
			return err
		}
		if count >= MaxAccountsPerBusiness {
			return ErrAccountLimit
		}
		var openingKobo int64
		err := tx.QueryRow(ctx, `
			INSERT INTO financial_accounts (business_id, name, kind, opening_balance_kobo, created_by)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, name, kind, opening_balance_kobo, created_at`,
			businessID, clean, kind, int64(opening), c.UserID).
			Scan(&acct.ID, &acct.Name, &acct.Kind, &openingKobo, &acct.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
				return ErrAccountExists
			}
			return err
		}
		acct.Opening, acct.Balance = money.NGN(money.Kobo(openingKobo)), money.NGN(money.Kobo(openingKobo))
		return auditAllowed(ctx, tx, c, businessID, "financial_account", acct.ID.String(), string(authz.CreateFinancialAccount),
			nil, accountState{ID: acct.ID, Name: acct.Name, Kind: acct.Kind, Opening: openingKobo})
	})
	if err != nil {
		return Account{}, expose(err)
	}
	return acct, nil
}

// ListAccounts returns the business's live accounts with balances. Authorization is the route's job.
func (s *Service) ListAccounts(ctx context.Context, businessID uuid.UUID) ([]Account, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.name, a.kind, a.opening_balance_kobo, a.created_at,
		       (a.opening_balance_kobo + COALESCE(SUM(t.amount_kobo), 0))::text
		FROM financial_accounts a LEFT JOIN transactions t ON t.account_id = a.id
		WHERE a.business_id = $1 AND a.deleted_at IS NULL
		GROUP BY a.id
		ORDER BY a.created_at, a.id
		LIMIT $2`, businessID, MaxAccountsPerBusiness)
	if err != nil {
		return nil, expose(err)
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
		var opening int64
		var balanceText string
		if err := rows.Scan(&a.ID, &a.Name, &a.Kind, &opening, &a.CreatedAt, &balanceText); err != nil {
			return nil, expose(err)
		}
		balance, err := parseBalance(balanceText)
		if err != nil {
			return nil, expose(err)
		}
		a.Opening, a.Balance = money.NGN(money.Kobo(opening)), money.NGN(balance)
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, expose(err)
	}
	return out, nil
}
