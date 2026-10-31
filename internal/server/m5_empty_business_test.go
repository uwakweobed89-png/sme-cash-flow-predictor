// internal/server/m5_empty_business_test.go
package server_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const (
	businessPrefix = "/api/v1/businesses/{business_id}"
	// m5Markers pick the M5 routes out of the router: alerts and charts live under these path segments.
	alertsSegment = "/alerts"
	chartsSegment = "/charts/"
)

// m5Route is one {business_id} route added by M5. wantState is the state a fresh empty business returns
// ("" for routes without one).
type m5Route struct {
	method, pattern string
	wantState       string
}

// m5Sweep lists every M5 business route. TestEveryM5RouteOnAnEmptyBusiness fails if the router mounts an M5
// route that is missing here, so a new route cannot ship without an empty-state and stranger check.
var m5Sweep = []m5Route{
	{"GET", businessPrefix + "/alerts", ""},
	{"POST", businessPrefix + "/alerts/{alert_id}/ack", ""},
	{"GET", businessPrefix + "/charts/cash-position", "empty"},
	{"GET", businessPrefix + "/charts/cash-flow", "empty"},
	{"GET", businessPrefix + "/charts/categories", "empty"},
	{"GET", businessPrefix + "/charts/forecast", "no_forecast"},
	{"GET", businessPrefix + "/charts/forecast-accuracy", "empty"},
}

func m5Path(pattern, biz string) string {
	out := strings.ReplaceAll(pattern, "{business_id}", biz)
	return strings.ReplaceAll(out, "{alert_id}", uuid.NewString())
}

func mountedM5Routes(t *testing.T, h http.Handler) []string {
	t.Helper()
	var mounted []string
	err := chi.Walk(h.(chi.Routes), func(method, pattern string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		pattern = strings.ReplaceAll(strings.ReplaceAll(pattern, "/*", ""), "//", "/")
		if strings.HasPrefix(pattern, businessPrefix+alertsSegment) || strings.HasPrefix(pattern, businessPrefix+chartsSegment) {
			mounted = append(mounted, method+" "+pattern)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return mounted
}

func TestEveryM5RouteOnAnEmptyBusiness(t *testing.T) {
	hn := setup(t)
	owner, stranger := hn.newClient(), hn.newClient()
	biz := createBusiness(t, owner)

	covered := make([]string, 0, len(m5Sweep))
	for _, rt := range m5Sweep {
		covered = append(covered, rt.method+" "+rt.pattern)
	}
	mounted := mountedM5Routes(t, owner.h)
	for _, route := range mounted {
		if !slices.Contains(covered, route) {
			t.Errorf("router mounts %s but the M5 sweep table does not cover it", route)
		}
	}
	for _, route := range covered {
		if !slices.Contains(mounted, route) {
			t.Errorf("sweep table lists %s but the router does not mount it", route)
		}
	}
	if len(mounted) == 0 {
		t.Fatal("walked no M5 routes")
	}

	for _, rt := range m5Sweep {
		label := rt.method + " " + rt.pattern
		if rt.wantState != "" {
			rec := owner.do(rt.method, m5Path(rt.pattern, biz), nil)
			var body struct {
				State string `json:"state"`
			}
			if rec.Code != http.StatusOK || json.Unmarshal(decodeEnvelope(t, rec).Data, &body) != nil || body.State != rt.wantState {
				t.Errorf("owner %s on an empty business = %d %s, want 200 with state %q", label, rec.Code, rec.Body.String(), rt.wantState)
			}
		}
		for _, target := range []string{biz, uuid.NewString()} {
			rec := stranger.do(rt.method, m5Path(rt.pattern, target), nil)
			if rec.Code != http.StatusNotFound || decodeEnvelope(t, rec).Error.Code != "not_found" {
				t.Errorf("stranger %s on %s = %d %s, want the uniform 404", label, target, rec.Code, rec.Body.String())
			}
		}
	}

	list := owner.do("GET", alertsPath(biz), nil)
	if list.Code != http.StatusOK || len(decodeAlertList(t, list)) != 0 {
		t.Errorf("owner GET alerts on an empty business = %d %s, want 200 and no alerts", list.Code, list.Body.String())
	}
	if !strings.Contains(list.Body.String(), `"alerts":[]`) {
		t.Errorf("empty alert list %s, want an empty array, not null", list.Body.String())
	}
	if rec := owner.do("POST", ackPath(biz, uuid.NewString()), map[string]any{"expected_severity": "warning"}); rec.Code != http.StatusNotFound {
		t.Errorf("owner ack of an unknown alert = %d %s, want 404", rec.Code, rec.Body.String())
	}
}
