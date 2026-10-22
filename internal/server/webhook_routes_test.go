package server

import (
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/uwakweobed89-png/sme-cash-flow-predictor/internal/provider/fake"
)

func TestRoutesOutsideTheAuthenticatedAPIAreExactlyHealthReadyAndWebhook(t *testing.T) {
	h, _ := buildAPI(t, nil)
	var outside []string
	for _, rt := range walkRoutes(t, h) {
		if !strings.HasPrefix(rt.pattern, "/api/v1") {
			outside = append(outside, rt.method+" "+rt.pattern)
		}
	}
	sort.Strings(outside)
	want := []string{"GET /healthz", "GET /readyz", "POST /webhooks/{provider}"}
	if strings.Join(outside, ",") != strings.Join(want, ",") {
		t.Fatalf("unauthenticated routes = %v, want %v", outside, want)
	}
}

func TestAWebhookSignatureIsNotAnAPICredential(t *testing.T) {
	h, _ := buildAPI(t, nil)
	body := []byte(`{"connection_id":"11111111-1111-1111-1111-111111111111","window_start":"2026-10-22T00:00:00Z","window_end":"2026-10-23T00:00:00Z","timestamp":"` + time.Now().UTC().Format(time.RFC3339) + `"}`)
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set(fake.SignatureHeader, fake.Sign([]byte("test-secret-not-real"), body))
	if rec := serve(h, req); rec.Code != http.StatusUnauthorized {
		t.Fatalf("/api/v1/me with a webhook signature = %d, want 401", rec.Code)
	}
}
