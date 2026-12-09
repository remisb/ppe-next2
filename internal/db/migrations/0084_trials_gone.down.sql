-- user_version_activity as migration 0045 created it (empty: its rows are gone).
CREATE TABLE user_version_activity (
    day     DATE NOT NULL,
    user_id UUID NOT NULL REFERENCES users (id),
    app     TEXT NOT NULL CONSTRAINT user_version_activity_app_check CHECK (app ~ '^[a-z][a-z0-9-]{1,30}$'),
    version TEXT NOT NULL CONSTRAINT user_version_activity_version_check CHECK (version ~ '^[0-9]{4}\.[0-9]{2}\.[0-9]{2}-[0-9a-z][0-9a-z.-]{0,39}$'),
    PRIMARY KEY (day, user_id, app, version)
);

CREATE INDEX user_version_activity_app_idx ON user_version_activity (app, version, day);
