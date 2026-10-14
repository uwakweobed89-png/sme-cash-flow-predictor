// internal/ledger/import_internal_test.go
package ledger

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestImportSlotsAreBounded(t *testing.T) {
	svc := NewService(nil) // the slot check happens before any database access
	for i := 0; i < maxConcurrentImports; i++ {
		svc.slots <- struct{}{}
	}
	_, err := svc.ImportCSV(context.Background(), Caller{UserID: uuid.New()}, uuid.New(), uuid.New(), []byte("x"))
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("want ErrBusy with every slot taken, got %v", err)
	}
	<-svc.slots
	if cap(svc.slots) != maxConcurrentImports {
		t.Fatalf("slot capacity %d", cap(svc.slots))
	}
}
