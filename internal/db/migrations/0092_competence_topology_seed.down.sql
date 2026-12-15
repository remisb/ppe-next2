-- The seed is published, so the guard refuses deleting it; the owner lifts
-- the trigger for this one statement.
ALTER TABLE competence.topology_versions DISABLE TRIGGER topology_versions_guard;
DELETE FROM competence.topology_versions WHERE number = 1 AND note = 'seeded by migration';
ALTER TABLE competence.topology_versions ENABLE TRIGGER topology_versions_guard;
