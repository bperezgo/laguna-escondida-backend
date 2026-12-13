-- Migration: add_product_photo_key
-- Version: 000105

ALTER TABLE products DROP COLUMN IF EXISTS photo_key;
