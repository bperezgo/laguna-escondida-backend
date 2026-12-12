-- Migration: agent_channel_identity
-- Version: 000089

ALTER TABLE open_bills DROP COLUMN contact_id, DROP COLUMN origin_channel, DROP COLUMN origin_user_id;
