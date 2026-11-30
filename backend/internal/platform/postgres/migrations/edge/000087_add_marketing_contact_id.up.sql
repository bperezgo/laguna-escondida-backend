-- Migration: add_marketing_contact_id
-- Version: 000087

-- Kept for schema parity with the cloud: origin never crosses sync.
ALTER TABLE open_bills ADD COLUMN marketing_contact_id uuid;
