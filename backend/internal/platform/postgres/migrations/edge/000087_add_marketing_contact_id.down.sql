-- Migration: add_marketing_contact_id
-- Version: 000087

ALTER TABLE open_bills DROP COLUMN IF EXISTS marketing_contact_id;
