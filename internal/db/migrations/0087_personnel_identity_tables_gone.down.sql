-- 0087's down recreates, empty, Personnel files' old identity tables and the
-- function that rewrapped their keys, as 0048, 0050, 0069 and 0086 had left
-- them: every column, check, key and index by the same name, so 0086's down
-- can refill them from the vault.
--
-- ppe_app may only read them, as after 0086 (grants.sql's default privileges
-- would otherwise give it every write on a new table in schema personnel),
-- and may not rewrap their keys.

CREATE TABLE personnel.subjects (
    employee_id         UUID NOT NULL,
    personal_index      BYTEA,
    employment_ended_on DATE,
    hold_until          DATE,
    hold_reason         TEXT,
    created_at          TIMESTAMPTZ NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL,
    updated_by_user_id  UUID NOT NULL,
    CONSTRAINT subjects_pkey PRIMARY KEY (employee_id),
    CONSTRAINT subjects_personal_index_key UNIQUE (personal_index),
    CONSTRAINT subjects_employee_id_fkey FOREIGN KEY (employee_id) REFERENCES public.employees (id),
    CONSTRAINT subjects_updated_by_user_id_fkey FOREIGN KEY (updated_by_user_id) REFERENCES public.users (id),
    CONSTRAINT subjects_check CHECK ((hold_until IS NULL) = (hold_reason IS NULL)),
    CONSTRAINT subjects_hold_reason_check CHECK (length(hold_reason) <= 500),
    CONSTRAINT subjects_personal_index_check CHECK (octet_length(personal_index) = 32)
);

CREATE TABLE personnel.subject_keys (
    employee_id UUID NOT NULL,
    sealed_key  BYTEA NOT NULL,
    key_id      SMALLINT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    CONSTRAINT subject_keys_pkey PRIMARY KEY (employee_id),
    CONSTRAINT subject_keys_employee_id_fkey FOREIGN KEY (employee_id) REFERENCES personnel.subjects (employee_id),
    CONSTRAINT subject_keys_key_id_check CHECK (key_id >= 1),
    CONSTRAINT subject_keys_sealed_key_check CHECK (octet_length(sealed_key) >= 29 AND octet_length(sealed_key) <= 100)
);

CREATE TABLE personnel.identity_documents (
    id                 UUID NOT NULL,
    employee_id        UUID NOT NULL,
    kind               TEXT NOT NULL,
    issuing_state      TEXT NOT NULL,
    issued_on          DATE,
    expires_on         DATE NOT NULL,
    on_employee_record BOOLEAN NOT NULL DEFAULT false,
    sealed             BYTEA NOT NULL,
    number_index       BYTEA NOT NULL,
    superseded_at      TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL,
    created_by_user_id UUID NOT NULL,
    updated_at         TIMESTAMPTZ NOT NULL,
    updated_by_user_id UUID NOT NULL,
    deleted_at         TIMESTAMPTZ,
    deleted_by_user_id UUID,
    CONSTRAINT identity_documents_pkey PRIMARY KEY (id),
    CONSTRAINT identity_documents_employee_id_fkey FOREIGN KEY (employee_id) REFERENCES personnel.subjects (employee_id),
    CONSTRAINT identity_documents_created_by_user_id_fkey FOREIGN KEY (created_by_user_id) REFERENCES public.users (id),
    CONSTRAINT identity_documents_updated_by_user_id_fkey FOREIGN KEY (updated_by_user_id) REFERENCES public.users (id),
    CONSTRAINT identity_documents_deleted_by_user_id_fkey FOREIGN KEY (deleted_by_user_id) REFERENCES public.users (id),
    CONSTRAINT identity_documents_check CHECK (issued_on IS NULL OR issued_on <= expires_on),
    CONSTRAINT identity_documents_issuing_state_check CHECK (issuing_state ~ '^[A-Z]{1,3}$'),
    CONSTRAINT identity_documents_kind_check CHECK (kind IN ('passport', 'id_card', 'residence_permit')),
    CONSTRAINT identity_documents_number_index_check CHECK (octet_length(number_index) = 32),
    CONSTRAINT identity_documents_sealed_check CHECK (octet_length(sealed) >= 29 AND octet_length(sealed) <= 8000)
);
CREATE INDEX identity_documents_employee_idx ON personnel.identity_documents (employee_id, created_at)
    WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX identity_documents_number_live_idx ON personnel.identity_documents (number_index, issuing_state)
    WHERE deleted_at IS NULL;

CREATE TABLE personnel.document_copies (
    id                 UUID NOT NULL,
    document_id        UUID NOT NULL,
    side               TEXT NOT NULL,
    object_key         TEXT NOT NULL,
    sha256             BYTEA NOT NULL,
    bytes              INTEGER NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL,
    created_by_user_id UUID NOT NULL,
    CONSTRAINT document_copies_pkey PRIMARY KEY (id),
    CONSTRAINT document_copies_document_id_side_key UNIQUE (document_id, side),
    CONSTRAINT document_copies_object_key_key UNIQUE (object_key),
    CONSTRAINT document_copies_document_id_fkey FOREIGN KEY (document_id) REFERENCES personnel.identity_documents (id),
    CONSTRAINT document_copies_created_by_user_id_fkey FOREIGN KEY (created_by_user_id) REFERENCES public.users (id),
    CONSTRAINT document_copies_bytes_check CHECK (bytes >= 1 AND bytes <= 5242880),
    CONSTRAINT document_copies_object_key_check CHECK (object_key ~ '^personnel/'),
    CONSTRAINT document_copies_sha256_check CHECK (octet_length(sha256) = 32),
    CONSTRAINT document_copies_side_check CHECK (side IN ('page', 'front', 'back', 'portrait'))
);

-- As 0069 wrote it.
CREATE FUNCTION personnel.rewrap_subject_key(employee UUID, new_sealed BYTEA, new_key SMALLINT, old_sealed BYTEA)
RETURNS BOOLEAN LANGUAGE plpgsql SECURITY DEFINER SET search_path = personnel, public, pg_temp AS $$
BEGIN
    UPDATE personnel.subject_keys SET sealed_key = new_sealed, key_id = new_key
        WHERE employee_id = employee AND sealed_key = old_sealed AND key_id <> new_key;
    RETURN FOUND;
END;
$$;
REVOKE EXECUTE ON FUNCTION personnel.rewrap_subject_key(UUID, BYTEA, SMALLINT, BYTEA) FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'ppe_app') THEN
        REVOKE INSERT, UPDATE, DELETE ON personnel.subjects, personnel.subject_keys, personnel.identity_documents,
            personnel.document_copies FROM ppe_app;
        REVOKE EXECUTE ON FUNCTION personnel.rewrap_subject_key(UUID, BYTEA, SMALLINT, BYTEA) FROM ppe_app;
    END IF;
END;
$$;
