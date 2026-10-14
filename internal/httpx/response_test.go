package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteJSONEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(withRequestID(req.Context(), "req-1"))

	WriteJSON(rec, req, http.StatusOK, map[string]string{"status": "ok"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Data map[string]string `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data["status"] != "ok" || body.Meta.RequestID != "req-1" {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type = %q", ct)
	}
}

func TestWriteErrorEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(withRequestID(req.Context(), "req-2"))

	WriteError(rec, req, http.StatusNotFound, "not_found", "Not found.")

	var body struct {
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 404 || body.Error.Code != "not_found" || body.Error.RequestID != "req-2" {
		t.Fatalf("unexpected: %d %s", rec.Code, rec.Body.String())
	}
}

func TestWriteErrorDetailsAddsDetailsOnlyWhenGiven(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/", nil)
	WriteErrorDetails(rec, req, 422, "unprocessable", "The file could not be imported.", map[string]any{"rows": []string{"x"}})
	var body struct {
		Error struct {
			Code    string         `json:"code"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 422 || body.Error.Code != "unprocessable" || body.Error.Details["rows"] == nil {
		t.Fatalf("%d %s %v", rec.Code, rec.Body.String(), err)
	}
	plain := httptest.NewRecorder()
	WriteError(plain, req, 404, "not_found", "Not found.")
	if strings.Contains(plain.Body.String(), "details") {
		t.Fatalf("WriteError must not emit a details key: %s", plain.Body.String())
	}
}
