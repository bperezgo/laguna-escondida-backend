-- Migration: drop_feedback
-- Version: 000101

DROP TABLE feedback;
DROP TABLE feedback_requests;
UPDATE organizations SET settings = settings - 'feedback' WHERE jsonb_typeof(settings) = 'object';
