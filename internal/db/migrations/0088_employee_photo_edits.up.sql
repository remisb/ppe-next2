-- Edit Photo (WARE-67): an edit is a new photo that keeps the original, which
-- edited_from names. The edit takes over the original's default and uses; the
-- original stays until someone removes it.
ALTER TABLE employee_photos ADD COLUMN edited_from UUID REFERENCES employee_photos (id);
