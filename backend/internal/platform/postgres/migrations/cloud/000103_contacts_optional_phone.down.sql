-- Migration: contacts_optional_phone
-- Version: 000103

DO $$ BEGIN IF EXISTS (SELECT 1 FROM contacts WHERE phone IS NULL) THEN
  RAISE EXCEPTION 'contacts without a phone exist: reassign or delete them first'; END IF; END $$;

DROP TABLE IF EXISTS contact_identities;
DROP INDEX IF EXISTS uq_contacts_organization_phone;
CREATE UNIQUE INDEX uq_contacts_organization_phone ON contacts (organization_id, phone);
ALTER TABLE contacts ALTER COLUMN phone SET NOT NULL;
