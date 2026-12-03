-- Migration: add_product_available_to_agent
-- Version: 000088

-- Kept for schema parity with the cloud: the edge stores the flag and never reads it.
ALTER TABLE products ADD COLUMN available_to_agent boolean NOT NULL DEFAULT true;
CREATE INDEX IF NOT EXISTS idx_products_org_live ON products (organization_id) WHERE deleted_at IS NULL;
