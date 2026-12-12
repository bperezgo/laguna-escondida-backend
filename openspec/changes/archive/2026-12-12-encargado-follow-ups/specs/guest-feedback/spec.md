## REMOVED Requirements

### Requirement: Feedback is requested the morning after a visit

**Reason**: Encargado's `visit-feedback` flow asks the guest, triggered by `reservation.visited`.

**Migration**: The `FEEDBACK_REQUEST_CRON` setting is removed and ignored if still set. Encargado skips any `feedback.requested` still in flight once its flow is active.

### Requirement: The guest's answer is recorded against their latest open request

**Reason**: Encargado records answers as survey responses.

**Migration**: None. Past feedback isn't used and is deleted with the `feedback` and `feedback_requests` tables.

### Requirement: Low ratings are escalated

**Reason**: Encargado's flow escalates ratings at or below its threshold (3 for Laguna), handing the conversation to staff.

**Migration**: None in the POS.

### Requirement: The review link is shared with every guest or with none

**Reason**: Encargado's flow holds the review link and offers it with every answer.

**Migration**: Copy the organization's `review_url`, if set, into Encargado's `visit-feedback` flow before this change deploys. The deploy deletes it.

### Requirement: Staff manage the feedback settings and read the feedback

**Reason**: Nothing reads the POS's feedback. Encargado's Seguimientos shows the answers.

**Migration**: `GET`/`POST /api/feedback`, the Opiniones page, the staff tool `list_feedback`, the `feedback` section of `/api/organization/settings` and the `feedback:read`, `feedback:create` and `settings:feedback:update` permissions are removed. A `PATCH /api/organization/settings` that still sends `feedback` has that key ignored. Past rows are dropped with their tables.
