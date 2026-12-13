-- Migration: add_product_photo_key
-- Version: 000090

-- Hex SHA-256 of the uploaded photo; null means the product has no photo.
ALTER TABLE products ADD COLUMN IF NOT EXISTS photo_key varchar(64);
