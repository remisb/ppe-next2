package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remisb/applauncher/launcher"
	"github.com/remisb/applauncher/launcherhttp"
	"github.com/remisb/foundation/kit"
	"github.com/remisb/foundation/kit/apperr"
	"github.com/remisb/ppe-next2/internal/audit"
	"github.com/remisb/ppe-next2/internal/domain/role"
	"github.com/remisb/ppe-next2/internal/domain/user"
	"github.com/remisb/ppe-next2/internal/system"
	"github.com/remisb/ppe-next2/internal/usage"
)

// App Launcher's routes (launcherhttp, ADR 0009) on this API: the launcher's
// for any signed-in user, Manage apps' for apps.manage, with this API's
// identity, JSON and error helpers and its Usage and System for Trials.
func registerLauncherRoutes(rt *router, svc *launcher.Service, use *usage.Service, errs *system.Service) {
	host := launcherhttp.Host{Actor: actorID, Can: can, Decode: decodeJSON, Write: writeJSON, Error: writeError}
	for _, r := range launcherhttp.Routes(svc, host, launcherTrials{use: use, errors: errs}, string(role.AppsManage)) {
		if r.Pattern == "PUT /api/v1/apps/{slug}/channels/{name}" {
			r.Handler = refuseOldBuilds(r.Handler)
		}
		if r.Permission == "" {
			rt.authenticated(r.Pattern, r.Handler)
		} else {
			rt.restricted(r.Pattern, r.Handler, role.Permission(r.Permission))
		}
	}
}

// errBuildTooOld refuses pointing a channel at a build from before A11-3b
// (commit 7aa7f15f, 2026-12-02): such a build renews its access token through
// POST /auth/refresh, gone since A11-3c, so it would sign its users out 15
// minutes after each sign-in.
var errBuildTooOld = apperr.New(apperr.Invalid, "launcher.version_too_old", "this version was built before 2026-12-02 and can no longer stay signed in; choose a newer one")

// buildTooOld reports whether version (YYYY.MM.DD-<commit>, its commit's
// date and hash: the Makefile's app_version) was built from a commit before
// A11-3b. Every commit dated before 2026.12.02 is; of main's commits that day,
// only 34ddec4ff0b3 is. It knows main's history only: a build from a branch
// committed on or after 2026-12-02 without A11-3b in it passes, so check such
// a build's commit by hand (git merge-base --is-ancestor 7aa7f15f <commit>).
func buildTooOld(version string) bool {
	return len(version) >= 10 && version[:10] < "2026.12.02" || version == "2026.12.02-34ddec4ff0b3"
}

// refuseOldBuilds wraps Manage apps' channel route so no channel is
// pointed at a build too old to stay signed in (buildTooOld); anything else
// passes through. api -publish-app -channel checks the same (publishApp).
func refuseOldBuilds(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		if err != nil {
			writeError(w, r, errBadRequest)
			return
		}
		var req struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &req) == nil && buildTooOld(strings.TrimSpace(req.Version)) {
			writeError(w, r, errBuildTooOld)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		next(w, r)
	}
}

// appReleases is what reportOldChannels needs of the registry.
type appReleases interface {
	List(ctx context.Context) ([]launcher.App, error)
	Releases(ctx context.Context, slug string) ([]launcher.Version, []launcher.Channel, error)
}

// reportOldChannels logs an error (which the post-deploy check counts), when
// the API starts serving, for each channel still pointing at a build too old
// to stay signed in (buildTooOld): the guards
// stop only new moves, and such a channel signs its users out 15 minutes
// after each sign-in until it is moved (docs/specs/app-launcher.md,
// "Channels"). It returns how many it found; a failure to read is logged and
// stops nothing.
func reportOldChannels(ctx context.Context, apps appReleases, logger *slog.Logger) int {
	list, err := apps.List(ctx)
	if err != nil {
		logger.Warn("could not check the channels' builds", slog.Any("error", err))
		return 0
	}
	n := 0
	for _, a := range list {
		_, channels, err := apps.Releases(ctx, a.Slug)
		if err != nil {
			logger.Warn("could not check the channels' builds", slog.String("app", a.Slug), slog.Any("error", err))
			continue
		}
		for _, c := range channels {
			if buildTooOld(c.Version) {
				n++
				logger.Error("a channel opens a build from before A11-3b, which signs its users out 15 minutes after each sign-in; point it at a newer version in Manage apps",
					slog.String("app", a.Slug), slog.String("channel", c.Name), slog.String("version", c.Version))
			}
		}
	}
	return n
}

// storedAudiences reads each tile's audience as launcher.apps stores it, the
// retired ones left out, before the registry leaves out the keys it does not
// know.
func storedAudiences(pool *pgxpool.Pool) func(context.Context) (map[string][]string, error) {
	return func(ctx context.Context) (map[string][]string, error) {
		rows, err := pool.Query(ctx, `SELECT slug, any_of FROM launcher.apps WHERE cardinality(any_of) > 0 AND stage <> 'retired'`)
		if err != nil {
			return nil, err
		}
		out := map[string][]string{}
		var slug string
		var anyOf []string
		if _, err := pgx.ForEachRow(rows, []any{&slug, &anyOf}, func() error {
			out[slug] = slices.Clone(anyOf)
			return nil
		}); err != nil {
			return nil, err
		}
		return out, nil
	}
}

// reportEmptiedAudiences logs an error (which the post-deploy check counts),
// when the API starts serving, for each tile whose stored audience names keys
// but none the catalogue has: the registry leaves them out, so the tile shows
// to everyone. An Administration tab from before A11-4, saving on the API from
// before while A11-5a deployed, could store one after migration 0075's
// rewrite. It returns how many it found; a failure to read is logged and stops
// nothing.
func reportEmptiedAudiences(ctx context.Context, read func(context.Context) (map[string][]string, error), logger *slog.Logger) int {
	audiences, err := read(ctx)
	if err != nil {
		logger.Warn("could not check the tiles' audiences", slog.Any("error", err))
		return 0
	}
	n := 0
	for _, slug := range slices.Sorted(maps.Keys(audiences)) {
		if len(role.Known(audiences[slug])) == 0 {
			n++
			logger.Error("a tile's audience names no permission the API knows, so it shows to everyone; rewrite its keys from before A11-1 (migration 0075's UPDATE) or set its audience in Manage apps",
				slog.String("app", slug), slog.Any("any_of", audiences[slug]))
		}
	}
	return n
}

// can is what the request's token grants, as the registry asks it.
func can(r *http.Request) func(string) bool {
	// Known leaves out a key the catalogue does not have.
	return func(p string) bool {
		ps := role.Known([]string{p})
		return len(ps) == 1 && holds(r, ps[0])
	}
}

// launcherAudit writes the registry's events to the audit trail, in the
// registry's transaction, with the request's ID, sign-in and app.
type launcherAudit struct{}

// Record writes evs with tx through the foundation's kit.Auditor (A11-7):
// an event's user is a user principal, none the system. A user of uuid.Nil
// names no one, and Record refuses it.
func (launcherAudit) Record(ctx context.Context, tx pgx.Tx, evs []launcher.Event) error {
	out := make([]kit.Event, 0, len(evs))
	for _, ev := range evs {
		actor := kit.Principal{Kind: kit.PrincipalSystem}
		if ev.ActorUserID != nil {
			actor = kit.Principal{Kind: kit.PrincipalUser, ID: *ev.ActorUserID, UserID: *ev.ActorUserID}
		}
		out = append(out, kit.Event{
			ID: ev.ID, Actor: actor, Name: ev.Event, EntityType: ev.EntityType, EntityID: ev.EntityID,
			At: ev.OccurredAt, Before: ev.Before, After: ev.After,
		})
	}
	return audit.Auditor{}.Record(ctx, tx, out...)
}

// launcherUserNames names feedback's senders by their accounts; a removed
// account has no name.
func launcherUserNames(users *user.Service) launcher.UserNames {
	return func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
		out := make(map[uuid.UUID]string, len(ids))
		for _, id := range ids {
			u, err := users.Get(ctx, id)
			if errors.Is(err, user.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out[id] = u.Name
		}
		return out, nil
	}
}

// launcherTrials is the Trials view's people (Usage, over usage.Days) and
// errors (System) per version.
type launcherTrials struct {
	use interface {
		VersionUse(context.Context, string) (map[string]usage.VersionUse, error)
	}
	errors interface {
		VersionErrors(context.Context, string) (map[string]system.VersionErrors, error)
	}
}

// Days is Usage's window.
func (launcherTrials) Days() int { return usage.Days }

// VersionUse is Usage's, per version.
func (t launcherTrials) VersionUse(ctx context.Context, app string) (map[string]launcherhttp.VersionUse, error) {
	use, err := t.use.VersionUse(ctx, app)
	if err != nil {
		return nil, err
	}
	out := make(map[string]launcherhttp.VersionUse, len(use))
	for v, u := range use {
		out[v] = launcherhttp.VersionUse{People: u.People, Days: u.Days}
	}
	return out, nil
}

// VersionErrors is System's, per version.
func (t launcherTrials) VersionErrors(ctx context.Context, app string) (map[string]launcherhttp.VersionErrors, error) {
	errs, err := t.errors.VersionErrors(ctx, app)
	if err != nil {
		return nil, err
	}
	out := make(map[string]launcherhttp.VersionErrors, len(errs))
	for v, e := range errs {
		out[v] = launcherhttp.VersionErrors{Kinds: e.Kinds, Occurrences: e.Occurrences}
	}
	return out, nil
}
