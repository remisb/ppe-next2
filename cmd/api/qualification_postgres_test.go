package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/remisb/ppe-next2/internal/competence/qualification"
	"github.com/remisb/ppe-next2/internal/competence/topology"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

// TestPostgresQualificationTopologyHTTP reads the topology as ppe_app: the
// seeded version 1 for a manager, its list and by number; none for an
// employee, who holds neither See qualifications nor See the topology.
func TestPostgresQualificationTopologyHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, mgr := api.userWith(t, role.KeyManager)
	_, staff := api.userWith(t, role.KeyEmployee)

	rec := api.do(t, "GET", "/api/v1/qualifications/topology", mgr, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("latest = %d %s", rec.Code, rec.Body)
	}
	v := decode[topology.Version](t, rec.Body.Bytes())
	if v.Number != 1 || v.State != topology.Published || v.Note != topology.SeedNote || len(topology.Check(v.Body)) != 0 {
		t.Fatalf("latest = %+v, problems %v", v.Summary, topology.Check(v.Body))
	}
	if g, ok := v.Body.Group("level"); !ok || g.Choice != topology.One {
		t.Errorf("level = %+v", g)
	}

	rec = api.do(t, "GET", "/api/v1/qualifications/topology/versions", mgr, nil)
	if list := decode[[]topology.Summary](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(list) != 1 || list[0].Number != 1 {
		t.Fatalf("versions = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/qualifications/topology/versions/1", mgr, nil); rec.Code != http.StatusOK {
		t.Errorf("version 1 = %d %s", rec.Code, rec.Body)
	}
	for _, n := range []string{"2", "x"} {
		if rec := api.do(t, "GET", "/api/v1/qualifications/topology/versions/"+n, mgr, nil); rec.Code != http.StatusNotFound {
			t.Errorf("version %s = %d %s", n, rec.Code, rec.Body)
		}
	}
	if rec := api.do(t, "GET", "/api/v1/qualifications/topology", staff, nil); rec.Code != http.StatusForbidden {
		t.Errorf("employee: latest = %d", rec.Code)
	}
}

// TestPostgresQualificationsHTTP is a person's card through the API as
// ppe_app (WARE-77): empty at first with its warning, a save refused without
// a Main (its findings in the answer), a save, the employee role kept out,
// the event on the person's Changes, and Merge Employees moving the removed
// record's qualifications to a kept record that has none.
func TestPostgresQualificationsHTTP(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, mgr := api.userWith(t, role.KeyManager)
	_, staff := api.userWith(t, role.KeyEmployee)
	add := func(first, last string) string {
		rec := api.do(t, "POST", "/api/v1/employees", mgr, map[string]any{"first_name": first, "last_name": last})
		if rec.Code != http.StatusCreated {
			t.Fatalf("add = %d %s", rec.Code, rec.Body)
		}
		return decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	}
	keep, remove := add("Jonas", "Petraitis"), add("Jonas", "Petraitis")
	card := "/api/v1/qualifications/employees/" + remove

	rec := api.do(t, "GET", card, mgr, nil)
	v := decode[qualification.View](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(v.Holdings) != 0 || len(v.Warnings) != 1 || v.Warnings[0].Code != topology.FindingNoPosition {
		t.Fatalf("empty card = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "PUT", card, mgr, map[string]any{"holdings": []map[string]any{{"path": "positions", "tag": "welder", "role": "additional"}}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"findings":[{"code":"main_missing","path":"positions"}]`) {
		t.Fatalf("no Main = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "PUT", card, mgr, map[string]any{"holdings": []map[string]any{
		{"path": "positions", "tag": "welder", "role": "main"},
		{"path": "other/systems", "tag": "hydraulics"},
	}})
	v = decode[qualification.View](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(v.Holdings) != 2 || v.TopologyVersion != 1 || len(v.Warnings) != 1 || v.Warnings[0].Code != topology.FindingWelderWithoutRecord {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", card, staff, nil); rec.Code != http.StatusForbidden {
		t.Errorf("employee role: GET = %d", rec.Code)
	}
	if rec := api.do(t, "GET", "/api/v1/qualifications/employees/"+uuid.NewString(), mgr, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown person = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/audit-events/employees/"+remove, mgr, nil); !strings.Contains(rec.Body.String(), qualification.EventChanged) {
		t.Errorf("the person's Changes have no %s: %s", qualification.EventChanged, rec.Body)
	}
	// The employee role does not see qualifications, nor their event on Changes.
	if rec := api.do(t, "GET", "/api/v1/audit-events/employees/"+remove, staff, nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), qualification.EventChanged) {
		t.Errorf("employee role: Changes = %d, with %s: %s", rec.Code, qualification.EventChanged, rec.Body)
	}

	// The Employees list's read: the person with their tags; the other, holding none, left out.
	rec = api.do(t, "GET", "/api/v1/qualifications/employees", mgr, nil)
	if list := decode[[]qualification.Holdings](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(list) != 1 || list[0].EmployeeID.String() != remove || len(list[0].Holdings) != 2 {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", "/api/v1/qualifications/employees", staff, nil); rec.Code != http.StatusForbidden {
		t.Errorf("employee role: list = %d", rec.Code)
	}

	// The record kept has none, so the removed one's move to it.
	path := "/api/v1/employees/" + keep + "/merge/" + remove
	rec = api.do(t, "GET", path, mgr, nil)
	if contents, _ := decode[map[string]any](t, rec.Body.Bytes())["contents"].(map[string]any); rec.Code != http.StatusOK || contents["qualifications"] != float64(2) {
		t.Fatalf("merge preview = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", path, mgr, map[string]any{"first_name": "Jonas", "last_name": "Petraitis"}); rec.Code != http.StatusOK {
		t.Fatalf("merge = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/qualifications/employees/"+keep, mgr, nil)
	if v := decode[qualification.View](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(v.Holdings) != 2 || v.TopologyVersion != 1 {
		t.Errorf("kept card after the merge = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "GET", card, mgr, nil); rec.Code != http.StatusNotFound {
		t.Errorf("the removed record's card = %d", rec.Code)
	}
	rec = api.do(t, "GET", "/api/v1/qualifications/employees", mgr, nil)
	if list := decode[[]qualification.Holdings](t, rec.Body.Bytes()); len(list) != 1 || list[0].EmployeeID.String() != keep {
		t.Errorf("list after the merge = %s", rec.Body)
	}
}
