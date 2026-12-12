# Proposal

## Why

A reservation cannot be created without a valid phone number (`customer_phone` is required in
`ReservationService.Create`). Two real cases break today:

- **Staff:** a guest who reached the restaurant over Instagram, or who won't give a number, cannot
  be entered, because the staff form requires "Teléfono".
- **WhatsApp agent:** WhatsApp now withholds the number of users with a username and identifies
  them only by a business-scoped user id (BSUID, e.g. `CO.1708865504238704`). The marketing-app
  change `whatsapp-bsuid-contacts` makes the agent answer them and send their BSUID. The
  reservation tools still require `X-Customer-Phone`, so the agent can never book for them.

Today, on 2026-12-05, a customer had to repeat a reservation over Instagram for this reason.

The agent will also run on Instagram, Messenger, TikTok and a web chat. Each gives the guest its
own user id, and none but WhatsApp verifies a phone. The identity model must therefore not be
WhatsApp-only, and it must not trust a phone that no platform verified.

## What Changes

- **Phone becomes optional on a reservation.** A contact can have a phone, and at most one user
  id per channel (`whatsapp`, `instagram`, `messenger`, `tiktok`, `web`), or neither. Within an
  organization there is one contact per phone and one per channel and user id. A guest with
  neither gets a new contact for each reservation.
- **Staff can create a reservation with no phone.** The form field becomes optional, and lists
  show "Sin teléfono" instead of broken `tel:` / `wa.me` links.
- **The agent's reservation tools** (`create_my_reservation`, `get_my_reservations`,
  `cancel_my_reservation`) accept `X-Customer-Phone`, or `X-Customer-Channel` with
  `X-Customer-User-Id`. They refuse when neither is present, a user id without its channel, and
  a phone from any channel other than WhatsApp (the only one that verifies it).
- **`create_my_reservation` only books from WhatsApp for now.** A reservation's `source` still
  says `whatsapp`; booking from other channels waits for the follow-up change that separates the
  source from the channel.
- **Ownership checks never match on an empty identity.** Customer list and cancel compare the
  phone, or the channel and user id together, and refuse when neither is supplied.
- **Events.** `guest_phone` is omitted when unknown. The marketing notification carries
  `contact_id` and an empty `customer_phone`. A reservation event with neither is skipped and
  logged.
- Order tools and order flows are unchanged: delivery still needs a phone.

## Non-Goals

- Separating the reservation `source` from the channel (`whatsapp` → `agent` plus the origin's
  channel). That is a follow-up change.
- Merging one guest's contacts across channels except through a shared phone.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `reservations`: a contact is identified by phone, by channel user ids, or by neither, and staff
  may create a reservation without a phone.
- `customer-agent-access`: the reservation tools take the customer from the phone header or the
  channel and user id headers, refuse an unverified phone, and own-reservation checks use
  whichever is present.
- `marketing-events`: the reservation notification envelope documents `contact_id` and an empty
  `customer_phone`.

## Impact

- **Trust boundaries:**
  - MCP tools: two identity headers and a channel-dependent rule for the phone header.
  - The roles behind customer-scoped list and cancel.
  - Tenant scoping on the new identity table.
- **Data:** cloud migration 000103 makes `contacts.phone` nullable with a partial unique index, and
  creates `contact_identities`. No backfill.
- **API:**
  - `contact_phone` in reservation responses can be `null`.
  - `customer_phone` becomes optional on create.
  - `customer_identity` (`{channel, id}`) is new on create and cancel; `identity_channel` and
    `identity_id` are new list filters.
- **Deploy order:** marketing-app `whatsapp-bsuid-contacts` must be live first, sending
  `X-Customer-Channel` with `X-Customer-User-Id` and accepting a notification with an empty
  `customer_phone`.
- **Touches:**
  - `backend/internal/platform/postgres/migrations/cloud/000103_*`
  - `backend/internal/domain/aggregate/shared/channel_identity.go`
  - `backend/internal/domain/dto/{reservation,contact,domain_events}.go`
  - `backend/internal/domain/aggregate/{contact,reservation,marketing_event}/`
  - `backend/internal/domain/service/{reservation_service,contact_service,marketing_event_service}.go`
  - `backend/internal/platform/postgres/repository/{contact,reservation}_repository.go`
  - `backend/internal/platform/handler/reservation_handler.go`
  - `backend/internal/platform/mcpserver/{tools_customer,tools_customer_reservations}.go`
  - `frontend/types/reservation.ts`
  - `frontend/components/reservations/{CreateReservationModal,ReservationsPageClient}.tsx`
  - `frontend/lib/reservations/reservations.ts`
  - `backend/docs/api/reservations.md`, `backend/docs/mcp-server.md`
- **Depends on:** marketing-app `whatsapp-bsuid-contacts` (deployed first, sending
  `X-Customer-Channel`).
