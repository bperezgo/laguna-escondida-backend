-- Migration: add_marketing_contact_id
-- Version: 000100

-- Encargado's contact id, echoed on marketing events. Not the POS contact (reservations.contact_id).
ALTER TABLE reservations ADD COLUMN marketing_contact_id uuid;
ALTER TABLE open_bills ADD COLUMN marketing_contact_id uuid;
