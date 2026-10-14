// internal/ledger/import_internal_test.go
package ledger

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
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

type readSpy struct{ read bool }

func (r *readSpy) Read([]byte) (int, error) { r.read = true; return 0, io.EOF }

func TestUploadBodyIsNotReadWhenNoSlotIsFree(t *testing.T) {
	svc := NewService(nil)
	for i := 0; i < maxConcurrentImports; i++ {
		svc.slots <- struct{}{}
	}
	h := &handlers{svc: svc, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), readTimeout: time.Minute, writeGrace: time.Minute}
	router := chi.NewRouter()
	router.Post("/{account_id}", h.importCSV)
	spy := &readSpy{}
	req := httptest.NewRequest("POST", "/"+uuid.NewString(), spy)
	req.ContentLength = 10
	req.Header.Set("Content-Type", "text/csv")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("want 429 with every slot taken, got %d %s", rec.Code, rec.Body.String())
	}
	if spy.read {
		t.Fatal("the body was read before a slot was acquired, so slots do not bound memory")
	}
}

func TestSlowUploadStillGetsItsResponse(t *testing.T) {
	h := &handlers{svc: NewService(nil), logger: slog.New(slog.NewTextHandler(io.Discard, nil)), readTimeout: 4 * time.Second, writeGrace: 2 * time.Second}
	router := chi.NewRouter()
	router.Post("/{account_id}", h.importCSV)
	srv := httptest.NewUnstartedServer(router)
	srv.Config.ReadTimeout = 500 * time.Millisecond // stand-ins for the production 15s and 30s
	srv.Config.WriteTimeout = time.Second
	srv.Start()
	defer srv.Close()

	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte("a"))
		time.Sleep(1500 * time.Millisecond) // longer than the server's WriteTimeout
		_, _ = pw.Write([]byte("bc"))
		_ = pw.Close()
	}()
	req, err := http.NewRequest("POST", srv.URL+"/"+uuid.NewString(), pr)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = 3
	req.Header.Set("Content-Type", "text/csv")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("a slow but valid upload must receive a response, got %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity { // "abc" is not a valid statement; the point is that we got an answer
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestServerErrorLogsTheCauseButNeverSendsIt(t *testing.T) {
	var logs bytes.Buffer
	h := &handlers{svc: NewService(nil), logger: slog.New(slog.NewTextHandler(&logs, nil))}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x", nil)
	h.fail(rec, req, expose(errors.New("deadlock detected")), nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(logs.String(), "deadlock detected") {
		t.Fatalf("the root cause must reach the server log: %s", logs.String())
	}
	if strings.Contains(rec.Body.String(), "deadlock") {
		t.Fatalf("the cause must never reach the client: %s", rec.Body.String())
	}
}

func TestOnlyOneImportRunsPerBusiness(t *testing.T) {
	svc := NewService(nil)
	a, b := uuid.New(), uuid.New()
	releaseA, err := svc.AcquireImportSlot(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AcquireImportSlot(a); !errors.Is(err, ErrBusy) {
		t.Fatalf("a second import for the same business must be refused, got %v", err)
	}
	releaseB, err := svc.AcquireImportSlot(b)
	if err != nil {
		t.Fatalf("another business is unaffected: %v", err)
	}
	releaseB()
	releaseA()
	if _, err := svc.AcquireImportSlot(a); err != nil {
		t.Fatalf("release must free the business: %v", err)
	}
	if len(svc.slots) != 1 {
		t.Fatalf("a refused acquire must not leak a slot, in use = %d", len(svc.slots))
	}
}
