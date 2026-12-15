package main

import (
	"net/http"
	"testing"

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
