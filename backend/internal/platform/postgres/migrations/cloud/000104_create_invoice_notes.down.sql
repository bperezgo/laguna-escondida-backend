-- Migration: create_invoice_notes
-- Version: 000104

DROP TABLE IF EXISTS invoice_notes;

ALTER TABLE organization_einvoicing
    DROP COLUMN IF EXISTS credit_note_prefix,
    DROP COLUMN IF EXISTS debit_note_prefix,
    DROP COLUMN IF EXISTS debit_note_range_key;
