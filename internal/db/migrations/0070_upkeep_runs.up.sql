-- Each run of the hourly upkeep (cmd/api/jobs.go): which process ran it
-- (API_UPKEEP: the API, the worker, or -upkeep by hand), when, whether a task
-- failed, its counts (result) and each task's time (tasks). System reads the
-- latest; the Overview says when none has finished for two hours. Kept 30
-- days, pruned by the recording.
CREATE TABLE upkeep_runs (
    id           UUID PRIMARY KEY,
    runner       TEXT NOT NULL CHECK (runner IN ('api', 'worker', 'manual')),
    started_at   TIMESTAMPTZ NOT NULL,
    finished_at  TIMESTAMPTZ NOT NULL CHECK (finished_at >= started_at),
    failed       BOOLEAN NOT NULL,
    result       JSONB NOT NULL,
    tasks        JSONB NOT NULL
);
CREATE INDEX upkeep_runs_finished_idx ON upkeep_runs (finished_at DESC);
