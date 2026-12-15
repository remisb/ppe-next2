package topology

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// testdata/topology/vectors.json is read by @ppe/topology's vectors.test.ts
// too, so the two engines give the same answers (ADR 0011 decision 20).
type vectors struct {
	Check []struct {
		Name     string          `json:"name"`
		Topology json.RawMessage `json:"topology"`
		Problems []Problem       `json:"problems"`
	} `json:"check"`
	Validate []struct {
		Name      string            `json:"name"`
		RetireTag []string          `json:"retire_tags"`
		RetireGrp []string          `json:"retire_groups"`
		SetChoice map[string]string `json:"set_choice"`
		Holdings  []Holding         `json:"holdings"`
		Kept      []Holding         `json:"kept"`
		Problems  []Finding         `json:"problems"`
		Warnings  []Finding         `json:"warnings"`
	} `json:"validate"`
}

func readVectors(t *testing.T) vectors {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/topology/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// sameSet reports whether a and b hold the same items, in any order.
func sameSet[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		if !slices.Contains(b, x) {
			return false
		}
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			return false
		}
	}
	return true
}

func TestVectorsCheck(t *testing.T) {
	for _, c := range readVectors(t).Check {
		t.Run(c.Name, func(t *testing.T) {
			var top Topology
			if string(c.Topology) == `"seed"` {
				top = Seed()
			} else {
				// Unmarshalled, not parsed: Parse refuses another format, which Check reports.
				if err := json.Unmarshal(c.Topology, &top); err != nil {
					t.Fatal(err)
				}
			}
			if got := Check(top); !sameSet(got, c.Problems) {
				t.Errorf("Check = %v, want %v", got, c.Problems)
			}
		})
	}
}

func TestVectorsValidate(t *testing.T) {
	for _, c := range readVectors(t).Validate {
		t.Run(c.Name, func(t *testing.T) {
			top := Seed()
			for i := range top.Tags {
				if slices.Contains(c.RetireTag, top.Tags[i].Code) {
					top.Tags[i].Retired = true
				}
			}
			for i := range top.Groups {
				if slices.Contains(c.RetireGrp, top.Groups[i].Code) {
					top.Groups[i].Retired = true
				}
				if choice, ok := c.SetChoice[top.Groups[i].Code]; ok {
					top.Groups[i].Choice = choice
				}
			}
			got := Validate(top, c.Holdings, c.Kept)
			if !sameSet(got.Problems, c.Problems) {
				t.Errorf("problems = %v, want %v", got.Problems, c.Problems)
			}
			if !sameSet(got.Warnings, c.Warnings) {
				t.Errorf("warnings = %v, want %v", got.Warnings, c.Warnings)
			}
		})
	}
}
