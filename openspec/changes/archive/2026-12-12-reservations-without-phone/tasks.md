# Tasks

## 1. Schema and channel identity value

- [x] 1.1 Write the tests first: in `backend/internal/domain/aggregate/shared/channel_identity_test.go`, write `TestNewChannelIdentity` with cases `whatsapp_bsuid` (`CO.1708865504238704`), `whatsapp_ent` (`US.ENT.11815799212886844830`), `instagram_digits` (`17841400000000000`), `messenger_digits`, `tiktok_token`, `web_session`, `empty_id_rejected`, `script_rejected` (`whatsapp`, `CO.<script>`), `too_long_rejected` (141 chars), `lowercase_country_rejected`, `instagram_letters_rejected`, `unknown_channel_rejected` (`snapchat`), each asserting the field (`customer_identity.channel` or `customer_identity.id`). In `backend/internal/platform/postgres/repository/contact_repository_test.go` keep `TestContactRepository_NullPhoneScansEmpty`. Verify: `cd backend && go test ./internal/domain/aggregate/shared -run TestNewChannelIdentity` fails because `NewChannelIdentity` is undefined.
- [x] 1.2 Rewrite `backend/internal/platform/postgres/migrations/cloud/000103_contacts_optional_phone.up.sql` and `.down.sql` exactly as design D2. Verify on a throwaway Postgres (never the shared one on 5432): `make migrate-up && make migrate-down && make migrate-up` succeeds on an empty DB; `make migrate-down` with a null-phone contact present fails with `contacts without a phone exist: reassign or delete them first`; inserting the same `(organization_id, channel, external_id)` twice, or a second id of one channel for one contact, inserts nothing under `ON CONFLICT DO NOTHING`.
- [x] 1.3 Create `backend/internal/domain/aggregate/shared/channel_identity.go` and `dto.ChannelIdentity` per D3, and delete `whatsapp_user_id.go` and its test. Verify: `go test ./internal/domain/aggregate/shared -run TestNewChannelIdentity` passes all cases.

## 2. Contacts

- [x] 2.1 Write the tests first in `backend/internal/domain/service/contact_service_test.go`: `TestContactService_Touch` cases `identity_only_creates_without_phone`, `same_identity_reuses_contact`, `neither_creates_new_each_time`, `phone_then_identity_attaches_identity`, `identity_then_phone_attaches_phone`, `identity_held_by_other_not_attached`, `contact_with_that_channel_keeps_its_id`, `other_channel_identity_is_added`, `concurrent_identity_create_one_contact`, `other_org_identity_separate`, `identity_lookup_error`. In `contact_repository_test.go`, `TestContactRepository_Identities_Integration`: found by identity, a conflicting create leaves no orphan contact, another org may hold the same identity, the same id on another channel is a different contact, two phoneless contacts coexist, update fills a missing phone and never replaces a stored phone or channel id, a phone conflict is still reported. Verify: they fail on the missing `Identity` field.
- [x] 2.2 Add `ChannelIdentity`, `Contact.Identities`, `ContactTouch.Identity` and `CustomerIdentity` in `backend/internal/domain/dto/contact.go`. Update `backend/internal/domain/aggregate/contact/contact.go`, replace `FindByWhatsAppUserID` with `FindByIdentity` in `backend/internal/domain/ports/contact_repository.go`, and run `make generate-mocks`. Verify: `go build ./internal/domain/...` succeeds.
- [x] 2.3 Implement D4 in `backend/internal/platform/postgres/repository/contact_repository.go` and in `backend/internal/domain/service/contact_service.go` `Touch`. Verify: `go test ./internal/domain/service -run TestContactService_Touch` passes, and `RUN_INTEGRATION_TESTS=true go test ./internal/platform/postgres/repository -run 'TestContactRepository|TestTenantScopeCheck_'` passes against the throwaway Postgres.

## 3. Reservations service and HTTP

- [x] 3.1 Write the tests first in `backend/internal/domain/service/reservation_service_test.go`:
  - `TestReservationService_Create` cases `staff_without_phone_confirmed`, `whatsapp_identity_only`, `whatsapp_identity_contact_knows_the_phone`, `whatsapp_neither_rejected_customer_phone`, `whatsapp_with_instagram_identity_rejected`, `invalid_phone_still_rejected` (keep the existing `bad phone` case unchanged), `malformed_identity_rejected`, `unknown_channel_rejected`;
  - `TestReservationService_CancelByCustomer_Identity` cases `empty_identity_not_found`, `identity_owner_cancels`, `other_identity_not_found`, `same_id_other_channel_not_found`, `phoneless_staff_reservation_not_found_for_phone`, `phoneless_staff_reservation_not_found_for_identity`, `phone_wins_over_identity`, `malformed_identity`;
  - `TestReservationService_List` cases `filter_by_identity`, `phone_wins_over_identity`, `identity_channel_without_id_rejected`, `malformed_identity_rejected`.

  Verify: they fail on the missing fields.
- [x] 3.2 Implement D5 and D6 in `backend/internal/domain/dto/reservation.go`, `backend/internal/domain/aggregate/reservation/reservation.go`, `backend/internal/domain/service/reservation_service.go` and `backend/internal/platform/postgres/repository/reservation_repository.go`. Verify: `go test ./internal/domain/service -run 'TestReservationService_(Create|CancelByCustomer|List)'` passes.
- [x] 3.3 Implement D6 in `backend/internal/platform/handler/reservation_handler.go` (`identity_channel` / `identity_id` query, cancel requires one identity). Acceptance tests in `backend/test/acceptance/reservations/reservations_test.go`:
  - `TestStaffCreatesWithoutPhone`: 201 and `contact_phone` null in the list;
  - `TestInvalidPhoneStill400`;
  - `TestAgentCancelWithoutIdentity400`: role with `reservations:create` but not `manage`, empty body and blank values;
  - `TestAgentBooksListsAndCancelsByIdentity`: books twice for one `whatsapp` id (one contact), lists by `identity_channel=whatsapp&identity_id=…`, cannot cancel another id's reservation, and the identity never appears in a response;
  - `TestAgentBookingFromInstagramRefused`: 400 naming `customer_identity.channel`;
  - the existing "the agent cannot confirm" (403) case still passes.

  Verify: `cd backend && DB_HOST= make test-acceptance` passes.
- [x] 3.4 Update `backend/docs/api/reservations.md` and `backend/docs/examples/curl-examples.md` per the Implementation Map. Verify: the documented phoneless staff create is the request `TestStaffCreatesWithoutPhone` sends, and it returns 201.

## 4. MCP tools (parallel-safe with §6)

- [x] 4.1 Write the tests first in `backend/internal/platform/mcpserver/tools_customer_reservations_test.go`:
  - `TestCreateMyReservation_IdentityOnly` (whatsapp);
  - `TestCreateMyReservation_BothHeadersSendBoth`;
  - `TestCustomerIdentity_NeitherHeader_NoBackendCall`;
  - `TestCustomerIdentity_MalformedHeaders_NoBackendCall`: a malformed id, an oversized id, an unknown channel, a user id without its channel, a valid id with an invalid phone;
  - `TestCustomerIdentity_PhoneFromUnverifiedChannel_NoBackendCall`: `web` and `instagram` with `X-Customer-Phone`;
  - `TestGetMyReservations_ByIdentityOnlyCallers`: the backend fake holds reservations of two whatsapp ids and a phoneless staff one, and only the caller's are returned, with query `identity_channel=whatsapp&identity_id=CO.1708865504238704`;
  - `TestGetMyReservations_ByInstagramIdentity`;
  - `TestGetMyReservations_PhoneWinsOverIdentity`;
  - `TestCancelMyReservation_OtherIdentityNotFound`;
  - `TestGetMyReservations_ModelNamedOtherUserID`: the header wins.

  Keep the existing `HeaderFailuresNeverReachTheBackend` unchanged. Verify: the new tests fail on the missing header handling.
- [x] 4.2 Implement D7 in `backend/internal/platform/mcpserver/tools_customer.go` and `tools_customer_reservations.go`, and document `X-Customer-Channel`, `X-Customer-User-Id` and the phone rule in `backend/docs/mcp-server.md`. Verify: `go test ./internal/platform/mcpserver` passes, including the order-tool tests.
- [x] 4.3 Update the §5 event tests and golden for the identity fields (`ContactIdentities` instead of the WhatsApp user id). Verify: `go test ./internal/domain/service -run 'ReservationEvent|GuestPhone'` passes and the golden carries no user id.

## 5. Events

- [x] 5.1 Write the tests first in `backend/internal/domain/service/marketing_event_service_test.go`:
  - `TestReservationEvent_NoPhoneWithContactID`: golden `testdata/marketing_events/reservation_confirmed_no_phone.json` has `customer_phone` `""` and `contact_id`;
  - `TestReservationEvent_NeitherSkippedAndLogged`: no event, a warning, and the reservation is confirmed.

  In `reservation_service_events_test.go`, add `TestGuestPhoneOmittedWhenEmpty`. Verify: they fail.
- [x] 5.2 Implement D8 in `backend/internal/domain/dto/domain_events.go` and `backend/internal/domain/service/marketing_event_service.go`. Verify: `go test ./internal/domain/service -run 'ReservationEvent|GuestPhone'` passes.

## 6. Frontend (parallel-safe with §4)

- [x] 6.1 Write the tests first in `frontend/lib/reservations/reservations.test.ts`: `whatsappLink(null)` returns `null`, and a fixture with `contact_phone: null` renders without a link. Verify: `cd frontend && pnpm test` fails on those cases.
- [x] 6.2 Implement D9 in `frontend/types/reservation.ts`, `frontend/components/reservations/CreateReservationModal.tsx`, `frontend/components/reservations/ReservationsPageClient.tsx` and `frontend/lib/reservations/reservations.ts`. Verify: `pnpm test` and `npx tsc --noEmit` pass, and creating a reservation with an empty phone in `pnpm dev` shows it with `Sin teléfono`.

## 7. Security review

- [x] 7.1 Run the security-audit skill in guidance mode (focused review) over the change's diff against design.md §Security: IDOR on cancel, empty-identity matching, unverified phone as identity, cross-channel id collision, prompt-injected identity, malformed headers, cross-tenant contact and identity lookup. Fix confirmed findings in this change and record needs-validation items in design.md. Verify: the review lists no open confirmed finding.
- [x] 7.2 Run `cd backend && make test && make lint | tail -40` and `cd frontend && pnpm test && pnpm lint`. Verify: all exit 0.

## Workflow follow-up

- Run the spec-readiness check on this change and resolve any blocking question before implementing.
- Deploy only after marketing-app `whatsapp-bsuid-contacts` is live and sends `X-Customer-Channel` (`-services`, then `-web`).
- Follow-up change: separate the reservation `source` from the channel (`whatsapp` → `agent` plus the origin's channel), then lift D5's WhatsApp-only rule.
- Archive after release.
