# Design

## Context

See proposal.md for the motivation. The current shape:

- **Orders require a phone in three places.**
  - The MCP order tools call `customerPhone(req)` (`backend/internal/platform/mcpserver/tools_customer.go:69`), which fails without `X-Customer-Phone`. It is used at `:776` (create), `:824` (update), `:861` (cancel) and `:888` (list).
  - `open_bill.NewFulfillment` (`backend/internal/domain/aggregate/open_bill/fulfillment.go:55-64`) refuses a `takeaway`/`delivery` order without a phone.
  - Ownership: `ordersOfPhone` (`tools_customer.go:523`) lists `GET /api/orders?customer_phone=…`. The handler reads the filter with `c.Query` (`backend/internal/platform/handler/order_handler.go:214-219`), so an absent and an empty value look the same. The repository skips an empty filter (`backend/internal/platform/postgres/repository/open_bill_repository.go:211-219`), so an empty phone lists every order.
- **Contacts.** The agent touches a contact only when there is a phone (`order_service.go:464-477`), after the order is created (`:386`). Orders store no contact. `contact_identities` and `ContactService.Touch` with an identity already exist (`reservations-without-phone`, cloud 000103).
- **Origin.** `OriginColumns` (`open_bill_repository.go:67-105`) is shared by `open_bills` and `reservations` (`reservation_repository.go:39, 74`). It has `channel_id`, `conversation_id`, `marketing_contact_id` and attribution. It holds no messaging channel name and no user id.
- **Events.** Every order and delivery event is skipped without a phone: `marketing_event_service.go:44, 73` and `marketing_event.go:74, 96, 134`. Reservation events already go out with `contact_id` and an empty phone (`unreachableGuest`, `marketing_event_service.go:121`).
- **Reservation `source` `whatsapp`** is read in 9 places: `reservation_handler.go:56`, `reservation_service.go:79, 127, 157`, `reservation.go:241`, `marketing_event_service.go:131`, `notification_rule.go:216`, `staff_notification_messages.go:85`, and `tools_customer_reservations.go:91` (sets it). The DB `CHECK` is inline at `cloud/000076:32`, so Postgres named it `reservations_source_check`.
- **Edge.** `open_bills` exists on the box. Its model is the same `openBillModel`, so every new model column needs an edge column. The `open_bill` sync payload carries no contact or origin field (`dto/sync.go:313`). The cloud applier updates only lifecycle columns (`open_bill_sync_applier.go:93`).
- **Feedback** was removed from the POS by `encargado-follow-ups` (#111). Only the envelope matters here.
- Latest migrations: cloud `000103`, edge `000088`.

## Goals / Non-Goals

**Goals:**
- An agent order never needs a phone. A staff order behaves exactly as today.
- No customer-scoped lookup of orders can match an empty identity, or fall through to an unfiltered list.
- Every event for an agent order or reservation carries the channel and the user id, and none is skipped for a missing phone.
- The box needs only additive nullable columns, and sync is unchanged.

**Non-Goals:**
- Backfilling `contact_id` on existing orders. Old unpaid orders are still found by phone, and they expire within the payment window.
- Making `X-Customer-Channel` mandatory. Without it, the runtime is read as today's WhatsApp-only runtime.
- Removing the `whatsapp` source alias. That is a follow-up once the agent sidecar sends `agent` (see Migration Plan).

## Decisions

### D1. Store the channel and the user id in the origin; store the contact link on the order

**Columns.**
- `OriginColumns` gains `OriginChannel *string` (`origin_channel`, `VARCHAR(16)`) and `OriginUserID *string` (`origin_user_id`, `VARCHAR(140)`). Both `open_bills` and `reservations` get them.
- `openBillModel` gains `ContactID *string` (`contact_id`, `UUID`).

**Why both.**
- The origin is "what marketing-app sent", immutable from creation. Every event path already carries `Origin`: payment, expiry, Wompi webhook, delivery, the edge-sync applier through `FindOrderOrigin`. So the envelope gets the channel and user id with no new lookups.
- `contact_id` is what ownership needs. A guest's contact may hold a phone and several user ids, and it is the same model reservations use.

**DTO.** `dto.Origin` gains `Channel *string \`json:"channel,omitempty"\`` and `UserID *string \`json:"-"\``. The user id never reaches an API response.

**Rejected alternatives:**
- Look up the contact's identity at event time: one extra query in five event paths. It also fails for a contact holding ids on several channels.
- Ownership by `origin_user_id` with no `contact_id`: it would not find an order taken with a phone for a guest who later writes without one, and it diverges from reservations.

### D2. Origin channel and user id are derived on the server

New `shared.AgentOriginChannel(identity *dto.ChannelIdentity, requested *string) (string, error)` in `backend/internal/domain/aggregate/shared/channel_identity.go`. It returns:
1. the identity's channel, when there is an identity;
2. otherwise `*requested`, when it is one of the five channels. Any other value fails with `ValidationError{Field:"origin.channel", Reason:"must be one of whatsapp, instagram, messenger, tiktok, web"}`;
3. otherwise `"whatsapp"`.

`origin.UserID` is the identity's id, or nil.

- `dto.OriginRequest` gains `Channel *string \`json:"channel,omitempty"\``. The MCP fills it from `X-Customer-Channel`.
- **Agent orders** (`permissions.IsAgentOnly`) and **`agent` reservations** set the channel always and the user id when known, even with no other origin header. `Fulfillment.WithOrigin` (`fulfillment.go`) and `OriginColumns.toDTO` must count `Channel` and `UserID` as non-empty.
- **Staff orders and staff reservations** ignore `origin.channel` and get neither.

### D3. Order create: who needs what

- `dto.OrderContactRequest` gains `CustomerIdentity *dto.ChannelIdentity \`json:"customer_identity,omitempty"\``.
- `open_bill.NewFulfillment(req, homeRegion string, agent bool)` takes the caller kind:
  - **Phone:** as today.
  - **Identity:** for an agent, a non-empty identity (channel or id non-blank) goes through `shared.NewChannelIdentity`. Its errors are `customer_identity.channel` / `customer_identity.id`, as in reservations. For staff, the identity is ignored.
  - **Held types (`takeaway`, `delivery`):** an agent needs a phone or an identity, and staff need a phone. Otherwise `NewMissingOrderFieldError("customer_phone")`.
  - `Fulfillment` keeps the identity in an unexported `customerIdentity *dto.ChannelIdentity`, read by `CustomerIdentity()`. It is not persisted on the order.
- `resolveFulfillment` (`order_service.go:490`) gains a separate `agentCaller bool`. The existing `agent && !manual` flag stays as the payment-links check.

### D4. Contact link inside the create transaction

- In `CreateOrder` (`order_service.go:380-392`), `touchAgentContact` moves **before** `openBillRepo.Create`, inside the same `unitOfWork.Do`.
- It touches with `Phone` (or `""`), `Identity: fulfillment.CustomerIdentity()`, name and attribution, and returns the contact.
- The new aggregate method `(*Aggregate).LinkContact(contactID string)` sets `fulfillment.contactID`, and then `openBillDTO.ContactID` is set.
- The touch runs when the caller is agent-only and the order has a phone or an identity. Otherwise it is skipped and `contact_id` stays NULL.
- If that touch is needed and `contacts == nil`, `CreateOrder` returns `fmt.Errorf("%w: no contact recorder for an agent order", orderError.ErrOrderCreationFailed)` before writing. The cloud always wires `WithContactRecorder`, and the edge takes no agent orders, so this only guards a wiring mistake. It also keeps `chk_open_bills_reachable` from failing at the database instead.
- `dto.OrderFulfillment` gains `ContactID *string \`json:"contact_id,omitempty"\``.
- `newOpenBill` model mapping (`open_bill_repository.go:471-477`) writes it, and `toFulfillment` (`:182-197`) reads it.

**Rejected:** touching after the order and running an `UPDATE` for `contact_id`. That is two writes and an order briefly without its contact.

### D5. Order list filters reject empty values and add the identity

- `orderListFilter` (`order_handler.go:214`) becomes `orderListFilter(c) (dto.OrderListFilter, error)` and uses `c.GetQuery`.
  - A key that is present but blank (`customer_phone`, `identity_channel`, `identity_id`) fails with `ValidationError{Field:<key>, Reason:"must not be empty"}`, which gives `400`.
  - Both list handlers return that error before calling the service.
- `dto.OrderListFilter` gains `Identity *dto.ChannelIdentity`.
- `normalizeListFilter` (`order_service.go:1191`):
  - Only one of channel and id fails with `ValidationError{Field:"identity_channel", Reason:"identity_channel and identity_id go together"}`.
  - Each is validated by `shared.NewChannelIdentity`. Errors are re-reported as `identity_channel` / `identity_id`.
  - When a phone is present, the identity is dropped.
- `applyOrderListFilter` (`open_bill_repository.go:211`) adds:
  `EXISTS (SELECT 1 FROM contact_identities ci WHERE ci.contact_id = open_bills.contact_id AND ci.organization_id = open_bills.organization_id AND ci.channel = ? AND ci.external_id = ?)`.
- This is the same shape as `reservation_repository.go:136-139`.

### D6. MCP order tools use `customerIdentity`

In `tools_customer.go`:
- **Create (`:776`):** replace `customerPhone(req)` with `customerIdentity(req)`. Set `CustomerPhone` only when `who.Phone != ""`, and `CustomerIdentity: who.Identity`.
- **Ownership and listing (`:824, :861, :888`):** replace the calls with `customerIdentity(req)` and pass `who` on.
- `ordersOfPhone` becomes `ordersOf(ctx, path string, who dto.CustomerIdentity)`.
  - It returns `errors.New("the customer identity is missing")` when `who.Empty()`, before any request.
  - Its query is `customer_phone` when there is a phone, else `identity_channel` and `identity_id`.
- `ownsUnpaidOrder` and `myOrders` take `who`.
- **Origin:** `customerOrigin` (`:140`) sets `Channel` from `X-Customer-Channel`, and counts it in its "empty origin" check.
- **Phone needs its channel:** `customerIdentity` refuses `X-Customer-Phone` without `X-Customer-Channel`, with `the customer phone in X-Customer-Phone needs its channel in X-Customer-Channel`, for every customer tool (orders and reservations). Before, a phone with no channel was read as WhatsApp. A channel adapter that forgot the header would then pass a typed, unverified phone as a verified one. Non-WhatsApp channels are about to be tested, so the gate is enforced now rather than observed first. This requires marketing-app to send `X-Customer-Channel` on every tool call before this release (Migration Plan step 0).
- **Cleanup:** delete `customerPhone`, which is unused afterwards.
- **Error strings:** reuse those of `customerIdentity` (`:83-120`).

### D7. Reservation source `agent`

- `dto.ReservationSourceAgent = "agent"`. `ReservationSourceWhatsApp` is renamed `ReservationSourceLegacyWhatsApp` and used only by `dto.NormalizeReservationSource(s ReservationSource) ReservationSource`, which maps `whatsapp` → `agent` and returns every other value unchanged. No legacy flag is needed: a legacy request carries no `customer_identity` of another channel and no `origin.channel`, so D2 gives it `whatsapp`.
- `ReservationHandler.CreateHandler` (`reservation_handler.go:56`) normalizes before the permission check, so `whatsapp` still needs `reservations:create`.
- `ReservationService.Create` (`:127-136`):
  - An `agent` reservation needs a non-empty `who`, else `ValidationError{Field:"customer_phone", Reason:"an agent reservation needs the guest's phone or user id"}`.
  - The WhatsApp-only identity rule is deleted.
  - The origin channel and user id come from D2.
- The remaining `whatsapp` reads become `agent`: `reservation_service.go:79, 157`, `reservation.go:241` (error reason `must be agent, phone, walk_in or staff`), `marketing_event_service.go:131`, and `tools_customer_reservations.go:91`.
- **Notification rules:** the validator at `notification_rule.go:216` accepts `agent`. The rewrite of `whatsapp` → `agent` happens in `backend/internal/domain/service/notification_rule_service.go`, in its create and update methods, which map `Conditions.Sources` through `dto.NormalizeReservationSource` before calling the aggregate. It lasts one release, because an older frontend bundle may send `whatsapp`. Any other value stays invalid.

### D8. Envelope and skip rule

**Envelope fields.** `orderBody` and `notificationBody` (`marketing_event.go:15-37`) gain, after `contact_id`:
- `Channel *string \`json:"channel"\``;
- `CustomerUserID *string \`json:"customer_user_id"\``.

Both come from `Origin.Channel` / `Origin.UserID`, and both are `null` when absent.

**Phone.** `CustomerPhone` is always `guestPhoneDigits(...)`, so it is `""` without a phone.

**Order guards.** The guards at `marketing_event.go:74, 96, 134` and `marketing_event_service.go:44, 73` become `subject.Origin == nil || subject.Origin.ChannelID == nil`. A new `reachable(phone *string, origin *dto.Origin) bool` is true when there is a phone, a `MarketingContactID` or a `UserID`.
- If it is false, `RecordOrder` and `RecordDelivery` log `WarnContext("skipped an order event: the guest has no phone, contact id or user id", order_id, type)` and return nil.

**Reservations.**
- `unreachableGuest` (`:121`) adds `Origin.UserID != nil` to its reachable test.
- A reservation's user id comes from `newNotification` (`marketing_event.go:204-230`), which already receives `*dto.Reservation`. It uses `r.Origin.UserID`, or, when that is nil, the `ID` of the entry in `r.ContactIdentities` whose `Channel` equals `*r.Origin.Channel`. `ContactIdentities` is already loaded by `reservation_repository.go`. If neither gives an id, the field is `null`. That covers rows from before this change that the migration could not backfill. The `ChannelID == nil` handling there stays as it is.

### D9. Staff-facing labels

- **Domain events.** `dto.OrderCreated`, `dto.OrderPaid`, `dto.ReservationRequested` and `dto.ReservationConfirmed` (`domain_events.go:30-75`) gain `Channel *string \`json:"channel,omitempty"\``, set from the origin.
- **`staff_notification_messages.go`:**
  - `channelLabel(c string) string`: `whatsapp` "WhatsApp", `instagram` "Instagram", `messenger` "Messenger", `tiktok` "TikTok", `web` "Web".
  - `sourceLabel` gains the channel: `agent` with channel X is `"Agente · " + channelLabel(X)`, and `"Agente · WhatsApp"` when nil.
  - `buildOrderMessage` adds a field `{Name:"Origen", Value:"Agente · <canal>"}` when the order has a channel, and `{Name:"Teléfono", Value:"Sin teléfono"}` for a takeaway/delivery order with no phone.
- **Delivery DTO.** `dto.DeliveryOrder` (`delivery.go:95-102`) gains `Channel *string \`json:"channel,omitempty"\``, mapped at `delivery_repository.go:112`.

### D10. One cloud migration, one edge migration

**Cloud `000104_agent_channel_identity.up.sql`:**

```sql
ALTER TABLE open_bills
    ADD COLUMN contact_id     UUID REFERENCES contacts(id),
    ADD COLUMN origin_channel VARCHAR(16)  CHECK (origin_channel IN ('whatsapp', 'instagram', 'messenger', 'tiktok', 'web')),
    ADD COLUMN origin_user_id VARCHAR(140);
CREATE INDEX idx_open_bills_contact ON open_bills (organization_id, contact_id) WHERE contact_id IS NOT NULL;
UPDATE open_bills SET origin_channel = 'whatsapp' WHERE channel_id IS NOT NULL;
ALTER TABLE open_bills ADD CONSTRAINT chk_open_bills_reachable
    CHECK (order_type NOT IN ('takeaway', 'delivery') OR customer_phone IS NOT NULL OR contact_id IS NOT NULL);

ALTER TABLE reservations
    ADD COLUMN origin_channel VARCHAR(16)  CHECK (origin_channel IN ('whatsapp', 'instagram', 'messenger', 'tiktok', 'web')),
    ADD COLUMN origin_user_id VARCHAR(140);
UPDATE reservations r SET origin_user_id = ci.external_id
  FROM contact_identities ci
 WHERE ci.contact_id = r.contact_id AND ci.organization_id = r.organization_id
   AND ci.channel = 'whatsapp' AND r.source = 'whatsapp';
ALTER TABLE reservations DROP CONSTRAINT reservations_source_check;
UPDATE reservations SET source = 'agent', origin_channel = 'whatsapp' WHERE source = 'whatsapp';
ALTER TABLE reservations ADD CONSTRAINT reservations_source_check CHECK (source IN ('agent', 'phone', 'walk_in', 'staff'));

UPDATE notification_rules
   SET conditions = jsonb_set(conditions, '{sources}',
       (SELECT jsonb_agg(CASE WHEN v = '"whatsapp"'::jsonb THEN '"agent"'::jsonb ELSE v END)
          FROM jsonb_array_elements(conditions->'sources') v))
 WHERE jsonb_typeof(conditions->'sources') = 'array' AND conditions->'sources' ? 'whatsapp';
```

**Cloud down:**
1. It first refuses, with `RAISE EXCEPTION 'orders without a phone exist: give them a phone or delete them first'`, if any takeaway or delivery order has a NULL `customer_phone`.
2. It then refuses with `'agent reservations from other channels exist'` if any `agent` reservation has an `origin_channel` other than `whatsapp`.
3. It reverses the rule rewrite and maps `agent` → `whatsapp`.
4. It restores the old `CHECK`, and drops the constraint, the index and the five columns.

**Edge `000089_agent_channel_identity.up.sql`** is parity only. The box never writes these columns:

```sql
ALTER TABLE open_bills
    ADD COLUMN contact_id     UUID,
    ADD COLUMN origin_channel VARCHAR(16),
    ADD COLUMN origin_user_id VARCHAR(140);
```

The edge down drops them.

**Rejected:** no `CHECK` constraint, relying on the code. The user asked that these values always exist. The constraint catches any future path, such as an import or a script, that skips the code.

### D11. Frontend

- **Reservations:**
  - `ReservationSource` becomes `"agent" | "phone" | "walk_in" | "staff"`.
  - `ReservationOrigin` gains `channel?: Channel`, with `type Channel = "whatsapp" | "instagram" | "messenger" | "tiktok" | "web"` in `frontend/types/reservation.ts`.
  - New `sourceLabel(r: Reservation): string` and `CHANNEL_LABEL` in `frontend/lib/reservations/reservations.ts`.
- **Order types:** `frontend/types/order.ts` and `frontend/types/delivery.ts` gain `origin?.channel` / `channel?`.
- **Copy:**
  - The cancel and decline helper text says "El cliente recibe un mensaje por <canal>."
  - The auto-confirm copy says "las reservas del agente".
  - The page subtitle says "las que llegan por el agente".
- **"Sin teléfono":** `OpenBillCard`, `DeliveryOrdersTab` (no `tel:` link) and `BagSlip` show it for a takeaway/delivery order without a phone.
- **Notification rules:** the `sources` type and label `agent` "Agente" (`frontend/types/notifications.ts:6`, `frontend/lib/settings/notifications.ts:36`).

## Security

| Boundary | Lower-trust principal | Input / action | Control (where) | Protected | If it fails |
|---|---|---|---|---|---|
| MCP order tools | the LLM and the guest's text | who the order is for | identity only from runtime headers, validated by `customerIdentity` (`tools_customer.go:83`); no tool argument carries an identity (D6) | other guests' orders | the agent lists, changes or cancels another guest's order |
| Unverified phone | anyone writing from Instagram, Messenger, TikTok or web | a typed phone in `X-Customer-Phone` | `customerIdentity` refuses a phone with any channel but `whatsapp` (D6) | orders of the phone's owner | anyone cancels or reads another person's orders by typing their number |
| Empty filter fall-through | an API key with orders read (the agent role) | `customer_phone=` / `identity_*=` blank | `orderListFilter` rejects present-but-blank keys (D5); `ordersOf` refuses `who.Empty()` (D6) | every active and closed order | one call lists every guest's orders and payment links |
| Cross-channel id | a guest on one channel | a user id equal to another channel's | channel and id compared together in the `EXISTS` (D5) and the unique index | another channel's guest | a Messenger id matches an Instagram guest's orders |
| Tenant scoping | another organization | channel user id, `contact_id` | `TenantDB` on the list query; the `EXISTS` repeats `organization_id`; contact touch is tenant-scoped (D4, D5) | other organizations' orders and contacts | cross-org order listing |
| Staff vs agent caller | an authenticated staff user | `customer_identity` on order create | identity is read only for agent-only callers (D3); staff still need a phone | contacts' identities | staff link an order to any guest's contact |
| Envelope (outbound) | none new; marketing-app is the receiver | `customer_user_id` | signed like every other field (existing HMAC); sent only to the org's configured events URL | the guest's channel id | the id reaches a non-configured URL; no new path |
| Response exposure | staff roles reading orders/reservations | `origin.UserID` | `json:"-"` on `dto.Origin.UserID` (D1) | guest user ids | ids shown in order JSON to every staff role |

**Attack classes considered:**
- From DATA-ISOLATION-AND-LIFECYCLE: missing tenant or owner enforcement, and policy and query disagreement (empty filter).
- From AI-AND-LLM: tool-argument injection, excessive agency or confused deputy (prompt-injected identity), and tool-schema and dispatcher disagreement (blank vs absent query keys).
- Also: malformed or oversized headers (bounded by `NewChannelIdentity` patterns, 140 characters).

**Needs validation:**
- The agent API key's roles in production include orders read and create, and not `orders:manage`-level listing beyond what it has today. Check the console's API keys page and `role_permissions.go` for the agent role.
- `get_my_orders` by identity trusts the backend's `identity_*` filter. A backend without this change ignores those keys and lists every order. The MCP server is a sidecar in the same image, but its target is `LAGUNA_API_URL`, which aws-infra sets. Confirm it points at the task-local backend, not a load balancer that can reach older tasks during a rolling deploy. If it does reach older tasks, release the backend first and enable the MCP change after (Migration Plan step 3).
- marketing-app sends `X-Customer-Channel` on every tool call, and never sends `X-Customer-Phone` from a non-WhatsApp channel. Checked 2026-12-12: it sends no channel header today (`whatsapp-agent/internal/tools/tools.go`). This is now a deploy precondition (Migration Plan step 0), owned by a marketing-app change.

**Review result (task 11.1, focused review of the backend diff):** no confirmed finding; no production code changed.

- Empty-filter fall-through: not reachable from the MCP tools. `orderListFilter` rejects present-but-blank `customer_phone`/`identity_channel`/`identity_id` (`order_handler.go:216`); `normalizeListFilter` rejects a half or unknown identity (`order_service.go:1228`, `normalizeListIdentity`); `ordersOf` refuses `who.Empty()` before any request (`tools_customer.go:511`); `applyOrderListFilter` adds a predicate only for a non-empty phone or non-nil identity, and `EXISTS` on a null `contact_id` matches nothing (`open_bill_repository.go:226`). The one empty-filter call is a plain `GET /api/orders` with no keys, which lists everything for any caller with orders read, as before this change (see Needs validation, agent role).
- Identity only from headers: `customerIdentity` (`tools_customer.go:70`) is the only source in all four order tools and the reservation tools; no tool input struct has a phone, channel or user id field.
- WhatsApp-only phone: a phone with a channel other than `whatsapp` is refused (`tools_customer.go:81`). A phone with no channel header is refused (`tools_customer.go:79`, D6 "Phone needs its channel", task 5.4); the backend does not enforce the rule itself, the MCP header check is the only gate.
- Cross-channel and cross-organization: the `EXISTS` compares `channel` and `external_id` together and repeats `organization_id`; the list runs under `TenantDB`. `Aggregate.BelongsTo` compares channel and id together and never matches an empty identity.
- Staff vs agent: `NewFulfillment` reads `customer_identity` only when `agent` is true; `OriginRequest` has no user id field, so only the server sets `origin.UserID`, and only for agent-only callers. Staff reservations (`reservations:manage`) may still carry a `customer_identity` that is linked to the contact; that role can already create reservations for any phone, so it is not an escalation.
- `origin.UserID` and `Reservation.ContactIdentities` are `json:"-"`; the reservation SSE hub publishes `dto.Reservation`. The id leaves only in the signed marketing envelope. `GET /api/contacts` shows `identities` to its own permission, by design.
- Added regression test `TestOrderService_OrderLists_RejectBlankIdentityBeforeTheRepository` (blank or half identities never reach the repository, active and closed lists).

**Needs validation (added by the review):**
- A request from the agent role with no query keys lists every active order. This predates the change; the MCP never sends it (`ordersOf` guard). Confirm the agent key's role should hold orders read at all, or add a role-scoped list in a follow-up.
- ~~A phone with no `X-Customer-Channel` is accepted and recorded as `whatsapp`.~~ Resolved: refused since D6 "Phone needs its channel" (task 5.4).

## Risks / Trade-offs

- **[Migration fails on a takeaway/delivery row without a phone]** → Run the pre-check in the Migration Plan before deploying. Today's code never wrote one, so none is expected.
- **[A guest with both an old phone order and a new phoneless order]** → `get_my_orders` with a phone finds orders by phone only. The `contact_id` link is written from now on, and old orders expire within the payment window.
- **[`whatsapp` alias left forever]** → Tracked as a follow-up task. It is removed one cloud release after the MCP sends `agent`.
- **[Edge columns unused]** → Accepted. They mirror cloud-only data, like `marketing_contact_id` (edge 000087).
- **[marketing-app rejects the new envelope fields or an empty phone on orders]** → Coordinated before deploy (proposal, "Coordinates with marketing-app"). The fields are additive.

## Migration Plan

0. **Precondition:** marketing-app is in production sending `X-Customer-Channel` on every tool call (`whatsapp` for WhatsApp and test channels). This release refuses a phone without its channel, so shipping first would fail every agent order and reservation. Rolling marketing-app back below that version after this release has the same effect.
1. Pre-check, read-only on cloud:
   `SELECT count(*) FROM open_bills WHERE order_type IN ('takeaway','delivery') AND customer_phone IS NULL;`
   It must be 0.
2. Confirm with marketing-app that its webhook accepts `channel`, `customer_user_id` and an empty `customer_phone` on order and delivery notifications.
3. Release `cloud/vX.Y.Z`. Migrations run on start, and the backend and the MCP sidecar ship together. If the "Needs validation" check on `LAGUNA_API_URL` found a load balancer, deploy with the MCP order-tool change behind the sidecar restart that follows the backend rollout.
4. Release `edge/vX.Y.Z`, since the edge migration adds the box's columns. The edge fingerprint changes because a migration was added. The cloud does not need the box columns first: the box never reads the cloud's.
5. **Rollback:** redeploy the previous cloud image. The down migration refuses while phoneless orders or non-WhatsApp agent reservations exist. In that case, keep the schema and roll back only the code: the old code reads the new columns as unknown and ignores them.

## Implementation Map

Paths are from the repo root. Grouped as in tasks.md.

### 1. Migrations
- Create `backend/internal/platform/postgres/migrations/cloud/000104_agent_channel_identity.up.sql` / `.down.sql`, copying the shape of `000103_contacts_optional_phone.*` (D10).
- Create `backend/internal/platform/postgres/migrations/edge/000089_agent_channel_identity.up.sql` / `.down.sql`, copying `edge/000087_add_marketing_contact_id.*`.

### 2. Domain: identity, origin, fulfillment
- `backend/internal/domain/dto/contact.go:15-30`: `Origin.Channel`, `Origin.UserID` (`json:"-"`), `OriginRequest.Channel`.
- `backend/internal/domain/aggregate/shared/channel_identity.go`: add `AgentOriginChannel` (D2).
- `backend/internal/domain/dto/open_bill.go:31-56`: `OrderFulfillment.ContactID`. `:156-163`: `OrderContactRequest.CustomerIdentity`. `:166-169`: `OrderListFilter.Identity`.
- `backend/internal/domain/aggregate/open_bill/fulfillment.go`:
  - `NewFulfillment(req, homeRegion, agent bool)` (D3);
  - fields `customerIdentity`, `contactID`;
  - `CustomerIdentity()`, `WithOrigin` counting `Channel`;
  - `ToDTO`/`RestoreFulfillment` carry `ContactID`.
- `backend/internal/domain/aggregate/open_bill/open_bill.go`: add `func (a *Aggregate) LinkContact(contactID string)`.

### 3. Domain: order service
- `backend/internal/domain/service/order_service.go`:
  - `:212-240`: pass `agent` to `resolveFulfillment` / `NewFulfillment`, and set the origin channel and user id (D2) after `NewOrigin` (`:233`).
  - `:380-392`: touch before `Create`, then `LinkContact` (D4).
  - `:464-477`: `touchAgentContact` returns `(*dto.Contact, error)`, touches with the identity.
  - `:490`: `resolveFulfillment(ctx, req, agentCaller, needsPaymentLinks bool)`.
  - `:1191-1205`: `normalizeListFilter` (D5).
- Tests: `backend/internal/domain/service/order_service_test.go`. Existing tests that assert a takeaway without a phone fails for the agent must change. That is the behavior this change specifies, so list them in the PR.

### 4. Platform: repositories and handler
- `backend/internal/platform/postgres/repository/open_bill_repository.go`:
  - `:36-50`: `ContactID` on the model;
  - `:67-105`: `OriginColumns` gains the two columns and maps them both ways;
  - `:182-197`: `toFulfillment` reads `ContactID`;
  - `:211-219`: identity `EXISTS`;
  - `:471-477`: write `ContactID`.
- `backend/internal/platform/postgres/repository/reservation_repository.go:39, 74`: nothing extra beyond `OriginColumns`. Check `toDTO` returns `Channel`/`UserID`.
- `backend/internal/platform/postgres/repository/delivery_repository.go:112`: map `Channel`.
- `backend/internal/platform/handler/order_handler.go:214-219`: `orderListFilter` with `GetQuery`, returning an error. Update both list handlers that call it.
- Acceptance tests (testcontainers, prefix `DB_HOST=`): the identity filter, cross-channel and cross-org isolation, a present-but-empty filter giving `400`, and the `chk_open_bills_reachable` constraint.

### 5. MCP
- `backend/internal/platform/mcpserver/tools_customer.go`:
  - `:69-80`: delete `customerPhone`;
  - `:140-165`: `customerOrigin` sets `Channel`;
  - `:523-575`: `ordersOf`, `ownsUnpaidOrder`, `myOrders` take `who`;
  - `:776-783`, `:824`, `:861`, `:888`: use `customerIdentity`.
- `backend/internal/platform/mcpserver/tools_customer_reservations.go:91`: `Source: dto.ReservationSourceAgent`.
- Tests: `tools_customer_test.go` and `tools_customer_reservations_test.go`. Rename the reservation test "A booking from Instagram before the channel is supported": it now succeeds.

### 6. Reservations and notification rules
- `backend/internal/domain/dto/reservation.go:16-21`: `ReservationSourceAgent`, `ReservationSourceLegacyWhatsApp`, `NormalizeReservationSource`.
- `backend/internal/platform/handler/reservation_handler.go:56`: normalize first.
- `backend/internal/domain/service/reservation_service.go:79, 127-136, 157`: D7.
- `backend/internal/domain/aggregate/reservation/reservation.go:241`: `agent`.
- `backend/internal/domain/aggregate/notification_rule/notification_rule.go:216`: accept `agent`.
- `backend/internal/domain/service/notification_rule_service.go`: create and update normalize `Conditions.Sources` with `dto.NormalizeReservationSource` before the aggregate validates it.

### 7. Marketing events
- `backend/internal/domain/aggregate/marketing_event/marketing_event.go:15-37`: envelope fields. `:74, :96, :134`: guards. `:204-230` (`newNotification`): reservation user id with the `ContactIdentities` fallback.
- `backend/internal/domain/service/marketing_event_service.go:44, 73`: guards plus `reachable`. `:121`: `unreachableGuest`. `:131`: `agent`.
- Tests: `marketing_event_service_test.go`.

### 8. Staff notifications
- `backend/internal/domain/dto/domain_events.go:30-75`: `Channel` on four events.
- `backend/internal/domain/service/order_service.go:430-460`: `publishOrderCreated` / `publishOrderPaid` set `Channel`.
- `backend/internal/domain/service/reservation_service.go`: the requested and confirmed publishers set `Channel`.
- `backend/internal/domain/service/staff_notification_messages.go:15-30, 32-60, 83-97`: facts gain `channel`, plus `channelLabel` and "Sin teléfono" (D9).
- `backend/internal/domain/service/staff_notification_consumer.go:123, 133` and the reservation cases: pass `e.Channel`.

### 9. Frontend
- `frontend/types/reservation.ts:9, 19-23`
- `frontend/lib/reservations/reservations.ts:18-23`
- `frontend/components/reservations/ReservationsPageClient.tsx:455, 490, 708-721`
- `frontend/components/reservations/CreateReservationModal.tsx:138` (copy only, if it mentions WhatsApp as the agent)
- `frontend/lib/reservations/settings.ts:133`
- `frontend/components/reservations/ReservationSettingsPageClient.tsx:97, 214`
- `frontend/types/notifications.ts:6`
- `frontend/lib/settings/notifications.ts:36, 79`
- `frontend/types/order.ts`
- `frontend/types/delivery.ts:30`
- `frontend/components/orders/OpenBillCard.tsx:37`
- `frontend/components/deliveries/DeliveryOrdersTab.tsx:200`
- `frontend/components/deliveries/BagSlip.tsx:49`

### 10. Docs
- `backend/docs/api/orders.md`: `customer_identity`, `identity_*` filters, `400` on blank filters, `contact_id`, `origin.channel`.
- `backend/docs/api/reservations.md`: `source: agent`, the alias, `origin.channel`.
- `backend/docs/api/deliveries.md`: `channel`.
- `backend/docs/api/notification-channels.md`: `sources: agent`.
- `backend/docs/mcp-server.md`: the order tools' identity headers.
- `backend/docs/examples/curl-examples.md`: one agent order with `customer_identity`.
