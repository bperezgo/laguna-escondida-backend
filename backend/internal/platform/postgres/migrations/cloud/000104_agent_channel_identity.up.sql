-- Migration: agent_channel_identity
-- Version: 000104

-- An agent order or reservation records the messaging channel and the guest's user id there; an order can point at a contact instead of a phone.
ALTER TABLE open_bills
    ADD COLUMN contact_id     UUID REFERENCES contacts(id),
    ADD COLUMN origin_channel VARCHAR(16)  CHECK (origin_channel IN ('whatsapp', 'instagram', 'messenger', 'tiktok', 'web')),
    ADD COLUMN origin_user_id VARCHAR(140);
CREATE INDEX idx_open_bills_contact ON open_bills (organization_id, contact_id) WHERE contact_id IS NOT NULL;
UPDATE open_bills SET origin_channel = 'whatsapp' WHERE channel_id IS NOT NULL;
ALTER TABLE open_bills ADD CONSTRAINT chk_open_bills_reachable
    CHECK (order_type NOT IN ('takeaway', 'delivery') OR customer_phone IS NOT NULL OR contact_id IS NOT NULL);

ALTER TABLE reservations
    ADD COLUMN origin_channel VARCHAR(16)  CHECK (origin_channel IN ('whatsapp', 'instagram', 'messenger', 'tiktok', 'web')),
    ADD COLUMN origin_user_id VARCHAR(140);
UPDATE reservations r SET origin_user_id = ci.external_id
  FROM contact_identities ci
 WHERE ci.contact_id = r.contact_id AND ci.organization_id = r.organization_id
   AND ci.channel = 'whatsapp' AND r.source = 'whatsapp';
ALTER TABLE reservations DROP CONSTRAINT reservations_source_check;
UPDATE reservations SET source = 'agent', origin_channel = 'whatsapp' WHERE source = 'whatsapp';
ALTER TABLE reservations ADD CONSTRAINT reservations_source_check CHECK (source IN ('agent', 'phone', 'walk_in', 'staff'));

UPDATE notification_rules
   SET conditions = jsonb_set(conditions, '{sources}',
       (SELECT jsonb_agg(CASE WHEN v = '"whatsapp"'::jsonb THEN '"agent"'::jsonb ELSE v END)
          FROM jsonb_array_elements(conditions->'sources') v))
 WHERE jsonb_typeof(conditions->'sources') = 'array' AND conditions->'sources' ? 'whatsapp';
