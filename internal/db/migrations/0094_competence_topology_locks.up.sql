-- Item locks in the qualifications topology's draft (ADR 0011 decision 13,
-- slice Q6, WARE-82): a group or tag being edited is locked for other
-- editors. Each acquisition has an id of its own, which a renew or a save
-- presents; a lock lapses two minutes after its last renewal (the service's
-- clock decides, not the database's). Discarding the draft deletes its locks
-- (the cascade); publishing it deletes them in the same transaction.
CREATE TABLE competence.topology_locks (
    draft_number INTEGER NOT NULL REFERENCES competence.topology_versions (number) ON DELETE CASCADE,
    item         TEXT NOT NULL CHECK (item ~ '^(group|tag):[a-z][a-z0-9_]{0,39}$'),
    lock_id      UUID NOT NULL UNIQUE,
    user_id      UUID NOT NULL REFERENCES users (id),
    taken_at     TIMESTAMPTZ NOT NULL,
    renewed_at   TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (draft_number, item)
);
