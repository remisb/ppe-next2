-- Back to one open period per employee. A person employed by two companies
-- now cannot go back without losing one of them, so refuse instead: end the
-- extra employments first.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM employments WHERE ended_on IS NULL AND deleted_at IS NULL
               GROUP BY employee_id HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'employees employed by more than one company now: end their extra employments before reverting 0095';
    END IF;
END $$;
DROP INDEX employments_open_company_idx;
CREATE UNIQUE INDEX employments_open_idx ON employments (employee_id) WHERE ended_on IS NULL AND deleted_at IS NULL;
