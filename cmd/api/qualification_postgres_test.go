package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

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

// TestPostgresQualificationTopologyDraftHTTP is the draft through the API as
// ppe_app (slice Q5a, WARE-80) and the handoff's acceptance checks for it:
// Edit draft for Manage the topology alone; Material made one, Plastic
// retired and Grinding added, with their effects; a published item never
// deleted; Publish only of the draft as last read; after it a card holding
// two Materials keeps them and is asked to fix them, Plastic stays held and
// in the filters' list, marked retired; a later draft restores it.
func TestPostgresQualificationTopologyDraftHTTP(t *testing.T) {
	api, owner := newPostgresAPI(t)
	_, admin := api.userWith(t, role.KeyAdmin)
	_, mgr := api.userWith(t, role.KeyManager)
	add := func(first string) string {
		rec := api.do(t, "POST", "/api/v1/employees", mgr, map[string]any{"first_name": first, "last_name": "Petraitis"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("add = %d %s", rec.Code, rec.Body)
		}
		return decode[map[string]any](t, rec.Body.Bytes())["id"].(string)
	}
	welder := func(materials ...string) []map[string]any {
		hs := []map[string]any{
			{"path": "positions", "tag": "welder", "role": "main"},
			{"path": "welding/process", "tag": "tig", "record": "6f1c2a4e-0000-4000-8000-000000000001"},
			{"path": "welding/scope", "tag": "pipe", "record": "6f1c2a4e-0000-4000-8000-000000000001"},
		}
		for _, m := range materials {
			hs = append(hs, map[string]any{"path": "welding/material", "tag": m, "record": "6f1c2a4e-0000-4000-8000-000000000001"})
		}
		return hs
	}
	two, plastic := add("Jonas"), add("Ivan")
	for id, hs := range map[string][]map[string]any{two: welder("black", "stainless"), plastic: welder("plastic")} {
		if rec := api.do(t, "PUT", "/api/v1/qualifications/employees/"+id, mgr, map[string]any{"holdings": hs}); rec.Code != http.StatusOK {
			t.Fatalf("save = %d %s", rec.Code, rec.Body)
		}
	}

	const draft = "/api/v1/qualifications/topology/draft"
	if rec := api.do(t, "POST", draft, mgr, nil); rec.Code != http.StatusForbidden {
		t.Errorf("a manager's Edit draft = %d", rec.Code)
	}
	if rec := api.do(t, "GET", draft, admin, nil); rec.Code != http.StatusNotFound {
		t.Errorf("no draft = %d %s", rec.Code, rec.Body)
	}
	rec := api.do(t, "POST", draft, admin, nil)
	d := decode[topology.DraftView](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || d.Number != 2 || d.Base != 1 {
		t.Fatalf("Edit draft = %d %s", rec.Code, rec.Body)
	}
	material, _ := d.Body.Group("material")
	material.Choice = topology.One
	if rec := api.do(t, "PUT", draft+"/groups/material", admin, material); rec.Code != http.StatusOK {
		t.Fatalf("Material one = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", draft+"/groups/scope", admin, material); rec.Code != http.StatusBadRequest {
		t.Errorf("a body for another code = %d", rec.Code)
	}
	tag, _ := d.Body.Tag("plastic")
	tag.Retired = true
	if rec := api.do(t, "PUT", draft+"/tags/plastic", admin, tag); rec.Code != http.StatusOK {
		t.Fatalf("retire Plastic = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", draft+"/tags/grinding", admin, topology.Tag{Code: "grinding", Labels: topology.Labels{EN: "Grinding"}}); rec.Code != http.StatusOK {
		t.Fatalf("Grinding = %d %s", rec.Code, rec.Body)
	}
	cutting, _ := d.Body.Group("cutting")
	cutting.Tags = append(cutting.Tags, "grinding")
	rec = api.do(t, "PUT", draft+"/groups/cutting", admin, cutting)
	d = decode[topology.DraftView](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(d.Problems) != 0 || d.CardsToFix == nil || *d.CardsToFix != 1 {
		t.Fatalf("draft = %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `{"kind":"rule","item":"group:material","fields":["choice"],"affected":1}`) ||
		!strings.Contains(rec.Body.String(), `{"kind":"retired","item":"tag:plastic","holders":1}`) {
		t.Errorf("changes = %s", rec.Body)
	}
	if rec := api.do(t, "PUT", draft+"/layout", admin, map[string]any{"material": map[string]float64{"x": 700, "y": 380}}); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"layout":{"material":{"x":700,"y":380}}`) {
		t.Errorf("layout = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", draft+"/layout", admin, map[string]any{"nope": map[string]float64{"x": 1, "y": 1}}); rec.Code != http.StatusBadRequest {
		t.Errorf("layout of no group = %d", rec.Code)
	}
	if rec := api.do(t, "DELETE", draft+"/tags/plastic", admin, nil); rec.Code != http.StatusConflict {
		t.Errorf("delete a published tag = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", draft+"/publish", admin, map[string]any{"seen": d.UpdatedAt.Add(-time.Second)}); rec.Code != http.StatusConflict {
		t.Errorf("stale Publish = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", draft+"/publish", admin, map[string]any{"seen": d.UpdatedAt}); rec.Code != http.StatusOK {
		t.Fatalf("Publish = %d %s", rec.Code, rec.Body)
	}

	// Publishing rewrote nobody's choices (decision 10).
	rec = api.do(t, "GET", "/api/v1/qualifications/employees/"+two, mgr, nil)
	v := decode[qualification.View](t, rec.Body.Bytes())
	if len(v.Holdings) != 5 || v.LatestVersion != 2 || len(v.Problems) == 0 || v.Problems[0].Code != topology.FindingTooMany {
		t.Errorf("two Materials after Publish = %s", rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/qualifications/employees", mgr, nil)
	if !strings.Contains(rec.Body.String(), `"tag":"plastic"`) {
		t.Errorf("Plastic left the list the filters read: %s", rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/qualifications/employees/"+plastic, mgr, nil)
	if v := decode[qualification.View](t, rec.Body.Bytes()); len(v.Problems) != 0 {
		t.Errorf("a retired tag held before stays without a problem: %s", rec.Body)
	}

	// A later draft restores Plastic.
	rec = api.do(t, "POST", draft, admin, nil)
	d = decode[topology.DraftView](t, rec.Body.Bytes())
	tag, _ = d.Body.Tag("plastic")
	tag.Retired = false
	rec = api.do(t, "PUT", draft+"/tags/plastic", admin, tag)
	d = decode[topology.DraftView](t, rec.Body.Bytes())
	if rec := api.do(t, "POST", draft+"/publish", admin, map[string]any{"seen": d.UpdatedAt}); rec.Code != http.StatusOK {
		t.Fatalf("Publish 3 = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", "/api/v1/qualifications/topology", mgr, nil)
	if latest := decode[topology.Version](t, rec.Body.Bytes()); latest.Number != 3 {
		t.Errorf("latest = %d", latest.Number)
	} else if got, _ := latest.Body.Tag("plastic"); got.Retired {
		t.Error("Plastic is still retired")
	}

	// A link taken away: Pipefitter no longer opens Level. The card holding a Level
	// under it is counted, keeps it after Publish (unknown_path), and saves without it.
	fitter := add("Petras")
	fitterCard := "/api/v1/qualifications/employees/" + fitter
	held := []map[string]any{{"path": "positions", "tag": "pipefitter", "role": "main"}, {"path": "positions/pipefitter/level", "tag": "l1"}}
	if rec := api.do(t, "PUT", fitterCard, mgr, map[string]any{"holdings": held}); rec.Code != http.StatusOK {
		t.Fatalf("save the fitter = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "POST", draft, admin, nil)
	d = decode[topology.DraftView](t, rec.Body.Bytes())
	pf, _ := d.Body.Tag("pipefitter")
	pf.Opens = []string{"pf_skills"}
	rec = api.do(t, "PUT", draft+"/tags/pipefitter", admin, pf)
	d = decode[topology.DraftView](t, rec.Body.Bytes())
	if !strings.Contains(rec.Body.String(), `{"kind":"links","item":"tag:pipefitter","fields":["opens"],"affected":1}`) {
		t.Errorf("the link's effect = %s", rec.Body)
	}
	if rec := api.do(t, "POST", draft+"/publish", admin, map[string]any{"seen": d.UpdatedAt}); rec.Code != http.StatusOK {
		t.Fatalf("Publish 4 = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", fitterCard, mgr, nil)
	if v := decode[qualification.View](t, rec.Body.Bytes()); len(v.Holdings) != 2 || len(v.Problems) != 1 || v.Problems[0].Code != topology.FindingUnknownPath {
		t.Errorf("the fitter after Publish = %s", rec.Body)
	}
	if rec := api.do(t, "PUT", fitterCard, mgr, map[string]any{"holdings": held[:1]}); rec.Code != http.StatusOK {
		t.Errorf("save without the Level taken away = %d %s", rec.Code, rec.Body)
	}

	// Discard draft, and the events.
	if rec := api.do(t, "POST", draft, admin, nil); rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	if rec := api.do(t, "DELETE", draft, admin, nil); rec.Code != http.StatusNoContent {
		t.Errorf("Discard draft = %d %s", rec.Code, rec.Body)
	}
	var published, discarded int
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE event = $1), count(*) FILTER (WHERE event = $2)
		FROM audit_events WHERE entity_type = $3`, topology.EventPublished, topology.EventDraftDiscarded, topology.Entity).Scan(&published, &discarded); err != nil ||
		published != 3 || discarded != 1 {
		t.Errorf("events: %d published, %d discarded, %v", published, discarded, err)
	}
}

// TestPostgresQualificationTopologyLocksHTTP is item locks through the API
// as ppe_app (slice Q6, WARE-82, the handoff's two editors): the second sees
// the item Locked by the first, by name, and may neither lock nor save it;
// Take over gives it to them, recorded; the first's save is then refused,
// also once the second let go; a lapsed lock frees the item; Publish clears
// the locks.
func TestPostgresQualificationTopologyLocksHTTP(t *testing.T) {
	api, owner := newPostgresAPI(t)
	first, a := api.userWith(t, role.KeyAdmin)
	_, b := api.userWith(t, role.KeyAdmin)
	const draft = "/api/v1/qualifications/topology/draft"
	const level = draft + "/locks/group/level"
	rec := api.do(t, "POST", draft, a, nil)
	d := decode[topology.DraftView](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK {
		t.Fatalf("Edit draft = %d %s", rec.Code, rec.Body)
	}
	group, _ := d.Body.Group("level")

	rec = api.do(t, "POST", level, a, map[string]any{})
	la := decode[topology.Lock](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || !la.Mine || la.Name != first.Name {
		t.Fatalf("a's lock = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "GET", draft, b, nil)
	if v := decode[topology.DraftView](t, rec.Body.Bytes()); len(v.Locks) != 1 || v.Locks[0].Mine || v.Locks[0].Name != first.Name || v.Locks[0].Item != "group:level" {
		t.Errorf("b sees = %s", rec.Body)
	}
	if rec := api.do(t, "POST", level, b, map[string]any{}); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"topology.locked"`) {
		t.Errorf("b's lock = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", draft+"/groups/level", b, group); rec.Code != http.StatusConflict {
		t.Errorf("b's save = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "POST", draft+"/locks/table/level", b, map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("a lock on no kind of item = %d", rec.Code)
	}

	rec = api.do(t, "POST", level+"/take-over", b, nil)
	lb := decode[topology.Lock](t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || !lb.Mine {
		t.Fatalf("Take over = %d %s", rec.Code, rec.Body)
	}
	rec = api.do(t, "PUT", draft+"/groups/level?lock="+la.ID.String(), a, group)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"topology.lock_lost"`) {
		t.Errorf("a's save after Take over = %d %s", rec.Code, rec.Body)
	}
	group.Min = 1
	if rec := api.do(t, "PUT", draft+"/groups/level?lock="+lb.ID.String(), b, group); rec.Code != http.StatusOK {
		t.Fatalf("b's save = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "DELETE", level+"?lock="+lb.ID.String(), b, nil); rec.Code != http.StatusNoContent {
		t.Errorf("b lets go = %d %s", rec.Code, rec.Body)
	}
	if rec := api.do(t, "PUT", draft+"/groups/level?lock="+la.ID.String(), a, group); rec.Code != http.StatusConflict {
		t.Errorf("a's stale save once b let go = %d %s", rec.Code, rec.Body)
	}

	// A lapsed lock frees the item.
	if rec := api.do(t, "POST", draft+"/locks/tag/tig", a, map[string]any{}); rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	if _, err := owner.Exec(t.Context(), `UPDATE competence.topology_locks SET renewed_at = renewed_at - interval '3 minutes'`); err != nil {
		t.Fatal(err)
	}
	if rec := api.do(t, "POST", draft+"/locks/tag/tig", b, map[string]any{}); rec.Code != http.StatusOK {
		t.Errorf("b takes the lapsed lock = %d %s", rec.Code, rec.Body)
	}

	// Publish clears the locks; one Take over was recorded.
	rec = api.do(t, "GET", draft, a, nil)
	d = decode[topology.DraftView](t, rec.Body.Bytes())
	if rec := api.do(t, "POST", draft+"/publish", a, map[string]any{"seen": d.UpdatedAt}); rec.Code != http.StatusOK {
		t.Fatalf("Publish = %d %s", rec.Code, rec.Body)
	}
	var locks, takeOvers int
	if err := owner.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM competence.topology_locks),
		(SELECT count(*) FROM audit_events WHERE event = $1)`, topology.EventLockTakenOver).Scan(&locks, &takeOvers); err != nil || locks != 0 || takeOvers != 1 {
		t.Errorf("after Publish: %d locks, %d Take overs, %v", locks, takeOvers, err)
	}
}
