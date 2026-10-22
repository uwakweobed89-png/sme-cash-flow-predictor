// internal/provider/provider.go
package provider

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// ErrBadSignature is the only error VerifyWebhook returns, whatever check failed, so a caller cannot
// leak which one it was.
var ErrBadSignature = errors.New("webhook rejected")

// Transaction is one provider row in kobo, already mapped to our field shapes.
type Transaction struct {
	ExternalID string
	PostedOn   time.Time
	AmountKobo int64
	Narration  string
}

// Page is one page of transactions. An empty NextCursor means the last page.
type Page struct {
	Transactions []Transaction
	NextCursor   string
}

// Event is a verified webhook: which connection to sync and over which window.
type Event struct {
	ConnectionID uuid.UUID
	WindowStart  time.Time
	WindowEnd    time.Time
	Timestamp    time.Time
}

type Provider interface {
	Name() string
	// VerifyWebhook checks the signature, the body and the timestamp (against now) and returns the event.
	VerifyWebhook(h http.Header, body []byte, now time.Time) (Event, error)
	// Fetch returns one page of transactions for the provider account externalRef, from cursor.
	Fetch(ctx context.Context, externalRef, cursor string) (Page, error)
}

type Registry struct{ byName map[string]Provider }

func NewRegistry(ps ...Provider) *Registry {
	r := &Registry{byName: map[string]Provider{}}
	for _, p := range ps {
		r.byName[p.Name()] = p
	}
	return r
}

func (r *Registry) Get(name string) (Provider, bool) {
	p, ok := r.byName[name]
	return p, ok
}
