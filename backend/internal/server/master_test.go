package server_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"timbangan/internal/auth"
)

// helpers ---------------------------------------------------------------------------------------

func (e *env) scalar(query string, args ...any) any {
	e.t.Helper()
	var v any
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(&v); err != nil {
		e.t.Fatal(err)
	}
	return v
}

func (e *env) idByName(table, name string) int64 {
	e.t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), "SELECT id FROM "+table+" WHERE lower(name) = lower($1)", name).Scan(&id); err != nil {
		e.t.Fatalf("%s %q: %v", table, name, err)
	}
	return id
}

func (e *env) listNames(token, kind, query string) []string {
	e.t.Helper()
	r := e.do("GET", "/api/master/"+kind+"/"+query, token, nil)
	if r.Code != 200 {
		e.t.Fatalf("list %s: %d %s", kind, r.Code, r.Body)
	}
	var rows []map[string]any
	if err := jsonUnmarshal(r.Body, &rows); err != nil {
		e.t.Fatal(err)
	}
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row["name"].(string)
	}
	return names
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// B-07: the seed from the client's template -----------------------------------------------------

func TestMasterSeedMatchesClientTemplate(t *testing.T) {
	e := newEnv(t)
	counts := map[string]int64{
		"regions": 8, "origins": 71, "receipt_categories": 8, "output_categories": 32,
		"vehicle_types": 5, "drivers": 31, "production_lines": 2, "locations": 18,
	}
	for table, want := range counts {
		if got := e.scalar("SELECT count(*) FROM " + table).(int64); got != want {
			t.Errorf("%s: want %d seeded rows, got %d", table, want, got)
		}
		// Names are trimmed with single spaces: this is what removes the template's "TPS 3R  Cakung" style noise.
		if bad := e.scalar("SELECT count(*) FROM " + table + " WHERE name <> btrim(name) OR name ~ '  '").(int64); bad != 0 {
			t.Errorf("%s: %d seeded names are not normalised", table, bad)
		}
	}

	originCases := []struct{ name, region, kind string }{
		{"CENGKARENG", "JAKARTA BARAT", "kecamatan"},
		{"TAMAN SARI", "JAKARTA BARAT", "kecamatan"}, // template spells it TAMANSARI in the summary
		{"TEBET", "JAKARTA SELATAN", "kecamatan"},    // the template also lists it under Barat (typo)
		{"KOJA", "JAKARTA UTARA", "kecamatan"},
		{"JRC", "UPST", "facility"},
		{"RDF ROROTAN", "UPST", "facility"},
		{"TPS 3R Cakung", "", "tps3r"}, // region not in the template: open question Q1
		{"PSLB 3 JAKARTA PUSAT", "", "facility"},
		{"BLACKLIST", "", "blacklist"},
	}
	for _, c := range originCases {
		var region *string
		var kind string
		err := e.pool.QueryRow(context.Background(),
			`SELECT r.name, o.kind FROM origins o LEFT JOIN regions r ON r.id = o.region_id WHERE lower(o.name) = lower($1)`, c.name).Scan(&region, &kind)
		if err != nil {
			t.Errorf("origin %q: %v", c.name, err)
			continue
		}
		gotRegion := ""
		if region != nil {
			gotRegion = *region
		}
		if gotRegion != c.region || kind != c.kind {
			t.Errorf("origin %q: want region %q kind %q, got region %q kind %q", c.name, c.region, c.kind, gotRegion, kind)
		}
	}

	flowCases := map[string]string{"RDF MSW": "production", "RDF LFW": "production", "RESIDU HUMUSOIL": "residue",
		"LFW DUAL PROSES": "dual_process", "Move Material A to B": "movement"}
	for name, want := range flowCases {
		if got := e.scalar("SELECT flow FROM output_categories WHERE name = $1", name); got != want {
			t.Errorf("output category %q: want flow %q, got %v", name, want, got)
		}
	}

	if n := e.scalar("SELECT count(*) FROM locations WHERE is_offtaker").(int64); n != 2 {
		t.Errorf("want exactly 2 offtakers (Indocement, SBI), got %d", n)
	}
	if n := e.scalar("SELECT count(*) FROM locations WHERE is_storage").(int64); n != 6 {
		t.Errorf("want the 6 storage locations from the production summary, got %d", n)
	}
	if n := e.scalar("SELECT count(*) FROM receipt_categories WHERE counts_as_waste_in").(int64); n != 2 {
		t.Errorf("want Fresh Waste and TPS 3R counted as waste in (assumption Q11), got %d", n)
	}
}

// B-01, B-06, A-06 --------------------------------------------------------------------------------

func TestMasterWriteAccessByRole(t *testing.T) {
	e := newEnv(t)
	tokens := map[string]string{}
	for _, role := range auth.AllRoles {
		e.seedUser("m_"+role, role, true)
		tokens[role] = e.token("m_" + role)
	}
	body := map[string]any{"name": "Pengemudi Baru"}

	for _, role := range []string{auth.RolePlantManager, auth.RolePlantHead} {
		if r := e.do("POST", "/api/master/drivers/", tokens[role], map[string]any{"name": "Driver " + role}); r.Code != 201 {
			t.Errorf("%s must be able to add master data, got %d %s", role, r.Code, r.Body)
		}
	}
	for _, role := range []string{auth.RoleWeighingAdmin, auth.RoleViewer} {
		if r := e.do("POST", "/api/master/drivers/", tokens[role], body); r.Code != 403 {
			t.Errorf("%s POST: want 403, got %d", role, r.Code)
		}
		if r := e.do("PATCH", "/api/master/drivers/1", tokens[role], map[string]any{"name": "X"}); r.Code != 403 {
			t.Errorf("%s PATCH: want 403, got %d", role, r.Code)
		}
	}
	// Everyone logged in can read (dropdowns, dashboard filters).
	for _, role := range auth.AllRoles {
		if r := e.do("GET", "/api/master/drivers/", tokens[role], nil); r.Code != 200 {
			t.Errorf("%s GET: want 200, got %d", role, r.Code)
		}
	}
	if r := e.do("GET", "/api/master/drivers/", "", nil); r.Code != 401 {
		t.Errorf("unauthenticated GET: want 401, got %d", r.Code)
	}
}

// B-01: every kind can be added to and appears in the list ---------------------------------------

func TestMasterCreateEveryKind(t *testing.T) {
	e := newEnv(t)
	e.seedUser("boss", auth.RolePlantManager, true)
	tok := e.token("boss")
	westID := e.idByName("regions", "JAKARTA BARAT")

	cases := []struct {
		kind string
		body map[string]any
	}{
		{"regions", map[string]any{"name": "Wilayah Baru"}},
		{"origins", map[string]any{"name": "Asal Baru", "region_id": westID, "kind": "kecamatan"}},
		{"receipt-categories", map[string]any{"name": "Kategori Terima Baru", "counts_as_waste_in": true}},
		{"output-categories", map[string]any{"name": "Kategori Hasil Baru", "flow": "residue"}},
		{"vehicle-types", map[string]any{"name": "Tipe Baru"}},
		{"drivers", map[string]any{"name": "Pengemudi Baru"}},
		{"production-lines", map[string]any{"name": "LINE C"}},
		{"locations", map[string]any{"name": "Lokasi Baru", "is_storage": true}},
	}
	for _, c := range cases {
		r := e.do("POST", "/api/master/"+c.kind+"/", tok, c.body)
		if r.Code != 201 {
			t.Errorf("create %s: %d %s", c.kind, r.Code, r.Body)
			continue
		}
		if !contains(e.listNames(tok, c.kind, ""), c.body["name"].(string)) {
			t.Errorf("%s: the new entry must appear in the list", c.kind)
		}
		if e.auditCount(`action='create' AND entity=$1`, c.kind) != 1 {
			t.Errorf("%s: creation must be audited", c.kind)
		}
	}

	// A new entry goes to the end of the order unless told otherwise.
	r := e.do("POST", "/api/master/drivers/", tok, map[string]any{"name": "Terakhir"})
	if int(r.JSON(t)["sort_order"].(float64)) <= 31 {
		t.Errorf("a new entry should be sorted after the 31 seeded drivers, got %v", r.JSON(t)["sort_order"])
	}
}

// B-02, B-03 --------------------------------------------------------------------------------------

func TestMasterRenameAndDeactivate(t *testing.T) {
	e := newEnv(t)
	e.seedUser("boss", auth.RolePlantManager, true)
	tok := e.token("boss")
	id := e.idByName("locations", "CAR WASH")
	path := fmt.Sprintf("/api/master/locations/%d", id)

	if r := e.do("PATCH", path, tok, map[string]any{"name": "Car Wash Utama"}); r.Code != 200 {
		t.Fatalf("rename: %d %s", r.Code, r.Body)
	}
	names := e.listNames(tok, "locations", "")
	if !contains(names, "Car Wash Utama") || contains(names, "CAR WASH") {
		t.Error("the rename must be visible in the list")
	}
	if e.auditCount(`action='update' AND entity='locations' AND old_values->>'name'='CAR WASH' AND new_values->>'name'='Car Wash Utama'`) != 1 {
		t.Error("the rename must be audited with old and new name")
	}

	// B-03: deactivated entries disappear from dropdowns but stay in the record.
	if r := e.do("PATCH", path, tok, map[string]any{"is_active": false}); r.Code != 200 {
		t.Fatalf("deactivate: %d %s", r.Code, r.Body)
	}
	if contains(e.listNames(tok, "locations", ""), "Car Wash Utama") {
		t.Error("a deactivated entry must not be in the default (dropdown) list")
	}
	if !contains(e.listNames(tok, "locations", "?include_inactive=true"), "Car Wash Utama") {
		t.Error("a deactivated entry must still be listed with include_inactive=true")
	}
	if e.scalar("SELECT count(*) FROM locations WHERE id = $1", id).(int64) != 1 {
		t.Error("rows are never deleted")
	}
	// Only changed fields go into the audit diff.
	if e.auditCount(`action='update' AND entity='locations' AND new_values ? 'is_active' AND NOT new_values ? 'name'`) != 1 {
		t.Error("the audit diff must hold only the fields that changed")
	}
}

// B-04, B-05 and validation ----------------------------------------------------------------------

func TestMasterValidation(t *testing.T) {
	e := newEnv(t)
	e.seedUser("boss", auth.RolePlantManager, true)
	tok := e.token("boss")

	// B-04: duplicates are caught regardless of case and spacing.
	if r := e.do("POST", "/api/master/origins/", tok, map[string]any{"name": "taman   sari "}); r.Code != 409 || r.JSON(t)["field"] != "name" {
		t.Errorf("duplicate with different case/spacing: want 409 on name, got %d %s", r.Code, r.Body)
	}
	// Spacing is normalised on the way in.
	r := e.do("POST", "/api/master/drivers/", tok, map[string]any{"name": "  Budi    Santoso  "})
	if r.Code != 201 || r.JSON(t)["name"] != "Budi Santoso" {
		t.Errorf("name must be stored trimmed with single spaces: %d %s", r.Code, r.Body)
	}

	problems := []struct {
		name, kind string
		body       map[string]any
		code       int
		field      string
	}{
		{"empty name", "drivers", map[string]any{"name": "   "}, 422, "name"},
		{"missing name", "drivers", map[string]any{"sort_order": 3}, 422, "name"},
		{"name too long", "drivers", map[string]any{"name": strings.Repeat("x", 101)}, 422, "name"},
		{"unknown field", "drivers", map[string]any{"name": "A", "colour": "red"}, 422, "colour"},
		{"is_active on create", "drivers", map[string]any{"name": "A", "is_active": false}, 422, "is_active"},
		{"B-05 unknown region", "origins", map[string]any{"name": "Asal X", "region_id": 999999}, 422, "region_id"},
		{"bad origin kind", "origins", map[string]any{"name": "Asal Y", "kind": "planet"}, 422, "kind"},
		{"bad flow", "output-categories", map[string]any{"name": "Kategori Z", "flow": "teleport"}, 422, "flow"},
		{"wrong type for a flag", "locations", map[string]any{"name": "L", "is_storage": "yes"}, 422, "is_storage"},
	}
	for _, p := range problems {
		got := e.do("POST", "/api/master/"+p.kind+"/", tok, p.body)
		if got.Code != p.code || got.JSON(t)["field"] != p.field {
			t.Errorf("%s: want %d on %q, got %d %s", p.name, p.code, p.field, got.Code, got.Body)
		}
	}

	// An origin may have no region yet (open question Q1), and a region can be cleared again.
	r = e.do("POST", "/api/master/origins/", tok, map[string]any{"name": "Asal Tanpa Wilayah", "region_id": nil})
	if r.Code != 201 || r.JSON(t)["region_id"] != nil {
		t.Errorf("origin without region: %d %s", r.Code, r.Body)
	}

	if r := e.do("GET", "/api/master/planets/", tok, nil); r.Code != 404 {
		t.Errorf("unknown kind: want 404, got %d", r.Code)
	}
	if r := e.do("PATCH", "/api/master/drivers/999999", tok, map[string]any{"name": "Z"}); r.Code != 404 {
		t.Errorf("unknown id: want 404, got %d", r.Code)
	}
	if r := e.do("PATCH", "/api/master/drivers/1", tok, map[string]any{}); r.Code != 400 {
		t.Errorf("empty patch: want 400, got %d", r.Code)
	}
	// Renaming onto an existing name is a conflict, not a silent overwrite.
	if r := e.do("PATCH", fmt.Sprintf("/api/master/drivers/%d", e.idByName("drivers", "YAHYA")), tok, map[string]any{"name": "suryana"}); r.Code != 409 {
		t.Errorf("rename onto an existing name: want 409, got %d", r.Code)
	}
}

// Moving an origin between regions is audited and the origin keeps working in lists.
func TestMasterOriginRegionChange(t *testing.T) {
	e := newEnv(t)
	e.seedUser("boss", auth.RolePlantManager, true)
	tok := e.token("boss")
	originID := e.idByName("origins", "TPS 3R Cakung")
	eastID := e.idByName("regions", "JAKARTA TIMUR")

	r := e.do("PATCH", fmt.Sprintf("/api/master/origins/%d", originID), tok, map[string]any{"region_id": eastID})
	if r.Code != 200 || int64(r.JSON(t)["region_id"].(float64)) != eastID {
		t.Fatalf("assign region: %d %s", r.Code, r.Body)
	}
	if e.auditCount(`action='update' AND entity='origins' AND old_values->'region_id' = 'null'::jsonb AND (new_values->>'region_id')::bigint = $1`, eastID) != 1 {
		t.Error("the region assignment must be audited (null -> id)")
	}
	// Setting the same value again changes nothing: the diff is empty.
	e.do("PATCH", fmt.Sprintf("/api/master/origins/%d", originID), tok, map[string]any{"region_id": eastID})
	if e.auditCount(`action='update' AND entity='origins' AND new_values = '{}'::jsonb`) != 1 {
		t.Error("a no-op update should produce an empty diff, not a phantom change")
	}
}
