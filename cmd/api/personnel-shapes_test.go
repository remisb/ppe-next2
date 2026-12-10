package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/remisb/ppe-next2/internal/domain/role"
)

var updatePersonnelShapes = flag.Bool("update-personnel-shapes", false, "rewrite testdata/personnel-shapes.golden")

// TestPostgresPersonnelAnswersKeepTheirShape pins the keys of every answer
// Personnel files gives the apps (docs-import, docs-scan, the employee
// page): A16 moves identity documents into the Document Vault behind the
// same routes (ADR 0010), so each answer must keep its shape.
func TestPostgresPersonnelAnswersKeepTheirShape(t *testing.T) {
	api, _ := newPostgresAPI(t)
	_, clerk := api.userWith(t, role.KeyPersonnel)
	_, staff := api.userWith(t, role.KeyEmployee)
	doc := map[string]any{
		"employee": map[string]any{"new": map[string]any{"first_name": "Jonas", "last_name": "Pavyzdys"}},
		"mrz":      specimenPassport, "kind": "passport", "surname": "Pavyzdys", "given_names": "Jonas",
		"issued_on": "2021-05-16", "place_of_birth": "Vilnius", "add_to_employee_record": true,
	}
	rec := api.saveDocument(t, clerk, doc, map[string][]byte{"copy_page": specimenJPEG(t)})
	if rec.Code != http.StatusCreated {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	saved := decode[map[string]any](t, rec.Body.Bytes())
	id, emp := saved["id"].(string), saved["employee_id"].(string)

	answers := []struct {
		name, method, path string
		token              string
		body               any
	}{
		{"save", "", "", "", nil},
		{"check", "POST", "/api/v1/personnel/documents/check", clerk, map[string]any{"mrz": specimenPassport, "surname": "Pavyzdys", "given_names": "Jonas"}},
		{"match", "POST", "/api/v1/personnel/documents/match", clerk, map[string]any{"mrz": specimenPassport}},
		{"summary", "GET", "/api/v1/personnel/documents/by-employee/" + emp, clerk, nil},
		{"validity", "GET", "/api/v1/personnel/documents/by-employee/" + emp + "/validity", staff, nil},
		{"show", "POST", "/api/v1/personnel/documents/" + id + "/show", clerk, map[string]any{}},
		{"retention", "GET", "/api/v1/personnel/subjects/" + emp, clerk, nil},
		{"employment ended", "PUT", "/api/v1/personnel/subjects/" + emp + "/employment-ended", clerk, map[string]any{"on": "2026-10-31"}},
		{"hold", "PUT", "/api/v1/personnel/subjects/" + emp + "/hold", clerk, map[string]any{"until": "2099-01-01", "reason": "A dispute"}},
	}
	var b strings.Builder
	for _, a := range answers {
		body := rec.Body.Bytes()
		if a.method != "" {
			r := api.do(t, a.method, a.path, a.token, a.body)
			if r.Code != http.StatusOK {
				t.Fatalf("%s = %d %s", a.name, r.Code, r.Body)
			}
			body = r.Body.Bytes()
		}
		var v any
		if err := json.Unmarshal(body, &v); err != nil {
			t.Fatalf("%s: %v", a.name, err)
		}
		fmt.Fprintf(&b, "%s: %s\n", a.name, strings.Join(shapeOf("", v), " "))
	}
	got := b.String()

	const golden = "testdata/personnel-shapes.golden"
	if *updatePersonnelShapes {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (-update-personnel-shapes writes it)", err)
	}
	if got != string(want) {
		t.Errorf("an answer changed shape; got:\n%s\nwant:\n%s", got, want)
	}
}

// shapeOf is v's keys as sorted paths ("check.valid", "candidates[].employee.id"),
// each with the JSON type of its value; an array's items are merged.
func shapeOf(path string, v any) []string {
	seen := map[string]bool{}
	var walk func(p string, v any)
	walk = func(p string, v any) {
		switch x := v.(type) {
		case map[string]any:
			if len(x) == 0 {
				seen[p+"{}"] = true
			}
			for k, c := range x {
				if p == "" {
					walk(k, c)
				} else {
					walk(p+"."+k, c)
				}
			}
		case []any:
			if len(x) == 0 {
				seen[p+"[]"] = true
			}
			for _, c := range x {
				walk(p+"[]", c)
			}
		case nil:
			seen[p+":null"] = true
		case string:
			seen[p+":string"] = true
		case float64:
			seen[p+":number"] = true
		case bool:
			seen[p+":bool"] = true
		}
	}
	walk(path, v)
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
