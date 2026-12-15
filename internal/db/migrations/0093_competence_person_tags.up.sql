-- A person's qualifications (ADR 0011 decisions 14 and 16, WARE-77,
-- docs/specs/qualification-service.md): one row per tag a person holds, by
-- path, and the topology version their card was last saved against.

-- A tag a person holds. path is the top-level group's code, then each step
-- down to the group it is held in ("positions/steel_fitter/level"); record
-- is a record's id inside a record group (Welding Capability); role is Main
-- or Additional on a position. Rows are added and removed by a save; a row a
-- save keeps keeps when it was added.
CREATE TABLE competence.person_tags (
    employee_id      UUID NOT NULL REFERENCES employees (id),
    path             TEXT NOT NULL CHECK (path ~ '^[a-z][a-z0-9_]*(/[a-z][a-z0-9_]*)*$' AND char_length(path) <= 400),
    tag              TEXT NOT NULL CHECK (tag ~ '^[a-z][a-z0-9_]{0,39}$'),
    record           UUID,
    role             TEXT CHECK (role IN ('main', 'additional')),
    added_at         TIMESTAMPTZ NOT NULL,
    added_by_user_id UUID NOT NULL REFERENCES users (id),
    CHECK (role IS NULL OR path = 'positions')
);

CREATE UNIQUE INDEX person_tags_once_idx ON competence.person_tags
    (employee_id, path, tag, coalesce(record, '00000000-0000-0000-0000-000000000000'));
-- The Employees filters (Q3) look tags up across people.
CREATE INDEX person_tags_tag_idx ON competence.person_tags (tag);

-- A person's card: the newest version it was saved against, and by whom.
CREATE TABLE competence.person_cards (
    employee_id        UUID PRIMARY KEY REFERENCES employees (id),
    topology_version   INTEGER NOT NULL REFERENCES competence.topology_versions (number),
    updated_at         TIMESTAMPTZ NOT NULL,
    updated_by_user_id UUID NOT NULL REFERENCES users (id)
);
