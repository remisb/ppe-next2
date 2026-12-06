package main

import (
	"os"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/remisb/applauncher/launcher"
	"github.com/remisb/ppe-next2/internal/domain/role"
)

// TestLauncherTilesAreValid: every default tile passes the registry's rules
// with this site's configuration.
func TestLauncherTilesAreValid(t *testing.T) {
	for _, d := range launcherTiles {
		f := launcher.Fields{Parent: d.Parent, Group: d.Group, Icon: d.Icon, Color: d.Color, Href: d.Href, Tier: d.Tier, Stage: d.Stage, Names: d.Names, AnyOf: d.AnyOf}
		if err := (launcher.CreateParams{Slug: d.Slug, Kind: d.Kind, Fields: f}).Validate(launcherConfig); err != nil {
			t.Errorf("default %s: %v", d.Slug, err)
		}
	}
	// Administration's tile follows every permission that opens one of its screens.
	for _, p := range []role.Permission{role.UsersManage, role.AuditRead, role.AppsManage} {
		if !slices.Contains(administration, p) {
			t.Errorf("Administration's tile misses %s", p)
		}
	}
	if !slices.Equal(launcherConfig.Known(launcherConfig.Permissions), launcherConfig.Permissions) {
		t.Error("the permission catalogue repeats a key")
	}
}

// TestWebClientListsTheIcons: the web draws each picture the API accepts.
func TestWebClientListsTheIcons(t *testing.T) {
	src, err := os.ReadFile("../../web/packages/api-client/src/app-icons.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)APP_ICONS = \[(.*?)\] as const`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no APP_ICONS list in app-icons.ts")
	}
	var web []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(m[1]))
	}
	if !slices.Equal(web, launcherConfig.Icons) {
		t.Errorf("app-icons.ts lists %v, the API %v", web, launcherConfig.Icons)
	}
}

// keysBeforeA11 is each permission's key before A11-1, as migration 0071's
// pairs name them: the code dropped them at A11-5a (0075), so the tests that
// show they are refused read them here.
func keysBeforeA11(t *testing.T) map[role.Permission]string {
	t.Helper()
	keysBeforeA11Once.Do(func() {
		src, err := os.ReadFile("../../internal/db/migrations/0071_action_keys.up.sql")
		if err != nil {
			keysBeforeA11Err = err
			return
		}
		keysBeforeA11Map = map[role.Permission]string{}
		for _, m := range regexp.MustCompile(`\('([^']+)', '([^']+)'\)`).FindAllSubmatch(src, -1) {
			keysBeforeA11Map[role.Permission(m[2])] = string(m[1])
		}
	})
	if keysBeforeA11Err != nil {
		t.Fatal(keysBeforeA11Err)
	}
	if len(keysBeforeA11Map) != 42 {
		t.Fatalf("0071 names %d pairs, want 42", len(keysBeforeA11Map))
	}
	return keysBeforeA11Map
}

var (
	keysBeforeA11Once sync.Once
	keysBeforeA11Map  map[role.Permission]string
	keysBeforeA11Err  error
)

// A11-4 and A11-5a: the default tiles' audiences name the catalogue's keys,
// and the registry knows no key from before A11-1: one in a stored audience
// is dropped as unknown (0075 rewrote them all), and one in an audience saved
// is refused.
func TestAudiencesUseTheActionKeys(t *testing.T) {
	for p, old := range keysBeforeA11(t) {
		if got := launcherConfig.Known([]string{old, string(p)}); !slices.Equal(got, []string{string(p)}) {
			t.Errorf("an audience of %s and %s reads as %v", old, p, got)
		}
	}
	for _, d := range launcherTiles {
		for _, k := range d.AnyOf {
			if !slices.ContainsFunc(role.Catalogue(), func(i role.Info) bool { return string(i.Key) == k }) {
				t.Errorf("tile %s's audience names %s, want a key of the catalogue", d.Slug, k)
			}
		}
	}
}

// TestAdministrationIsTheWebsList: the Administration tile's audience is the
// permissions that open a screen of Administration, as the web lists them
// (ADMINISTRATION_PERMISSIONS in web/packages/app-shell/src/session.ts).
func TestAdministrationIsTheWebsList(t *testing.T) {
	src, err := os.ReadFile("../../web/packages/app-shell/src/session.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)ADMINISTRATION_PERMISSIONS: readonly Permission\[\] = \[(.*?)\]`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no ADMINISTRATION_PERMISSIONS in session.ts")
	}
	var web []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(m[1]))
	}
	if got := role.Strings(administration); !slices.Equal(got, web) {
		t.Errorf("the Administration tile's audience %v, the web's %v", got, web)
	}
}
