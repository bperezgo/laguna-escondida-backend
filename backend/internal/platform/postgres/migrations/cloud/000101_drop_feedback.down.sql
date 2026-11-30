-- Migration: drop_feedback
-- Version: 000101

-- Recreates the tables empty; past feedback and the settings key are not restored.
CREATE TABLE feedback_requests (
    id              UUID        PRIMARY KEY,
    organization_id UUID        NOT NULL REFERENCES organizations(id),
    reservation_id  UUID        NOT NULL REFERENCES reservations(id),
    contact_id      UUID        NOT NULL REFERENCES contacts(id),
    requested_at    TIMESTAMPTZ NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX uq_feedback_requests_reservation_id ON feedback_requests (reservation_id);
CREATE INDEX idx_feedback_requests_contact_id ON feedback_requests (contact_id, requested_at);

CREATE TABLE feedback (
    id                  UUID          PRIMARY KEY,
    organization_id     UUID          NOT NULL REFERENCES organizations(id),
    feedback_request_id UUID          NOT NULL REFERENCES feedback_requests(id),
    rating              SMALLINT      NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment             VARCHAR(1000),
    needs_attention     BOOLEAN       NOT NULL,
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ   NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX uq_feedback_feedback_request_id ON feedback (feedback_request_id);
CREATE INDEX idx_feedback_organization_updated_at ON feedback (organization_id, updated_at);
