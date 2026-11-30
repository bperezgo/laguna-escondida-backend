## Why

Encargado (marketing-app) now runs follow-ups itself: feedback after a visit or a delivery, and a
"we missed you" after a no-show (its change `follow-up-flows`). The POS should only state facts: did
the guest come, and which Encargado contact the reservation or order belongs to. Today the POS
presumes a visit two hours after the start, asks for feedback with its own cron, and records the
answer through its own tool. A presumed visit would now trigger a real message to someone who may
not have come. Nothing reads the POS's feedback anymore, so the whole feature goes; what's left for
the POS is to publish the events correctly.

## What Changes

- **Staff mark attendance.** New `POST /api/reservations/:id/visited` ("Llegó"), next to "No llegó",
  from `requested` or `confirmed` once the reservation's time is near. A mistaken mark can be flipped
  either way. The 2-hour visit job is removed. **BREAKING**: a reservation nobody marks stays where it
  was, and the list shows it as awaiting attendance.
- **The contact id travels back.** `create_my_reservation` and `create_delivery_order` read
  `X-Contact-Id` and store it as the origin's `marketing_contact_id`. Every marketing event carries it
  as a top-level `contact_id` (null when unknown).
- **The POS drops feedback entirely.** The feedback request job, the `feedback.requested` event,
  `record_my_feedback`, `POST` and `GET /api/feedback`, the staff tool `list_feedback`, the Opiniones
  page, the `feedback` settings section (review link), the feedback list on a contact, the
  reservation's `feedback_requested` field, and the `feedback` and `feedback_requests` tables are
  removed. **BREAKING** for the event contract, the customer toolset (now eleven tools), the settings
  and contact APIs, and past feedback rows, which are deleted.
- A staff MCP tool `mark_reservation_visited` matches `mark_reservation_no_show`.

### Non-goals

- Importing past feedback into Encargado. Nobody uses it, so it's dropped.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `reservations`: staff mark `visited`; transitions change; the visit job is removed.
- `marketing-events`: `contact_id` on every envelope; `feedback.requested` removed; `visited` is staff's
  statement, not a presumption.
- `customer-agent-access`: `X-Contact-Id` is read into the origin; `record_my_feedback` is removed.
- `reservations`: a contact's history no longer includes feedback.
- `guest-feedback`: every requirement is removed; the capability is retired.
- `organization-plans`: the Customer channels feature no longer lists `/api/feedback*`.

## Impact

- Trust boundaries: MCP tools (a new header read from the caller, and two tools removed), and the signed
  outgoing marketing events (a new field). Staff role checks on the new endpoint reuse
  `reservations:manage`.
- Touches: `backend/internal/platform/postgres/migrations/{cloud/000100,cloud/000101,edge/000087}`,
  `backend/internal/domain/{dto,aggregate/shared,aggregate/reservation,aggregate/marketing_event,aggregate/feedback,service,ports,permissions,plans,error}/`,
  `backend/internal/platform/{mcpserver,handler,cron,config,cache,postgres/repository}/`,
  `backend/internal/bootstrap/{routes_cloud.go,cloud.go,testdata/routes_cloud.golden}`, `backend/docs/`,
  `frontend/{lib/reservations,lib/feedback,lib/api,lib/home,lib/permissions,lib/plans.ts,components/reservations,components/feedback,app/(main)/feedback,app/api/feedback,app/api/reservations,types}/`.
- Depends on: marketing-app `follow-up-flows` deployed and seeded first. Its agents stop allowing
  `record_my_feedback`, and an agent whose server lacks an allowed tool fails closed. The
  organization's `review_url`, if set, is copied into Encargado's `visit-feedback` flow before this
  change deploys, because the deploy deletes it.
