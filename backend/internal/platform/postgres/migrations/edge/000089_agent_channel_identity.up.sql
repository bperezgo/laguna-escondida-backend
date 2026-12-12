-- Migration: agent_channel_identity
-- Version: 000089

-- Kept for schema parity with the cloud: the box never writes these columns.
ALTER TABLE open_bills
    ADD COLUMN contact_id     UUID,
    ADD COLUMN origin_channel VARCHAR(16),
    ADD COLUMN origin_user_id VARCHAR(140);
