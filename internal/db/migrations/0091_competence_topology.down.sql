DELETE FROM access.role_actions
WHERE action IN ('competence.qualification.read', 'competence.qualification.write', 'competence.topology.read', 'competence.topology.write');

DROP SCHEMA competence CASCADE;
