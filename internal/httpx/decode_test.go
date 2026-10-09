package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type sample struct {
	Name string `json:"name"`
}

func decode(body string) (sample, error) {
	var s sample
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	return s, DecodeJSON(httptest.NewRecorder(), req, &s)
}

func TestDecodeJSONAcceptsValid(t *testing.T) {
	s, err := decode(`{"name":"Shop"}`)
	if err != nil || s.Name != "Shop" {
		t.Fatalf("got %+v, %v", s, err)
	}
}

func TestDecodeJSONAcceptsTrailingWhitespace(t *testing.T) {
	if _, err := decode("{\"name\":\"a\"}\n  \n"); err != nil {
		t.Fatalf("trailing whitespace must be accepted: %v", err)
	}
}

func TestDecodeJSONRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field":       `{"name":"a","role":"owner"}`,
		"trailing data":       `{"name":"a"}{"name":"b"}`,
		"trailing garbage":    `{"name":"a"} xyz`,
		"not json":            `hello`,
		"empty":               ``,
		"null body":           `null`,
		"wrong type":          `{"name":5}`,
		"array":               `[{"name":"a"}]`,
		"truncated":           `{"name":"a"`,
		"deeply nested":       strings.Repeat("[", 100000),
		"deeply nested value": `{"name":` + strings.Repeat("[", 100000) + `}`,
		"too large":           `{"name":"` + strings.Repeat("a", 2<<20) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := decode(body); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestWriteDecodeErrorStatuses(t *testing.T) {
	cases := map[string]struct {
		body   string
		status int
		code   string
	}{
		"too large": {`{"name":"` + strings.Repeat("a", 2<<20) + `"}`, http.StatusRequestEntityTooLarge, "payload_too_large"},
		"malformed": {`{"name":`, http.StatusBadRequest, "invalid_request"},
		"unknown":   {`{"nope":1}`, http.StatusBadRequest, "invalid_request"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var s sample
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			err := DecodeJSON(rec, req, &s)
			if err == nil {
				t.Fatal("expected error")
			}
			WriteDecodeError(rec, req, err)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "nope") || strings.Contains(rec.Body.String(), "unknown field") {
				t.Fatalf("decoder detail leaked: %s", rec.Body.String())
			}
		})
	}
}
