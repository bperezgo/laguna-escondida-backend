-- Migration: contacts_optional_phone
-- Version: 000103

-- A guest may have a phone, a user id per messaging channel, both or neither; each is unique per organization.
ALTER TABLE contacts ALTER COLUMN phone DROP NOT NULL;
DROP INDEX uq_contacts_organization_phone;
CREATE UNIQUE INDEX uq_contacts_organization_phone ON contacts (organization_id, phone) WHERE phone IS NOT NULL;

CREATE TABLE contact_identities (
    id              UUID         PRIMARY KEY,
    organization_id UUID         NOT NULL REFERENCES organizations(id),
    contact_id      UUID         NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    channel         VARCHAR(16)  NOT NULL CHECK (channel IN ('whatsapp', 'instagram', 'messenger', 'tiktok', 'web')),
    external_id     VARCHAR(140) NOT NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX uq_contact_identities_external ON contact_identities (organization_id, channel, external_id);
CREATE UNIQUE INDEX uq_contact_identities_contact_channel ON contact_identities (contact_id, channel);
