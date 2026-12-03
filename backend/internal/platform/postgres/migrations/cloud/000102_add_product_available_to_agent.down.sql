-- Migration: add_product_available_to_agent
-- Version: 000102

DROP INDEX IF EXISTS idx_products_org_live;
ALTER TABLE products DROP COLUMN IF EXISTS available_to_agent;
