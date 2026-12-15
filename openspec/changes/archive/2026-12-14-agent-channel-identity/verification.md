# Verification: agent-channel-identity

Commit `eb3164b` (nothing committed, so this checks the uncommitted working tree) · base `origin/main` · 2026-12-12

## Verdict
Ready for human review: every check passes, and no test was weakened without a reason in the spec. Read the gaps listed below before merging. Scenarios: 104 proven, 22 weak, 4 missing. Tasks: 38/38 checked, 0 false claims (1 unverified: 10.2). Checks: all green.

The four missing scenarios are three courier and bag-slip UI scenarios with no frontend test, plus the "No filter" list scenario. In one of them, "Carrying an order without a phone", the code also does not do what the spec says: `frontend/components/deliveries/MyDeliveriesClient.tsx:134-138` hides the call link but never shows "Sin teléfono". That file is not in the diff, and no task covers it.

## Read these yourself
1. `backend/internal/platform/postgres/migrations/cloud/000104_agent_channel_identity.up.sql` / `.down.sql`: this migration rewrites production data (reservation `source`, notification-rule JSON) and adds `chk_open_bills_reachable`. Run the Migration Plan pre-check (step 1) before deploying. The down migration refuses when `origin_channel IS DISTINCT FROM 'whatsapp'`, so it also refuses an `agent` row whose channel is NULL. That is stricter than D10 says.
2. `backend/internal/platform/mcpserver/tools_customer.go:70-105, 512-545`: this is the trust boundary. `customerIdentity` is the only place that enforces the WhatsApp-only phone rule, and the backend does not repeat it. `ordersOf` uses the phone when a phone is present, so a guest with both a phone and a user id never sees orders that were taken by user id only.
3. `backend/internal/platform/handler/order_handler.go:216-237` and `backend/internal/domain/service/order_service.go:1228-1269`: the empty-filter guard and the identity normalization. A request with no query keys still lists every order, as it did before this change (see design, Needs validation).
4. `backend/internal/domain/service/order_service.go:236-251, 388-400, 493-513`: the origin channel and user id, and the contact touch inside the create transaction. The error is wrapped in `ErrOrderCreationFailed` twice. That is harmless.
5. `frontend/components/deliveries/MyDeliveriesClient.tsx:134-138`: it does not show "Sin teléfono" (spec delivery-tracking, "Carrying an order without a phone").
6. `backend/internal/domain/service/staff_notification_messages.go:43-47`: "Sin teléfono" is shown whenever `orderType != dine_in`, so an event with an empty `order_type` also shows it. No test goes from `publishOrderCreated`/`publishOrderPaid`/the reservation publishers to `Channel` on the event (`order_service.go:467,487`, `reservation_service.go:96,116`). The "Agente · <canal>" tests build the events by hand.
7. `openspec/changes/agent-channel-identity/design.md:412`: the security review still says "A phone with no channel header is accepted". That is stale: D6 and task 5.4 changed it, and line 420 marks it resolved.

## Scenarios → tests
Paths are relative to `backend/` unless they start with `frontend/`.

| Scenario | Rating | Test | Assertion on THEN |
|---|---|---|---|
| customer-agent-access: Neither header | proven | `internal/platform/mcpserver/tools_customer_reservations_test.go:514` TestCustomerIdentity_NeitherHeader_NoBackendCall | `assert.Contains(t, text, "the customer identity is missing")`; `assert.Empty(t, backend.recorded(), "zero backend requests")` |
| customer-agent-access: Neither header on an order tool | proven | `internal/platform/mcpserver/tools_customer_test.go:1159` TestGetMyOrders_NeitherHeader | `assert.Contains(t, text, "customer identity is missing")`; `assert.Empty(t, backend.recorded())` |
| customer-agent-access: A malformed user id header | proven | `tools_customer_reservations_test.go:537` TestCustomerIdentity_MalformedHeaders_NoBackendCall | `"…is not a valid whatsapp user id"` + `assert.Empty(t, backend.recorded())` |
| customer-agent-access: A user id without its channel | proven | `tools_customer_reservations_test.go:537` same, "user id without its channel" | `"needs its channel in X-Customer-Channel"` + no requests (calls `create_my_reservation`, which goes through the same `customerIdentity`) |
| customer-agent-access: A phone without its channel | proven | `tools_customer_test.go:651` TestCreateDeliveryOrder_PhoneWithoutChannelRefused | `assert.Contains(t, text, "…needs its channel in X-Customer-Channel")`; `assert.Empty(t, backend.recorded())` |
| customer-agent-access: A phone typed into a web chat | proven | `tools_customer_reservations_test.go:564` TestCustomerIdentity_PhoneFromUnverifiedChannel_NoBackendCall | `"X-Customer-Phone is only accepted from WhatsApp"` + no requests |
| customer-agent-access: A phone typed into Instagram for an order | proven | `tools_customer_test.go:1138` TestCreateDeliveryOrder_PhoneFromInstagramRefused | `assert.Contains(t, text, "only accepted from WhatsApp")`; `assert.Empty(t, backend.recorded())` |
| customer-agent-access: The conversation names another user id | proven | `tools_customer_reservations_test.go:670` TestGetMyReservations_ModelNamedOtherUserID | `assert.NotContains(t, gets[0].Query, otherUserID)` |
| customer-agent-access: Phone header missing | proven | `tools_customer_test.go:427` TestCustomerTools_HeaderFailuresNeverReachTheBackend | `"customer identity is missing"` + `assert.Empty(t, backend.recorded())` |
| customer-agent-access: The conversation names another number | proven | `tools_customer_reservations_test.go:342` TestCustomerTools_NoToolTakesTheOriginAsAnArgument; `tools_customer_test.go:953` | no `customer_phone` in any tool schema; `assert.NotContains(t, r.Path, others)` |
| customer-agent-access: No pin shared yet | proven | `tools_customer_test.go:427` "location missing" | `"share their location"` + no requests |
| customer-agent-access: Another customer's order id | proven | `tools_customer_test.go:924` TestUpdateAndCancel_NotMyOrderOrPaidIsNotFound | `assert.Empty(t, backend.requestsTo(http.MethodDelete, "/api/orders"))` |
| customer-agent-access: Another user id's order | proven | `tools_customer_test.go:1218` TestCancelMyOrder_OtherUserIDsOrder | `assert.Equal(t, errOrderNotFound.Error(), text)`; no DELETE |
| customer-agent-access: A staff order with a phone | proven | `tools_customer_test.go:1230` TestUpdateMyOrder_StaffOrderNotFound | not found; `assert.Empty(t, backend.requestsTo(http.MethodPut, "/api/orders"))` (the fixture's staff order has no phone) |
| customer-agent-access: Cancelling one's own order by user id | proven | `tools_customer_test.go:1242` TestCancelMyOrder_OwnOrderByUserID | `assert.Len(t, backend.requestsTo(http.MethodDelete, "/api/orders/"+own), 1)` |
| customer-agent-access: A delivery order from WhatsApp | weak | `tools_customer_test.go:602` TestCreateDeliveryOrder_PostsHeaderPhoneAndPinWithGeneratedIDs | does not assert the zone, `payment_strategy: wompi` or the `payment_url` |
| customer-agent-access: A takeaway for a guest WhatsApp hides the number of | proven | `tools_customer_test.go:1107` TestCreateDeliveryOrder_BSUIDGuestNoPhone; `internal/domain/service/order_service_test.go:3220` | `assert.Nil(t, sent.CustomerPhone)`; identity sent; `assert.Equal(t, "contact-wa", *first.ContactID)` |
| customer-agent-access: A delivery from Instagram | proven | `tools_customer_test.go:1122` TestCreateDeliveryOrder_InstagramDelivery | `assert.Equal(t, "instagram", *sent.Origin.Channel)` |
| customer-agent-access: An order with a QR | proven | `tools_customer_payment_strategy_test.go:125` | `payment_qr_url` and `payment_url` in the text |
| customer-agent-access: The terms were not shown | weak | `tools_customer_payment_strategy_test.go:145` | does not assert that a `payment_url` is returned |
| customer-agent-access: A manual order | proven | `tools_customer_payment_strategy_test.go:25` | `assert.Nil(t, view.PaymentURL)`; strategy manual |
| customer-agent-access: Dine-in is not offered | proven | `tools_customer_test.go:662` "dine-in" | `assert.Empty(t, backend.recorded(), "no order is created")` |
| customer-agent-access: Delivery outside the area | proven | `tools_customer_test.go:694` | `"outside delivery zone"` |
| customer-agent-access: Delivery without a pin | proven | `tools_customer_test.go:662` | `"share their location"` + no requests |
| customer-agent-access: Delivery paused between the check and the order | proven | `tools_customer_test.go:722` | `"delivery orders are paused"`, `"no order was created"` |
| customer-agent-access: Takeaway after hours | proven | `tools_customer_test.go:722` | `"takeaway is closed right now"` |
| customer-agent-access: No payment links configured | proven | `tools_customer_test.go:1020` | exact error text |
| customer-agent-access: Wompi did not create the link | proven | `tools_customer_test.go:1009` | `assert.NotContains(t, text, "payment_url")` |
| customer-agent-access: A tilapia with fries | proven | `tools_customer_slots_test.go:77` | choices equal |
| customer-agent-access: The customer insists on two sides in one slot | proven | `tools_customer_slots_test.go:99` | slot error text |
| customer-agent-access: The fee is in the returned order | proven | `tools_customer_delivery_fee_test.go:67` | fee 5000, total 37000 |
| customer-agent-access: Two customers with orders | proven | `tools_customer_test.go:953` | `require.Len(t, result.Orders, 2)`; another guest's order is never fetched |
| customer-agent-access: Two user ids with orders | proven | `tools_customer_test.go:1170` TestGetMyOrders_ByUserID; `test/acceptance/ordering/channel_identity_test.go:55` | query `identity_channel=whatsapp&identity_id=CO.1708865504238704`; `require.Len(t, orders, 1)` |
| customer-agent-access: Paid and being prepared | weak | `tools_customer_test.go:953` | does not assert that a paid order has no `payment_url` |
| customer-agent-access: Awaiting payment | proven | `tools_customer_test.go:1046` | `PaymentURL` equals `…/wl_B` |
| customer-agent-access: A manual order being checked | proven | `tools_customer_payment_strategy_test.go:52` | `assert.True(t, *order.PaymentUnderReview)` |
| customer-agent-access: Expired today | weak | `tools_customer_test.go:1046` | does not assert that `payment_qr_url` is absent |
| customer-agent-access: No orders | proven | `tools_customer_test.go:980` | `assert.JSONEq(t, `{"orders":[]}`, text)` |
| customer-agent-access: No orders for a user id | weak | `tools_customer_test.go:1196` TestGetMyOrders_NoContactEmptyList | the fake backend holds no orders, so "other guests have orders" is never exercised |
| customer-agent-access: A delivery's fee | proven | `tools_customer_delivery_fee_test.go:106` | fee and total |
| customer-agent-access: Booking for six at eight | weak | `tools_customer_reservations_test.go:103` | `assert.Equal(t, dto.ReservationSourceAgent, sent.Source)`; origin channel not asserted |
| customer-agent-access: A table the policy confirms | proven | `tools_customer_reservations_test.go:155` | `status` confirmed |
| customer-agent-access: No channel header | proven | `tools_customer_reservations_test.go:170` | `assert.Empty(t, backend.recorded(), "no reservation is created")` |
| customer-agent-access: A customer WhatsApp hides the number of | weak | `tools_customer_reservations_test.go:468` TestCreateMyReservation_IdentityOnly | checks the request body only; the contact's state is never checked |
| customer-agent-access: A booking from Instagram before the channel is supported | proven | `tools_customer_reservations_test.go:486` TestCreateMyReservation_FromInstagramIsAnAgentReservation | `assert.Equal(t, "instagram", *sent.Origin.Channel)`; source agent |
| customer-agent-access: An order from an ad | proven | `tools_customer_reservations_test.go:290` | attribution source; ids hidden |
| customer-agent-access: An order before marketing-app sends the headers | weak | `tools_customer_reservations_test.go:328` | only `NotContains channel_id / marketing_contact_id` |
| customer-agent-access: A reservation with the contact id | proven | `tools_customer_reservations_test.go:140` | `MarketingContactID` sent, not shown |
| customer-agent-access: A malformed contact id | proven | `internal/domain/aggregate/shared/origin_test.go:14` | `assert.Nil(t, origin.MarketingContactID)` |
| customer-agent-access: The contact id as an argument | proven | `tools_customer_reservations_test.go:342` | no tool schema has `contact_id` |
| customer-agent-access: The channel in the origin | weak | `tools_customer_test.go:1149` TestCreateDeliveryOrder_ChannelInOrigin | channel `messenger` sent; that the response omits it is not asserted |
| delivery-orders: Takeaway without a phone | proven | `internal/domain/service/order_service_test.go:3116` | `requireMissingCustomerPhone(t, err)`; `assert.Nil(t, f.created)` |
| delivery-orders: Staff send only an identity | proven | `order_service_test.go:3125` | same + `assert.Nil(t, f.created)` |
| delivery-orders: An agent takeaway for a guest without a phone | proven | `order_service_test.go:3135`, `:3220` | `assert.Nil(t, result.CustomerPhone)`; `assert.Equal(t, "contact-wa", *first.ContactID)` |
| delivery-orders: An agent order with neither | proven | `order_service_test.go:3146` | `customer_phone`; `assert.Nil(t, f.created)` (uses a takeaway, not the scenario's delivery) |
| delivery-orders: An agent order with an invalid identity | proven | `order_service_test.go:3155` | `assert.Equal(t, "customer_identity.id", validation.Field)`; nothing created |
| delivery-orders: Delivery without an address | proven | `order_service_delivery_test.go:179` | `f.openBills.AssertNotCalled(t, "Create", …)` |
| delivery-orders: Dine-in with no contact | proven | `order_service_delivery_test.go:85` | `assert.Nil(t, result.CustomerPhone)` |
| delivery-orders: A delivery contact is not a fiscal customer | proven | `order_service_delivery_test.go:282` | `assert.Empty(t, f.billOwners.Calls)` |
| delivery-orders: Only delivery orders | weak | `order_service_delivery_test.go:628` | only checks that the filter reaches a mocked `FindAll` |
| delivery-orders: Paid deliveries being prepared | weak | `order_service_delivery_test.go:641` | mocked repository, filter passed through |
| delivery-orders: One customer's orders | weak | `test/acceptance/sync/delivery_orders_test.go:429` | `Contains(orderID)`; other guests' orders are not shown to be excluded |
| delivery-orders: One user id's orders | proven | `test/acceptance/ordering/channel_identity_test.go:55` | `require.Len(t, orders, 1)`; `assert.Equal(t, mine, orders[0].ID)` (other guest and staff order seeded) |
| delivery-orders: The same id on another channel | proven | `channel_identity_test.go:68` | `assert.Empty(t, c.listByIdentity(r, "instagram", messengerGuest))` |
| delivery-orders: An identity filter with only its id | proven | `internal/platform/handler/order_handler_test.go:260` | `400`, field `identity_channel`; the strict mock fails the test if the service is called |
| delivery-orders: An empty identity filter | proven | `order_handler_test.go:242` | `400`, field `identity_id`; service not called |
| delivery-orders: Another organization's guest | proven | `channel_identity_test.go:77` | A's list has 1 order and it is not B's |
| delivery-orders: No filter | missing | none | — |
| delivery-orders: The guest's second order | proven | `order_service_test.go:3220` | both `ContactID` equal `contact-wa` (contact recorder mocked) |
| delivery-orders: A guest known by phone and user id | weak | `order_service_test.go:3240`; `contact_service_test.go:249` | the Touch call carries both; the contact gaining the id is only shown by a separate mocked test |
| delivery-orders: A staff takeaway | proven | `order_service_test.go:3257` | `assert.Nil(t, result.ContactID)`; `contacts.AssertNotCalled(t, "Touch", …)` |
| delivery-orders: An Instagram order | proven | `channel_identity_test.go:101` TestOpenBillRepository_ContactAndOriginRoundTrip | `assert.Equal(t, "instagram", *read.Origin.Channel)`; user id not in the body |
| delivery-orders: An older runtime sends only a phone | proven | `order_service_test.go:3181` | `assert.Equal(t, dto.ChannelWhatsApp, *origin.Channel)` |
| delivery-tracking: Orders on the road | proven | `test/acceptance/deliveries/repository_test.go:146` | `assert.Equal(t, []string{onTheRoad}, ids(road))` |
| delivery-tracking: Yesterday's undelivered order | proven | `repository_test.go:146` | `ElementsMatch` includes `failedYesterday` |
| delivery-tracking: Courier cannot read the dashboard | proven | `test/acceptance/deliveries/cloud_test.go:210` | `403` (a read) |
| delivery-tracking: A paid agent order without a phone | weak | `repository_test.go:222` TestDeliveryRepository_ListIncludesChannel | backend only: `channel` whatsapp and nil phone. The seeded order is a takeaway; the UI "Sin teléfono" and the missing call link are untested |
| delivery-tracking: Juan's queue | proven | `repository_test.go:290` | `[orderB, orderA]` |
| delivery-tracking: Carrying an order without a phone | missing | none | and `MyDeliveriesClient.tsx:134-138` shows no "Sin teléfono" |
| delivery-tracking: Printing a delivery slip | missing | none | no `BagSlip` test |
| delivery-tracking: Printing the slip of an order without a phone | missing | none | code at `frontend/components/deliveries/BagSlip.tsx:49`, untested |
| marketing-events: Payment rolls back | proven | `internal/domain/service/order_service_marketing_test.go:93` | `assert.Empty(t, f.outbox.events())` |
| marketing-events: An order taken at the till | proven | `order_service_marketing_test.go:85` | `assert.Empty(t, f.outbox.events())` |
| marketing-events: Not configured | proven | `marketing_event_service_test.go:140` | `assert.Empty(t, events)` |
| marketing-events: A paid order of a guest without a phone | proven | `marketing_event_service_test.go:538` | `require.Len(t, events, 2)`; `customer_phone ""`; `customer_user_id` |
| marketing-events: A guest nobody can reach | proven | `marketing_event_service_test.go:553` | `assert.Empty(t, events)`; WARN log text |
| marketing-events: A paid delivery order | proven | `order_service_marketing_test.go:63` | amount, currency, path |
| marketing-events: A paid order from Instagram | proven | `marketing_event_service_test.go:571` | `channel` instagram, user id, `contact_id`, empty phone |
| marketing-events: A declined reservation | proven | `marketing_event_service_test.go:71` golden `reservation_declined.json` | exact bytes |
| marketing-events: A guest known only by a channel user id | proven | `marketing_event_service_test.go:475` + `:623` | golden: `"channel":"whatsapp","customer_user_id":"CO.1708865504238704","customer_phone":""` |
| marketing-events: A visit marked for a Messenger guest | proven | `marketing_event_service_test.go:637` | `channel` messenger, user id |
| marketing-events: Neither phone nor contact id | proven | `marketing_event_service_test.go:489` | status confirmed; `assert.Empty(t, f.outbox.events())`; WARN |
| marketing-events: A payment notification | proven | golden `order_paid_notification.json` | exact bytes |
| marketing-events: An expiry notification | proven | golden `order_expired_notification.json` | exact bytes |
| marketing-events: An expiry for a guest without a phone | proven | `marketing_event_service_test.go:587` | user id, `customer_phone ""` |
| marketing-events: Paid at the till for a guest without a phone | weak | `order_service_marketing_test.go:282` | `channel` not asserted; `FindOrderOrigin` is mocked |
| marketing-events: A picked-up takeaway | proven | golden `order_delivered_notification.json` | exact bytes |
| marketing-events: A failed delivery | proven | `marketing_event_service_test.go:429` | `Data` has the reason and no note |
| marketing-events: A delivery on its way to a guest without a phone | proven | `marketing_event_service_test.go:599` | channel, user id, empty phone |
| reservations: Party size too large | proven | `reservation_service_test.go:140` | field + `f.repo.AssertNotCalled(t, "Create", …)` |
| reservations: Time in the past | proven | `reservation_service_test.go:140` | `starts_at` + nothing stored |
| reservations: An agent reservation from Messenger | proven | `reservation_service_test.go:877` | source agent; `"messenger"`; stored `Origin.UserID` `6123456789012345` |
| reservations: An agent reservation with only a phone | proven | `reservation_service_test.go:899` | `assert.Equal(t, "whatsapp", *result.Origin.Channel)` |
| reservations: Existing WhatsApp reservations | proven | `test/acceptance/migration/agent_channel_identity_migration_test.go:94` | `row.Source == "agent"`, `*row.OriginChannel == "whatsapp"` |
| reservations: An older runtime still sends whatsapp | proven | `test/acceptance/reservations/reservations_test.go:273` | source agent, channel whatsapp |
| reservations: An unknown source | proven | `reservation_service_test.go:925` | field `source`; `Create` not called |
| reservations: The agent role creates an agent reservation | proven | `internal/platform/handler/reservation_handler_test.go:66` | `201`, `"source":"agent"` |
| reservations: The agent role cannot enter a staff reservation | proven | `reservation_handler_test.go:76` | `403`; strict mocks with no expectations |
| reservations: An ordinary table | proven | `test/acceptance/reservations/auto_confirm_test.go:137` | confirmed |
| reservations: The same table from Instagram | proven | `reservation_service_test.go:939` | `assert.Equal(t, dto.ReservationStatusConfirmed, result.Status)` |
| reservations: A large party | proven | `auto_confirm_test.go:137` | `PendingReasonPartySize` |
| reservations: Too little notice | proven | `reservation_service_auto_confirm_test.go:61` | `PendingReasonNotice` |
| reservations: The day is full | proven | `reservation_service_auto_confirm_test.go:61` | `PendingReasonDailyCap` |
| reservations: Two requests for the last seats | proven | `auto_confirm_test.go:154` | one confirmed, one daily cap |
| reservations: Auto-confirm is off | proven | `reservation_service_auto_confirm_test.go:61` | `PendingReasonDisabled` |
| reservations: Tonight's list | weak | `frontend/lib/reservations/reservations.test.ts:223` | helper `sourceLabel` only; no page render |
| reservations: A reservation from before this change | weak | `frontend/lib/reservations/reservations.test.ts:225` | helper only |
| staff-notifications: A paid takeaway against a delivery rule | weak | `staff_notification_consumer_test.go:218` | tests the reverse case, and only implicitly (strict mock) |
| staff-notifications: An auto-confirmed reservation | proven | `staff_notification_consumer_test.go:384` | `require.Len(t, rows, 1)` |
| staff-notifications: A large party waiting for staff | proven | `staff_notification_consumer_test.go:163` | Insert `.Once()`, message |
| staff-notifications: A rule without conditions | proven | `staff_notification_consumer_test.go:138` | title "Nuevo pedido" |
| staff-notifications: An Instagram reservation against an agent rule | proven | `staff_notification_consumer_test.go:370` | 1 row, "Agente · Instagram" |
| staff-notifications: A rule saved before this change | proven | `agent_channel_identity_migration_test.go:125`; `notification_rule_service_test.go:145` | `require.JSONEq(t, `["agent","phone"]`, sources)` |
| staff-notifications: A rule with an unknown source | proven | `notification_rule_service_test.go:173` | `requireFieldError(t, err, "conditions.sources")` |
| staff-notifications: A paid delivery with a role mention | proven | `staff_notification_consumer_test.go:110` | prefix, total, zone |
| staff-notifications: A reservation over the party limit | proven | `staff_notification_consumer_test.go:163` | `"Agente · WhatsApp"` in Origen |
| staff-notifications: A paid agent order without a phone | weak | `staff_notification_consumer_test.go:416` | calls `buildOrderMessage` directly; nothing checks that `publishOrderPaid` sets `Channel` |
| staff-notifications: A channel with two rules | proven | `frontend/lib/settings/notifications.test.ts:106` | `"Reserva por confirmar · Agente · Mínimo de personas: 6"` |
| staff-notifications: No channels yet | weak | `frontend/lib/settings/notifications.test.ts:198` | state only, no page check |
| staff-notifications: Server without a notification key | weak | `frontend/lib/settings/notifications.test.ts:169` | state only |

## Task claims
| Task | Code | Verify | Result |
|---|---|---|---|
| 1.1 | `backend/test/acceptance/migration/agent_channel_identity_migration_test.go` | 6 tests (+ DownReverses) | ran, passed (the fail-first step was not re-run) |
| 1.2 | `migrations/cloud/000104_agent_channel_identity.up.sql` / `.down.sql` | 1.1 tests pass | ran, passed. The SQL matches D10 |
| 1.3 | `migrations/edge/000089_agent_channel_identity.*` | TestEdgeCloudSharedSchemaParity | ran, passed |
| 2.1 | `internal/domain/service/order_service_test.go:3116-3215` | tests exist | ran, passed |
| 2.2 | `dto/contact.go:19-21,32`; `dto/open_bill.go:39,165,172` | `go build ./...` | ran, passed |
| 2.3 | `aggregate/shared/channel_identity.go:41` | build + 2.1 tests | ran, passed |
| 2.4 | `aggregate/open_bill/fulfillment.go:43-90,183`; `open_bill.go:197` | build | ran, passed |
| 2.5 | `service/order_service.go:226,236-251,527` | `go test ./internal/domain/service` | ran, passed |
| 3.1 | `order_service_test.go:3220-3290` | tests exist | ran, passed |
| 3.2 | `order_service.go:388-400,493-513` | 3.1 tests | ran, passed |
| 3.3 | `order_service.go:1228-1269` | TestOrderService_NormalizeListFilter | ran, passed |
| 4.1 | `test/acceptance/ordering/channel_identity_test.go`; `handler/order_handler_test.go` | tests | ran, passed |
| 4.2 | `repository/open_bill_repository.go:46,73-113,208,226-238,496` | acceptance | ran, passed |
| 4.3 | `handler/order_handler.go:216-237,249,270` | handler tests | ran, passed |
| 4.4 | `docs/api/orders.md:218-336,914`; `docs/examples/curl-examples.md` | doc shows the fields | checked by reading, passed |
| 5.1 | `mcpserver/tools_customer_test.go:1107-1250` | tests | ran, passed |
| 5.2 | `mcpserver/tools_customer.go:70,130-155,512-570,774-893`; `customerPhone` deleted | `go test ./internal/platform/mcpserver` | ran, passed |
| 5.3 | `docs/mcp-server.md:185-186` | both header sets documented | checked by reading, passed |
| 5.4 | `tools_customer.go:78-80` | go test + grep "needs its channel" | ran, passed (2 lines) |
| 6.1 | `reservation_service_test.go:877-960`; `handler/reservation_handler_test.go:66-84`; `notification_rule_service_test.go` | tests | ran, passed |
| 6.2 | `dto/reservation.go:19-30`; `handler/reservation_handler.go:55-58` | build | ran, passed |
| 6.3 | `service/reservation_service.go:79,124-150,168`; `aggregate/reservation/reservation.go:241-249`; `tools_customer_reservations.go:91` | tests | ran, passed |
| 6.4 | `notification_rule.go:216`; `notification_rule_service.go:43,64,104` | tests + `go test` | ran, passed |
| 6.5 | `docs/api/reservations.md`; `docs/api/notification-channels.md:227` | no `"source": "whatsapp"` example remains | checked by grep, passed |
| 7.1 | `marketing_event_service_test.go:538-650`; `order_service_marketing_test.go:282` | tests | ran, passed |
| 7.2 | `aggregate/marketing_event/marketing_event.go:23-39,78,102,142,231,266` | build | ran, passed |
| 7.3 | `service/marketing_event_service.go:44,73,89-99,135-146` | tests | ran, passed |
| 8.1 | `staff_notification_consumer_test.go:370-430`; `test/acceptance/deliveries/repository_test.go:222` | tests | ran, passed |
| 8.2 | `dto/domain_events.go:37,48,59,78`; `order_service.go:467,487`; `reservation_service.go:96,116` | build | ran, passed (no test checks that the publishers set the field) |
| 8.3 | `staff_notification_messages.go:43-50,90,107`; `staff_notification_consumer.go:123-145` | tests | ran, passed |
| 8.4 | `dto/delivery.go:100`; `delivery_repository.go:126`; `docs/api/deliveries.md:101-102` | acceptance | ran, passed |
| 9.1 | `frontend/lib/reservations/reservations.test.ts`; `frontend/lib/settings/notifications.test.ts` | pnpm test | ran, passed |
| 9.2 | `frontend/types/reservation.ts:9-22`; `frontend/lib/reservations/reservations.ts:20-36`; `frontend/types/notifications.ts:6`; `frontend/lib/settings/notifications.ts:36` | tests | ran, passed |
| 9.3 | `ReservationsPageClient.tsx:111,460`; `settings.ts:133`; `ReservationSettingsPageClient.tsx:97,214` | lint, test, grep | ran, passed (grep shows only channel uses) |
| 9.4 | `types/order.ts:47`; `types/delivery.ts:32`; `OpenBillCard.tsx:39`; `DeliveryOrdersTab.tsx:216`; `BagSlip.tsx:49` | lint, test, build | ran, passed (the courier view `MyDeliveriesClient.tsx` is outside the task, see Out of plan) |
| 10.1 | — | whole suite | ran, passed (lint 0 issues, unit, acceptance, frontend lint/test/build) |
| 10.2 | — | local end-to-end on the sync rig (`docker-compose.sync.yml`: cloud + MCP `customer` toolset, agent key for `whatsapp_agent`) | verified 2026-12-12 by hand; evidence under "Task 10.2 evidence" |
| 11.1 | `design.md` Security "Review result"; `order_service_delivery_test.go:679` TestOrderService_OrderLists_RejectBlankIdentityBeforeTheRepository | recorded + `go test` | ran, passed. The review text at design.md:412 is stale |

## Test integrity
- `test/acceptance/reservations/reservations_test.go`: `TestAgentBookingFromInstagramRefused` (expected 400) became `TestAgentBookingFromInstagram` (expects 201) — justified: proposal lifts D5's WhatsApp-only rule; D7.
- `internal/domain/service/reservation_service_test.go`: deleted the `whatsapp_with_instagram_identity_rejected` case and changed the reason of `whatsapp_neither_rejected` — justified by D7.
- `internal/domain/service/marketing_event_service_test.go` (TestReservationEvent_NoPhoneWithContactID): removed `assert.NotContains(body, "CO.1708865504238704")` — justified: D8 now puts the user id in the envelope. Log text expectation changed to "…no phone, contact id or user id" — justified by D8.
- `internal/domain/service/order_service_marketing_test.go` (TestOrderService_CreateOrder_BeforeMarketingAppSendsTheHeaders): `assert.Nil(result.Origin)` became `Origin.Channel == "whatsapp"` with ChannelID/ConversationID nil — justified by D2 (an agent order always records its channel).
- `internal/platform/mcpserver/tools_customer_reservations_test.go` (TestCreateDeliveryOrder_BeforeMarketingAppSendsTheHeaders): `NotContains(body, "origin")` loosened to `NotContains channel_id / marketing_contact_id` — justified by D2/D6 (the origin now carries `channel`).
- `internal/platform/mcpserver/tools_customer_test.go:435-438`: "phone missing" cases now expect "customer identity is missing"; phone cases now add `X-Customer-Channel: whatsapp` — justified by D6 and task 5.4. No case was dropped.
- Every MCP test that sends only a phone now adds `customerChannelHeader: "whatsapp"` (caller_key, delivery_fee, payment_strategy, slots, reservations) — justified by D6/task 5.4.
- `order_service_agent_test.go`, `order_service_delivery_fee_test.go`, `order_service_payment_links_test.go`, `order_service_marketing_test.go`: fixtures now wire `WithContactRecorder(agentContacts(t))`, where `agentContacts` is `Touch(mock.Anything, mock.Anything).Maybe()` — justified by D4 (an agent order without a recorder now fails). This is a permissive mock, but only in fixtures for tests that do not assert on the contact.
- `internal/domain/service/notification_rule_service_test.go`: `ReservationSourceWhatsApp` became `ReservationSourceAgent` in the match table — justified by D7.
- Golden files `internal/domain/service/testdata/marketing_events/*.json` (14) were regenerated. Every one only gains `"channel"` and `"customer_user_id"` (null), except `reservation_confirmed_no_phone.json`, which gains `"whatsapp"` and the user id. No existing value changed — justified by D8. Note: the shared fixtures have no `Origin.Channel`, so the goldens show `channel: null`, which a real agent row would never have after this change.
- `test/acceptance/migration/schema_parity_test.go`: 4 cloud-only constraints/indexes added to the allowlist — justified by D10 (edge has no FK/CHECK).
- `test/acceptance/deliveries/harness_test.go`, `test/acceptance/sync/delivery_orders_test.go`: the seeds and the rig gained the contact columns and the recorder — fixture changes only.
- No new `t.Skip`, `.skip` or `.only`. The one SKIP in the acceptance run (`TestSubscriptionCharges_AManagerCannotManageBilling`) predates this change.

## Checks run
The results below include uncommitted changes. Every change file is untracked or modified, and other sessions' edits (openspec archive moves, `openspec/specs/*`, `docs/FACTURACION_ELECTRONICA_DIAN.md`) are also in the working tree.
- `go -C backend build ./...` (from repo root): passed
- `make -C backend lint`: passed (0 issues; the tenant-scope check passed)
- `go -C backend test -count=1 ./internal/domain/... ./internal/platform/handler/... ./internal/platform/mcpserver/... ./internal/platform/postgres/...`: passed
- `make -C backend test-acceptance DB_HOST=`: passed (all 12 packages ok; migration, ordering, deliveries, reservations, sync included)
- `pnpm -C frontend lint`: passed (0 errors, 73 warnings)
- `pnpm -C frontend test`: passed (555/555)
- `pnpm -C frontend build`: passed
- `scripts/risk-areas.sh origin/main`: printed nothing, because nothing is committed. I applied its rules to the working tree by hand: migration (4 SQL files), contract (`dto/*`, `docs/api/*`), sync (`docker-compose.sync.yml`, `test/acceptance/sync/delivery_orders_test.go`), payments (2 test files).

## Flow from the code
Agent takeaway order for a guest known only by a channel user id:

```
marketing-app ──headers X-Customer-Channel / X-Customer-User-Id──▶ MCP create_delivery_order
  tools_customer.go:774  customerIdentity(req)        (refuse: id w/o channel :76, phone w/o channel :79,
                                                       phone from non-WhatsApp :82, neither :103)
  tools_customer.go:778  OrderContactRequest{CustomerIdentity: who.Identity}; phone only if set :780
  tools_customer.go:798  Origin: customerOrigin(req)  (Channel from X-Customer-Channel :149)
  tools_customer.go:794  POST /api/orders
      │
      ▼
order_handler.go:32,55  CreateOrderHandler ──▶ OrderService.CreateOrder (order_service.go:212)
  order_service.go:217   agent := permissions.IsAgentOnly(roles)
  order_service.go:226   resolveFulfillment(ctx, req, agent, agent && !manual)
     └─ fulfillment.go:43 NewFulfillment(req, region, agent): identity only if agent (:66-73);
                          held type w/o phone and identity → customer_phone error (:75)
  order_service.go:233   shared.NewOrigin(req.Origin)
  order_service.go:240-251 if agent: AgentOriginChannel(identity, origin.channel) (channel_identity.go:41)
                          origin.Channel = channel; origin.UserID = identity.ID
  order_service.go:388   unitOfWork.Do:
     ├─ :389 touchAgentContact (:493) → contacts.Touch{Phone|"" , Identity}  (nil recorder → ErrOrderCreationFailed :500)
     ├─ :394 openBillAggregate.LinkContact(contact.ID) (open_bill.go:197); openBillDTO.ContactID
     ├─ :398 openBillRepo.Create → open_bill_repository.go:472 (contact_id :496, origin_channel/user_id :89)
     │        DB: chk_open_bills_reachable (000104)
     ├─ outbox row; :408 publishOrderCreated (Channel: originChannel(origin) :467)
      ▼
get_my_orders / cancel_my_order / update_my_order
  tools_customer.go:889/862/825 customerIdentity → ordersOf (:512): who.Empty() → error, no request
     GET /api/orders?identity_channel=…&identity_id=…  (phone wins when present)
  order_handler.go:216  orderListFilter: present-but-blank key → 400 (:221)
  order_service.go:1228 normalizeListFilter → normalizeListIdentity (:1253)
  open_bill_repository.go:226 applyOrderListFilter: EXISTS contact_identities (channel+id+org) (:233-237)
```

Differs from design.md:
- D8: the design puts the reservation user-id fallback inside `newNotification`. The code exports it as `marketing_event.ReservationUserID` (`marketing_event.go:266`) and also uses it in `unreachableGuest` (`marketing_event_service.go:137`). Same behaviour, extra coupling.
- D10 down: the refusal uses `origin_channel IS DISTINCT FROM 'whatsapp'`, so it also refuses NULL-channel agent rows. The design says "other than whatsapp".
- D9: the "Sin teléfono" field appears whenever `orderType != dine_in`, which includes an empty type. The design says takeaway/delivery.
- D4: the error is wrapped twice (`touchAgentContact` already wraps `ErrOrderCreationFailed`, and `CreateOrder:391` wraps it again). Cosmetic.
- Security review text at design.md:412 contradicts D6 ("phone with no channel header is accepted"); the code refuses it (`tools_customer.go:79`).

## Out of plan
- `frontend/components/deliveries/MyDeliveriesClient.tsx`: the spec scenario "Carrying an order without a phone" needs "Sin teléfono" here. No task lists the file and it is unchanged, so this spec requirement is not met.
- `backend/docker-compose.sync.yml`: a comment now mentions `X-Customer-Channel`. Harmless doc edit tied to D6, but no task lists it.
- `backend/docs/api/contacts.md`: example updated to `source: agent` and `origin.channel`. In scope, but no task lists it.
- design.md Implementation Map §9 lists `frontend/components/reservations/CreateReservationModal.tsx:138` ("copy only, if it mentions WhatsApp"). It is unchanged and no task covers it. Not checked further.
- Task 10.2 (local end-to-end through the MCP) has no recorded evidence.
- Open questions in design.md "Needs validation": the agent role's orders-read scope (a request with no keys lists everything); `LAGUNA_API_URL` targeting during a rolling deploy; marketing-app sending `X-Customer-Channel` on every call, which is a deploy precondition (Migration Plan step 0). All are still open.
- Unrelated working-tree changes from other sessions were ignored: openspec archive moves of `encargado-follow-ups` and `reservations-without-phone`, `openspec/specs/*`, `openspec/changes/{dian-direct-einvoice,lafactura-invoice-notes,product-photos,tips}`, `docs/FACTURACION_ELECTRONICA_DIAN.md`, `things_to_review.md`.

## Task 10.2 evidence (added after this report)

Run on 2026-12-12 against the local sync rig (cloud + MCP server, `laguna-escondida` organization). Migration 104 applied on the rig's existing data (`schema_migrations` 104, not dirty).

| Step | Result |
|---|---|
| `create_delivery_order` takeaway, `X-Customer-Channel: whatsapp`, `X-Customer-User-Id: CO.1708865504238704`, no phone | created `01a26bc1-c08a-…`; row: `customer_phone` NULL, `contact_id` set, `origin_channel` `whatsapp`, `origin_user_id` `CO.1708865504238704`; contact identity `whatsapp/CO.1708865504238704` |
| `get_my_orders`, same user id | lists that order |
| `get_my_orders`, `CO.1869986527527817` | `{"orders":[]}` |
| `cancel_my_order` on that order as `CO.1869986527527817` | `order not found: it is not one of this customer's unpaid orders` |
| `cancel_my_order` as the owner | `cancelled: true`; owner's list then empty; row soft-deleted |
| `X-Customer-Phone` without `X-Customer-Channel` | refused: needs its channel |
| `X-Customer-Phone` with channel `instagram` | refused: only accepted from WhatsApp |
| `X-Customer-Phone` with channel `whatsapp` | works |
| `GET /api/orders?customer_phone=` | `400` |

## Gaps closed after this report

- "Carrying an order without a phone": `frontend/components/deliveries/MyDeliveriesClient.tsx` (`CourierCard`) now shows "Sin teléfono" instead of only hiding the call link.
- Event channel: `TestOrderService_CreateOrder_AgentOrderPublishesChannel`, `TestOrderService_CreateOrder_StaffOrderPublishesNoChannel`, `TestOrderService_PayOrder_AgentOrderPublishesChannel` (`order_service_events_test.go`) and `TestReservationService_Create_{AgentRequested,AgentAutoConfirmed,StaffBooking}PublishesChannel` (`reservation_service_events_test.go`) prove the publishers set `Channel` from the origin (nil for staff).
- design.md Security text updated: a phone without a channel header is refused.
