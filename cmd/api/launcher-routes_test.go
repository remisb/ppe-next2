package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/remisb/applauncher/launcher"
)

// A channel may not be pointed at a build from before A11-3b (A11-3c): it
// renews through the removed /auth/refresh. Builds from 2026.12.02 on pass,
// but for main's one commit that day before A11-3b.
func TestBuildTooOld(t *testing.T) {
	for version, want := range map[string]bool{
		"2026.11.15-1c7b93137634": true,
		"2026.11.22-3d0f9bbf7f26": true,
		"2026.12.01-cf52ea4b3516": true,
		"2026.12.02-34ddec4ff0b3": true,
		"2026.12.02-0a5631855fd1": false,
		"2026.12.05-217eb6be0000": false,
		"2027.01.10-abc":          false,
		"":                        false,
	} {
		if got := buildTooOld(version); got != want {
			t.Errorf("buildTooOld(%q) = %v, want %v", version, got, want)
		}
	}
}

// The guard refuses a build too old with 400 and passes anything else to the
// channel route with its body intact.
func TestRefuseOldBuilds(t *testing.T) {
	var got string
	h := refuseOldBuilds(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		w.WriteHeader(http.StatusOK)
	})
	for body, code := range map[string]int{
		`{"version":"2026.11.15-1c7b93137634"}`: http.StatusBadRequest,
		`{"version":"2026.12.02-0a5631855fd1"}`: http.StatusOK,
		`not json`:                              http.StatusOK,
	} {
		got = ""
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest("PUT", "/api/v1/apps/sim-scan/channels/stable", strings.NewReader(body)))
		if rec.Code != code {
			t.Errorf("%s = %d %s, want %d", body, rec.Code, rec.Body, code)
		}
		if code == http.StatusOK && got != body {
			t.Errorf("%s reached the route as %q", body, got)
		}
		if code == http.StatusBadRequest && (got != "" || !strings.Contains(rec.Body.String(), "launcher.version_too_old")) {
			t.Errorf("%s: route reached %q, answer %s", body, got, rec.Body)
		}
	}
}

// api -publish-app refuses to point a channel at a build too old, before it
// publishes anything; without a channel it is not stopped here.
func TestPublishAppRefusesOldBuildsOnAChannel(t *testing.T) {
	cfg := config{PublishApp: "sim-scan", PublishVersion: "2026.11.15-1c7b93137634", PublishChannel: "stable"}
	if err := publishApp(context.Background(), services{}, cfg, strings.NewReader(""), io.Discard); !errors.Is(err, errBuildTooOld) {
		t.Errorf("publishing an old build to Stable = %v, want errBuildTooOld", err)
	}
}

// fakeReleases is a registry's apps and their channels.
type fakeReleases map[string][]launcher.Channel

func (f fakeReleases) List(context.Context) ([]launcher.App, error) {
	var apps []launcher.App
	for slug := range f {
		apps = append(apps, launcher.App{Slug: slug})
	}
	return apps, nil
}

func (f fakeReleases) Releases(_ context.Context, slug string) ([]launcher.Version, []launcher.Channel, error) {
	return nil, f[slug], nil
}

// Start-up names each channel still on a build too old, and only those, at
// ERROR: the post-deploy check counts ERROR lines (docs/deployment.md).
// A11-5a: a tile whose stored audience names keys, none the catalogue's (an
// audience of keys from before A11-1 saved during the deploy), shows to
// everyone: the API logs it at ERROR as it starts. One naming a key it knows,
// unknown ones beside, is fine.
func TestReportEmptiedAudiences(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	read := func(context.Context) (map[string][]string, error) {
		return map[string][]string{
			"docs-scan": {"personnel.documents.manage"},
			"sim-scan":  {"asset.sim.read", "sim_codes.read"},
			"crew":      {"dashboard.overview.read"},
		}, nil
	}
	if n := reportEmptiedAudiences(context.Background(), read, logger); n != 1 {
		t.Errorf("found %d, want 1\n%s", n, logs.String())
	}
	if !strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "app=docs-scan") || strings.Contains(logs.String(), "sim-scan") {
		t.Errorf("logged:\n%s", logs.String())
	}
	failing := func(context.Context) (map[string][]string, error) { return nil, errors.New("down") }
	logs.Reset()
	if n := reportEmptiedAudiences(context.Background(), failing, logger); n != 0 || strings.Contains(logs.String(), "level=ERROR") {
		t.Errorf("a failed read: %d\n%s", n, logs.String())
	}
}

func TestReportOldChannels(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	apps := fakeReleases{
		"sim-scan":  {{Name: "stable", Version: "2026.11.15-1c7b93137634"}, {Name: "preview", Version: "2026.12.02-0a5631855fd1"}},
		"docs-scan": {{Name: "beta", Version: "2026.11.22-3d0f9bbf7f26"}},
		"workwear":  nil,
	}
	if n := reportOldChannels(context.Background(), apps, logger); n != 2 {
		t.Errorf("found %d, want 2\n%s", n, logs.String())
	}
	for _, want := range []string{"app=sim-scan channel=stable version=2026.11.15-1c7b93137634", "app=docs-scan channel=beta"} {
		line := ""
		for _, l := range strings.Split(logs.String(), "\n") {
			if strings.Contains(l, want) {
				line = l
			}
		}
		if !strings.Contains(line, "level=ERROR") {
			t.Errorf("the line with %q is not at ERROR: %q", want, line)
		}
		if !strings.Contains(logs.String(), want) {
			t.Errorf("no warning with %q:\n%s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), "preview") {
		t.Errorf("a new build warned about:\n%s", logs.String())
	}
}
