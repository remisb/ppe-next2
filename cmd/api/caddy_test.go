package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/remisb/foundation/launcher"
)

// The web image runs the Caddy CI's end-to-end tests run behind (and make
// e2e-caddy), not whichever caddy:2 is newest when the image is built.
func TestWebImageRunsCIsCaddy(t *testing.T) {
	ci, err := os.ReadFile("../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	dockerfile, err := os.ReadFile("../../web/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	pinned := regexp.MustCompile(`CADDY_VERSION: (\S+)`).FindSubmatch(ci)
	image := regexp.MustCompile(`(?m)^ARG CADDY_VERSION=(\S+)$`).FindSubmatch(dockerfile)
	if pinned == nil || image == nil {
		t.Fatalf("CADDY_VERSION in ci.yml = %q, in web/Dockerfile = %q", pinned, image)
	}
	if string(pinned[1]) != string(image[1]) {
		t.Errorf("web/Dockerfile builds on Caddy %s, CI tests behind %s", image[1], pinned[1])
	}
	if !regexp.MustCompile(`(?m)^FROM caddy:\$\{CADDY_VERSION\}-alpine$`).Match(dockerfile) {
		t.Error("web/Dockerfile's Caddy stage is not caddy:${CADDY_VERSION}-alpine")
	}
}

// The staff origin's /apps/ paths Caddy answers itself (App Launcher's
// own files) are slugs the launcher reserves, so no app's old address is
// taken from the API's redirect; and the apps origin's site hands
// everything to the API and sets no policy of its own (the API sends each
// profile's).
func TestCaddyLeavesTheAppsToTheAPI(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/Caddyfile")
	if err != nil {
		t.Fatal(err)
	}
	caddyfile := string(raw)
	for _, line := range strings.Split(caddyfile, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "@") && !strings.HasPrefix(line, "handle") {
			continue
		}
		for _, m := range regexp.MustCompile(`/apps/([^/\s*{]+)/`).FindAllStringSubmatch(line, -1) {
			if !slices.Contains(launcher.ReservedSlugs, m[1]) {
				t.Errorf("Caddy takes /apps/%s/, which the launcher does not reserve", m[1])
			}
		}
	}
	at := strings.Index(caddyfile, "{$APPS_ADDRESS")
	if at < 0 {
		t.Fatal("no {$APPS_ADDRESS} site in deploy/Caddyfile")
	}
	site := caddyfile[at:]
	if !strings.Contains(site, "import api") || strings.Contains(site, "Content-Security-Policy") || strings.Contains(site, "Permissions-Policy") ||
		strings.Contains(site, "file_server") {
		t.Errorf("the apps origin's site:\n%s", site)
	}
}
