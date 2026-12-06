package main

import (
	"os"
	"regexp"
	"slices"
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

// A11-4: the default tiles' audiences name the catalogue's keys, as migration
// 0074 rewrote the stored ones. The registry keeps only its configured keys in
// an audience it reads or saves, so until A11-5 each key before A11-1 is still
// one: an old key written after the migration must not leave its tile showing
// to everyone.
func TestAudiencesUseTheActionKeys(t *testing.T) {
	for _, p := range role.Catalogue() {
		old := role.Legacy(p.Key)
		if old == "" {
			continue
		}
		if got := launcherConfig.Known([]string{string(old), string(p.Key)}); len(got) != 2 {
			t.Errorf("an audience of %s and %s reads as %v", old, p.Key, got)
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
