-- Concurrent employments (WARE-88, docs/specs/employee-service.md,
-- "Employment"): a person may be employed by several of the organisation's
-- companies at the same time. One open period (no end) per employee and
-- company replaces one per employee; periods at the same company still never
-- overlap (the service checks that under the employee's row lock), periods at
-- different companies may.
DROP INDEX employments_open_idx;
CREATE UNIQUE INDEX employments_open_company_idx ON employments (employee_id, company_id)
    WHERE ended_on IS NULL AND deleted_at IS NULL;
