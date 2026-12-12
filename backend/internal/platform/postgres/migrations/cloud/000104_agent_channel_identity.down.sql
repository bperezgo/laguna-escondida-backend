-- Migration: agent_channel_identity
-- Version: 000104

DO $$ BEGIN IF EXISTS (SELECT 1 FROM open_bills WHERE order_type IN ('takeaway', 'delivery') AND customer_phone IS NULL) THEN
  RAISE EXCEPTION 'orders without a phone exist: give them a phone or delete them first'; END IF; END $$;
DO $$ BEGIN IF EXISTS (SELECT 1 FROM reservations WHERE source = 'agent' AND origin_channel IS DISTINCT FROM 'whatsapp') THEN
  RAISE EXCEPTION 'agent reservations from other channels exist'; END IF; END $$;

UPDATE notification_rules
   SET conditions = jsonb_set(conditions, '{sources}',
       (SELECT jsonb_agg(CASE WHEN v = '"agent"'::jsonb THEN '"whatsapp"'::jsonb ELSE v END)
          FROM jsonb_array_elements(conditions->'sources') v))
 WHERE jsonb_typeof(conditions->'sources') = 'array' AND conditions->'sources' ? 'agent';

ALTER TABLE reservations DROP CONSTRAINT reservations_source_check;
UPDATE reservations SET source = 'whatsapp' WHERE source = 'agent';
ALTER TABLE reservations ADD CONSTRAINT reservations_source_check CHECK (source IN ('whatsapp', 'phone', 'walk_in', 'staff'));
ALTER TABLE reservations DROP COLUMN origin_channel, DROP COLUMN origin_user_id;

ALTER TABLE open_bills DROP CONSTRAINT chk_open_bills_reachable;
DROP INDEX idx_open_bills_contact;
ALTER TABLE open_bills DROP COLUMN contact_id, DROP COLUMN origin_channel, DROP COLUMN origin_user_id;
