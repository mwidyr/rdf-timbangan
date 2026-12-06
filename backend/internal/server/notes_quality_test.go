package server_test

import "testing"

// defaultNow is 12 Nov 2026 (see editrequests_test.go).

func TestDailyNotesRoles(t *testing.T) {
	e := newEnv(t)
	f := e.setup()

	r := e.do("POST", "/api/daily-notes/", f.managerTok, map[string]any{"note_date": "2026-11-12", "body": "Mesin sortir MSW selesai diperbaiki", "plant": "msw"})
	if r.Code != 201 {
		t.Fatalf("create: %d %s", r.Code, r.Body)
	}
	id := r.JSON(t)["id"]
	for _, tok := range []string{f.adminTok, f.viewerTok} {
		if r := e.do("POST", "/api/daily-notes/", tok, map[string]any{"body": "x"}); r.Code != 403 {
			t.Errorf("write by a read-only role: %d", r.Code)
		}
		if r := e.do("DELETE", path("/api/daily-notes/", id), tok, nil); r.Code != 403 {
			t.Errorf("delete by a read-only role: %d", r.Code)
		}
	}
	for _, tok := range []string{f.adminTok, f.viewerTok, f.headTok} {
		r := e.do("GET", "/api/daily-notes/", tok, nil)
		items, _ := r.JSON(t)["items"].([]any)
		if r.Code != 200 || len(items) != 1 {
			t.Errorf("read: %d %s", r.Code, r.Body)
		}
	}

	long := make([]byte, 256)
	for i := range long {
		long[i] = 'a'
	}
	for name, body := range map[string]map[string]any{
		"empty":     {"body": "   "},
		"too long":  {"body": string(long)},
		"bad plant": {"body": "x", "plant": "abc"},
		"bad date":  {"body": "x", "note_date": "12-11-2026"},
	} {
		if r := e.do("POST", "/api/daily-notes/", f.headTok, body); r.Code != 422 {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}

	if r := e.do("DELETE", path("/api/daily-notes/", id), f.headTok, nil); r.Code != 204 {
		t.Fatalf("delete: %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", path("/api/daily-notes/", id), f.headTok, nil); r.Code != 404 {
		t.Errorf("delete twice: %d", r.Code)
	}
	var n int
	if err := e.pool.QueryRow(e.ctx(), "SELECT count(*) FROM audit_logs WHERE entity = 'daily_notes'").Scan(&n); err != nil || n != 2 {
		t.Errorf("audit rows for notes: %d %v (want create + delete)", n, err)
	}
}

func TestQualityTrend(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	put := func(tok, date, plant string, score float64) resp {
		return e.do("PUT", "/api/quality-trends/", tok, map[string]any{"tx_date": date, "plant": plant, "score": score})
	}

	if r := put(f.managerTok, "2026-11-12", "msw", 8.54); r.Code != 200 {
		t.Fatalf("put: %d %s", r.Code, r.Body)
	}
	put(f.managerTok, "2026-11-12", "lfw", 6.0)
	put(f.managerTok, "2026-11-10", "msw", 7.0)
	if r := put(f.managerTok, "2026-11-12", "msw", 9.0); r.Code != 200 { // replaces, not a second row
		t.Fatalf("replace: %d %s", r.Code, r.Body)
	}

	get := func(plant string) []any {
		r := e.do("GET", "/api/quality-trends/?plant="+plant, f.viewerTok, nil)
		pts, _ := r.JSON(t)["points"].([]any)
		if r.Code != 200 || len(pts) != 7 {
			t.Fatalf("get %s: %d %s", plant, r.Code, r.Body)
		}
		return pts
	}
	score := func(pts []any, i int) any { return pts[i].(map[string]any)["score"] }
	msw := get("msw")
	if msw[0].(map[string]any)["date"] != "2026-11-06" || msw[6].(map[string]any)["date"] != "2026-11-12" {
		t.Errorf("window: %v", msw)
	}
	if score(msw, 6) != 9.0 || score(msw, 4) != 7.0 || score(msw, 5) != nil {
		t.Errorf("msw points: %v", msw)
	}
	if got := score(get("gabungan"), 6); got != 7.5 { // (9.0 + 6.0) / 2
		t.Errorf("gabungan average: %v", got)
	}

	r30 := e.do("GET", "/api/quality-trends/?plant=msw&days=30", f.viewerTok, nil)
	if pts, _ := r30.JSON(t)["points"].([]any); r30.Code != 200 || len(pts) != 30 || pts[29].(map[string]any)["date"] != "2026-11-12" {
		t.Errorf("days=30: %d %s", r30.Code, r30.Body)
	}
	for _, bad := range []string{"0", "32", "x"} {
		if r := e.do("GET", "/api/quality-trends/?days="+bad, f.viewerTok, nil); r.Code != 422 && r.Code != 400 {
			t.Errorf("days=%s should be refused, got %d", bad, r.Code)
		}
	}

	for name, c := range map[string]struct {
		tok   string
		date  string
		score float64
		want  int
	}{
		"score above range": {f.managerTok, "2026-11-12", 10.5, 422},
		"future date":       {f.managerTok, "2026-11-13", 5, 422},
		"viewer":            {f.viewerTok, "2026-11-12", 5, 403},
		"anggota":           {f.adminTok, "2026-11-12", 5, 403},
		"SPV past H+1":      {f.headTok, "2026-11-10", 5, 403},
		"SPV on H+1":        {f.headTok, "2026-11-11", 5, 200},
	} {
		if r := put(c.tok, c.date, "msw", c.score); r.Code != c.want {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	var rows, audits int
	_ = e.pool.QueryRow(e.ctx(), "SELECT count(*) FROM quality_trends WHERE tx_date = '2026-11-12' AND plant = 'msw'").Scan(&rows)
	_ = e.pool.QueryRow(e.ctx(), "SELECT count(*) FROM audit_logs WHERE entity = 'quality_trends' AND action = 'update'").Scan(&audits)
	if rows != 1 || audits < 1 {
		t.Errorf("one row per date and plant, update audited: rows %d audits %d", rows, audits)
	}
}
