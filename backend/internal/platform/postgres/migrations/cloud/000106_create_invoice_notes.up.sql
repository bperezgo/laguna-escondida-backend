-- Migration: create_invoice_notes
-- Version: 000104

CREATE TABLE invoice_notes (
    id               UUID          PRIMARY KEY,
    organization_id  UUID          NOT NULL REFERENCES organizations(id),
    bill_id          UUID          NOT NULL REFERENCES bills(id),
    kind             VARCHAR(8)    NOT NULL CHECK (kind IN ('credit', 'debit', 'void')),
    discrepancy_code SMALLINT      NULL,
    reason           TEXT          NOT NULL,
    prefix           VARCHAR(16)   NOT NULL,
    lines            JSONB         NOT NULL DEFAULT '[]',
    total_amount     NUMERIC(19,4) NOT NULL DEFAULT 0,
    tax_amount       NUMERIC(19,4) NOT NULL DEFAULT 0,
    pay_amount       NUMERIC(19,4) NOT NULL,
    status           VARCHAR(16)   NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'rejected')),
    tascode          VARCHAR(255)  NULL,
    document_number  VARCHAR(64)   NULL,
    cude             VARCHAR(255)  NULL,
    provider_message TEXT          NULL,
    document_url     TEXT          NULL,
    pdf_storage_path TEXT          NULL,
    xml_storage_path TEXT          NULL,
    created_by       UUID          NOT NULL REFERENCES users(id),
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_invoice_notes_bill ON invoice_notes (organization_id, bill_id);
CREATE INDEX idx_invoice_notes_pending ON invoice_notes (organization_id, created_at) WHERE status = 'pending';

ALTER TABLE organization_einvoicing
    ADD COLUMN credit_note_prefix    VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN debit_note_prefix     VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN debit_note_range_key  VARCHAR(64) NOT NULL DEFAULT '';
