-- A15-3c: App Launcher on the foundation's launcher module (launcherpg's
-- schema "launcher") in place of github.com/remisb/applauncher's. The old
-- schema is renamed aside, the module's SQL creates the new one (copied
-- below, each file under its name; TestPostgresLauncherSchemaIsTheModules
-- keeps the copy equal to the module's), this site's foreign keys to users
-- are added, and the tiles, pins and feedback are copied over. Published
-- apps start fresh: no version, channel or tester's choice is carried over
-- (a deploy publishes each app's build again). Scan SIMs, Import Documents
-- and Scan Documents become published apps (their address is on the apps
-- origin, API_APPS_URL); an administrator's edits to a tile are kept.

ALTER SCHEMA launcher RENAME TO launcher_0068;
CREATE SCHEMA launcher;

-- launcherpg's 0001_launcher.up.sql
-- The launcher's tiles (apps, and shortcuts to a screen inside an app),
-- declared in code and kept here so an administrator may change one; each
-- user's pinned tiles; feedback on apps. Users are ids: no foreign key to
-- the host's tables (identity erases through Service.ForgetUser).
CREATE TABLE launcher.apps (
    id         UUID PRIMARY KEY,
    slug       TEXT NOT NULL UNIQUE CHECK (slug ~ '^[a-z][a-z0-9-]{1,30}$'),
    kind       TEXT NOT NULL CHECK (kind IN ('app', 'shortcut')),
    parent     TEXT NOT NULL DEFAULT '',
    grp        TEXT NOT NULL CHECK (char_length(grp) BETWEEN 1 AND 40),
    icon       TEXT NOT NULL CHECK (char_length(icon) BETWEEN 1 AND 40),
    color      TEXT NOT NULL CHECK (color ~ '^#[0-9a-f]{6}$'),
    tier       TEXT NOT NULL CHECK (tier IN ('here', 'linked', 'published')),
    href       TEXT NOT NULL DEFAULT '' CHECK (char_length(href) <= 300),
    stage      TEXT NOT NULL CHECK (stage IN ('live', 'pilot', 'poc', 'dev', 'retired')),
    names      JSONB NOT NULL CHECK (jsonb_typeof(names) = 'object'),
    any_of     TEXT[] NOT NULL DEFAULT '{}',
    all_of     TEXT[] NOT NULL DEFAULT '{}',
    position   INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    -- NULL while the code's spec owns the tile (EnsureDefaults).
    updated_by UUID,
    CHECK ((kind = 'app') = (parent = ''))
);

CREATE INDEX apps_position_idx ON launcher.apps (position);

CREATE TABLE launcher.pins (
    user_id  UUID NOT NULL,
    app_id   UUID NOT NULL REFERENCES launcher.apps (id),
    position INTEGER NOT NULL,
    PRIMARY KEY (user_id, app_id)
);

CREATE TABLE launcher.feedback (
    id         UUID PRIMARY KEY,
    app_id     UUID NOT NULL REFERENCES launcher.apps (id),
    -- NULL once the sender is forgotten, with their text, device and language.
    user_id    UUID,
    rating     TEXT NOT NULL CHECK (rating IN ('works', 'confusing', 'broken')),
    text       TEXT NOT NULL DEFAULT '' CHECK (char_length(text) <= 2000),
    device     TEXT NOT NULL DEFAULT '' CHECK (device IN ('', 'phone', 'tablet', 'desktop')),
    language   TEXT NOT NULL DEFAULT '' CHECK (char_length(language) <= 10),
    version    TEXT NOT NULL DEFAULT '' CHECK (char_length(version) <= 60),
    created_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX feedback_app_idx ON launcher.feedback (app_id, created_at DESC);
CREATE INDEX feedback_user_idx ON launcher.feedback (user_id) WHERE user_id IS NOT NULL;

-- launcherpg's 0002_releases.up.sql
-- Published apps' builds (A5-3): each version's files are in the files
-- Store (launcher/<slug>/<version id>/<hash of the path>), recorded here;
-- a version never changes once published. Channels point at one version
-- each; a tester's chosen channel opens their tile there.
CREATE TABLE launcher.versions (
    id           UUID PRIMARY KEY,
    app_id       UUID NOT NULL REFERENCES launcher.apps (id),
    version      TEXT NOT NULL CHECK (version ~ '^[0-9]{4}\.[0-9]{2}\.[0-9]{2}-[0-9a-z][0-9a-z.-]{0,39}$'),
    profile      TEXT NOT NULL CHECK (profile IN ('standard', 'device')),
    commit       TEXT NOT NULL DEFAULT '' CHECK (char_length(commit) <= 80),
    files        INTEGER NOT NULL CHECK (files > 0),
    bytes        BIGINT NOT NULL CHECK (bytes >= 0),
    published_at TIMESTAMPTZ NOT NULL,
    published_by UUID,
    UNIQUE (app_id, version)
);
CREATE INDEX versions_app_idx ON launcher.versions (app_id, published_at DESC);

CREATE TABLE launcher.version_files (
    version_id   UUID NOT NULL REFERENCES launcher.versions (id) ON DELETE CASCADE,
    path         TEXT NOT NULL CHECK (char_length(path) BETWEEN 1 AND 300),
    content_type TEXT NOT NULL,
    size         BIGINT NOT NULL CHECK (size >= 0),
    sha256       TEXT NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    PRIMARY KEY (version_id, path)
);

CREATE TABLE launcher.channels (
    app_id     UUID NOT NULL REFERENCES launcher.apps (id),
    name       TEXT NOT NULL CHECK (name IN ('stable', 'beta', 'preview')),
    version_id UUID NOT NULL REFERENCES launcher.versions (id),
    updated_at TIMESTAMPTZ NOT NULL,
    updated_by UUID,
    PRIMARY KEY (app_id, name)
);

CREATE TABLE launcher.choices (
    user_id UUID NOT NULL,
    app_id  UUID NOT NULL REFERENCES launcher.apps (id),
    channel TEXT NOT NULL CHECK (channel IN ('beta', 'preview')),
    PRIMARY KEY (user_id, app_id)
);

-- This site's keys to users, as the old schema had them: a person's pins
-- and channel choices go with them, and TRUNCATE users CASCADE empties the
-- launcher for the tests and e2e (EnsureDefaults puts the tiles back).
ALTER TABLE launcher.apps ADD FOREIGN KEY (updated_by) REFERENCES users (id);
ALTER TABLE launcher.pins ADD FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE;
ALTER TABLE launcher.feedback ADD FOREIGN KEY (user_id) REFERENCES users (id);
ALTER TABLE launcher.versions ADD FOREIGN KEY (published_by) REFERENCES users (id);
ALTER TABLE launcher.channels ADD FOREIGN KEY (updated_by) REFERENCES users (id);
ALTER TABLE launcher.choices ADD FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE;

INSERT INTO launcher.apps (id, slug, kind, parent, grp, icon, color, tier, href, stage, names, any_of, all_of,
    position, created_at, updated_at, updated_by)
SELECT id, slug, kind, parent, app_group, icon, color,
    CASE WHEN slug IN ('sim-scan', 'docs-import', 'docs-scan') THEN 'published' ELSE tier END,
    CASE WHEN slug IN ('sim-scan', 'docs-import', 'docs-scan') THEN '' ELSE href END,
    stage, names, any_of, '{}', position, created_at, updated_at, updated_by_user_id
FROM launcher_0068.apps;

INSERT INTO launcher.pins (user_id, app_id, position)
SELECT user_id, app_id, position FROM launcher_0068.pins;

INSERT INTO launcher.feedback (id, app_id, user_id, rating, text, device, language, version, created_at)
SELECT id, app_id, user_id, rating, text, device, language, COALESCE(version, ''), created_at
FROM launcher_0068.feedback;

DROP SCHEMA launcher_0068 CASCADE;
