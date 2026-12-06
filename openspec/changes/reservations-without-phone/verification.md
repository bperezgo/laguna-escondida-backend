# Verification: reservations-without-phone

Commit `1014cec` · base `origin/main` · 2026-12-06

## Verdict
Ready for human review: every check is green and the security-relevant scenarios have real assertions, but one deploy-time risk from design.md is still open (see item 1 below). Scenarios 34 proven, 3 weak,
0 missing. Tasks 19/19 checked, 0 false claims. Checks: all green.

## Read these yourself
1. `backend/internal/platform/mcpserver/tools_customer_reservations.go:113-136`: when the guest is known only by a user id, `get_my_reservations` relies entirely on the backend's `identity_*` filter. The post-filter at :133 accepts every row when `who.Phone == ""`. design.md "Needs validation" says a backend without this change ignores `identity_*`, so the request becomes `from` alone and returns every guest's reservations. The fix it names ("add an MCP-side guard before deploying" if `LAGUNA_API_URL` can reach older tasks) is still open. Confirm `LAGUNA_API_URL` before deploying.
2. `backend/internal/platform/postgres/repository/contact_repository.go:97-165`: `Create` inserts with `ON CONFLICT DO NOTHING` and no target, then deletes the contact if its identity lost a race. `Update` uses `COALESCE(phone, ?)` and identity inserts that skip silently. This is where contacts get merged or not. Integration tests pass, but only when `RUN_INTEGRATION_TESTS=true`, so CI's default unit run skips them.
3. `backend/internal/platform/mcpserver/tools_customer.go:83-116`: `customerIdentity`, the gate for the "phone only from WhatsApp" rule. A phone sent with no `X-Customer-Channel` is still trusted (on purpose, for older runtimes). That rule therefore depends on marketing-app always sending the channel header.
4. `backend/internal/domain/service/contact_service.go:32-98`: the `Touch` matching order (phone, then identity, then create, re-find after a race) and `heldByOther`.
5. `backend/internal/domain/service/reservation_service.go:121-135, 230-268, 355-370`: the WhatsApp-only create rule, `CancelByCustomer` refusing an empty identity, and the list filter's identity branch.
6. `backend/internal/platform/mcpserver/tools_customer_reservations_test.go:642`: `TestGetMyReservations_ModelNamedOtherUserID` passes without checking anything (see Test integrity).
7. `backend/internal/domain/service/marketing_event_service.go:22-40, 119-128`: a logger in a domain service. design D8 decided this, but `backend/AGENTS.md` says "Don't log in the domain layer". Decide which one wins.

## Scenarios → tests
| Scenario | Rating | Test | Assertion on THEN |
|---|---|---|---|
| customer-agent-access: Booking for six at eight | proven | `tools_customer_reservations_test.go:103` TestCreateMyReservation_BookingForSixAtEight; `reservations_test.go:58` | `assert.Equal(t, "+573005551234", sent.CustomerPhone…)`, `assert.Equal(t, "requested", view["status"])`, `assert.Equal(t, "disabled", view["pending_reason"])` |
| customer-agent-access: A table the policy confirms | proven | `tools_customer_reservations_test.go:155` TestCreateMyReservation_ATableThePolicyConfirms | `assert.Equal(t, "confirmed", view["status"])`; `assert.NotContains(t, view, "pending_reason")` |
| customer-agent-access: No channel header | proven | `tools_customer_reservations_test.go:170` TestCreateMyReservation_NoChannelHeader | `assert.Empty(t, backend.recorded(), "no reservation is created")` |
| customer-agent-access: A customer WhatsApp hides the number of | proven | `tools_customer_reservations_test.go:466` TestCreateMyReservation_IdentityOnly; `reservations_test.go:208` TestAgentBooksListsAndCancelsByIdentity; `reservation_service_test.go` Create/whatsapp_identity_only | `assert.Equal(t, waIdentity(callerUserID), *sent.CustomerIdentity)`; `assert.Equal(t, first.ContactID, second.ContactID…)`; `assert.Nil(t, result.ContactPhone)` |
| customer-agent-access: A booking from Instagram before the channel is supported | proven | `reservations_test.go:253` TestAgentBookingFromInstagramRefused; `reservation_service_test.go` Create/whatsapp_with_instagram_identity_rejected | `assert.Contains(t, string(resp.body), `"field":"customer_identity.channel"`)`; `f.repo.AssertNotCalled(t, "Create", …)` |
| customer-agent-access: Another guest's reservation | proven | `reservations_test.go:116` TestReservations_TheGuestCancelsOnlyTheirOwn | `assert.Equal(t, http.StatusNotFound, foreign.status)`; `assert.Equal(t, dto.ReservationStatusRequested, theirsNow.Status, "unchanged")` |
| customer-agent-access: Cancelling tomorrow's table | proven | `reservations_test.go:116`; `tools_customer_reservations_test.go:232` TestCancelMyReservation | `assert.Equal(t, dto.ReservationStatusCancelled, list.Reservations[0].Status)` |
| customer-agent-access: Listing by user id | proven | `tools_customer_reservations_test.go:573` TestGetMyReservations_ByIdentityOnlyCallers; `reservations_test.go:208` | MCP: `assert.Equal(t, "r-mine", …)`, `assert.Contains(t, gets[0].Query, "identity_id=CO.1708865504238704")`; real backend: `require.Len(t, list.Reservations, 2)` for the caller's id when 3 exist |
| customer-agent-access: Listing by an Instagram user id | weak | `tools_customer_reservations_test.go:595` TestGetMyReservations_ByInstagramIdentity | The filtering is done by the test's own fake backend (`holds(s, want)`). The real `EXISTS` filter is only exercised with `whatsapp` and `tiktok` ids in acceptance. |
| customer-agent-access: The same id on another channel | proven | `reservations_test.go:208`; `contact_repository_test.go` Identities_Integration | `assert.Empty(t, none.Reservations, "an id matches only on its own channel")` (tiktok vs whatsapp, same id); repo: `assert.ErrorIs(t, err, domainError.ErrContactNotFound)` for instagram vs messenger |
| customer-agent-access: Cancelling another user id's reservation | proven | `reservation_service_test.go` CancelByCustomer_Identity/other_identity_not_found; `reservations_test.go:208` | `require.ErrorIs(t, err, domainError.ErrReservationNotFound)`; `assert.Nil(t, f.updated, "unchanged")`; HTTP `404` |
| customer-agent-access: Cancelling a phoneless staff reservation | proven | `reservations_test.go:181` TestAgentCancelWithoutIdentity400; service `phoneless_staff_reservation_not_found_for_*` | `assert.Equal(t, http.StatusNotFound, other.status)`; `assert.Equal(t, dto.ReservationStatusConfirmed, still.Status, "unchanged")` |
| customer-agent-access: Cancel through the API with no identity | proven | `reservations_test.go:181` TestAgentCancelWithoutIdentity400 | `assert.Equal(t, http.StatusBadRequest, resp.status…)` for nil, `{}` and blank values; then `still.Status == confirmed` |
| customer-agent-access: Neither header | proven | `tools_customer_reservations_test.go:497` TestCustomerIdentity_NeitherHeader_NoBackendCall | `assert.Contains(t, text, "the customer identity is missing")`; `assert.Empty(t, backend.recorded(), "zero backend requests")` |
| customer-agent-access: A malformed user id header | proven | `tools_customer_reservations_test.go:520` TestCustomerIdentity_MalformedHeaders_NoBackendCall | `wantErr: "…is not a valid whatsapp user id"`; `assert.Empty(t, backend.recorded())` |
| customer-agent-access: A user id without its channel | proven | `tools_customer_reservations_test.go:520` (case "user id without its channel") | `assert.Contains(t, text, "needs its channel in X-Customer-Channel")`; zero requests. Exercised via `create_my_reservation`, not `get_my_reservations`; both tools call the same `customerIdentity`. |
| customer-agent-access: A phone typed into a web chat | proven | `tools_customer_reservations_test.go:547` TestCustomerIdentity_PhoneFromUnverifiedChannel_NoBackendCall | `assert.Contains(t, text, "X-Customer-Phone is only accepted from WhatsApp")`; `assert.Empty(t, backend.recorded())`, so nothing can change |
| customer-agent-access: The conversation names another user id | weak | `tools_customer_reservations_test.go:642` TestGetMyReservations_ModelNamedOtherUserID | Passes without checking anything. I ran a probe: the call returns `isErr=true` with 0 backend GETs because the tool's schema rejects the extra args, so the `if err == nil && !res.IsError` block and the loop over GETs never run. The property does hold (the tool takes no arguments), but the test never asserts the error. |
| marketing-events: A declined reservation | proven | `marketing_event_service_test.go:102` (golden `reservation_declined.json`) | `requireFixture` compares the full body with the golden |
| marketing-events: A guest known only by a channel user id | proven | `marketing_event_service_test.go` TestReservationEvent_NoPhoneWithContactID | `requireFixture(t, "reservation_confirmed_no_phone.json", …)` (golden has `"customer_phone":""` and `contact_id`); `assert.NotContains(…, "CO.1708865504238704")` |
| marketing-events: Neither phone nor contact id | proven | `marketing_event_service_test.go` TestReservationEvent_NeitherSkippedAndLogged | `assert.Empty(t, f.outbox.events())`; `assert.Contains(t, logs.String(), "level=WARN")`; `assert.Equal(t, dto.ReservationStatusConfirmed, result.Status)` |
| reservations: First reservation creates the contact | proven | `contact_service_test.go:40` | `assert.Equal(t, crmPhone, contact.Phone)`; `assert.Equal(t, "Ana", *contact.Name)` |
| reservations: A returning guest | proven | `contact_service_test.go:62` | `assert.Equal(t, "c1", updated.ID, "no new contact")`; `assert.Equal(t, "Ana María", *updated.Name)`; `LastSeenAt == now` |
| reservations: Same phone in two restaurants | proven | `reservations_test.go:296` TestContacts_OrganizationBCannotReadOrganizationAs | `assert.NotEqual(t, inA.ContactID, inB.ContactID…)`; B gets `404` on A's contact |
| reservations: A guest known only by a channel user id | proven | `reservations_test.go:208`; `contact_service_test.go` Touch/same_identity_reuses_contact | `assert.Equal(t, first.ContactID, second.ContactID, "one contact per channel identity")` |
| reservations: A guest with neither | proven | `reservations_test.go:144` TestStaffCreatesWithoutPhone | `assert.NotEqual(t, list.Reservations[0].ContactID, list.Reservations[1].ContactID, "guests with neither never merge")` |
| reservations: The phone arrives for a known user id | proven | `contact_service_test.go` Touch/identity_then_phone_attaches_phone; `contact_repository_test.go` "update fills a missing phone…" | `assert.Equal(t, "c1", updated.ID)`; `assert.Equal(t, crmPhone, updated.Phone)`; repo: `assert.Equal(t, "+573005551234", got.Phone)` |
| reservations: Same user id in two restaurants | proven | `contact_repository_test.go` Identities_Integration "other org cannot see it…" | `require.ErrorIs(t, err, domainError.ErrContactNotFound)` for org B, then org B's create succeeds |
| reservations: The same id on two channels | proven | `contact_repository_test.go` "the same id on another channel is another contact" | `assert.ErrorIs(t, err, domainError.ErrContactNotFound)`; a separate create succeeds |
| reservations: A malformed user id | proven | `reservation_service_test.go` Create/malformed_identity_rejected | `assert.Equal(t, "customer_identity.id", validation.Field)`; `f.repo.AssertNotCalled(t, "Create", …)` |
| reservations: An unknown channel | proven | `reservation_service_test.go` Create/unknown_channel_rejected | `assert.Equal(t, "customer_identity.channel", …)`; Touch and Create not called |
| reservations: Tonight's list | proven | `reservations_test.go:87`; `:144` | `assert.Equal(t, []string{early.ID, middle.ID, late.ID}, …)`; `assert.Nil(t, got.ContactPhone)` for the phoneless guest |
| reservations: A phone booking entered by staff | proven | `reservation_service_test.go:121` TestReservationService_Create_StaffBookingsAreConfirmed | `assert.Equal(t, dto.ReservationStatusConfirmed, result.Status)` |
| reservations: A booking without a phone | proven | `reservations_test.go:144` TestStaffCreatesWithoutPhone | `assert.Contains(…, `"contact_phone":null`)`; `assert.Nil(t, got.ContactPhone)`; status confirmed |
| reservations: An invalid phone is still refused | proven | `reservations_test.go:169` TestInvalidPhoneStill400; service `invalid_phone_still_rejected` | `require.Equal(t, http.StatusBadRequest…)`, `Contains "customer_phone"`; service: `f.repo.AssertNotCalled(t, "Create", …)` |
| reservations: A user without the permission | weak | `internal/bootstrap/reservation_routes_test.go:68`; `reservations_test.go:58` | Checks only the `403` status. That nothing changed is implied only indirectly, because the manager's later confirm succeeds. |
| reservations: On the edge box | proven | `internal/bootstrap/reservation_routes_test.go:54` | `assert.Equal(t, http.StatusNotFound, serve(t, config.ModeEdge, …))` |

## Task claims
| Task | Code | Verify | Result |
|---|---|---|---|
| 1.1 | `aggregate/shared/channel_identity_test.go:13`; `contact_repository_test.go` NullPhoneScansEmpty | test fails before `NewChannelIdentity` exists | unverified: the "fails first" step cannot be replayed on a single squashed commit. The tests exist with every named case. |
| 1.2 | `migrations/cloud/000103_contacts_optional_phone.{up,down}.sql` | up/down/up on a throwaway DB; down refuses with a null phone; duplicate identity inserts nothing | ran, passed. Throwaway Postgres on :55432: up, down, up OK. A duplicate `(org,channel,id)` and a 2nd id for one channel both gave `INSERT 0 0`. Down with null phones failed with `contacts without a phone exist: reassign or delete them first`, and golang-migrate then marks the version dirty, as it always does. |
| 1.3 | `aggregate/shared/channel_identity.go:24` | `go test ./internal/domain/aggregate/shared -run TestNewChannelIdentity` | ran, passed. "Delete `whatsapp_user_id.go`" did nothing: that file never existed on `origin/main`. |
| 2.1 | `contact_service_test.go` TestContactService_Touch (11 cases); `contact_repository_test.go` Identities_Integration | tests fail on missing field | unverified: the "fails first" step cannot be replayed. All named cases are present. |
| 2.2 | `dto/contact.go:48-85`; `aggregate/contact/contact.go:57,91`; `ports/contact_repository.go:19`; `ports/mocks/mock_ContactRepository.go` | `go build ./internal/domain/...` | ran, passed (`go build ./...`) |
| 2.3 | `contact_repository.go:97-185`; `contact_service.go:32-98` | `go test ./internal/domain/service -run TestContactService_Touch`; `RUN_INTEGRATION_TESTS=true go test ./internal/platform/postgres/repository -run 'TestContactRepository\|TestTenantScopeCheck_'` | ran, passed (integration run against the throwaway DB) |
| 3.1 | `reservation_service_test.go` TestReservationService_Create / CancelByCustomer_Identity / List | fail on missing fields | unverified: the "fails first" step cannot be replayed. All named cases are present. |
| 3.2 | `reservation_service.go:121-135,230-268,355-370`; `reservation.go:202`; `reservation_repository.go:136-140,194`; `dto/reservation.go:64-125` | `go test ./internal/domain/service -run 'TestReservationService_(Create\|CancelByCustomer\|List)'` | ran, passed |
| 3.3 | `reservation_handler.go:29,98-121` | `DB_HOST= make test-acceptance` | ran, passed (all 5 named acceptance tests PASS, plus the "agent cannot confirm" 403) |
| 3.4 | `backend/docs/api/reservations.md`, `docs/examples/curl-examples.md` | documented phoneless create = the request `TestStaffCreatesWithoutPhone` sends | ran, passed. The doc's body `{"name","party_size","starts_at","source":"staff"}` has the same fields as the test's request, and the test returns 201. |
| 4.1 | `tools_customer_reservations_test.go:466-662` | new tests fail first | unverified: the "fails first" step cannot be replayed. One test (`ModelNamedOtherUserID`) passes without checking anything. |
| 4.2 | `tools_customer.go:83-116`; `tools_customer_reservations.go:76,109-136,146-156`; `docs/mcp-server.md:186` | `go test ./internal/platform/mcpserver` | ran, passed |
| 4.3 | `marketing_event_service_test.go` NoPhoneWithContactID | `go test ./internal/domain/service -run 'ReservationEvent\|GuestPhone'`, golden carries no user id | ran, passed. The golden has no user id, and the test asserts `NotContains` for it. |
| 5.1 | `marketing_event_service_test.go` (3 tests); `reservation_service_events_test.go` TestGuestPhoneOmittedWhenEmpty | fail first | unverified: the "fails first" step cannot be replayed |
| 5.2 | `dto/domain_events.go:52,69`; `marketing_event_service.go:22-40,89,105,119-128`; `bootstrap/cloud.go:79` | `go test ./internal/domain/service -run 'ReservationEvent\|GuestPhone'` | ran, passed |
| 6.1 | `frontend/lib/reservations/reservations.test.ts` (2 new tests) | `pnpm test` fails first | unverified: the "fails first" step cannot be replayed. The "renders without a link" case tests `contactLinks`, not the rendered component. |
| 6.2 | `types/reservation.ts`; `CreateReservationModal.tsx:62,114-117`; `ReservationsPageClient.tsx:109,368,384-388,454`; `lib/reservations/reservations.ts:151-168` | `pnpm test`, `tsc --noEmit`, manual check in `pnpm dev` | `pnpm test` and `tsc --noEmit` ran, passed. Manual check unverified: no browser session. |
| 7.1 | design.md §Security "Review result" | the review lists no open confirmed finding | unverified: this was a review, not a command. The result recorded in design.md lists none. The rolling-deploy "Needs validation" item is still open. |
| 7.2 | — | `make test && make lint`; `pnpm test && pnpm lint` | ran, passed: lint (0 issues), changed-package unit tests, frontend tests and lint (0 errors, 73 warnings). The full `make test` was not run; changed packages plus acceptance were. |

## Test integrity
- `reservation_service_test.go:83,99,134`, `reservations_test.go:65,106`: existing expected values now dereference `*ContactPhone`. The values themselves are unchanged. Justified by D5 (`ContactPhone *string`).
- `reservation_service_test.go:558,583,586`, `reservation_service_live_test.go:68`: `CancelByCustomer` now takes `dto.CustomerIdentity{Phone: …}`, with the same inputs and expectations. Justified by D6.
- `tools_customer_reservations_test.go:55-95`: the shared fake backend changed. Its cancel ownership now also matches identity, and its list now filters by `identity_*` itself. Justified by D7, but because the fake does the filtering, MCP tests cannot prove the server filter (one more reason "Listing by an Instagram user id" is rated weak).
- `tools_customer_reservations_test.go:642` `TestGetMyReservations_ModelNamedOtherUserID`: a new test whose assertions are all conditional on success. The call always fails schema validation, so it asserts nothing. Unjustified: it should assert `res.IsError` or `err != nil` and zero GETs.
- `aggregate/shared/channel_identity_test.go`: a new test file under `domain/aggregate/`, which `backend/AGENTS.md` forbids ("No test files under `domain/aggregate/`"). Task 1.1 asked for it, and `origin_test.go` already exists in the same folder on main.
- No deleted tests, no new `t.Skip`/`.only`, and no matcher widened to `mock.Anything` on an existing expectation. One golden file was added (`reservation_confirmed_no_phone.json`); none were regenerated.

## Checks run
The working tree has one uncommitted tracked change, `docs/FACTURACION_ELECTRONICA_DIAN.md` (a doc unrelated to this change). It does not affect these results.
- `go -C backend build ./...` (from repo root): passed
- `make -C backend lint` (from repo root): passed (`0 issues`; `TestTenantScopeCheck_` ok)
- `go -C backend test -count=1` on `aggregate/shared`, `domain/service`, `platform/handler`, `platform/mcpserver`, `postgres/repository`, `bootstrap`, `domain/dto` (from repo root): passed
- `RUN_INTEGRATION_TESTS=true DB_HOST=127.0.0.1 DB_PORT=55432 go -C backend test ./internal/platform/postgres/repository -run 'TestContactRepository|TestTenantScopeCheck_'` (throwaway Postgres, since removed): passed
- migration 000103 up/down/up plus the down-refusal check on the same throwaway Postgres: passed
- `make -C backend test-acceptance DB_HOST=` (from repo root): passed (all packages ok; one existing SKIP, `TestSubscriptionCharges_AManagerCannotManageBilling`, not touched here)
- `pnpm -C frontend lint`: passed (0 errors, 73 warnings)
- `pnpm -C frontend test`: passed (554/554)
- `pnpm -C frontend exec tsc --noEmit`: passed

## Flow from the code
`create_my_reservation` for a WhatsApp guest known only by user id:

```
agent runtime ──headers X-Customer-Channel/X-Customer-User-Id/X-Channel-Id──▶ MCP tool
  tools_customer_reservations.go:76  who := customerIdentity(req)
    tools_customer.go:83-116         user id needs channel; phone refused unless channel∈{"",whatsapp};
                                     NewInternationalPhone; shared.NewChannelIdentity; refuse Empty()
  tools_customer_reservations.go:84  POST /api/reservations {customer_phone?, customer_identity, source:whatsapp, origin}
        │
        ▼
reservation_handler.go:49-63         bind → ReservationService.Create
reservation_service.go:121           Create
  reservation_service.go:251-268     customerIdentity: trim; NewPhone if non-blank; NewChannelIdentity if non-blank
    channel_identity.go:24-37        per-channel regex, ≤140 chars
  reservation_service.go:127-135     source=whatsapp: neither → 400 customer_phone; non-whatsapp identity → 400 customer_identity.channel
  reservation_service.go:148         unitOfWork.Do (one tx)
    reservation_service.go:150       ContactService.Touch{Phone, Identity, Name, Attribution}
      contact_service.go:33-39       neither → Create new contact (no lookup)
      contact_service.go:75-87       find: FindByPhone, else FindByIdentity
        contact_repository.go:171    contact_identities WHERE channel AND external_id (TenantDB) → findOne + loadIdentities
      contact_service.go:41-52       not found → Create; ErrContactAlreadyExists → re-find
        contact_repository.go:97-122 INSERT contact ON CONFLICT DO NOTHING; addIdentity ON CONFLICT DO NOTHING;
                                     identity lost → DELETE that contact → ErrContactAlreadyExists
      contact_service.go:57-65       found by phone & lacks channel & id held by other → drop identity
      contact_service.go:66-70       aggregate.Touch → Update (COALESCE phone, addIdentity skip-on-conflict)
    reservation_service.go:163       NewFromCreateRequest(req, contact.ID, contact.Phone…) (phone "" → nil)
    reservation_service.go:168       reservations.Create
    reservation_service.go:171       events.RecordReservationCreated → marketing_event_service.go:89 unreachableGuest skip+WARN
    reservation_service.go:174       publishCreated (guest_phone omitempty)
        │
        ▼
MCP tool returns view (identity never in JSON: dto/reservation.go:67 `json:"-"`)
```

Differs from design.md:
- D6 says the list `EXISTS` repeats `ci.organization_id = ?` bound to the tenant. The code uses `ci.organization_id = reservations.organization_id` (`reservation_repository.go:137-139`). Since `reservations` is already tenant-scoped, the effect is the same, but it is not the bound parameter the design says.
- D7: when the guest is known only by an identity, the MCP "guard that the query key is non-empty" (`tools_customer_reservations.go:115-117`) is there. It cannot catch an old backend that ignores `identity_*` (see Read #1). design.md already records this as needing validation; it is not fixed.
- D8 adds a logger to a domain service, which conflicts with `backend/AGENTS.md` ("Don't log in the domain layer"). The design chose this explicitly.
- Otherwise the code follows D1–D9. Migration 000103 matches D2 line for line.

## Out of plan
- `frontend/lib/reservations/reservations.ts:158-168`: the new `contactLinks` repeats the `wa.me` building of `whatsappLink`, and `ReservationsPageClient.tsx` no longer imports `whatsappLink`. Minor duplication; D9 names both functions.
- Task 1.3's "delete `whatsapp_user_id.go` and its test" removed nothing: that file was never on `origin/main`, apparently left over from an earlier draft.
- Open items in design.md "Needs validation": (a) the agent API key's roles in production; (b) whether `LAGUNA_API_URL` can reach an older backend during a rolling deploy (MCP identity listing, Read #1); (c) the real TikTok and web id formats; (d) marketing-app always sending `X-Customer-Channel` with a phone. All four are still open, and (b) blocks deploy.
- Deploy dependency: marketing-app `whatsapp-bsuid-contacts` must be live first (proposal and tasks follow-up). This cannot be checked from this repo.
- Every changed file is covered by a task.

## After verification

- Item 6 (`TestGetMyReservations_ModelNamedOtherUserID` asserted nothing) is fixed: it now
  requires the call naming another identity to be refused with zero backend requests, and a plain
  call to look up only the header's identity.
