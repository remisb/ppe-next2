// Package competence holds the Competence context's modules (ADR 0001, ADR
// 0011): topology, and a person's qualifications to come.
package competence

import (
	"os/exec"
	"strings"
	"testing"
)

// TestCompetenceImportsNoContext pins ADR 0011 decision 18: nothing under
// internal/competence imports another context (a domain, Personnel files, the
// vault). What it needs from them comes through ports it declares, adapted in
// cmd/api/wire_competence.go.
func TestCompetenceImportsNoContext(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "./...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, dep := range strings.Fields(string(out)) {
		for _, banned := range []string{"/internal/domain/", "/internal/personnel/", "/internal/vault"} {
			if strings.Contains(dep, banned) {
				t.Errorf("internal/competence depends on %s", dep)
			}
		}
	}
}
