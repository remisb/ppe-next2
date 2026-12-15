-- The qualifications topology (ADR 0011, docs/specs/qualification-topology-service.md):
-- the Competence context's schema, the topology's versions, and three of the
-- four new permissions for the built-in Manager (all but managing the
-- topology). Version 1 is seeded by 0092.

CREATE SCHEMA competence;

-- One version of the topology: the groups, tags and canvas layout as
-- ppe.topology.v1 (internal/competence/topology). One draft at most, and
-- published versions, which never change; the staff app uses the newest
-- published one.
CREATE TABLE competence.topology_versions (
    number               INTEGER PRIMARY KEY CHECK (number >= 1),
    state                TEXT NOT NULL CHECK (state IN ('draft', 'published')),
    body                 JSONB NOT NULL CHECK (body ->> 'format' = 'ppe.topology.v1' AND octet_length(body::text) <= 1048576),
    -- "seeded by migration" for version 1; empty otherwise.
    note                 TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
    -- The user columns are NULL for a version no user made (the seed).
    created_at           TIMESTAMPTZ NOT NULL,
    created_by_user_id   UUID REFERENCES users (id),
    updated_at           TIMESTAMPTZ NOT NULL,
    updated_by_user_id   UUID REFERENCES users (id),
    published_at         TIMESTAMPTZ,
    published_by_user_id UUID REFERENCES users (id),
    CHECK ((state = 'published') = (published_at IS NOT NULL)),
    CHECK (published_by_user_id IS NULL OR published_at IS NOT NULL)
);

CREATE UNIQUE INDEX topology_versions_one_draft_idx ON competence.topology_versions ((true)) WHERE state = 'draft';

-- A published version is never changed or deleted; a draft may be saved,
-- published (once) or discarded.
CREATE FUNCTION competence.topology_versions_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state = 'published' THEN
        RAISE EXCEPTION 'a published topology version is never changed or deleted';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER topology_versions_guard BEFORE UPDATE OR DELETE ON competence.topology_versions
    FOR EACH ROW EXECUTE FUNCTION competence.topology_versions_guard();

-- The permissions (internal/domain/role): Administrator's come from the code
-- at start-up (role.EnsureBuiltins); the built-in Manager keeps what it has,
-- so it is given its three here, and its holders' access versions are bumped
-- so no cached answer outlives the change.
INSERT INTO access.role_actions (role_id, action)
SELECT r.id, a.action
FROM access.roles r
CROSS JOIN (VALUES ('competence.qualification.read'), ('competence.qualification.write'), ('competence.topology.read')) AS a (action)
WHERE r.key = 'manager'
ON CONFLICT DO NOTHING;

UPDATE access.versions v SET version = v.version + 1
FROM access.grants g JOIN access.roles r ON r.id = g.role_id AND r.key = 'manager'
WHERE v.principal_kind = g.principal_kind AND v.principal_id = g.principal_id;
