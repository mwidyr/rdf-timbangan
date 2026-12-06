package server_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// defaultNow is Thursday 12 Nov 2026 18:00 Jakarta. A receipt dated the 12th is "H", the 11th "H+1",
// the 10th is older than both windows for Anggota and the 9th is older than SPV's window too.

func (e *env) request(tok string, kind string, id any, action, reason string) resp {
	return e.do("POST", "/api/edit-requests/", tok, map[string]any{"kind": kind, "tx_id": id, "action": action, "reason": reason})
}

func (e *env) decide(tok string, id any, decision, note string) resp {
	return e.do("POST", fmt.Sprintf("/api/edit-requests/%v/decision", id), tok, map[string]any{"decision": decision, "note": note})
}

func (e *env) list(tok, scope string) []map[string]any {
	e.t.Helper()
	r := e.do("GET", "/api/edit-requests/?scope="+scope, tok, nil)
	if r.Code != 200 {
		e.t.Fatalf("list %s: %d %s", scope, r.Code, r.Body)
	}
	var out []map[string]any
	if err := json.Unmarshal(r.Body, &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) badge(tok string) int {
	e.t.Helper()
	r := e.do("GET", "/api/edit-requests/count", tok, nil)
	if r.Code != 200 {
		e.t.Fatalf("count: %d %s", r.Code, r.Body)
	}
	return num(r.JSON(e.t), "badge")
}

func (e *env) receiptOn(f fixture, day int) map[string]any {
	return e.mustCreate("/api/receipts/", f.managerTok, f.receipt(day, 9, 0))
}

func (e *env) status(id any) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(e.ctx(), "SELECT status FROM edit_requests WHERE id = $1", id).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) plate(id any) string {
	e.t.Helper()
	var p string
	if err := e.pool.QueryRow(e.ctx(), "SELECT plate_no FROM receipts WHERE id = $1", id).Scan(&p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

// E-06, E-14 and the audit trail: Anggota -> SPV -> Pengawas -> Anggota edits exactly once.
func TestFullApprovalFlowForAnggota(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rc := e.receiptOn(f, 10)
	path := path("/api/receipts/", rc["id"])
	body := clone(f.receipt(10, 9, 0), map[string]any{"plate_no": "B 1111 XX"})

	// E-02: Anggota is outside H, the API refuses and says a request is possible.
	r := e.do("PUT", path, f.adminTok, body)
	if r.Code != 403 || r.JSON(t)["needs_request"] != true {
		t.Fatalf("direct edit must need a request: %d %s", r.Code, r.Body)
	}

	req := e.request(f.adminTok, "receipt", rc["id"], "edit", "salah plat")
	if req.Code != 201 || req.JSON(t)["status"] != "menunggu_spv" {
		t.Fatalf("file request: %d %s", req.Code, req.Body)
	}
	id := req.JSON(t)["id"]
	if r := e.request(f.adminTok, "receipt", rc["id"], "edit", "lagi"); r.Code != 409 {
		t.Errorf("a second open request for the same change: %d", r.Code)
	}
	if e.badge(f.headTok) != 1 || e.badge(f.managerTok) != 0 || e.badge(f.adminTok) != 0 {
		t.Errorf("badge while waiting for SPV: head %d manager %d admin %d", e.badge(f.headTok), e.badge(f.managerTok), e.badge(f.adminTok))
	}
	if r := e.do("PUT", path, f.adminTok, body); r.Code != 403 {
		t.Errorf("a request alone is no permission: %d", r.Code)
	}

	if r := e.decide(f.headTok, id, "approve", "ok"); r.Code != 200 || r.JSON(t)["status"] != "menunggu_pengawas" {
		t.Fatalf("SPV approve: %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", path, f.adminTok, body); r.Code != 403 {
		t.Errorf("SPV approval alone is not enough: %d", r.Code)
	}
	if e.badge(f.headTok) != 0 || e.badge(f.managerTok) != 1 {
		t.Errorf("badge after SPV: head %d manager %d", e.badge(f.headTok), e.badge(f.managerTok))
	}

	r = e.decide(f.managerTok, id, "approve", "setuju")
	got := r.JSON(t)
	if r.Code != 200 || got["status"] != "disetujui" || got["expires_at"] == nil || got["spv_by"] != "T_PLANT_HEAD" || got["pengawas_by"] != "T_PLANT_MANAGER" {
		t.Fatalf("Pengawas approve: %d %s", r.Code, r.Body)
	}
	if e.badge(f.adminTok) != 1 {
		t.Errorf("Anggota's badge shows the request ready to use: %d", e.badge(f.adminTok))
	}

	// The grant is used once.
	if r := e.do("PUT", path, f.adminTok, body); r.Code != 200 {
		t.Fatalf("edit with grant: %d %s", r.Code, r.Body)
	}
	if e.plate(rc["id"]) != "B 1111 XX" || e.status(id) != "selesai" {
		t.Errorf("plate %q status %q", e.plate(rc["id"]), e.status(id))
	}
	if r := e.do("PUT", path, f.adminTok, clone(body, map[string]any{"plate_no": "B 2222 YY"})); r.Code != 403 {
		t.Errorf("the grant must be single-use, got %d", r.Code)
	}
	if e.plate(rc["id"]) != "B 1111 XX" {
		t.Error("second edit must not change data")
	}
	if e.badge(f.adminTok) != 0 {
		t.Errorf("used grant leaves no badge: %d", e.badge(f.adminTok))
	}

	// Every step is in the audit log, so the audit page of M7 shows them.
	sid := fmt.Sprint(id)
	for what, n := range map[string]int{
		`entity='edit_requests' AND entity_id=$1 AND action='create' AND reason='salah plat'`:                                                                     1,
		`entity='edit_requests' AND entity_id=$1 AND action='approve' AND new_values->>'stage'='spv' AND reason='ok'`:                                             1,
		`entity='edit_requests' AND entity_id=$1 AND action='approve' AND new_values->>'stage'='pengawas' AND reason='setuju'`:                                    1,
		`entity='edit_requests' AND entity_id=$1 AND action='update' AND new_values->>'status'='selesai'`:                                                         1,
		`entity='receipts' AND action='update' AND reason=('izin edit #' || $1) AND new_values->>'plate_no'='B 1111 XX' AND old_values->>'plate_no'='B 9204 PJA'`: 1,
	} {
		if got := e.auditCount(what, sid); got != n {
			t.Errorf("audit rows for %s: got %d, want %d", what, got, n)
		}
	}
}

// E-07 and E-08.
func TestRejections(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rc := e.receiptOn(f, 10)
	body := clone(f.receipt(10, 9, 0), map[string]any{"plate_no": "B 3333 ZZ"})

	id := e.request(f.adminTok, "receipt", rc["id"], "edit", "x").JSON(t)["id"]
	if r := e.decide(f.headTok, id, "reject", ""); r.Code != 422 {
		t.Errorf("a rejection needs a reason: %d", r.Code)
	}
	if r := e.decide(f.headTok, id, "reject", "bukan salah input"); r.Code != 200 || r.JSON(t)["status"] != "ditolak" {
		t.Fatalf("SPV reject: %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", path("/api/receipts/", rc["id"]), f.adminTok, body); r.Code != 403 || e.plate(rc["id"]) != "B 9204 PJA" {
		t.Errorf("rejected request grants nothing: %d", r.Code)
	}
	mine := e.list(f.adminTok, "mine")
	if len(mine) != 1 || mine[0]["status"] != "ditolak" || mine[0]["spv_note"] != "bukan salah input" {
		t.Errorf("the requester sees the reason: %v", mine)
	}
	// A rejected request does not block a new one.
	id2 := e.request(f.adminTok, "receipt", rc["id"], "edit", "ulang").JSON(t)["id"]
	e.decide(f.headTok, id2, "approve", "")
	if r := e.decide(f.managerTok, id2, "reject", "tidak perlu"); r.Code != 200 || e.status(id2) != "ditolak" {
		t.Fatalf("Pengawas reject: %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", path("/api/receipts/", rc["id"]), f.adminTok, body); r.Code != 403 {
		t.Errorf("rejected by Pengawas: %d", r.Code)
	}
	if e.auditCount(`entity='edit_requests' AND action='reject'`) != 2 {
		t.Error("both rejections must be audited")
	}
	if got := e.list(f.managerTok, "history"); len(got) != 2 {
		t.Errorf("history: %d", len(got))
	}
}

// E-04 and E-09: SPV past H+1 asks Pengawas directly.
func TestPlantHeadRequestGoesToPengawas(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	old := e.receiptOn(f, 9)     // 3 days old
	recent := e.receiptOn(f, 11) // H+1: SPV may edit directly (E-03)
	body := clone(f.receipt(9, 9, 0), map[string]any{"plate_no": "B 4444 AA"})

	if r := e.do("PUT", path("/api/receipts/", recent["id"]), f.headTok, clone(f.receipt(11, 9, 0), map[string]any{"plate_no": "B 5555 BB"})); r.Code != 200 {
		t.Errorf("SPV at H+1 edits directly: %d", r.Code)
	}
	if r := e.request(f.headTok, "receipt", recent["id"], "edit", "tidak perlu"); r.Code != 422 {
		t.Errorf("no request needed inside the window: %d", r.Code)
	}
	if r := e.do("PUT", path("/api/receipts/", old["id"]), f.headTok, body); r.Code != 403 {
		t.Fatalf("SPV at H+3: %d", r.Code)
	}
	req := e.request(f.headTok, "receipt", old["id"], "edit", "koreksi")
	if req.Code != 201 || req.JSON(t)["status"] != "menunggu_pengawas" {
		t.Fatalf("SPV request: %d %s", req.Code, req.Body)
	}
	id := req.JSON(t)["id"]
	// E-12: SPV may not approve their own request, and the SPV stage is not theirs to decide anyway.
	if r := e.decide(f.headTok, id, "approve", ""); r.Code != 403 {
		t.Errorf("own request: %d", r.Code)
	}
	if r := e.decide(f.managerTok, id, "approve", ""); r.Code != 200 {
		t.Fatalf("Pengawas approve: %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", path("/api/receipts/", old["id"]), f.headTok, body); r.Code != 200 || e.plate(old["id"]) != "B 4444 AA" {
		t.Errorf("SPV edits with the grant: %d", r.Code)
	}
}

// E-10: the window runs out; and a grant covers one user, one transaction and one action.
func TestGrantExpiryAndScope(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rc := e.receiptOn(f, 10)
	other := e.receiptOn(f, 10)
	body := clone(f.receipt(10, 9, 0), map[string]any{"plate_no": "B 6666 CC"})
	approve := func(who string, id any) {
		e.decide(f.headTok, id, "approve", "")
		if r := e.decide(f.managerTok, id, "approve", ""); r.Code != 200 {
			t.Fatalf("approve %s: %d", who, r.Code)
		}
	}
	id := e.request(f.adminTok, "receipt", rc["id"], "edit", "x").JSON(t)["id"]
	approve("edit", id)

	// Scope: not another transaction, not another action, not another user.
	if r := e.do("PUT", path("/api/receipts/", other["id"]), f.adminTok, clone(body, nil)); r.Code != 403 {
		t.Errorf("grant must not cover another transaction: %d", r.Code)
	}
	if r := e.do("DELETE", path("/api/receipts/", rc["id"]), f.adminTok, nil); r.Code != 403 {
		t.Errorf("an edit grant must not allow deleting: %d", r.Code)
	}
	e.seedUser("t_admin2", "weighing_admin", true)
	if r := e.do("PUT", path("/api/receipts/", rc["id"]), e.token("t_admin2"), body); r.Code != 403 {
		t.Errorf("grant must not cover another user: %d", r.Code)
	}

	// Window: 24 hours after approval at 18:00.
	e.now = e.now.Add(25 * time.Hour)
	if r := e.do("PUT", path("/api/receipts/", rc["id"]), f.adminTok, body); r.Code != 403 {
		t.Errorf("expired grant: %d", r.Code)
	}
	// Expiry is applied lazily, the next time anyone reads requests; the edit above was refused
	// either way because the grant is checked against its expiry time.
	if got := e.list(f.adminTok, "mine"); got[0]["status"] != "kedaluwarsa" {
		t.Errorf("mine: %v", got)
	}
	e.list(f.headTok, "inbox") // reading again must not audit the expiry a second time
	if e.status(id) != "kedaluwarsa" || e.plate(rc["id"]) != "B 9204 PJA" {
		t.Errorf("status %q plate %q", e.status(id), e.plate(rc["id"]))
	}
	if e.auditCount(`entity='edit_requests' AND entity_id=$1 AND reason='jendela edit habis'`, fmt.Sprint(id)) != 1 {
		t.Error("expiry must be audited exactly once")
	}
	if e.badge(f.adminTok) != 0 {
		t.Error("expired grants do not count in the badge")
	}
}

// E-11: delete follows the same rule and the audit keeps the old values.
func TestDeleteWithGrant(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rc := e.receiptOn(f, 10)
	if r := e.do("DELETE", path("/api/receipts/", rc["id"]), f.adminTok, nil); r.Code != 403 || r.JSON(t)["needs_request"] != true {
		t.Fatalf("direct delete: %d %s", r.Code, r.Body)
	}
	id := e.request(f.adminTok, "receipt", rc["id"], "delete", "input ganda").JSON(t)["id"]
	e.decide(f.headTok, id, "approve", "")
	e.decide(f.managerTok, id, "approve", "")
	if r := e.do("DELETE", path("/api/receipts/", rc["id"]), f.adminTok, nil); r.Code != 200 {
		t.Fatalf("delete with grant: %d %s", r.Code, r.Body)
	}
	if e.auditCount(`entity='receipts' AND action='delete' AND old_values->>'plate_no'='B 9204 PJA' AND reason=('izin edit #' || $1)`, fmt.Sprint(id)) != 1 {
		t.Error("the delete must be audited with the old values and the request it used")
	}
	if e.status(id) != "selesai" {
		t.Errorf("status %q", e.status(id))
	}
	// The request list survives the deletion of the transaction.
	if got := e.list(f.adminTok, "mine"); got[0]["tx_summary"] != "(data sudah dihapus)" {
		t.Errorf("summary: %v", got[0]["tx_summary"])
	}
}

// Outputs use the same flow, including moving the record to another date.
func TestOutputGrant(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	o := e.mustCreate("/api/outputs/", f.managerTok, f.output(10, 9, 0, f.locStorage))
	body := clone(f.output(10, 9, 0, f.locStorage), map[string]any{"time_in": at(12, 9, 0), "time_out": at(12, 9, 30)})
	if r := e.do("PUT", path("/api/outputs/", o["id"]), f.adminTok, body); r.Code != 403 {
		t.Fatalf("direct: %d", r.Code)
	}
	id := e.request(f.adminTok, "output", o["id"], "edit", "salah tanggal").JSON(t)["id"]
	e.decide(f.headTok, id, "approve", "")
	e.decide(f.managerTok, id, "approve", "")
	r := e.do("PUT", path("/api/outputs/", o["id"]), f.adminTok, body)
	if r.Code != 200 || r.JSON(t)["tx_date"] != "2026-11-12" {
		t.Errorf("edit with grant: %d %s", r.Code, r.Body)
	}
}

// E-12, E-13 and input validation.
func TestRequestPermissions(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rc := e.receiptOn(f, 10)
	today := e.receiptOn(f, 12)

	for name, tok := range map[string]string{"viewer": f.viewerTok, "manager": f.managerTok} {
		if r := e.request(tok, "receipt", rc["id"], "edit", "x"); r.Code != 403 {
			t.Errorf("%s may not file requests: %d", name, r.Code)
		}
	}
	if r := e.do("GET", "/api/edit-requests/?scope=mine", f.viewerTok, nil); r.Code != 403 {
		t.Errorf("viewer list: %d", r.Code)
	}
	if r := e.do("GET", "/api/edit-requests/count", f.viewerTok, nil); r.Code != 403 {
		t.Errorf("viewer count: %d", r.Code)
	}
	if r := e.do("GET", "/api/edit-requests/?scope=mine", "", nil); r.Code != 401 {
		t.Errorf("no login: %d", r.Code)
	}

	id := e.request(f.adminTok, "receipt", rc["id"], "edit", "x").JSON(t)["id"]
	for name, tok := range map[string]string{"admin": f.adminTok, "viewer": f.viewerTok} {
		if r := e.decide(tok, id, "approve", ""); r.Code != 403 {
			t.Errorf("%s may not decide: %d", name, r.Code)
		}
	}
	// The wrong stage: Pengawas cannot skip SPV.
	if r := e.decide(f.managerTok, id, "approve", ""); r.Code != 403 {
		t.Errorf("Pengawas deciding the SPV stage: %d", r.Code)
	}
	if e.status(id) != "menunggu_spv" {
		t.Error("none of those may change the request")
	}
	e.decide(f.headTok, id, "approve", "")
	if r := e.decide(f.headTok, id, "approve", ""); r.Code != 403 && r.Code != 409 {
		t.Errorf("SPV deciding a request already at Pengawas: %d", r.Code)
	}
	if r := e.decide(f.headTok, 999999, "approve", ""); r.Code != 404 {
		t.Errorf("unknown request: %d", r.Code)
	}
	e.decide(f.managerTok, id, "reject", "tidak")
	if r := e.decide(f.managerTok, id, "approve", ""); r.Code != 409 {
		t.Errorf("deciding a closed request: %d", r.Code)
	}
	// Inbox is for deciders only.
	if r := e.do("GET", "/api/edit-requests/?scope=inbox", f.adminTok, nil); r.Code != 403 {
		t.Errorf("admin inbox: %d", r.Code)
	}
	if r := e.do("GET", "/api/edit-requests/?scope=history", f.adminTok, nil); r.Code != 403 {
		t.Errorf("admin history: %d", r.Code)
	}

	for name, r := range map[string]resp{
		"inside the window":   e.request(f.adminTok, "receipt", today["id"], "edit", "x"),
		"unknown transaction": e.request(f.adminTok, "receipt", 999999, "edit", "x"),
		"bad kind":            e.request(f.adminTok, "weighing", rc["id"], "edit", "x"),
		"bad action":          e.request(f.adminTok, "receipt", rc["id"], "rename", "x"),
		"empty reason":        e.request(f.adminTok, "receipt", rc["id"], "edit", "  "),
		"long reason":         e.request(f.adminTok, "receipt", rc["id"], "edit", string(make([]rune, 256))),
	} {
		if r.Code != 422 && r.Code != 404 {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	if r := e.request(f.adminTok, "receipt", 999999, "edit", "x"); r.Code != 404 {
		t.Errorf("unknown transaction: %d", r.Code)
	}
}

// The admin sees only their own requests; SPV and Pengawas see the inbox for their stage.
func TestInboxPerRole(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	a, b := e.receiptOn(f, 10), e.receiptOn(f, 9)
	e.request(f.adminTok, "receipt", a["id"], "edit", "dari anggota")
	e.request(f.headTok, "receipt", b["id"], "edit", "dari spv")
	if got := e.list(f.headTok, "inbox"); len(got) != 1 || got[0]["reason"] != "dari anggota" {
		t.Errorf("SPV inbox: %v", got)
	}
	if got := e.list(f.managerTok, "inbox"); len(got) != 1 || got[0]["reason"] != "dari spv" {
		t.Errorf("Pengawas inbox: %v", got)
	}
	if got := e.list(f.adminTok, "mine"); len(got) != 1 || got[0]["reason"] != "dari anggota" {
		t.Errorf("admin mine: %v", got)
	}
	if got := e.list(f.headTok, "mine"); len(got) != 1 || got[0]["reason"] != "dari spv" {
		t.Errorf("SPV mine: %v", got)
	}
}

// Q16: Anggota may still file a request up to H+5; after that the API refuses both the edit and the
// request. SPV can still request (to Pengawas) for the same row.
func TestAnggotaCannotEditOrRequestAfterHPlus5(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	body := func(day int) map[string]any {
		return clone(f.receipt(day, 9, 0), map[string]any{"plate_no": "B 2222 XX"})
	}

	atLimit := e.receiptOn(f, 7) // the 12th is H+5 for the 7th
	if r := e.request(f.adminTok, "receipt", atLimit["id"], "edit", "salah plat"); r.Code != 201 {
		t.Fatalf("H+5 request: %d %s", r.Code, r.Body)
	}

	old := e.receiptOn(f, 6) // H+6
	if r := e.do("PUT", path("/api/receipts/", old["id"]), f.adminTok, body(6)); r.Code != 403 || r.JSON(t)["needs_request"] == true {
		t.Errorf("H+6 edit by Anggota must be refused without offering a request: %d %s", r.Code, r.Body)
	}
	if r := e.request(f.adminTok, "receipt", old["id"], "edit", "terlambat"); r.Code != 422 {
		t.Errorf("H+6 request by Anggota: %d %s", r.Code, r.Body)
	}
	if r := e.request(f.headTok, "receipt", old["id"], "edit", "mendesak"); r.Code != 201 {
		t.Errorf("SPV may still request after H+5: %d %s", r.Code, r.Body)
	}
}

// Per-transaction history: every create and update is listed newest first; Anggota sees it only up
// to H+5, Pelihat never.
func TestTransactionHistoryAccess(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rc := e.receiptOn(f, 12)
	p := path("/api/receipts/", rc["id"])
	if r := e.do("PUT", p, f.managerTok, clone(f.receipt(12, 9, 0), map[string]any{"plate_no": "B 3333 XX"})); r.Code != 200 {
		t.Fatalf("update: %d %s", r.Code, r.Body)
	}

	for _, tok := range []string{f.adminTok, f.headTok, f.managerTok} {
		r := e.do("GET", p+"/history", tok, nil)
		items, _ := r.JSON(t)["items"].([]any)
		if r.Code != 200 || len(items) != 2 || items[0].(map[string]any)["action"] != "update" || items[1].(map[string]any)["action"] != "create" {
			t.Fatalf("history: %d %s", r.Code, r.Body)
		}
	}
	if r := e.do("GET", p+"/history", f.viewerTok, nil); r.Code != 403 {
		t.Errorf("Pelihat history: %d", r.Code)
	}

	old := e.receiptOn(f, 6) // H+6
	op := path("/api/receipts/", old["id"])
	if r := e.do("GET", op+"/history", f.adminTok, nil); r.Code != 403 {
		t.Errorf("Anggota history after H+5: %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", op+"/history", f.headTok, nil); r.Code != 200 {
		t.Errorf("SPV history after H+5: %d", r.Code)
	}
	if r := e.do("GET", "/api/receipts/999999/history", f.managerTok, nil); r.Code != 404 {
		t.Errorf("unknown id: %d", r.Code)
	}
}
