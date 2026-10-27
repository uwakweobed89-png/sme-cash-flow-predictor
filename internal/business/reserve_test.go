// internal/business/reserve_test.go
package business_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func strPtr(value string) *string { return &value }

type reserveView struct {
	Data struct {
		Name                 string `json:"name"`
		OperatingReserveKobo *int64 `json:"operating_reserve_kobo"`
	} `json:"data"`
}

func decodeView(t *testing.T, body []byte) reserveView {
	t.Helper()
	var view reserveView
	if err := json.Unmarshal(body, &view); err != nil {
		t.Fatal(err)
	}
	return view
}

func TestUpdateReserveRequiresOwnerOrAdminAndWritesAudit(t *testing.T) {
	api, pool := newAPI(t)
	owner, admin, accountant := uuid.New(), uuid.New(), uuid.New()
	rec := call(api, owner, "POST", "/businesses/", `{"name":"Acme"}`)
	expect(t, "create", rec, 201)
	if view := decodeView(t, rec.Body.Bytes()); view.Data.OperatingReserveKobo == nil || *view.Data.OperatingReserveKobo != 0 {
		t.Fatalf("create must return operating_reserve_kobo 0, got %s", rec.Body)
	}
	biz := dataID(t, rec)
	base := "/businesses/" + biz
	expect(t, "add admin", call(api, owner, "POST", base+"/members", `{"user_id":"`+admin.String()+`","role":"admin"}`), 201)
	expect(t, "add accountant", call(api, owner, "POST", base+"/members", `{"user_id":"`+accountant.String()+`","role":"accountant"}`), 201)

	expect(t, "accountant patch", call(api, accountant, "PATCH", base+"/", `{"operating_reserve_kobo":500000}`), 403)
	var denied int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_events WHERE business_id=$1 AND user_id=$2 AND result='denied' AND action='edit_business_settings'`,
		biz, accountant).Scan(&denied); err != nil || denied != 1 {
		t.Fatalf("denied audit rows = %d err=%v", denied, err)
	}

	rec = call(api, admin, "PATCH", base+"/", `{"operating_reserve_kobo":500000}`)
	expect(t, "admin patch", rec, 200)
	if view := decodeView(t, rec.Body.Bytes()); view.Data.OperatingReserveKobo == nil || *view.Data.OperatingReserveKobo != 500000 {
		t.Fatalf("update must return the new reserve, got %s", rec.Body)
	}
	expect(t, "get", call(api, owner, "GET", base+"/", ""), 200)
	var before, after string
	if err := pool.QueryRow(context.Background(), `
		SELECT before_state::text, after_state::text FROM audit_events
		WHERE business_id=$1 AND user_id=$2 AND result='allowed' AND action='edit_business_settings'`,
		biz, admin).Scan(&before, &after); err != nil {
		t.Fatal(err)
	}
	var beforeState, afterState struct {
		Reserve *int64 `json:"operating_reserve_kobo"`
	}
	if err := json.Unmarshal([]byte(before), &beforeState); err != nil || beforeState.Reserve == nil || *beforeState.Reserve != 0 {
		t.Fatalf("before audit = %s err=%v", before, err)
	}
	if err := json.Unmarshal([]byte(after), &afterState); err != nil || afterState.Reserve == nil || *afterState.Reserve != 500000 {
		t.Fatalf("after audit = %s err=%v", after, err)
	}
}

func TestReserveRejectsNegativeAndOverRange(t *testing.T) {
	api, _ := newAPI(t)
	owner := uuid.New()
	biz := dataID(t, call(api, owner, "POST", "/businesses/", `{"name":"Acme"}`))
	base := "/businesses/" + biz
	expect(t, "negative", call(api, owner, "PATCH", base+"/", `{"operating_reserve_kobo":-1}`), 422)
	expect(t, "over range", call(api, owner, "PATCH", base+"/", `{"operating_reserve_kobo":10000000000001}`), 422)
	expect(t, "max", call(api, owner, "PATCH", base+"/", `{"operating_reserve_kobo":10000000000000}`), 200)
	expect(t, "zero", call(api, owner, "PATCH", base+"/", `{"operating_reserve_kobo":0}`), 200)
	expect(t, "empty body", call(api, owner, "PATCH", base+"/", `{}`), 400)
	expect(t, "unknown field", call(api, owner, "PATCH", base+"/", `{"operating_reserve_kobo":1,"is_demo":true}`), 400)
}

func TestUpdateNameOnlyStillWorks(t *testing.T) {
	api, _ := newAPI(t)
	owner := uuid.New()
	biz := dataID(t, call(api, owner, "POST", "/businesses/", `{"name":"Acme"}`))
	base := "/businesses/" + biz
	expect(t, "set reserve", call(api, owner, "PATCH", base+"/", `{"operating_reserve_kobo":700}`), 200)
	rec := call(api, owner, "PATCH", base+"/", `{"name":"  Acme 2  "}`)
	expect(t, "rename", rec, 200)
	view := decodeView(t, rec.Body.Bytes())
	if view.Data.Name != "Acme 2" || view.Data.OperatingReserveKobo == nil || *view.Data.OperatingReserveKobo != 700 {
		t.Fatalf("a name-only update must keep the reserve: %s", rec.Body)
	}
	expect(t, "blank name", call(api, owner, "PATCH", base+"/", `{"name":"   "}`), 422)
}
