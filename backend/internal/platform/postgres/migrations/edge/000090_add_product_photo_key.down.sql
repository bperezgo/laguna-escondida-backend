-- Migration: add_product_photo_key
-- Version: 000090

ALTER TABLE products DROP COLUMN IF EXISTS photo_key;
