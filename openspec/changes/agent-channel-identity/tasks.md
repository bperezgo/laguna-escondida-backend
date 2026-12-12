# Tasks

Run backend commands from `backend/`, frontend commands from `frontend/`. Acceptance tests run with
`DB_HOST= make test-acceptance` (an empty `DB_HOST` makes them start testcontainers).

## 1. Migrations

- [x] 1.1 Write a failing test, copying the setup of `backend/test/acceptance/migration/delivery_orders_migration_test.go`, in a new `backend/test/acceptance/migration/agent_channel_identity_migration_test.go`:
  - `TestAgentChannelIdentityMigration_ReservationsBackfill`: a `whatsapp` reservation becomes `agent` + `whatsapp`, and its contact's WhatsApp id lands in `origin_user_id`;
  - `TestAgentChannelIdentityMigration_RulesRewritten`: `sources ["whatsapp","phone"]` becomes `["agent","phone"]`;
  - `TestAgentChannelIdentityMigration_AgentOrdersGetChannel`: an order with `channel_id` gets `origin_channel` `whatsapp`;
  - `TestAgentChannelIdentityMigration_DownRefusesPhonelessOrders`;
  - `TestAgentChannelIdentityMigration_DownRefusesNonWhatsAppAgentReservations`: an `agent` reservation with `origin_channel` `instagram` makes the down fail;
  - `TestAgentChannelIdentityMigration_ReachableConstraint`: after up, inserting a takeaway with NULL phone and NULL `contact_id` fails on `chk_open_bills_reachable`.

  Verify: `DB_HOST= make test-acceptance` fails on the missing columns.
- [x] 1.2 Create `backend/internal/platform/postgres/migrations/cloud/000104_agent_channel_identity.up.sql` and `.down.sql` with exactly the SQL of design D10 (columns, index, `chk_open_bills_reachable`, reservation backfill and source `CHECK`, notification-rule rewrite; the down refuses with the two D10 messages, then reverses). Verify: the 1.1 tests pass with `DB_HOST= make test-acceptance`.
- [x] 1.3 Create `backend/internal/platform/postgres/migrations/edge/000089_agent_channel_identity.up.sql` and `.down.sql` (three nullable columns, no FK, no CHECK; down drops them), copying the header style of `edge/000087_add_marketing_contact_id.up.sql`. Verify: `backend/test/acceptance/migration/schema_parity_test.go` passes with `DB_HOST= make test-acceptance` (the box's `open_bills` has every column the shared model writes).

## 2. Domain: fulfillment, identity and origin channel

- [x] 2.1 Write failing tests in `backend/internal/domain/service/order_service_test.go`:
  - `TestOrderService_CreateOrder_StaffTakeawayWithoutPhone` (validation error `customer_phone`);
  - `TestOrderService_CreateOrder_StaffSendsOnlyIdentity` (validation error `customer_phone`);
  - `TestOrderService_CreateOrder_AgentTakeawayWithIdentityNoPhone` (created, phone nil);
  - `TestOrderService_CreateOrder_AgentWithNeither` (`customer_phone`);
  - `TestOrderService_CreateOrder_AgentInvalidIdentity` (`customer_identity.id`);
  - `TestOrderService_CreateOrder_OriginChannelFromIdentity` (`instagram`);
  - `TestOrderService_CreateOrder_OriginChannelDefaultsToWhatsApp` (phone only);
  - `TestOrderService_CreateOrder_StaffOrderHasNoChannel`;
  - `TestOrderService_CreateOrder_UnknownOriginChannel` (`origin.channel`).

  Verify: `go test ./internal/domain/service -run 'TestOrderService_CreateOrder_(Staff|Agent|Origin|Unknown)'` fails to compile on the missing `CustomerIdentity` field.
- [x] 2.2 Add to `backend/internal/domain/dto/contact.go`: `Origin.Channel *string \`json:"channel,omitempty"\``, `Origin.UserID *string \`json:"-"\`` and `OriginRequest.Channel *string \`json:"channel,omitempty"\``. Add to `backend/internal/domain/dto/open_bill.go`: `OrderContactRequest.CustomerIdentity *ChannelIdentity \`json:"customer_identity,omitempty"\``, `OrderFulfillment.ContactID *string \`json:"contact_id,omitempty"\`` and `OrderListFilter.Identity *ChannelIdentity`. Verify: `go build ./...` passes.
- [x] 2.3 Add `AgentOriginChannel(identity *dto.ChannelIdentity, requested *string) (string, error)` to `backend/internal/domain/aggregate/shared/channel_identity.go` with exactly the three rules and the error of design D2. Verify: `go build ./...` passes; it is exercised by the 2.1 origin tests.
- [x] 2.4 In `backend/internal/domain/aggregate/open_bill/fulfillment.go`:
  - change `NewFulfillment` to `NewFulfillment(req dto.OrderContactRequest, homeRegion string, agent bool)` with the D3 rules;
  - add the unexported `customerIdentity` and `contactID` fields, and `CustomerIdentity()`;
  - make `WithOrigin` count `Channel` and `UserID` as non-empty (design D2);
  - carry `ContactID` in `ToDTO` and `RestoreFulfillment`.

  Add `func (a *Aggregate) LinkContact(contactID string)` to `backend/internal/domain/aggregate/open_bill/open_bill.go`. Verify: `go build ./...` passes.
- [x] 2.5 In `backend/internal/domain/service/order_service.go`, change `resolveFulfillment` (`:490`) to `resolveFulfillment(ctx, req, agentCaller, needsPaymentLinks bool)`, and call it from `CreateOrder` (`:226`) with `agent` and `agent && !manual`. After `shared.NewOrigin` (`:233`), for agent-only callers, set `origin.Channel` from `AgentOriginChannel(fulfillment.CustomerIdentity(), req.Origin.Channel)` and `origin.UserID` from the identity's id. For other callers, set neither. Verify: the 2.1 tests pass, and `go test ./internal/domain/service` passes.

## 3. Domain: contact link and list filter

- [x] 3.1 Write failing tests in `backend/internal/domain/service/order_service_test.go`:
  - `TestOrderService_CreateOrder_SecondOrderSameContact` (both orders get the contact id the mock `ContactRecorder` returns for `CO.1708865504238704`);
  - `TestOrderService_CreateOrder_PhoneAndIdentityTouchedTogether` (the `Touch` call carries the phone and the identity);
  - `TestOrderService_CreateOrder_StaffTakeawayNotLinked` (`Touch` never called, `ContactID` nil);
  - `TestOrderService_CreateOrder_TouchFailureRollsBack` (no order persisted);
  - `TestOrderService_CreateOrder_AgentIdentityWithoutRecorder` (service built without `WithContactRecorder`, agent takeaway with only an identity → error wrapping `ErrOrderCreationFailed`, `openBillRepo.Create` never called);
  - `TestOrderService_NormalizeListFilter` (table: only `identity_id` → `identity_channel`; bad id → `identity_id`; phone plus identity → identity dropped; valid identity kept).

  Verify: `go test ./internal/domain/service -run 'TestOrderService_(CreateOrder_(Second|PhoneAnd|StaffTakeaway|Touch)|NormalizeListFilter)'` fails on assertions.
- [x] 3.2 In `order_service.go`:
  - `touchAgentContact` (`:464`) returns `(*dto.Contact, error)`, runs for agent-only callers whose order has a phone or an identity, and touches with `Phone` (or `""`), `Identity`, name and attribution. When the touch is needed and `s.contacts == nil`, it returns `fmt.Errorf("%w: no contact recorder for an agent order", orderError.ErrOrderCreationFailed)` (design D4).
  - In `CreateOrder` (`:380-392`), call it first inside `unitOfWork.Do`, then `openBillAggregate.LinkContact(contact.ID)` and set `openBillDTO.ContactID`, then `openBillRepo.Create`.

  Verify: the 3.1 create tests pass.
- [x] 3.3 In `order_service.go`, extend `normalizeListFilter` (`:1191`) with the D5 rules and errors (`identity_channel and identity_id go together`, the field names `identity_channel` / `identity_id`, phone wins). Verify: `TestOrderService_NormalizeListFilter` passes and `go test ./internal/domain/service` passes.

## 4. Platform: order repository, handler and API doc

- [x] 4.1 Write failing tests:
  - Acceptance tests in a new `backend/test/acceptance/ordering/channel_identity_test.go`, using that package's `harness_test.go`:
    - `TestOpenBillRepository_ListByIdentity` (only `CO.1708865504238704`'s orders, not `CO.1869986527527817`'s nor a staff takeaway's);
    - `TestOpenBillRepository_ListByIdentity_OtherChannel` (`instagram` + a Messenger id returns nothing);
    - `TestOpenBillRepository_ListByIdentity_OtherOrganization` (A's list excludes B's order for the same id);
    - `TestOpenBillRepository_ReachableConstraint` (inserting a takeaway with NULL phone and NULL contact fails on `chk_open_bills_reachable`);
    - `TestOpenBillRepository_ContactAndOriginRoundTrip` (`contact_id`, `origin_channel`, `origin_user_id` written and read back; `origin.channel` in the DTO).
  - Handler tests in `backend/internal/platform/handler/order_handler_test.go`:
    - `TestOrderHandler_List_BlankFilter` (table: `customer_phone=`, `identity_channel=whatsapp&identity_id=`, `identity_id=` → `400`, service not called);
    - `TestOrderHandler_List_IdentityWithoutChannel` (`400` naming `identity_channel`);
    - `TestOrderHandler_ListClosed_BlankFilter` (`GET` on the closed list with `customer_phone=` → `400`, service not called).

  Verify: they fail (missing columns or filter; handler returns `200`).
- [x] 4.2 In `backend/internal/platform/postgres/repository/open_bill_repository.go`:
  - add `ContactID *string \`gorm:"column:contact_id;type:uuid"\`` to `openBillModel` (`:36-50`);
  - add `OriginChannel` (`origin_channel`) and `OriginUserID` (`origin_user_id`) to `OriginColumns` (`:69-78`), mapped in `newOriginColumns` and `toDTO`, with `toDTO` counting them as non-empty;
  - write `ContactID` in the create mapping (`:471-477`) and read it in `toFulfillment` (`:182-197`);
  - add the D5 `EXISTS` to `applyOrderListFilter` (`:211-219`).

  Verify: the 4.1 acceptance tests pass with `DB_HOST= make test-acceptance`.
- [x] 4.3 In `backend/internal/platform/handler/order_handler.go`:
  - change `orderListFilter` (`:214`) to `orderListFilter(c *gin.Context) (dto.OrderListFilter, error)`, using `c.GetQuery` for `order_type`, `customer_phone`, `identity_channel` and `identity_id`;
  - return `ValidationError{Field:<key>, Reason:"must not be empty"}` for a present blank key, and build `Identity` when both identity keys are present;
  - in both list handlers, respond `400` through the existing validation-error path before calling the service.

  Verify: the 4.1 handler tests pass.
- [x] 4.4 Update `backend/docs/api/orders.md`:
  - `customer_identity` on create, with who needs a phone;
  - `identity_channel`/`identity_id` list filters;
  - `400` for blank filters;
  - `contact_id` and `origin.channel` in responses.

  Add an agent order with `customer_identity` to `backend/docs/examples/curl-examples.md`. Verify: both files show the new fields with a realistic JSON request and response.

## 5. MCP order tools and doc

- [x] 5.1 Write failing tests in `backend/internal/platform/mcpserver/tools_customer_test.go`:
  - `TestCreateDeliveryOrder_BSUIDGuestNoPhone` (the body has `customer_identity` whatsapp `CO.1708865504238704`, no `customer_phone`, and `origin.channel` `whatsapp`);
  - `TestCreateDeliveryOrder_InstagramDelivery` (`origin.channel` `instagram`);
  - `TestCreateDeliveryOrder_PhoneFromInstagramRefused` (error "only accepted from WhatsApp", no backend call);
  - `TestCreateDeliveryOrder_ChannelInOrigin` (messenger);
  - `TestGetMyOrders_NeitherHeader` (identity-missing error, no backend call);
  - `TestGetMyOrders_ByUserID` (query carries `identity_channel=whatsapp&identity_id=CO.1708865504238704` and no `customer_phone`);
  - `TestGetMyOrders_NoContactEmptyList`;
  - `TestCancelMyOrder_OtherUserIDsOrder` ("order not found", no DELETE);
  - `TestUpdateMyOrder_StaffOrderNotFound`;
  - `TestCancelMyOrder_OwnOrderByUserID` (DELETE sent).

  Verify: `go test ./internal/platform/mcpserver -run 'Test(CreateDeliveryOrder|GetMyOrders|CancelMyOrder|UpdateMyOrder)_'` fails on assertions.
- [x] 5.2 In `backend/internal/platform/mcpserver/tools_customer.go`:
  - replace `ordersOfPhone` (`:523`) with `ordersOf(ctx, path string, who dto.CustomerIdentity)`, which refuses `who.Empty()` before any request and queries by phone, else by `identity_channel` and `identity_id`;
  - change `ownsUnpaidOrder` (`:536`) and `myOrders` (`:561`) to take `who`;
  - use `customerIdentity(req)` in `create_delivery_order` (`:776`, setting `CustomerPhone` only when non-empty, and `CustomerIdentity`), `update_my_order` (`:824`), `cancel_my_order` (`:861`) and `get_my_orders` (`:888`);
  - set `Channel` from `X-Customer-Channel` in `customerOrigin` (`:140-165`), counted as non-empty;
  - delete `customerPhone` (`:69-80`).

  Verify: the 5.1 tests pass and `go test ./internal/platform/mcpserver` passes.
- [x] 5.3 Update `backend/docs/mcp-server.md`: the order tools take the guest from `X-Customer-Phone`, or from `X-Customer-Channel` with `X-Customer-User-Id`, with the WhatsApp-only phone rule. Verify: the doc lists both header sets for `create_delivery_order`, `update_my_order`, `cancel_my_order` and `get_my_orders`.

- [x] 5.4 Enforce "phone needs its channel" (design D6):
  - Write failing tests in `backend/internal/platform/mcpserver/tools_customer_test.go`: `TestCreateDeliveryOrder_PhoneWithoutChannelRefused` (the error names `X-Customer-Channel`, no backend call), and the same for `get_my_reservations` in `tools_customer_reservations_test.go`.
  - In `customerIdentity` (`tools_customer.go`), refuse a non-empty `X-Customer-Phone` with an empty `X-Customer-Channel`, before any request.
  - Add `X-Customer-Channel: whatsapp` to every existing MCP test that sends only a phone.
  - Update `backend/docs/mcp-server.md`: the phone needs `X-Customer-Channel` `whatsapp`.

  Verify: `go test ./internal/platform/mcpserver` passes, and `grep -n "needs its channel" backend/internal/platform/mcpserver/tools_customer.go` shows both the user-id and the phone rule.

## 6. Reservation source `agent` and notification rules

Run after §5: 6.3 uses the `customerOrigin` change from 5.2.

- [x] 6.1 Write failing tests:
  - In `backend/internal/domain/service/reservation_service_test.go`:
    - `TestReservationService_Create_AgentFromMessenger` (`source` `agent`, `origin.channel` `messenger`, and the repository receives `Origin.UserID` `6123456789012345`);
    - `TestReservationService_Create_AgentPhoneOnlyDefaultsWhatsApp`;
    - `TestReservationService_Create_LegacyWhatsAppSource` (stored `agent` + `whatsapp`);
    - `TestReservationService_Create_UnknownSource` (`instagram` → `source` error);
    - `TestReservationService_Create_AgentFromInstagramAutoConfirmed` (same policy outcome as WhatsApp);
    - `TestReservationService_Create_AgentNeedsIdentity`.
  - In a new `backend/internal/platform/handler/reservation_handler_test.go`, using the gin test setup of `backend/internal/platform/handler/order_handler_test.go`:
    - `TestReservationHandler_Create_AgentRoleCreatesAgent` (`reservations:create` only → `201`);
    - `TestReservationHandler_Create_AgentRoleCannotEnterPhone` (`403`);
    - `TestReservationHandler_Create_LegacyWhatsAppNeedsCreatePermission`.
  - In `backend/internal/domain/service/notification_rule_service_test.go`:
    - `TestNotificationRuleService_Save_SourcesAgent`;
    - `TestNotificationRuleService_Save_LegacyWhatsAppNormalized` (reads back `agent`);
    - `TestNotificationRuleService_Save_UnknownSource` (`instagram` → validation error).
  - In `backend/internal/platform/mcpserver/tools_customer_reservations_test.go`, update the test for "A booking from Instagram before the channel is supported" so it expects success with `source` `agent`, and assert `source` `agent` in the booking-for-six test.

  Verify: these fail on the missing `ReservationSourceAgent`.
- [x] 6.2 In `backend/internal/domain/dto/reservation.go:16-21`, add `ReservationSourceAgent = "agent"`, rename `ReservationSourceWhatsApp` to `ReservationSourceLegacyWhatsApp`, and add `func NormalizeReservationSource(s ReservationSource) ReservationSource`, which maps `whatsapp` → `agent` and returns any other value unchanged (no legacy flag; design D7). Normalize `req.Source` first in `backend/internal/platform/handler/reservation_handler.go:56`, and check `reservations:create` for `agent`. Verify: `go build ./...` passes.
- [x] 6.3 Apply D7:
  - In `backend/internal/domain/service/reservation_service.go`:
    - `:79` and `:157`: `agent`;
    - `:127-136`: an agent reservation needs a non-empty `who`, with the D7 error, and the WhatsApp-only rule is deleted;
    - set the origin channel and user id with `AgentOriginChannel`, as in 2.5.
  - `backend/internal/domain/aggregate/reservation/reservation.go:241`: `agent`, with the D7 reason.
  - `backend/internal/platform/mcpserver/tools_customer_reservations.go:91`: `ReservationSourceAgent`, and the request's origin `Channel` from `customerOrigin`.

  Verify: the 6.1 reservation, handler and MCP tests pass.
- [x] 6.4 In `backend/internal/domain/aggregate/notification_rule/notification_rule.go:216`, accept `agent`. In `backend/internal/domain/service/notification_rule_service.go`, in the create and update methods, map each entry of `Conditions.Sources` through `dto.NormalizeReservationSource` before the aggregate validates it. Verify: the three 6.1 notification-rule tests pass, and `go test ./...` passes.
- [x] 6.5 Update `backend/docs/api/reservations.md` (`source` `agent`, the `whatsapp` alias for one release, `origin.channel`) and `backend/docs/api/notification-channels.md` (`sources` `agent`). Verify: no `"source": "whatsapp"` example remains except the alias note.

## 7. Marketing event envelope

- [x] 7.1 Write failing tests in `backend/internal/domain/service/marketing_event_service_test.go`:
  - `TestMarketingEventService_RecordOrder_PaidWithoutPhone` (both bodies recorded, `customer_phone` `""`, `customer_user_id` `CO.1708865504238704`);
  - `TestMarketingEventService_RecordOrder_Unreachable` (no event, warning logged);
  - `TestMarketingEventService_RecordOrder_InstagramEnvelope` (`channel` `instagram`, `customer_user_id`, `contact_id`);
  - `TestMarketingEventService_RecordOrder_ExpiredWithoutPhone`;
  - `TestMarketingEventService_RecordDelivery_OutForDeliveryWithoutPhone`;
  - `TestMarketingEventService_RecordReservation_UserIDOnly` (`channel` `whatsapp`, `customer_user_id`, `customer_phone` `""`);
  - `TestMarketingEventService_RecordReservation_VisitedMessenger`;
  - `TestMarketingEventService_RecordReservation_UserIDFromContactIdentities` (origin user id nil, falls back to the contact's identity);
  - `TestMarketingPaymentSyncApplier_PaidAtTillWithoutPhone` in `backend/internal/domain/service/order_service_marketing_test.go`.

  Verify: they fail on assertions (no event recorded, or missing fields).
- [x] 7.2 In `backend/internal/domain/aggregate/marketing_event/marketing_event.go`:
  - add `Channel *string \`json:"channel"\`` and `CustomerUserID *string \`json:"customer_user_id"\`` after `ContactID` in `orderBody` and `notificationBody` (`:15-37`);
  - fill them from the origin. For reservations, in `newNotification` (`:204-230`), use `r.Origin.UserID`, else the `ID` of the `r.ContactIdentities` entry whose `Channel` equals `*r.Origin.Channel`, else `nil` (design D8);
  - guard only on `Origin == nil || Origin.ChannelID == nil` (`:74, :96, :134`), with `customer_phone` from `guestPhoneDigits`.

  Verify: `go build ./...` passes.
- [x] 7.3 In `backend/internal/domain/service/marketing_event_service.go`:
  - add `reachable(phone *string, origin *dto.Origin) bool` and use it in `RecordOrder` (`:44`) and `RecordDelivery` (`:73`) with the D8 warning;
  - add `Origin.UserID` to `unreachableGuest` (`:121`);
  - `:131`: `ReservationSourceAgent`.

  Verify: the 7.1 tests pass and `go test ./internal/domain/service` passes.

## 8. Staff notifications and delivery list

- [x] 8.1 Write failing tests:
  - In `backend/internal/domain/service/staff_notification_consumer_test.go`:
    - `TestStaffNotificationConsumer_InstagramReservationMatchesAgentRule`;
    - `TestStaffNotificationConsumer_LegacyRuleMatchesMessengerReservation` (rule stored with `agent` after migration);
    - `TestStaffNotificationConsumer_AutoConfirmedAgentReservation` (`confirmed_by` `auto`);
    - `TestStaffNotificationMessages_AgentReservationLabel` ("Agente · WhatsApp");
    - `TestStaffNotificationMessages_PaidAgentOrderWithoutPhone` ("Sin teléfono" and "Agente · Instagram").
  - In `backend/test/acceptance/deliveries/repository_test.go`:
    - `TestDeliveryRepository_ListIncludesChannel` (a phoneless agent delivery lists with `channel` `whatsapp` and a nil phone).

  Verify: they fail on assertions or missing fields.
- [x] 8.2 Add `Channel *string \`json:"channel,omitempty"\`` to `OrderCreated`, `OrderPaid`, `ReservationRequested` and `ReservationConfirmed` in `backend/internal/domain/dto/domain_events.go:30-75`. Set it from the origin in `publishOrderCreated` / `publishOrderPaid` (`order_service.go:430-460`) and in the reservation publishers in `reservation_service.go`. Verify: `go build ./...` passes.
- [x] 8.3 In `backend/internal/domain/service/staff_notification_messages.go`:
  - add `channel *string` to `staffOrderFacts` and `staffReservationFacts`;
  - add `channelLabel` and the `sourceLabel(source, channel)` of D9;
  - in `buildOrderMessage`, add the "Origen" field and "Sin teléfono" for a takeaway/delivery order with no phone.

  Pass `e.Channel` in `backend/internal/domain/service/staff_notification_consumer.go:123, 133` and in the reservation cases. Verify: the 8.1 consumer and message tests pass.
- [x] 8.4 Add `Channel *string \`json:"channel,omitempty"\`` to `dto.DeliveryOrder` (`backend/internal/domain/dto/delivery.go:95-102`), mapped from `fulfillment.Origin.Channel` at `backend/internal/platform/postgres/repository/delivery_repository.go:112`. Document `channel` and a possibly absent `customer_phone` in `backend/docs/api/deliveries.md`. Verify: `TestDeliveryRepository_ListIncludesChannel` passes with `DB_HOST= make test-acceptance`.

## 9. Frontend

- [x] 9.1 Write failing tests:
  - `frontend/lib/reservations/reservations.test.ts`: `sourceLabel` gives "Agente · Instagram" for `agent` + `instagram`, "Agente · WhatsApp" for `agent` with no channel, and "Teléfono" for `phone`.
  - `frontend/lib/settings/notifications.test.ts`: the rule summary "Reserva por confirmar · Agente · Mínimo de personas: 6".

  Verify: `pnpm test` fails on the missing `sourceLabel` and the old label.
- [x] 9.2 Types and labels:
  - In `frontend/types/reservation.ts:9, 19-23`: `ReservationSource` = `"agent" | "phone" | "walk_in" | "staff"`, the `Channel` type, and `ReservationOrigin.channel?: Channel`.
  - In `frontend/lib/reservations/reservations.ts:18-23`: `SOURCE_LABEL.agent = "Agente"`, `CHANNEL_LABEL`, and `sourceLabel(r: Reservation)`.
  - In `frontend/types/notifications.ts:6` and `frontend/lib/settings/notifications.ts:36`: `agent` "Agente".

  Verify: the 9.1 tests pass.
- [x] 9.3 Reservation pages:
  - In `frontend/components/reservations/ReservationsPageClient.tsx`: use `sourceLabel(reservation)` at `:455`; the subtitle at `:490` says "Las reservas del día, las que llegan por el agente y lo que pasó con cada una."; at `:708-721`, `source === "agent"` with the text `El cliente recibe un mensaje por ${CHANNEL_LABEL[channel ?? "whatsapp"]}.`.
  - Change "reservas de WhatsApp" to "reservas del agente" in `frontend/lib/reservations/settings.ts:133` and `frontend/components/reservations/ReservationSettingsPageClient.tsx:97, 214`.

  Verify: `pnpm lint` and `pnpm test` pass, and `grep -rn '"whatsapp"' frontend/components/reservations frontend/lib/reservations` shows only channel uses.
- [x] 9.4 Orders and deliveries:
  - Add `origin?: { channel?: Channel }` to the order type in `frontend/types/order.ts` and `channel?: Channel` to `frontend/types/delivery.ts:30`.
  - Show "Sin teléfono" for a takeaway/delivery order with no phone in `frontend/components/orders/OpenBillCard.tsx:37`, `frontend/components/deliveries/DeliveryOrdersTab.tsx:200` (no `tel:` link) and `frontend/components/deliveries/BagSlip.tsx:49`.
  - Show the channel label next to the customer in `DeliveryOrdersTab.tsx`.

  Verify: `pnpm lint`, `pnpm test` and `pnpm build` pass.

## 10. Integration check

- [x] 10.1 Run the whole suite. Verify: from `backend/`, `make lint` exits 0, `go test ./...` passes and `DB_HOST= make test-acceptance` passes. From `frontend/`, `pnpm lint && pnpm test && pnpm build` pass.
- [x] 10.2 Drive one agent order end to end against a local cloud (`make run`) with the MCP server: `create_delivery_order` (takeaway) with headers `X-Customer-Channel: whatsapp` and `X-Customer-User-Id: CO.1708865504238704` and no phone, then `get_my_orders`, then `cancel_my_order`. Verify: the order is created with no phone, listed, and cancelled. With `X-Customer-User-Id: CO.1869986527527817`, `get_my_orders` returns an empty list.

## 11. Security review

- [x] 11.1 Run the `security-audit` skill in guidance mode (focused review) over this change's diff against design.md's Security section: the empty-filter fall-through, identity from headers only, the WhatsApp-only phone, cross-channel and cross-org matching, staff vs agent identity, and `origin.UserID` never in a response. Fix confirmed findings with a regression test, and record needs-validation items under design.md's "Needs validation". Verify: the review result is recorded in design.md's Security section and `go test ./...` passes.

## Workflow follow-up

- Before deploy: run the pre-check query and confirm the marketing-app envelope (design Migration Plan steps 1–2).
- One cloud release after this ships: remove the `whatsapp` source alias (`NormalizeReservationSource` and rule normalization), as a separate change.
- Archive the change after review.
