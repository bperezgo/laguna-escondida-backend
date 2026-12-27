-- Migration: add_line_choice_is_exception
-- Version: 000107

ALTER TABLE open_bill_product_choices ADD COLUMN IF NOT EXISTS is_exception BOOLEAN NOT NULL DEFAULT FALSE;
