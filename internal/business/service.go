// internal/business/service.go
package business

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/audit"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/authz"
	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/db"
)

const uniqueViolation = "23505"

// Audit snapshots are explicit and small: ids, role and name only.
type businessState struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// OperatingReserveKobo is recorded only on updates that touch the reserve.
	OperatingReserveKobo *int64 `json:"operating_reserve_kobo,omitempty"`
}

type memberState struct {
	UserID uuid.UUID  `json:"user_id"`
	Role   authz.Role `json:"role"`
}

type roleState struct {
	Role authz.Role `json:"role"`
}

// OnReserveChange runs inside the transaction that changes a business's operating reserve, after the row is
// updated and before the audit row is written. An error aborts the transaction, so the change is not stored.
// It is a plain func so packages that react to the reserve (alerts) can be wired in without business
// importing them.
type OnReserveChange func(ctx context.Context, tx pgx.Tx, businessID uuid.UUID, reserveKobo int64) error

type Service struct {
	pool            *pgxpool.Pool
	onReserveChange OnReserveChange
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// WithOnReserveChange sets the hook called when an update stores a reserve that differs from the old one.
// Name-only updates and updates that repeat the stored reserve do not call it.
func (s *Service) WithOnReserveChange(fn OnReserveChange) *Service {
	copied := *s
	copied.onReserveChange = fn
	return &copied
}

// expose passes typed sentinels through and hides everything else (driver and SQL text)
// behind ErrInternal. The cause stays reachable through errors.Unwrap for server-side logs.
func expose(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{
		ErrNotFound, ErrSelfRoleChange, ErrOwnerOnly, ErrLastOwner, ErrAlreadyMember,
		ErrInvalidName, ErrInvalidReserve, ErrNothingToUpdate, ErrBusinessLimit, ErrForbidden, authz.ErrNoMembership,
	} {
		if errors.Is(err, known) {
			return known
		}
	}
	return &internalError{cause: err}
}

func (s *Service) RoleFor(ctx context.Context, userID, businessID uuid.UUID) (authz.Role, error) {
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT m.role FROM memberships m
		JOIN businesses b ON b.id = m.business_id
		WHERE m.user_id = $1 AND m.business_id = $2 AND b.deleted_at IS NULL`,
		userID, businessID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", authz.ErrNoMembership
	}
	if err != nil {
		return "", expose(err)
	}
	parsed, ok := authz.ParseRole(role)
	if !ok {
		return "", authz.ErrNoMembership
	}
	return parsed, nil
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, requestID, name string) (Business, error) {
	clean, err := cleanName(name)
	if err != nil {
		return Business{}, err
	}
	var biz Business
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var createErr error
		biz, createErr = s.CreateTx(ctx, tx, userID, requestID, clean)
		return createErr
	})
	if err != nil {
		return Business{}, expose(err)
	}
	return biz, nil
}

// CreateTx creates a business inside the caller's transaction: the per-user cap check (under the per-user
// advisory lock), the business row, the owner membership and the audit row. The caller commits or rolls
// back, so it can add more rows atomically. Errors are returned raw (not exposed); the caller exposes them.
func (s *Service) CreateTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, requestID, name string) (Business, error) {
	clean, err := cleanName(name)
	if err != nil {
		return Business{}, err
	}
	// Serialise this user's creates so concurrent requests cannot slip past the cap together.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, userID.String()); err != nil {
		return Business{}, err
	}
	var owned int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM businesses WHERE created_by = $1 AND deleted_at IS NULL`, userID).Scan(&owned); err != nil {
		return Business{}, err
	}
	if owned >= MaxBusinessesPerUser {
		return Business{}, ErrBusinessLimit
	}
	var biz Business
	if err := tx.QueryRow(ctx, `
		INSERT INTO businesses (name, created_by) VALUES ($1, $2)
		RETURNING id, name, currency, created_at, operating_reserve_kobo`, clean, userID).
		Scan(&biz.ID, &biz.Name, &biz.Currency, &biz.CreatedAt, &biz.OperatingReserveKobo); err != nil {
		return Business{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO memberships (user_id, business_id, role) VALUES ($1, $2, 'owner')`, userID, biz.ID); err != nil {
		return Business{}, err
	}
	if err := audit.Write(ctx, tx, audit.Event{
		BusinessID: &biz.ID, UserID: &userID, EntityType: "business", EntityID: biz.ID.String(),
		Action: "create_business", Result: audit.ResultAllowed, RequestID: requestID,
		After: businessState{ID: biz.ID, Name: biz.Name},
	}); err != nil {
		return Business{}, err
	}
	return biz, nil
}

// Expose is the public form of expose, for callers that run CreateTx inside their own transaction.
func Expose(err error) error { return expose(err) }

func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID) ([]Business, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT b.id, b.name, b.currency, b.created_at, b.operating_reserve_kobo
		FROM businesses b JOIN memberships m ON m.business_id = b.id
		WHERE m.user_id = $1 AND b.deleted_at IS NULL
		ORDER BY b.created_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, expose(err)
	}
	defer rows.Close()
	out := []Business{}
	for rows.Next() {
		var b Business
		if err := rows.Scan(&b.ID, &b.Name, &b.Currency, &b.CreatedAt, &b.OperatingReserveKobo); err != nil {
			return nil, expose(err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, expose(err)
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Business, error) {
	var b Business
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, currency, created_at, operating_reserve_kobo FROM businesses WHERE id = $1 AND deleted_at IS NULL`, id).
		Scan(&b.ID, &b.Name, &b.Currency, &b.CreatedAt, &b.OperatingReserveKobo)
	if errors.Is(err, pgx.ErrNoRows) {
		return Business{}, ErrNotFound
	}
	if err != nil {
		return Business{}, expose(err)
	}
	return b, nil
}

// Update changes the fields set in input and leaves the others as they are. Input is validated before
// the transaction; the caller's real role is checked under lock inside it.
func (s *Service) Update(ctx context.Context, c Caller, id uuid.UUID, input UpdateInput) (Business, error) {
	if input.Name == nil && input.OperatingReserveKobo == nil {
		return Business{}, ErrNothingToUpdate
	}
	var cleanedName *string
	if input.Name != nil {
		clean, err := cleanName(*input.Name)
		if err != nil {
			return Business{}, err
		}
		cleanedName = &clean
	}
	if reserve := input.OperatingReserveKobo; reserve != nil && (*reserve < 0 || *reserve > MaxOperatingReserveKobo) {
		return Business{}, ErrInvalidReserve
	}
	var before, after Business
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT id, name, currency, created_at, operating_reserve_kobo FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).
			Scan(&before.ID, &before.Name, &before.Currency, &before.CreatedAt, &before.OperatingReserveKobo); err != nil {
			return notFoundOr(err)
		}
		if _, err := requireCaller(ctx, tx, c, id, authz.EditBusinessSettings); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			UPDATE businesses SET name = COALESCE($2, name), operating_reserve_kobo = COALESCE($3, operating_reserve_kobo), updated_at = now()
			WHERE id = $1
			RETURNING id, name, currency, created_at, operating_reserve_kobo`, id, cleanedName, input.OperatingReserveKobo).
			Scan(&after.ID, &after.Name, &after.Currency, &after.CreatedAt, &after.OperatingReserveKobo); err != nil {
			return err
		}
		beforeState, afterState := businessState{ID: before.ID, Name: before.Name}, businessState{ID: after.ID, Name: after.Name}
		if input.OperatingReserveKobo != nil {
			beforeState.OperatingReserveKobo, afterState.OperatingReserveKobo = &before.OperatingReserveKobo, &after.OperatingReserveKobo
		}
		if s.onReserveChange != nil && after.OperatingReserveKobo != before.OperatingReserveKobo {
			if err := s.onReserveChange(ctx, tx, id, after.OperatingReserveKobo); err != nil {
				return err
			}
		}
		return auditAllowed(ctx, tx, c, id, "business", id.String(), string(authz.EditBusinessSettings), beforeState, afterState)
	})
	if err != nil {
		return Business{}, expose(err)
	}
	return after, nil
}

func (s *Service) Delete(ctx context.Context, c Caller, id uuid.UUID) error {
	return expose(db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, `
			SELECT name FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&name); err != nil {
			return notFoundOr(err)
		}
		if _, err := requireCaller(ctx, tx, c, id, authz.DeleteBusiness); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE businesses SET deleted_at = now(), updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		return auditAllowed(ctx, tx, c, id, "business", id.String(), string(authz.DeleteBusiness),
			businessState{ID: id, Name: name}, nil)
	}))
}

func (s *Service) ListMembers(ctx context.Context, businessID uuid.UUID) ([]Member, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.user_id, m.role, m.created_at
		FROM memberships m JOIN businesses b ON b.id = m.business_id
		WHERE m.business_id = $1 AND b.deleted_at IS NULL
		ORDER BY m.created_at, m.user_id LIMIT 200`, businessID)
	if err != nil {
		return nil, expose(err)
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		var role string
		if err := rows.Scan(&m.UserID, &role, &m.CreatedAt); err != nil {
			return nil, expose(err)
		}
		m.Role = authz.Role(role)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, expose(err)
	}
	return out, nil
}

func (s *Service) AddMember(ctx context.Context, c Caller, businessID, userID uuid.UUID, role authz.Role) (Member, error) {
	if _, ok := authz.ParseRole(string(role)); !ok {
		return Member{}, ErrNotFound
	}
	var m Member
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		state, err := lockMembers(ctx, tx, businessID, c.UserID, userID)
		if err != nil {
			return err
		}
		real, err := state.caller(c, authz.InviteMember)
		if err != nil {
			return err
		}
		if role == authz.RoleOwner && real.Role != authz.RoleOwner {
			return ErrOwnerOnly
		}
		var r string
		err = tx.QueryRow(ctx, `
			INSERT INTO memberships (user_id, business_id, role) VALUES ($1, $2, $3)
			RETURNING user_id, role, created_at`, userID, businessID, string(role)).Scan(&m.UserID, &r, &m.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
				return ErrAlreadyMember
			}
			return err
		}
		m.Role = authz.Role(r)
		return auditAllowed(ctx, tx, real, businessID, "membership", userID.String(), string(authz.InviteMember),
			nil, memberState{UserID: m.UserID, Role: m.Role})
	})
	if err != nil {
		return Member{}, expose(err)
	}
	return m, nil
}

func (s *Service) ChangeRole(ctx context.Context, c Caller, businessID, target uuid.UUID, role authz.Role) (Member, error) {
	if _, ok := authz.ParseRole(string(role)); !ok {
		return Member{}, ErrNotFound
	}
	var after Member
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		state, err := lockMembers(ctx, tx, businessID, c.UserID, target)
		if err != nil {
			return err
		}
		real, err := state.caller(c, authz.ChangeMemberRole)
		if err != nil {
			return err
		}
		current, ok := state.roles[target]
		if !ok {
			return ErrNotFound
		}
		if err := checkChange(real, target, current, role, false, state.owners); err != nil {
			return err
		}
		var r string
		if err := tx.QueryRow(ctx, `
			UPDATE memberships SET role = $3 WHERE business_id = $1 AND user_id = $2
			RETURNING user_id, role, created_at`, businessID, target, string(role)).Scan(&after.UserID, &r, &after.CreatedAt); err != nil {
			return err
		}
		after.Role = authz.Role(r)
		return auditAllowed(ctx, tx, real, businessID, "membership", target.String(), string(authz.ChangeMemberRole),
			roleState{Role: current}, roleState{Role: after.Role})
	})
	if err != nil {
		return Member{}, expose(err)
	}
	return after, nil
}

func (s *Service) RemoveMember(ctx context.Context, c Caller, businessID, target uuid.UUID) error {
	return expose(db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		state, err := lockMembers(ctx, tx, businessID, c.UserID, target)
		if err != nil {
			return err
		}
		real, err := state.caller(c, authz.RemoveMember)
		if err != nil {
			return err
		}
		current, ok := state.roles[target]
		if !ok {
			return ErrNotFound
		}
		if err := checkChange(real, target, current, "", true, state.owners); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM memberships WHERE business_id = $1 AND user_id = $2`, businessID, target); err != nil {
			return err
		}
		return auditAllowed(ctx, tx, real, businessID, "membership", target.String(), string(authz.RemoveMember),
			roleState{Role: current}, nil)
	}))
}

// memberLocks is the locked, authoritative view used by one member-change transaction.
type memberLocks struct {
	owners int
	roles  map[uuid.UUID]authz.Role
}

// caller returns the caller with the role read under lock (never the handler-supplied one)
// and enforces the matrix for the action against that real role.
func (l memberLocks) caller(c Caller, action authz.Action) (Caller, error) {
	role, ok := l.roles[c.UserID]
	if !ok {
		return Caller{}, authz.ErrNoMembership
	}
	if !authz.Can(role, action) {
		return Caller{}, ErrForbidden
	}
	return Caller{UserID: c.UserID, Role: role, RequestID: c.RequestID}, nil
}

// lockMembers takes a share lock on the live business row (so a concurrent soft delete waits),
// then locks, in one user_id-ordered statement, every owner row plus the caller and target rows.
// A single global order means concurrent member changes cannot deadlock, and any two changes
// that could drop the owner count serialise on the shared owner rows. Under READ COMMITTED a
// waiting transaction re-evaluates the rows after the winner commits, so it sees the new owner count.
func lockMembers(ctx context.Context, tx pgx.Tx, businessID, callerID, target uuid.UUID) (memberLocks, error) {
	var live int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM businesses WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, businessID).Scan(&live); err != nil {
		return memberLocks{}, notFoundOr(err)
	}
	rows, err := tx.Query(ctx, `
		SELECT user_id, role FROM memberships
		WHERE business_id = $1 AND (role = 'owner' OR user_id = $2 OR user_id = $3)
		ORDER BY user_id FOR UPDATE`, businessID, callerID, target)
	if err != nil {
		return memberLocks{}, err
	}
	defer rows.Close()
	locks := memberLocks{roles: map[uuid.UUID]authz.Role{}}
	for rows.Next() {
		var id uuid.UUID
		var role string
		if err := rows.Scan(&id, &role); err != nil {
			return memberLocks{}, err
		}
		locks.roles[id] = authz.Role(role)
		if role == string(authz.RoleOwner) {
			locks.owners++
		}
	}
	if err := rows.Err(); err != nil {
		return memberLocks{}, err
	}
	return locks, nil
}

// requireCaller re-reads the caller's real role under a share lock (the business row is
// already locked by the caller of this helper) and enforces the matrix against it.
func requireCaller(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, action authz.Action) (Caller, error) {
	var role string
	err := tx.QueryRow(ctx, `
		SELECT role FROM memberships WHERE business_id = $1 AND user_id = $2 FOR SHARE`, businessID, c.UserID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return Caller{}, authz.ErrNoMembership
	}
	if err != nil {
		return Caller{}, err
	}
	real, ok := authz.ParseRole(role)
	if !ok || !authz.Can(real, action) {
		return Caller{}, ErrForbidden
	}
	return Caller{UserID: c.UserID, Role: real, RequestID: c.RequestID}, nil
}

func auditAllowed(ctx context.Context, tx pgx.Tx, c Caller, businessID uuid.UUID, entityType, entityID, action string, before, after any) error {
	return audit.Write(ctx, tx, audit.Event{
		BusinessID: &businessID, UserID: &c.UserID, EntityType: entityType, EntityID: entityID,
		Action: action, Result: audit.ResultAllowed, RequestID: c.RequestID, Before: before, After: after,
	})
}

func notFoundOr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
