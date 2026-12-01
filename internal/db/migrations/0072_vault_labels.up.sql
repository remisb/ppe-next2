-- A11-2b: a document's and a link's access is by labels, classifications the
-- Authorizer maps to the action each requires (internal/vault/labels.go):
--   vault           vault.document.read   (stored before as vault.read)
--   employment      vault.employment.read (vault.employment.read)
--   asset.sim       asset.sim.read        (sim_cards.read)
--   asset.equipment asset.equipment.read  (equipment.read)
-- requires stays, written beside labels, for one release: an API from before
-- this, still serving while this runs or brought back by a rollback, reads
-- and writes it as now. A later migration (A11-5) drops it and the trigger.

-- labels_of maps stored keys to labels. A key it does not know becomes a
-- label no one is granted, so a document with one stays hidden.
CREATE FUNCTION vault.labels_of(keys TEXT[]) RETURNS TEXT[] LANGUAGE sql IMMUTABLE AS $$
    SELECT coalesce(array_agg(DISTINCT CASE k
        WHEN 'vault.read' THEN 'vault'
        WHEN 'vault.employment.read' THEN 'employment'
        WHEN 'sim_cards.read' THEN 'asset.sim'
        WHEN 'equipment.read' THEN 'asset.equipment'
        ELSE k END ORDER BY CASE k
        WHEN 'vault.read' THEN 'vault'
        WHEN 'vault.employment.read' THEN 'employment'
        WHEN 'sim_cards.read' THEN 'asset.sim'
        WHEN 'equipment.read' THEN 'asset.equipment'
        ELSE k END), '{}')
    FROM unnest(keys) AS k
$$;

ALTER TABLE vault.documents ADD COLUMN labels TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE vault.links ADD COLUMN labels TEXT[] NOT NULL DEFAULT '{}';
UPDATE vault.documents SET labels = vault.labels_of(requires);
UPDATE vault.links SET labels = vault.labels_of(requires);
CREATE INDEX vault_documents_labels_idx ON vault.documents USING GIN (labels);

-- A row the code before this writes (requires only: the deploy's window, a
-- rollback, vault.move_signed_copies) gets its labels from requires, so it
-- never reads as label-free, which every reader may see.
CREATE FUNCTION vault.labels_from_requires() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.labels = '{}' THEN
            NEW.labels := vault.labels_of(NEW.requires);
        END IF;
    ELSIF NEW.requires IS DISTINCT FROM OLD.requires AND NEW.labels IS NOT DISTINCT FROM OLD.labels THEN
        NEW.labels := vault.labels_of(NEW.requires);
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER vault_documents_labels BEFORE INSERT OR UPDATE ON vault.documents
    FOR EACH ROW EXECUTE FUNCTION vault.labels_from_requires();
CREATE TRIGGER vault_links_labels BEFORE INSERT OR UPDATE ON vault.links
    FOR EACH ROW EXECUTE FUNCTION vault.labels_from_requires();

-- Every document carries its type's label and its old key: one written with
-- neither fails rather than reading as anyone's.
ALTER TABLE vault.documents ADD CONSTRAINT documents_labelled
    CHECK (cardinality(labels) > 0 AND cardinality(requires) > 0);
