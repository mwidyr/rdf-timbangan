package server_test

import (
	"net/http/httptest"
	"testing"
)

// tvGet is what a screen does: no login, the token in a header.
func (e *env) tvGet(slug, token string) resp {
	e.t.Helper()
	req := httptest.NewRequest("GET", "/api/tv/"+slug, nil)
	if token != "" {
		req.Header.Set("X-Screen-Token", token)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return resp{Code: rec.Code, Body: rec.Body.Bytes()}
}

func (e *env) screens(tok string) map[string]string {
	e.t.Helper()
	r := e.do("GET", "/api/tv-screens/", tok, nil)
	if r.Code != 200 {
		e.t.Fatalf("list screens: %d %s", r.Code, r.Body)
	}
	out := map[string]string{}
	for _, it := range r.JSON(e.t)["items"].([]any) {
		m := it.(map[string]any)
		out[m["slug"].(string)] = m["token"].(string)
	}
	return out
}

// Today in the tests is 12 Nov 2026. Worked out by hand:
//
//	MSW receipt 7250 kg; RDF MSW to storage 17880 kg; RDF MSW delivered 17880 kg (never counted);
//	RDF LFW 5000 kg; BAHAN BAKU LFW feed |40000-10000| = 30000 kg; humus residue 17880 kg (LFW plant).
func TestTVScreensFiguresAndToken(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.mustCreate("/api/receipts/", f.managerTok, f.receipt(12, 9, 0))
	e.mustCreate("/api/outputs/", f.managerTok, f.output(12, 9, 0, f.locStorage))
	e.mustCreate("/api/outputs/", f.managerTok, f.output(12, 10, 0, f.locOfftaker))
	out := func(cat string, in, outW int) {
		e.mustCreate("/api/outputs/", f.managerTok, clone(f.output(12, 11, 0, f.locStorage), map[string]any{
			"category_id": e.idByName("output_categories", cat), "weight_in_kg": in, "weight_out_kg": outW, "time_out": at(12, 11, 20)}))
	}
	out("RDF LFW", 8000, 3000)
	out("BAHAN BAKU LFW", 40000, 10000)
	out("RESIDU HUMUSOIL", 13120, 31000)

	tokens := e.screens(f.managerTok)
	if len(tokens) != 3 {
		t.Fatalf("seeded screens: %v", tokens)
	}
	get := func(slug, token string) resp { return e.tvGet(slug, token) }

	for slug, want := range map[string][6]int{ // incoming kg/trips, processing kg/trips, output kg/trips
		"baru":    {7250, 1, 0, 0, 17880, 1},
		"lama":    {30000, 1, 17880, 1, 5000, 1},
		"kontrol": {37250, 2, 17880, 1, 22880, 2},
	} {
		r := get(slug, tokens[slug])
		if r.Code != 200 {
			t.Fatalf("%s: %d %s", slug, r.Code, r.Body)
		}
		d := r.JSON(t)
		got := [6]int{kg(d, "incoming"), trips(d, "incoming"), kg(d, "processing"), trips(d, "processing"), kg(d, "output"), trips(d, "output")}
		if got != want || d["date"] != "2026-11-12" {
			t.Errorf("%s: got %v on %v, want %v", slug, got, d["date"], want)
		}
	}

	for name, r := range map[string]resp{
		"no token":      get("baru", ""),
		"wrong token":   get("baru", "nope"),
		"other screen":  get("baru", tokens["lama"]),
		"unknown slug":  get("xyz", tokens["baru"]),
		"post refused":  e.do("POST", "/api/tv/baru", "", map[string]any{}),
		"delete":        e.do("DELETE", "/api/tv/baru", "", nil),
		"token no auth": e.do("GET", "/api/tv-screens/", "", nil),
		"token in url":  e.do("GET", "/api/tv/baru?token="+tokens["baru"], "", nil),
	} {
		if r.Code == 200 || r.Code == 201 || r.Code == 204 {
			t.Errorf("%s must be refused: %d", name, r.Code)
		}
	}
}

func TestTVTokenRotationAndAccess(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	old := e.screens(f.managerTok)["baru"]

	for _, tok := range []string{f.headTok, f.adminTok, f.viewerTok} {
		if r := e.do("GET", "/api/tv-screens/", tok, nil); r.Code != 403 {
			t.Errorf("list by a non-Pengawas role: %d", r.Code)
		}
		if r := e.do("POST", "/api/tv-screens/baru/rotate", tok, nil); r.Code != 403 {
			t.Errorf("rotate by a non-Pengawas role: %d", r.Code)
		}
	}
	r := e.do("POST", "/api/tv-screens/baru/rotate", f.managerTok, nil)
	fresh, _ := r.JSON(t)["token"].(string)
	if r.Code != 200 || fresh == "" || fresh == old {
		t.Fatalf("rotate: %d %s", r.Code, r.Body)
	}
	if r := e.tvGet("baru", old); r.Code != 403 {
		t.Errorf("old link after rotation: %d", r.Code)
	}
	if r := e.tvGet("baru", fresh); r.Code != 200 {
		t.Errorf("new link: %d", r.Code)
	}
	if r := e.do("POST", "/api/tv-screens/nope/rotate", f.managerTok, nil); r.Code != 404 {
		t.Errorf("unknown screen: %d", r.Code)
	}
	var leaked int
	if err := e.pool.QueryRow(e.ctx(), "SELECT count(*) FROM audit_logs WHERE entity = 'tv_screens' AND (new_values::text LIKE '%'||$1||'%' OR new_values::text LIKE '%'||$2||'%')", old, fresh).Scan(&leaked); err != nil || leaked != 0 {
		t.Errorf("tokens must never reach the audit log: %d %v", leaked, err)
	}
	if n := e.auditCount("entity = 'tv_screens' AND action = 'update'"); n != 1 {
		t.Errorf("rotation audited once: %d", n)
	}
}
