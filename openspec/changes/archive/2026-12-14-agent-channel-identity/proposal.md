# Proposal

## Why

The customer agent still identifies a guest by phone in two places that must stop doing so:

- **Orders (urgent).** WhatsApp withholds the number of users with a username and identifies them
  only by a business-scoped user id (BSUID). `create_delivery_order` requires `X-Customer-Phone`,
  and a `takeaway` or `delivery` order requires a customer phone, so the agent cannot take an order
  from these guests. Orders are being lost today.
- **Reservations.** `reservations-without-phone` lets a contact carry a user id per channel, but a
  reservation's `source` still has one value for the agent, `whatsapp`, which means two things:
  - **who entered it:** the agent, not staff;
  - **which channel:** WhatsApp.

  About ten places read it as "the agent booked this": the auto-confirm policy,
  `reservations:create` versus `reservations:manage`, the marketing-app events, the staff
  notification text, the notification rules that filter by source, and the frontend's cancel
  dialog. Until the two meanings are separated, `ReservationService.Create` refuses a `whatsapp`
  reservation whose identity is from another channel, so the agent cannot book from Instagram,
  Messenger, TikTok or a web chat.

Both have the same fix: the agent identifies a guest by channel identity (channel and user id), and
the phone is only one more attribute of the guest, trusted only when WhatsApp verified it.

## What Changes

**Orders**
- A `takeaway` or `delivery` order no longer requires a customer phone:
  - an agent order needs a phone or a channel identity;
  - a staff order still needs a phone, as today;
  - a `delivery` order still needs an address and a location, whoever enters it.
- Every `takeaway` and `delivery` order therefore has a phone or a contact with a channel identity,
  so there is always a way to reach the guest. Dine-in orders keep needing neither.
- A missing phone or contact is stored as `NULL`, never as a placeholder such as `""` or a fake
  number. A shared placeholder would match every phoneless order in ownership checks, merge every
  phoneless guest into one contact, and send notifications to a number nobody owns.
- The agent does not ask a phoneless guest for a number. It reaches them through the chat, and
  marketing-app notifications go back through the same channel (see "Notifications return what
  marketing-app sent"). A staff order has no origin, so it sends no notification, as today.
- An agent order is linked to the guest's contact (`open_bills.contact_id`), which the agent already
  touches when creating an order. Today it is only touched when there is a phone; it will also be
  touched by identity.
- `create_delivery_order`, `update_my_order`, `cancel_my_order` and `get_my_orders` read the guest
  from `X-Customer-Phone`, or from `X-Customer-Channel` with `X-Customer-User-Id`, with the same
  rules as the reservation tools: neither is refused, and a phone from any channel other than
  WhatsApp is refused.
- Ownership of an order is checked by the phone or by the contact's channel identity. An empty
  identity never matches. It must not fall through to an unfiltered order list, which is what an
  empty `customer_phone` filter returns today.
- Order events (`order.created`, `order.paid`, `order.expired`) and delivery-progress notifications
  are recorded whenever the order has a `channel_id`, with an empty `customer_phone` when there is
  none, as reservation notifications already do. Today they are silently skipped without a phone,
  so a phoneless guest never hears that their order was paid or is on its way.
- Staff views, slips and notifications show "Sin teléfono" instead of a missing or broken phone.

**Reservations**
- `source` says only who entered the reservation: `agent`, `phone`, `walk_in` or `staff`. Existing
  `whatsapp` rows become `agent`.
- The channel the guest wrote on is stored with the reservation's origin (`whatsapp`, `instagram`,
  `messenger`, `tiktok`, `web`), taken from the identity or from `X-Customer-Channel`.
- The auto-confirm policy, permissions, events, staff notifications, notification rules and the
  frontend all read "agent" from `source` and the channel from the origin.
- No rule differs per channel: the auto-confirm policy, events and notification rules depend only
  on the agent having entered the reservation, whatever channel it came from.
- `create_my_reservation` books from any supported channel, and D5's WhatsApp-only rule in
  `reservations-without-phone` is lifted.
- The API keeps accepting `"source": "whatsapp"` from older runtimes as `agent` with channel
  `whatsapp`, for one release.

**Both**
- An order's origin also records the channel, so orders and reservations describe where the guest
  wrote in the same way.
- **Notifications return what marketing-app sent.** The origin already keeps `channel_id`,
  `conversation_id` and `marketing_contact_id` from the agent's headers. Order, delivery and
  reservation notifications now also carry the guest's `channel` and their user id on
  it, and `customer_phone` is `""` when there is none. marketing-app routes the message back
  through the same channel. A notification is skipped only when the record has no `channel_id`,
  never for a missing phone.
- **Staff labels.** Wherever staff see who entered an agent reservation or order (the reservations
  list, staff notifications), it reads "Agente · <canal>", for example "Agente · Instagram";
  existing rows read "Agente · WhatsApp". The auto-confirm settings speak of "las reservas del
  agente" instead of "las reservas de WhatsApp".

**Feedback**
- The POS keeps no feedback since `encargado-follow-ups` (#111): marketing-app asks for and records
  it after the attendance events. Those events (`reservation.visited`, `reservation.no_show`) carry
  the guest's channel and user id like every other notification, so marketing-app asks for feedback
  on the channel the guest booked from. Nothing else changes for feedback here.

**Edge box**
- `open_bills.contact_id` and the order's origin channel and user id are cloud data. The box gets them as
  nullable twin columns for schema parity only, as it already has `marketing_contact_id`
  (`edge/000087`) and the delivery tracking columns (`edge/000080`):
  - no foreign key, since the box has no `contacts` table;
  - the box never writes them;
  - the `open_bill` sync payload and applier are unchanged. The payload carries no contact or
    origin field, and the cloud applier updates only lifecycle columns, so a box snapshot can
    never overwrite or clear them.

## Non-Goals

- Rules that differ per channel.
- The agent asking a phoneless guest for a phone.
- Adding or changing a phone on an order after it is created.
- Merging one guest's contacts across channels, except through a shared phone.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `delivery-orders`: an agent's takeaway or delivery order carries a phone or a channel identity
  and is linked to the guest's contact; a staff one still carries a phone.
- `customer-agent-access`: the order tools take the guest from the phone header or the channel and
  user id headers, and check ownership by whichever is present; `create_my_reservation` books from
  any supported channel.
- `reservations`: a reservation's source says who entered it, and its origin records the channel.
- `marketing-events`: order, delivery and reservation events are sent whenever the record
  has a `channel_id`, carry the guest's channel and user id, and have an empty `customer_phone`
  when there is none.
- `delivery-tracking`: delivery lists and slips handle an order without a phone.
- `staff-notifications`: order and reservation notifications show "Agente · <canal>" and handle a
  guest without a phone.

## Impact

- **Trust boundaries:**
  - The order tools' identity headers and ownership checks, including the empty-filter case.
  - Tenant scoping of the order-to-contact link.
- **Data:**
  - A cloud migration adds `open_bills.contact_id`, the origin channel and user id on orders and
    reservations, a check that every takeaway/delivery order has a phone or a contact, rewrites the reservation `source` CHECK constraint, and backfills `whatsapp` →
    `agent` with channel `whatsapp`. Notification rules that filter on `whatsapp` are migrated the
    same way.
  - An edge migration adds the nullable twin columns `open_bills.contact_id`, `origin_channel`
    and `origin_user_id`. No sync change and no backfill.
- **API:**
  - On takeaway and delivery orders, `customer_phone` stays required for staff; an agent order
    needs it or a customer identity.
  - A customer identity is accepted on order create, and as an order list filter.
  - Reservation `source` values change, with `whatsapp` accepted as an alias for one release.
  - A new `origin.channel` appears in order and reservation responses.
  - `backend/docs/api/{orders,reservations}.md`, `backend/docs/mcp-server.md`.
- **Code:**
  - `open_bill/fulfillment.go`, `order_service.go`, `open_bill_repository.go`,
    `order_handler.go`.
  - `mcpserver/tools_customer.go` (order tools), `tools_customer_reservations.go`.
  - `marketing_event` aggregate and `marketing_event_service.go`, `delivery_service.go`,
    `staff_notification_consumer.go`, `marketing_sync_applier.go`.
  - Every `ReservationSourceWhatsApp` reference in the backend (about 10).
  - Frontend: the `ReservationSource` type and the "Agente · <canal>" labels
    (`lib/reservations/reservations.ts`), the auto-confirm copy (`lib/reservations/settings.ts`,
    `ReservationSettingsPageClient.tsx`) (the staff order form keeps its required phone); the
    order, delivery and slip views that show the phone (`OpenBillCard.tsx`,
    `DeliveryOrdersTab.tsx`, `BagSlip.tsx`).
- **Depends on:** `reservations-without-phone` (channel identities), merged in #120.
- **Depends on marketing-app shipping first:** this change refuses `X-Customer-Phone` without
  `X-Customer-Channel`, and marketing-app sends no channel header today. A marketing-app change
  sends it on every tool call and must be in production before this release.
- **Coordinates with marketing-app** (to confirm before deploy):
  - it sends `X-Customer-Channel`, `X-Customer-User-Id`, `X-Channel-Id` and `X-Contact-Id` on every
    channel;
  - its webhook handler accepts order and delivery notifications with an empty `customer_phone`
    (reservations already work this way);
  - it accepts the new `channel` and customer user id fields in the envelopes, and events from
    non-WhatsApp channels.
