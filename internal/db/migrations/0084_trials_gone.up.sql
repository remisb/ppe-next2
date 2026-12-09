-- A15-5: App Launcher's Trials view was dropped (2026-12-08), so the days each
-- user used each version of a published app (migration 0045) are no longer
-- kept. user_activity, the days per app, stays.
DROP TABLE user_version_activity;
