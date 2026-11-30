# Design

## Context

See proposal.md for why. The current state, as the code has it:

- Attendance today:
  - `ReservationService.MarkVisited` (`backend/internal/domain/service/reservation_service.go:340-371`) moves every `confirmed` reservation to `visited` once it's `VisitedAfter = 2h` past its start (`backend/internal/domain/aggregate/reservation/reservation.go:21-22`).
  - It's scheduled by `crm_scheduler.go:73-78`.
  - Staff can only mark `no_show` (`POST /api/reservations/:id/no-show`, `routes_cloud.go:168`).
  - The "Llegó" button on an overdue request (`ReservationsPageClient.tsx:91-93`) is really "confirm", and relies on the job.
- Feedback today:
  - `FeedbackService.RequestDue` (`feedback_service.go:50-88`, cron `crm_scheduler.go:80-85`) creates the request and its `feedback.requested` event.
  - `record_my_feedback` (`tools_customer_reservations.go:171-196`) calls `POST /api/feedback` → `FeedbackService.Record`.
  - `GET /api/feedback`, staff `list_feedback`, a contact's detail (`contact_service.go:76-99`) and the Opiniones page read the result.
  - The `feedback` settings section (review link) is patched through `PATCH /api/organization/settings` (`organization_settings_service.go:62-131`).
  - Nothing outside the POS reads any of it, and Encargado now collects feedback itself.
- Origin today:
  - `customerOrigin` (`tools_customer.go:96-121`) turns `X-Channel-Id`, `X-Conversation-Id` and `X-Attribution-*` into `dto.OriginRequest`.
  - `shared.NewOrigin` (`aggregate/shared/origin.go:32-75`) validates it.
  - Reservations store it in their own columns (cloud only, `cloud/000076:37-43`).
  - Orders store it on `open_bills` (`cloud/000077`, `edge/000075`). The edge keeps the columns only for schema parity, and origin never crosses sync (`dto/sync.go:311-325`).
- The name `contact_id` is the POS's own contact (`reservations.contact_id`, `dto.Reservation.contact_id`), so Encargado's id needs a different name everywhere inside the POS.

## Goals / Non-Goals

**Goals:** publish the events correctly. Attendance is only what staff say, and every event names
Encargado's contact. The POS keeps no feedback at all: code, settings, page and tables go.

**Non-Goals:** importing old feedback into Encargado; any change to how the edge box syncs.

## Decisions

### D1. `marketing_contact_id`, a UUID, on the origin

- **Storage:** new column `marketing_contact_id uuid` on `reservations` (cloud migration 000100) and on
  `open_bills` (cloud 000100 and edge 000087, the same SQL, because `TestEdgeCloudSharedSchemaParity`
  compares `open_bills`).
- **API field:** `dto.Origin`/`dto.OriginRequest` gain `MarketingContactID *string \`json:"marketing_contact_id,omitempty"\``.
- **Validation:** `shared.NewOrigin` accepts it only when `uuid.Parse` succeeds and the value is in
  canonical lowercase 8-4-4-4-12 form. Otherwise it's dropped with field name
  `origin.marketing_contact_id` in the `dropped` list, exactly like a garbled `clicked_at`. Dropping
  never fails the create.
- **The MCP server:** reads `X-Contact-Id` (constant `contactIDHeader`) in `customerOrigin`.

*Alternatives:* naming the column `contact_id`, which collides with the POS contact; or linking to
`contacts`, which is keyed by phone and isn't Encargado's.

### D2. Every event body carries `contact_id`

`orderBody` gains `ContactID *string \`json:"contact_id"\`` right after `channel_id`, and
`notificationBody` right after `conversation_id`. The value is the subject origin's
`MarketingContactID`, and `null` when absent: present on every body, as `conversation_id` already is.
It's filled at the three places that build bodies (`marketing_event.go:84`, `:123`/`:163`, `:227`).
The order constructors read it from `MarketingOrderSubject.Origin`; the reservation and attendance
ones from `dto.Reservation.Origin`.

### D3. Staff mark visited; the job goes

- **Aggregate** (`reservation.go`):
  - `transitions` becomes `requested → {confirmed, declined, cancelled, no_show, visited}`,
    `confirmed → {visited, cancelled, no_show}`, `visited → {no_show}`, `no_show → {visited}`.
  - `MarkVisited(now)` refuses with `ReservationTransitionError` when `now` is before
    `startsAt - VisitableBefore`, where `VisitableBefore = 60 * time.Minute` replaces `VisitedAfter`.
  - `MarkNoShow` keeps its requested-before-start guard and drops the `feedbackRequested` guard.
- **Service:** `ReservationService.MarkVisited(ctx, id string) (*dto.Reservation, error)` reuses
  `transition` (`:232-270`), which already records the attendance event (`:256-258`). The cron's
  `MarkVisited(ctx) (int, error)` is deleted, along with `ListConfirmedStartedBefore` (port
  `ports/reservation_repository.go:21-22`, repo `:145-149`).
- **Route:** `POST /api/reservations/:id/visited`, `reservations:manage`, handler `VisitedHandler`,
  copying `NoShowHandler` (`reservation_handler.go:124-131`). Errors go through `respondCRMError`
  (409 `INVALID_RESERVATION_TRANSITION`, 404 for another organization's reservation, as today).
- **Staff MCP tool:** `mark_reservation_visited`, through the same `transition(...)` helper
  (`tools_reservations.go:102-105`), with the description "Mark a reservation as visited: the guest
  came (cloud only). Allowed from 60 minutes before its start, and to correct a no-show."
  `mark_reservation_no_show`'s description becomes "Mark a reservation as a no-show (cloud only),
  also to correct a mistaken visit."
- **Cron and config:** `CRMJobs.Reservations`, `visitedCron`, `RESERVATION_VISITED_CRON` and
  `cfg.ReservationVisitedCron` are removed. An env var still set is ignored, since config only reads
  what it knows.

### D4. The POS drops feedback entirely

Nothing reads the POS's feedback, so nothing is kept for history.

- **Backend, removed with their tests:**
  - `FeedbackService` (whole file), `FeedbackHandler`, `aggregate/feedback/` (including
    `ApplySettingsPatch` and `TouchesSettings`), `ports.FeedbackRepository`, `ports.FeedbackMerge`,
    `repository/feedback_repository.go`, `dto/feedback.go`, and their mocks;
  - `ReservationRepository.ListAwaitingFeedback`, the `feedback_requested` subquery
    (`reservation_repository.go:48-56,218`), `dto.Reservation.FeedbackRequested` and the aggregate's
    `feedbackRequested` (`reservation.go:46,112,157,210`);
  - the error sentinels `ErrNoVisitAwaitingFeedback`, `ErrFeedbackRequestExists`,
    `ErrFeedbackOperation` (`error/reservation_error.go:13-16`) and the `ErrNoVisitAwaitingFeedback` case in `respondCRMError` (`reservation_handler.go:230`);
  - the cron job and `FEEDBACK_REQUEST_CRON`;
  - `RecordFeedbackRequested`, `NewFeedbackRequestedEvent`, `feedbackRequestedData` (dropped from the
    `newNotification` constraint at `marketing_event.go:218`), `MarketingEventFeedbackRequested`, and
    the fixture `feedback_requested.json`;
  - `record_my_feedback`, `errNoVisitAwaitingFeedback`, `recordMyFeedbackInput`, `feedbackView`;
  - staff `list_feedback` and `listFeedbackInput` (`tools_reservations.go:36,119-133`); the
    descriptions at `:69` and `:137` lose their feedback wording;
  - `GET` and `POST /api/feedback` (`routes_cloud.go:174-176`), the `feedback` handler field and
    parameter of `RegisterReservationRoutes` (`:43,136,160`), and the plan prefix
    (`plans/plans.go:50`);
  - the permissions `feedback:read`, `feedback:create`, `settings:feedback:update`
    (`permissions.go:159-167,238-239`) and their grants (`role_permissions.go:94-95,127-130`);
  - `ContactService`'s feedback dependency and `dto.ContactDetail.Feedback` (`contact.go:60`);
  - the settings section: `dto.FeedbackSettings`/`FeedbackSettingsPatch` and the `Feedback` fields of
    the settings DTOs (`dto/organization_settings.go:8,54,61,75`), `UpdateFeedback` in the port, the
    repository (`organization_settings_repository.go:94-103`) and the cache (`cache/...:75-76`), and the
    feedback branches of `OrganizationSettingsService` (`:62-131`). A patch body that still has
    `feedback` has the key ignored, as JSON decoding ignores unknown keys.
- **Data:** cloud migration `000101_drop_feedback`:
  `DROP TABLE feedback; DROP TABLE feedback_requests; UPDATE organizations SET settings = settings - 'feedback' WHERE jsonb_typeof(settings) = 'object';`
  The down file recreates both empty tables and their indexes exactly as `000076` does. The rows
  and the settings key aren't restored. The edge has neither table.
- **Mocks:** regenerated with `make generate-mocks`.

### D5. Frontend

- **Types:** `ReservationAction` gains `"visited"`. `ACTION_LABEL.visited = "Llegó"`; `"no-show"`
  stays "No llegó". The overdue-confirm relabel at `ReservationsPageClient.tsx:91-93` is removed.
- **`actionsFor(r, now)`**, with `started = starts_at <= now` and `near = starts_at - 60 min <= now`:

  | Status | Actions |
  |---|---|
  | requested | started ? `[visited, no-show]` : near ? `[confirm, visited, decline, cancel]` : `[confirm, decline, cancel]` |
  | confirmed | started ? `[visited, no-show, cancel]` : near ? `[visited, cancel]` : `[cancel]` |
  | visited | `[no-show]` |
  | no_show | `[visited]` |
  | others | `[]` |

  The queue at `:366` uses `actionsFor` instead of its hardcoded list.
- **Marking visited runs at once,** like confirm. "No llegó" keeps its modal, with the body "Marca que
  el cliente no llegó. Si fue un error, puedes marcar que llegó." (replacing `:719-723`).
- **Awaiting attendance:** a `requested`/`confirmed` reservation with `starts_at` more than 2 hours
  past shows a `warning` badge "Falta marcar asistencia" (constant `ATTENDANCE_OVERDUE_MS = 2 * 60 * 60 * 1000`
  in `frontend/lib/reservations/reservations.ts`).
- **Proxy:** `frontend/app/api/reservations/[id]/[action]/route.ts:5` adds `"visited"` to `ACTIONS`.
- **Feedback removed:** the Opiniones page (`app/(main)/feedback/page.tsx`,
  `components/feedback/FeedbackPageClient.tsx`), the proxy `app/api/feedback/route.ts`,
  `lib/api/feedback.ts`, `lib/feedback/feedback{,.test}.ts`, `types/feedback.ts`, the nav item
  (`lib/home/navItems.ts:158-162`), `PERMISSIONS.FEEDBACK_READ` (`lib/permissions/constants.ts:116-117`),
  and the `/feedback` entry in `lib/plans.ts:100`. `Reservation.feedback_requested`
  (`types/reservation.ts:41`) goes with its check in `actionsFor` (`reservations.ts:127`).
- **`whatsappLink`** is still used by `ReservationsPageClient.tsx:10`, so it moves from
  `lib/feedback/feedback.ts` to `lib/reservations/reservations.ts` with its test cases.

### D6. Rollout order

1. marketing-app `follow-up-flows` is deployed and seeded. Its agents no longer allow
   `record_my_feedback`, and its flows are paused. The organization's `review_url`, if one is set, is
   copied into `visit-feedback` now, because step 2 deletes it.
2. This change ships to the cloud. Reservations are marked by staff from then on, and no feedback is
   requested.
3. The same day, Encargado's flows are activated.

Between steps 2 and 3 nobody is asked for feedback, which is acceptable for a few hours. Rollback is to
run the `000101` down migration, redeploy the previous cloud image and pause the flows. Past feedback
and the review link stay lost. The old job would then presume visits for reservations staff left
unmarked.

## Security

| Boundary | Lower-trust principal | Input it controls | Control (where) | Protected | If it fails |
|---|---|---|---|---|---|
| MCP customer tools | The marketing-app runtime (authenticated by its org API key) and, indirectly, the customer chatting | `X-Contact-Id` header | Read only from headers, never from tool arguments (`customerOrigin`); UUID check in `shared.NewOrigin`; parameterized GORM insert | DB integrity, other organizations | A non-UUID is dropped. A valid but foreign UUID only labels this organization's own row, which Encargado validates against org + channel + phone (its D4) |
| Outgoing marketing events | — (the POS is the sender) | `contact_id` in the body | The body is signed whole with the org secret (`marketing_events_client.go`) | Encargado's contacts | A tampered body fails Encargado's signature check |
| `POST /api/reservations/:id/visited` | Signed-in staff | Reservation id, timing | JWT, `reservations:manage` (`routes_cloud.go`); org-scoped repository lookup | Other organizations' reservations; guests (a wrong mark makes Encargado message them) | 403 without the permission; 404 for another org's id; 409 more than 60 min early |
| Removed tools and routes | Any caller | `record_my_feedback`, `list_feedback`, `GET`/`POST /api/feedback`, the `feedback` settings key | Not registered; the key isn't decoded | — | Unknown tool, route not found, or the key is ignored |

Attack classes considered: injection through headers, IDOR across organizations, privilege (missing
permission), replay and tampering of signed events, and an LLM steering tool arguments (the agent can't
set the id because no tool schema has it).

**Needs validation:** that the production marketing-app sends `X-Contact-Id` as a canonical lowercase
UUID. Check one `create_my_reservation` request in the MCP server logs after marketing-app deploys.

## Risks / Trade-offs

- [Staff forget to mark attendance] → the "Falta marcar asistencia" badge on the reservations page.
  No follow-up is sent for an unmarked reservation, which is the safe failure.
- [A late correction (visited → no_show) after Encargado already asked for feedback] → Encargado
  cancels only waiting runs. A guest already asked stays asked, which is acceptable.
- [`feedback.requested` in the retry queue at deploy] → Encargado skips it as `superseded` once its flow
  is active, and sends it before that, as today.
- [Edge schema parity] → twin migrations with identical SQL, checked by `TestEdgeCloudSharedSchemaParity`.
  `000101` is cloud-only: neither feedback table exists on the edge.
- [Past feedback is deleted] → accepted. Nobody reads it, and the rollback doesn't restore it.

## Implementation Map

### §1 The contact id in the origin

- `backend/internal/platform/postgres/migrations/cloud/000100_add_marketing_contact_id.up.sql` /
  `.down.sql` (new, `make new-migration name=add_marketing_contact_id set=cloud`):
  `ALTER TABLE reservations ADD COLUMN marketing_contact_id uuid; ALTER TABLE open_bills ADD COLUMN marketing_contact_id uuid;`
  Down drops both.
- `backend/internal/platform/postgres/migrations/edge/000087_add_marketing_contact_id.up.sql` /
  `.down.sql` (new): only the `open_bills` statement.
- `backend/internal/domain/dto/contact.go:15-27`: `MarketingContactID *string \`json:"marketing_contact_id,omitempty"\``
  on `Origin` and `OriginRequest`.
- `backend/internal/domain/aggregate/shared/origin.go`: constant `originFieldMarketingContact = "origin.marketing_contact_id"` (`:18-24`); in `NewOrigin` (`:32-75`) the UUID check from D1.
- `backend/internal/platform/postgres/repository/open_bill_repository.go`: `OriginColumns` (`:67-77`)
  gains `MarketingContactID *string \`gorm:"column:marketing_contact_id"\``; `newOriginColumns` `:79-89`;
  `toDTO` `:91-104`, with its emptiness check at `:100`; `fulfillmentColumns` `:153-159` adds
  `open_bills.marketing_contact_id`. Reservations embed `OriginColumns` (`reservation_repository.go:39`),
  so they need nothing more.
- `backend/internal/domain/aggregate/open_bill/fulfillment.go:144`: the emptiness check includes the new field.
- `backend/internal/platform/mcpserver/tools_customer.go`: `contactIDHeader = "X-Contact-Id"` next to
  `:33`; `customerOrigin` `:96-121` reads it, and its all-nil check at `:117` includes it.
- Tests:
  - `backend/internal/platform/mcpserver/tools_customer_reservations_test.go`, near `:82`;
  - `backend/internal/platform/mcpserver/tools_customer_reservations_test.go`, next to `TestCreateDeliveryOrder_AnOrderFromAnAd` `:286` and `TestCustomerTools_NoToolTakesTheOriginAsAnArgument` `:320` (both live in this file);
  - `backend/internal/domain/service/reservation_service_test.go` and `order_service_test.go`, for `NewOrigin` through the services.
- Docs: `backend/docs/mcp-server.md:188-189`, `backend/docs/api/reservations.md:96-112`,
  `backend/docs/api/orders.md:221-224`.

### §2 `contact_id` in every event

- `backend/internal/domain/aggregate/marketing_event/marketing_event.go`: `orderBody` `:17-26`,
  `notificationBody` `:28-36`, the builders at `:84`, `:123`, `:163`, `:227`.
- Fixtures: the 13 files in `backend/internal/domain/service/testdata/marketing_events/` other than
  `feedback_requested.json` gain `"contact_id":null`, or the subject's id where the test's origin sets one.
- Tests (`backend/internal/domain/service/marketing_event_service_test.go`): `orderSubject` `:46-50`
  sets `MarketingContactID` on one subject; `TestMarketingEventService_EventBodiesMatchTheContract` `:61`.
- Docs: `backend/docs/api/marketing-events.md:63-118`.

### §3 Staff mark visited

- `backend/internal/domain/aggregate/reservation/reservation.go:21-30`, `:154-170` (D3).
- `backend/internal/domain/service/reservation_service.go:209-211` (new `MarkVisited` next to
  `MarkNoShow`), `:340-371` (delete); port and repo `ListConfirmedStartedBefore` (delete).
- `backend/internal/platform/handler/reservation_handler.go:124-131` (add `VisitedHandler`).
- `backend/internal/bootstrap/routes_cloud.go:168` (add the route after it);
  `backend/internal/bootstrap/testdata/routes_cloud.golden:157` (add
  `POST /api/reservations/:id/visited laguna-escondida/backend/internal/platform/handler.(*ReservationHandler).VisitedHandler-fm`
  after the no-show line, edited by hand); `backend/internal/bootstrap/reservation_routes_test.go:28,83`.
- `backend/internal/platform/mcpserver/tools_reservations.go:102-105`; staff tool tests in
  `tools_customer_reservations_test.go:346-390` (`staffReservationTools`).
- `backend/internal/platform/cron/crm_scheduler.go:20-24,33-34,43,72-78,127-136`;
  `crm_scheduler_test.go:31-62`; `backend/internal/bootstrap/cloud.go:224-237`;
  `backend/internal/platform/config/cloud.go:57-60,151-154,202-203`; `config/marketing_events_test.go:57-73`.
- Tests to rewrite:
  - `reservation_service_test.go:660-795`, cron cases deleted and staff `MarkVisited` cases added;
  - `reservation_service_live_test.go:116-129`;
  - `backend/test/acceptance/reservations/attendance_events_test.go:69-91`;
  - `backend/test/acceptance/reservations/repositories_test.go:20-62`, the job queries deleted.
- Docs: `backend/docs/api/reservations.md:9-43,60-71,321-387`, `backend/docs/examples/curl-examples.md`.

### §4 Feedback removed

- Collection: `backend/internal/domain/service/feedback_service.go` (delete), `feedback_service_test.go`
  (delete); `ports/feedback_repository.go` (delete); `repository/feedback_repository.go` (delete);
  `aggregate/feedback/` (delete); `dto/feedback.go` (delete); `ports/reservation_repository.go:27-29`
  and `repository/reservation_repository.go:151-157` (`ListAwaitingFeedback`); `make generate-mocks`.
- `feedback_requested`: `repository/reservation_repository.go:48-56,218`; `dto/reservation.go:76-77`;
  `aggregate/reservation/reservation.go:46,112,157,210`.
- Errors: `error/reservation_error.go:13-16`; `handler/reservation_handler.go:230`.
- Cron and config: `crm_scheduler.go:80-85,138-147`; `cloud.go:60,63,221-237,416`;
  `config/cloud.go:147-150`.
- Events: `marketing_event.go:70-76,207-218`; `marketing_event_service.go:112-126`;
  `ports/marketing_events.go:37-51`; `dto/marketing_event.go:17-18`; fixture `feedback_requested.json`;
  tests at `marketing_event_service_test.go:100,225-272`.
- MCP: `tools_customer_reservations.go:26,39-42,57-60,171-196`; `tools_customer_test.go:312-322`
  (`customerToolNames`, eleven; test renamed `..._CustomerToolsetIsExactlyTheElevenTools`);
  `tools_customer_reservations_test.go:239,278`; `tools_reservations.go:36,69,105,119-137` and its tests.
- Routes and permissions: `routes_cloud.go:43,136,157-176`; `routes_cloud.golden` (both
  `/api/feedback` lines); `handler/` `FeedbackHandler` file; `permissions/permissions.go:159-167,238-239`;
  `role_permissions.go:94-95,127-130`, `role_permissions_test.go`; `plans/plans.go:50`, `plans_test.go`;
  `agent_routes_test.go:77-78`, `app_test.go`, `reservation_routes_test.go`.
- Contacts: `service/contact_service.go:23-27,76-99`, `contact_service_test.go`; `dto/contact.go:60`.
- Settings: `dto/organization_settings.go:8,54,61,75` and the feedback types;
  `ports/organization_settings_repository.go`; `repository/organization_settings_repository.go:62,94-103`;
  `cache/organization_settings_repository.go:75-76`; `service/organization_settings_service.go:8,62-131`;
  tests `organization_settings_feedback_test.go` (delete), `organization_settings_service_test.go`,
  `organization_settings_reservations_test.go`, `handler/organization_settings_handler_test.go`,
  `handler/organization_handler_test.go`.
- Migration: `backend/internal/platform/postgres/migrations/cloud/000101_drop_feedback.{up,down}.sql`
  (new, `make new-migration name=drop_feedback set=cloud`), SQL in D4.
- Acceptance: `backend/test/acceptance/reservations/{reservations_test.go:208-258,harness_test.go,auto_confirm_test.go,repositories_test.go}`.
- Docs: `backend/docs/api/feedback.md` (delete); `backend/docs/api/{marketing-events,organization-settings,organizations,contacts,reservations}.md`;
  `backend/docs/mcp-server.md`; `backend/docs/examples/curl-examples.md`.

### §5 Frontend

- `frontend/types/reservation.ts:52`; `frontend/lib/reservations/reservations.ts:9-16,117-134`;
  `frontend/lib/reservations/reservations.test.ts:133-146`;
  `frontend/components/reservations/ReservationsPageClient.tsx:46-51,72-75,91-93,332-340,366,396-404,463-471,719-723`;
  `frontend/app/api/reservations/[id]/[action]/route.ts:5`.
- Deleted: `frontend/app/(main)/feedback/page.tsx`, `frontend/app/api/feedback/route.ts`,
  `frontend/components/feedback/`, `frontend/lib/api/feedback.ts`, `frontend/lib/feedback/`,
  `frontend/types/feedback.ts`.
- Edited: `frontend/lib/home/navItems.ts:158-162` (and `navItems.test.ts`),
  `frontend/lib/navigation/shell.test.ts`, `frontend/lib/permissions/constants.ts:116-117`,
  `frontend/lib/plans.ts:100` (and `plans.test.ts`), `frontend/types/reservation.ts:41`,
  `frontend/components/reservations/ReservationsPageClient.tsx:10` (import `whatsappLink` from
  `@/lib/reservations/reservations`).
