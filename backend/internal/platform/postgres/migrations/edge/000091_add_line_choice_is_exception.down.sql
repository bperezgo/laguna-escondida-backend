-- Migration: add_line_choice_is_exception
-- Version: 000091

ALTER TABLE open_bill_product_choices DROP COLUMN IF EXISTS is_exception;
