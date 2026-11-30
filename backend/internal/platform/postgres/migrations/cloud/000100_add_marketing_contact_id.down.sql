-- Migration: add_marketing_contact_id
-- Version: 000100

ALTER TABLE open_bills DROP COLUMN IF EXISTS marketing_contact_id;
ALTER TABLE reservations DROP COLUMN IF EXISTS marketing_contact_id;
