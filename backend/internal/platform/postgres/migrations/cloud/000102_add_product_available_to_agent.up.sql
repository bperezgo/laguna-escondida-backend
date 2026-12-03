-- Migration: add_product_available_to_agent
-- Version: 000102

-- Whether the customer-facing agent may sell the product; true keeps existing menus unchanged.
ALTER TABLE products ADD COLUMN available_to_agent boolean NOT NULL DEFAULT true;
CREATE INDEX IF NOT EXISTS idx_products_org_live ON products (organization_id) WHERE deleted_at IS NULL;
