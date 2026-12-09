-- Back to applauncher's schema (migrations 0042 to 0068), with no published
-- version: the tiles, pins and feedback are copied back, a published app's
-- tile opens /apps/<slug>/ on the staff origin again, and a deploy of the
-- code before A15-3c publishes each app's build there (make prod-up).
-- Feedback whose sender was forgotten is not copied (the old schema needs
-- them).

ALTER SCHEMA launcher RENAME TO launcher_module;
CREATE SCHEMA launcher;

CREATE TABLE launcher.apps (
    id                     UUID NOT NULL,
    slug                   TEXT NOT NULL,
    kind                   TEXT NOT NULL,
    parent                 TEXT NOT NULL DEFAULT '',
    app_group              TEXT NOT NULL,
    icon                   TEXT NOT NULL,
    color                  TEXT NOT NULL,
    href                   TEXT NOT NULL,
    tier                   TEXT NOT NULL,
    stage                  TEXT NOT NULL,
    any_of                 TEXT[] NOT NULL DEFAULT '{}',
    position               INTEGER NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL,
    updated_at             TIMESTAMPTZ NOT NULL,
    updated_by_user_id     UUID,
    stable_follows_deploys BOOLEAN NOT NULL DEFAULT false,
    names                  JSONB NOT NULL,
    CONSTRAINT apps_pkey PRIMARY KEY (id),
    CONSTRAINT apps_slug_key UNIQUE (slug),
    CONSTRAINT apps_color_check CHECK (color ~ '^#[0-9a-f]{6}$'),
    CONSTRAINT apps_group_check CHECK (app_group ~ '^[a-z][a-z0-9-]{0,30}$'),
    CONSTRAINT apps_href_check CHECK (href <> '' AND char_length(href) <= 300),
    CONSTRAINT apps_icon_check CHECK (icon ~ '^[a-z]+$'),
    CONSTRAINT apps_kind_check CHECK (kind IN ('app', 'shortcut')),
    CONSTRAINT apps_names_check CHECK (jsonb_typeof(names) = 'object' AND names <> '{}'),
    CONSTRAINT apps_parent_check CHECK ((kind = 'app') = (parent = '')),
    CONSTRAINT apps_shortcut_here CHECK (kind = 'app' OR tier = 'here'),
    CONSTRAINT apps_slug_check CHECK (slug ~ '^[a-z][a-z0-9-]{1,30}$'),
    CONSTRAINT apps_stage_check CHECK (stage IN ('live', 'pilot', 'poc', 'dev', 'retired')),
    CONSTRAINT apps_tier_check CHECK (tier IN ('here', 'linked')),
    CONSTRAINT apps_updated_by_user_id_fkey FOREIGN KEY (updated_by_user_id) REFERENCES users (id)
);

CREATE TABLE launcher.pins (
    user_id  UUID NOT NULL,
    app_id   UUID NOT NULL,
    position INTEGER NOT NULL,
    CONSTRAINT pins_pkey PRIMARY KEY (user_id, app_id),
    CONSTRAINT pins_app_id_fkey FOREIGN KEY (app_id) REFERENCES launcher.apps (id) ON DELETE CASCADE,
    CONSTRAINT pins_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE TABLE launcher.feedback (
    id         UUID NOT NULL,
    app_id     UUID NOT NULL,
    user_id    UUID NOT NULL,
    rating     TEXT NOT NULL,
    text       TEXT NOT NULL DEFAULT '',
    device     TEXT NOT NULL,
    language   TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    version    TEXT,
    CONSTRAINT feedback_pkey PRIMARY KEY (id),
    CONSTRAINT feedback_device_check CHECK (device IN ('phone', 'tablet', 'desktop')),
    CONSTRAINT feedback_language_check CHECK (language ~ '^[a-z]{2,3}$'),
    CONSTRAINT feedback_rating_check CHECK (rating IN ('works', 'confusing', 'broken')),
    CONSTRAINT feedback_text_check CHECK (char_length(text) <= 2000),
    CONSTRAINT feedback_app_id_fkey FOREIGN KEY (app_id) REFERENCES launcher.apps (id),
    CONSTRAINT feedback_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id)
);
CREATE INDEX feedback_app_idx ON launcher.feedback (app_id, created_at DESC);

CREATE TABLE launcher.versions (
    id                   UUID NOT NULL,
    app_id               UUID NOT NULL,
    version              TEXT NOT NULL,
    profile              TEXT NOT NULL,
    capabilities         TEXT[] NOT NULL DEFAULT '{}',
    commit               TEXT NOT NULL DEFAULT '',
    published_at         TIMESTAMPTZ NOT NULL,
    published_by_user_id UUID,
    CONSTRAINT versions_pkey PRIMARY KEY (id),
    CONSTRAINT versions_app_version_key UNIQUE (app_id, version),
    CONSTRAINT versions_profile_check CHECK (profile IN ('standard', 'device')),
    CONSTRAINT versions_version_check CHECK (version ~ '^[0-9]{4}\.[0-9]{2}\.[0-9]{2}-[0-9a-z][0-9a-z.-]{0,39}$'),
    CONSTRAINT versions_app_id_fkey FOREIGN KEY (app_id) REFERENCES launcher.apps (id),
    CONSTRAINT versions_published_by_user_id_fkey FOREIGN KEY (published_by_user_id) REFERENCES users (id)
);

CREATE TABLE launcher.channels (
    id                 UUID NOT NULL,
    app_id             UUID NOT NULL,
    name               TEXT NOT NULL,
    version_id         UUID NOT NULL,
    updated_at         TIMESTAMPTZ NOT NULL,
    updated_by_user_id UUID,
    CONSTRAINT channels_pkey PRIMARY KEY (id),
    CONSTRAINT channels_app_name_key UNIQUE (app_id, name),
    CONSTRAINT channels_name_check CHECK (name IN ('stable', 'beta', 'preview')),
    CONSTRAINT channels_app_id_fkey FOREIGN KEY (app_id) REFERENCES launcher.apps (id),
    CONSTRAINT channels_version_id_fkey FOREIGN KEY (version_id) REFERENCES launcher.versions (id),
    CONSTRAINT channels_updated_by_user_id_fkey FOREIGN KEY (updated_by_user_id) REFERENCES users (id)
);

CREATE TABLE launcher.channel_choices (
    user_id UUID NOT NULL,
    app_id  UUID NOT NULL,
    channel TEXT NOT NULL,
    CONSTRAINT channel_choices_pkey PRIMARY KEY (user_id, app_id),
    CONSTRAINT channel_choices_channel_check CHECK (channel IN ('beta', 'preview')),
    CONSTRAINT channel_choices_app_id_fkey FOREIGN KEY (app_id) REFERENCES launcher.apps (id) ON DELETE CASCADE,
    CONSTRAINT channel_choices_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

-- A published tile opens its address on the staff origin; a shortcut into
-- one is here.
INSERT INTO launcher.apps (id, slug, kind, parent, app_group, icon, color, href, tier, stage, any_of, position,
    created_at, updated_at, updated_by_user_id, names)
SELECT id, slug, kind, parent, grp, icon, color,
    CASE WHEN tier = 'published' AND kind = 'app' THEN '/apps/' || slug || '/' ELSE href END,
    CASE WHEN tier = 'published' THEN 'here' ELSE tier END,
    stage, any_of, position, created_at, updated_at, updated_by, names
FROM launcher_module.apps;

INSERT INTO launcher.pins (user_id, app_id, position)
SELECT user_id, app_id, position FROM launcher_module.pins;

INSERT INTO launcher.feedback (id, app_id, user_id, rating, text, device, language, created_at, version)
SELECT id, app_id, user_id, rating, text, device, language, created_at, NULLIF(version, '')
FROM launcher_module.feedback
WHERE user_id IS NOT NULL AND device <> '' AND language ~ '^[a-z]{2,3}$';

DROP SCHEMA launcher_module CASCADE;
