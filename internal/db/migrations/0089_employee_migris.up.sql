-- Migris (WARE-70): a person's application to Lithuania's migration
-- information system, as the staff record it. Submit for Migris sets the day
-- the documents went in (the status becomes waiting); Update Migris records
-- the answer (waiting, approved or rejected), the day it came and notes.
-- Nothing of it is set before a submission.
ALTER TABLE employees
    ADD COLUMN migris_submitted_on DATE,
    ADD COLUMN migris_status TEXT,
    ADD COLUMN migris_responded_on DATE,
    ADD COLUMN migris_notes TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT employees_migris_status_check
        CHECK (migris_status IN ('waiting', 'approved', 'rejected')),
    ADD CONSTRAINT employees_migris_submitted_check
        CHECK ((migris_submitted_on IS NULL) = (migris_status IS NULL)
            AND (migris_submitted_on IS NOT NULL OR (migris_responded_on IS NULL AND migris_notes = ''))),
    ADD CONSTRAINT employees_migris_responded_check
        CHECK (migris_responded_on IS NULL OR migris_responded_on >= migris_submitted_on),
    ADD CONSTRAINT employees_migris_notes_check
        CHECK (length(migris_notes) <= 2000);
