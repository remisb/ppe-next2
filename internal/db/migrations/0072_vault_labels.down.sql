ALTER TABLE vault.documents DROP CONSTRAINT documents_labelled;
DROP TRIGGER vault_links_labels ON vault.links;
DROP TRIGGER vault_documents_labels ON vault.documents;
DROP FUNCTION vault.labels_from_requires();
DROP INDEX vault.vault_documents_labels_idx;
ALTER TABLE vault.links DROP COLUMN labels;
ALTER TABLE vault.documents DROP COLUMN labels;
DROP FUNCTION vault.labels_of(TEXT[]);
