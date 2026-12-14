-- The permit's valid until date (WARE-73): typed with Update Migris when the
-- answer is Approved. It belongs to the permit, not the submission: it stays
-- when the person is submitted again for an extension, until a new Approved
-- answer replaces it. Nothing ties it to a status or the answer's day here: a
-- later rejection of an extension may be dated after the old permit's end.
ALTER TABLE employees
    ADD COLUMN migris_valid_until DATE,
    ADD CONSTRAINT employees_migris_valid_until_check
        CHECK (migris_valid_until IS NULL OR migris_submitted_on IS NOT NULL);
