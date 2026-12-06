# Design

## Context

See proposal.md for the motivation. The current shape:

- **Schema.** A reservation stores only `contact_id`, which is `NOT NULL` and references `contacts`
  (`cloud/000076:27`). `contact_phone` comes from an inner `JOIN contacts`
  (`reservation_repository.go:48-54, 173`). `contacts.phone` is `NOT NULL`, with
  `uq_contacts_organization_phone (organization_id, phone)` (`000076:9, 22`).
- **Creating a reservation.** `ReservationService.Create` (`reservation_service.go:121`) rejects a
  request without `shared.NewPhone`, then `ContactService.Touch` finds or creates by phone
  (`contact_service.go:31`).
- **Customer checks compare the phone:**
  - `CancelByCustomer` compares `a.ContactPhone() != phone` (`:225`).
  - `listFilter` filters `contacts.phone = ?` (`:312`, `reservation_repository.go:133`).
  - The MCP `get_my_reservations` post-filters `r.ContactPhone == phone`
    (`tools_customer_reservations.go:124`).
- **Prior art.** Orders already skip the contact touch and the events when there is no phone
  (`order_service.go:465-473`; `marketing_event_service.go` order paths).
- **Channels.** The agent will run on WhatsApp, Instagram, Messenger, TikTok and a web chat.
  - Each platform gives the guest its own user id, scoped to the business or page, so the same
    person has a different id on each channel.
  - Only WhatsApp verifies a phone (the sender's `wa_id`). The others give none. A web chat has
    no verified identity: only a session id its widget issues to the browser.
- **The marketing-app side** (`whatsapp-bsuid-contacts`):
  - It sends `X-Customer-Channel` and `X-Customer-User-Id`, plus `X-Customer-Phone` only when
    WhatsApp gave the phone.
  - It sends `X-Contact-Id` (its contact ref, a UUID) for every contact.
  - It accepts notifications with an empty `customer_phone` when `contact_id` is set.

## Goals / Non-Goals

**Goals:**
- Staff and the agent create reservations without a phone.
- The agent lists and cancels for a guest known by any channel's user id, and books for a guest
  known by a WhatsApp user id.
- A new channel needs no migration and no new column: one entry in the list of channels.
- No ownership check can match an empty identity or a phone that no platform verified.

**Non-Goals:**
- Orders without a phone (delivery needs it).
- Separating the reservation `source` from the channel (`whatsapp` → `agent` plus the origin's
  channel), so the agent can book from other channels. Follow-up change.
- Merging one guest's contacts across channels, except through a shared phone.
- Merging duplicate contacts.
- A contacts UI.

## Decisions

### D1. Keep `reservations.contact_id NOT NULL`; make the contact's phone optional

Every reservation keeps a contact, so history, attribution and the inner join keep working.
`contacts.phone` becomes nullable, and channel user ids live in their own table.

**Rejected:** a nullable `contact_id` with a LEFT JOIN. It touches every read path and loses
contact history and first-touch attribution.

**Rejected:** a column per channel (`whatsapp_user_id`, `instagram_user_id`, ...). Each new
channel would need a migration, a column and new API fields.

**Rejected:** using marketing-app's contact id (`X-Contact-Id`) as the only identity. The POS
contact would then follow marketing-app's merges (a merged contact changes id, and its guest loses
their reservations), and reservations not made through marketing-app would have no identity.

### D2. Migration `cloud/000103_contacts_optional_phone`

**Up:**

```sql
ALTER TABLE contacts ALTER COLUMN phone DROP NOT NULL;
DROP INDEX uq_contacts_organization_phone;
CREATE UNIQUE INDEX uq_contacts_organization_phone ON contacts (organization_id, phone) WHERE phone IS NOT NULL;

CREATE TABLE contact_identities (
    id              UUID         PRIMARY KEY,
    organization_id UUID         NOT NULL REFERENCES organizations(id),
    contact_id      UUID         NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    channel         VARCHAR(16)  NOT NULL CHECK (channel IN ('whatsapp', 'instagram', 'messenger', 'tiktok', 'web')),
    external_id     VARCHAR(140) NOT NULL,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX uq_contact_identities_external ON contact_identities (organization_id, channel, external_id);
CREATE UNIQUE INDEX uq_contact_identities_contact_channel ON contact_identities (contact_id, channel);
```

A new channel is one more value in the `CHECK` and in D3's list.

**Down** first refuses if any contact has a null phone:

```sql
DO $$ BEGIN IF EXISTS (SELECT 1 FROM contacts WHERE phone IS NULL) THEN
  RAISE EXCEPTION 'contacts without a phone exist: reassign or delete them first'; END IF; END $$;
```

It then drops `contact_identities` and restores the plain unique index and `NOT NULL`.

### D3. Identity values

- **Phone:** `shared.NewPhone(raw, homeRegion)`, as today, applied only when the raw value is
  non-empty after trimming.
- **Channel user id:** new `shared.NewChannelIdentity(channel, id string) (dto.ChannelIdentity, error)`
  in `backend/internal/domain/aggregate/shared/channel_identity.go`. One pattern per channel, all
  anchored and at most 140 characters:

  | Channel | Pattern | Example |
  |---|---|---|
  | `whatsapp` | `^[A-Z]{2}\.[A-Za-z0-9.]{1,137}$` (BSUID) | `CO.1708865504238704` |
  | `instagram` | `^[0-9]{1,32}$` (IGSID) | `17841400000000000` |
  | `messenger` | `^[0-9]{1,32}$` (PSID) | `6123456789012345` |
  | `tiktok` | `^[A-Za-z0-9._:-]{1,140}$` | |
  | `web` | `^[A-Za-z0-9._:-]{1,140}$` (widget session id) | |

- Errors:
  - unknown channel: `ValidationError{Field:"customer_identity.channel", Reason:"must be one of whatsapp, instagram, messenger, tiktok, web"}`;
  - bad id: `ValidationError{Field:"customer_identity.id", Reason:"is not a valid <channel> user id"}`.
- `dto.ChannelIdentity{Channel, ID string}` (`json:"channel"`, `json:"id"`) is the value; both
  fields are always set together.

### D4. Contact touch

- `dto.ContactTouch` gains `Identity *dto.ChannelIdentity` (nil for none). `Phone` stays a string,
  with `""` meaning none, so the order callers are unchanged.
- `dto.Contact` gains `Identities []dto.ChannelIdentity` (`json:"identities,omitempty"`). `Phone`
  stays a string in the DTO, and the model maps `""` to `NULL`.
- A contact holds at most one user id per channel.

`ContactService.Touch` order:
1. If `Phone != ""`, find by phone.
   - If found, it has no id for the touch's channel, and the touch's identity is not held by
     another contact, add it.
2. Else, if `Identity != nil`, find by identity (`FindByIdentity(channel, id)`).
   - If found, and its phone is null, set the phone (step 1's miss shows no contact holds it).
3. Else, if both are empty, create a new contact. No lookup, so guests without either never merge.
4. If no contact was found, create one with what the touch has.
   - Concurrent creates resolve as today: an `ErrContactAlreadyExists` is followed by a re-find.

**Repository:**
- `Create` inserts the contact with `ON CONFLICT DO NOTHING` (no target, covering the partial phone
  index), then its identity with `ON CONFLICT DO NOTHING`. If the identity was not inserted, it
  deletes the new contact and returns `ErrContactAlreadyExists`. Both run in the caller's
  transaction.
- `Update` writes `phone` only when the stored one is null (`COALESCE(phone, ?)`), and inserts each
  identity the stored contact lacks with `ON CONFLICT DO NOTHING`. A stored identity never
  changes, and a concurrent attach of the same id is silently skipped instead of failing the
  reservation.
- New `FindByIdentity(ctx, channel, id string)`.
- Every read loads the contact's identities with one more query, scoped by `TenantDB`.

### D5. Create request and validation

- `dto.CreateReservationRequest` gains `CustomerIdentity *dto.ChannelIdentity \`json:"customer_identity,omitempty"\``.
- In `ReservationService.Create`:
  - an invalid non-empty phone keeps today's `customer_phone` error;
  - an invalid identity fails as in D3;
  - `source` `whatsapp` with neither fails with
    `ValidationError{Field:"customer_phone", Reason:"a WhatsApp reservation needs the guest's phone or WhatsApp user id"}`;
  - `source` `whatsapp` with an identity of another channel fails with
    `ValidationError{Field:"customer_identity.channel", Reason:"a WhatsApp reservation takes a WhatsApp user id"}`.
    The follow-up change lifts this;
  - staff sources (`phone`, `walk_in`, `staff`) may have neither.
- `reservation.NewFromCreateRequest` receives the contact's phone (possibly `""`).
- `dto.Reservation.ContactPhone` becomes `*string` (`json:"contact_phone"`, `null` when none).
  `reservationRow.ContactPhone` becomes `*string`.
- `dto.Reservation.ContactIdentities []dto.ChannelIdentity \`json:"-"\`` carries the contact's
  identities for ownership checks; the reservation JSON never exposes them.

### D6. Customer-scoped list and cancel

**Identity type.** `dto.CustomerIdentity{Phone string; Identity *ChannelIdentity}` with
`Empty() bool`.

**List:**
- `ReservationListQuery` gains `IdentityChannel`, `IdentityID`; `ReservationListFilter` gains
  `Identity *ChannelIdentity`. The handler reads `identity_channel` and `identity_id`.
- `listFilter` requires both or neither (else `ValidationError{Field:"identity_channel", Reason:"identity_channel and identity_id go together"}`)
  and validates them with D3, reporting the fields as `identity_channel` and `identity_id`.
- The repository filters with
  `EXISTS (SELECT 1 FROM contact_identities ci WHERE ci.contact_id = reservations.contact_id AND ci.organization_id = ? AND ci.channel = ? AND ci.external_id = ?)`.
- If `phone` and an identity are both given, the phone wins and the identity is ignored.

**Cancel:**
- `CancelReservationRequest` gains `CustomerIdentity *dto.ChannelIdentity \`json:"customer_identity,omitempty"\``.
- The handler (`reservation_handler.go:111`), for non-managers, requires a non-blank phone or a
  complete identity, else 400
  `{"error":"customer_phone or customer_identity is required","code":"VALIDATION_ERROR","field":"customer_phone"}`.
- The service becomes `CancelByCustomer(ctx, id string, who dto.CustomerIdentity)`:
  - `who.Empty()` returns `ErrReservationNotFound`.
  - It matches when `who.Phone != ""` and the contact phone equals it, **or** `who.Phone == ""` and
    one of the contact's identities equals `who.Identity` in both channel and id.
  - Otherwise it returns `ErrReservationNotFound`, as today.

### D7. MCP identity

Headers, set only by the agent runtime:
- `X-Customer-Phone`, as today.
- `X-Customer-Channel`: `whatsapp`, `instagram`, `messenger`, `tiktok` or `web`.
- `X-Customer-User-Id`: the channel's user id.

New `customerIdentity(req) (dto.CustomerIdentity, error)` in `tools_customer.go`, which fails
before any backend call:
- `X-Customer-User-Id` without `X-Customer-Channel`: `the customer user id in X-Customer-User-Id needs its channel in X-Customer-Channel`.
- `X-Customer-Channel` and `X-Customer-User-Id` go through `NewChannelIdentity`. Invalid: `the customer user id in X-Customer-User-Id is not a valid <channel> user id`
  (or `the channel in X-Customer-Channel is not supported`).
- `X-Customer-Phone` with `X-Customer-Channel` other than `whatsapp`: `X-Customer-Phone is only accepted from WhatsApp, which verifies the number`.
  Without a channel, the phone is read as today, for runtimes that predate the header.
- `X-Customer-Phone` goes through `NewInternationalPhone`. Invalid: `the customer phone in X-Customer-Phone is not a valid international number`.
- Neither phone nor user id: `the customer identity is missing: the channel sent neither X-Customer-Phone nor X-Customer-User-Id`.

**Reservation tools:**
- `create_my_reservation` sends `customer_phone` and `customer_identity`. The backend refuses an
  identity of a channel other than WhatsApp (D5), and the tool returns that error.
- `get_my_reservations` queries `phone`, or else `identity_channel` and `identity_id`, plus `from`.
  It post-filters by phone: `r.ContactPhone != nil && *r.ContactPhone == phone`. For an identity
  it relies on the server filter, because identities are not in the JSON, and adds a guard that
  the query key is non-empty.
- `cancel_my_reservation` sends `customer_phone`, or else `customer_identity`.

Order tools keep `customerPhone`.

### D8. Events

- `GuestPhone` in `domain_events.go:49-57, 66-75` becomes `json:"guest_phone,omitempty"`.
- In `marketing_event.go:220`, `CustomerPhone` stays a string, possibly `""`.
- `MarketingEventService.RecordReservation*` (`marketing_event_service.go:73-110`): when the phone
  is empty **and** `Origin.MarketingContactID == nil`, it logs
  `WARN skipped a reservation event: the guest has neither phone nor contact id` with
  `reservation_id` and `type`, and returns nil. The service takes an optional logger
  (`WithMarketingEventLogger`), wired in `bootstrap/cloud.go`.

### D9. Frontend

- `frontend/types/reservation.ts`: `contact_phone: string | null`, and `customer_phone?: string` on
  create.
- `CreateReservationModal.tsx`:
  - drop `required`;
  - label `Teléfono (opcional)`;
  - helper text `Déjalo vacío si el cliente no dio número.`;
  - send `customer_phone` only when trimmed non-empty.
- `ReservationsPageClient.tsx:379, 383, 448`: render the `tel:` and WhatsApp links only when
  `contact_phone`; otherwise show `Sin teléfono` (muted).
- `lib/reservations/reservations.ts`: `whatsappLink(phone: string | null)` returns `null` for a
  null phone, and `contactLinks(reservation)` returns `null` when there is no phone.

## Security

| Boundary | Lower-trust principal | Input | Control (where) | Protected | If it fails |
|---|---|---|---|---|---|
| MCP customer tools | the LLM agent and the customer's text | identity headers | set only by the marketing-app runtime; no tool argument carries identity; `customerIdentity` validates and refuses empty (`tools_customer.go`) | other guests' reservations | the agent books, lists or cancels for another guest |
| Unverified channel (web, and any non-WhatsApp channel) | anyone typing in a web chat | a phone the guest typed, forwarded as `X-Customer-Phone` | `customerIdentity` refuses `X-Customer-Phone` with a channel other than `whatsapp` | reservations of the person who owns that phone | anyone lists or cancels another person's reservations by typing their phone |
| Cross-channel id collision | a guest on one channel | a user id equal to another channel's | the unique index and every comparison use channel and id together | reservations of the other channel's guest | an Instagram id matches a Messenger guest's reservations |
| Customer-scoped cancel (HTTP) | an API key with `reservations:create` (the agent role) | `customer_phone` / `customer_identity` | handler requires one; `CancelByCustomer` never matches an empty key (`reservation_service.go`) | phoneless reservations | any phoneless reservation cancellable (the `"" == ""` bug) |
| Customer-scoped list (HTTP) | an API key with `reservations:read` | `phone` / `identity_*` / `from` | MCP refuses an empty identity, and the post-filter needs a non-empty key | all reservations from a date | an empty phone plus `from` lists everyone. Note: `from` alone is a legitimate staff query, so the guard lives in the MCP tool, which is the only customer-scoped caller |
| Tenant scoping | another organization | channel user id | `TenantDB` on every contact and identity query; the identity `EXISTS` filter repeats `organization_id`; the unique index includes `organization_id` | contacts of other orgs | cross-org contact merge |

Attack classes considered: identity confusion / IDOR on cancel, empty-value matching, unverified
phone as identity, cross-channel id collision, prompt injection of identity, malformed or
oversized header input, cross-tenant lookup.

Needs validation:
- The agent API key's roles in production (`role_permissions.go:129`: agent = reservations read +
  create). Check this in the console's API keys page before deploy.
- `get_my_reservations` by identity trusts the backend's `identity_*` filter, because identities
  are not in the JSON. A backend without this change ignores those parameters, so the request
  becomes `from` alone and returns every guest's reservations from yesterday on. The MCP server
  ships in the same image as a sidecar, but its target is `LAGUNA_API_URL`, which aws-infra sets.
  Confirm it points at the task-local backend and not a load balancer that can reach older tasks
  during a rolling deploy; if it does, add an MCP-side guard before deploying.
- The real formats of TikTok and web user ids. D3 uses a bounded safe charset for both until
  marketing-app confirms them.
- marketing-app sends `X-Customer-Channel` with every `X-Customer-User-Id`, and never sends
  `X-Customer-Phone` from a channel other than WhatsApp. A runtime that sends a phone without any
  channel is read as today's WhatsApp-only runtime, so the phone rule depends on the channel
  header being present.

Review result (task 7.1, guidance mode): no confirmed findings.
- Cancel never matches an empty identity: the handler ignores a blank identity, and
  `CancelByCustomer` and `BelongsTo` refuse an empty one.
- An id matches only with its channel: in `BelongsTo`, in the list's `EXISTS`, and in the unique
  index.
- `customerIdentity` refuses a phone from any channel but WhatsApp, a user id without its channel,
  and an unknown channel, before any backend call. Identity comes only from headers.
- Every contact and identity query goes through `TenantDB`, and the `EXISTS` repeats
  `organization_id` (`TestTenantScopeCheck_` passes).
- When an identity loses a race, `Create` deletes only the contact row it inserted, inside the
  caller's transaction.
- Reservations, events and logs never carry an identity. The staff contacts API does show
  identities, to roles that can already read every reservation.

## Risks / Trade-offs

- **[Risk]** Staff-entered phoneless guests are never merged, so one person can have several
  contacts. → Accepted; the contacts list search by name still finds them.
- **[Risk]** One person on two channels has two contacts unless a phone joins them. → Accepted; the
  platforms give unrelated ids, and guessing a merge is worse than a duplicate.
- **[Risk]** A page-scoped id (Instagram, Messenger) changes when the restaurant changes page. →
  The guest then gets a new contact; their old reservations stay on the old one.
- **[Risk]** `contact_phone: null` breaks a client that assumes a string. → The only clients are
  this repo's frontend and the MCP tools, both updated here.
- **[Risk]** Deleting the just-created contact when its identity conflicts. → It runs in the
  caller's transaction and only touches the row that statement inserted.

## Migration Plan

1. marketing-app `whatsapp-bsuid-contacts` is live, sending `X-Customer-Channel`.
2. Release `cloud/v*`.
3. Deploy `-services` (migration 000103 runs at boot as today), then `-web`.

**Rollback:** redeploy the previous tag. The old code reads `phone` as a non-null string: GORM
scans a NULL into `""` for `string` (verified by `TestContactRepository_NullPhoneScansEmpty`), and
it never reads `contact_identities`. Otherwise, roll forward.

## Implementation Map

### §1 Schema and identity
- `backend/internal/platform/postgres/migrations/cloud/000103_contacts_optional_phone.up.sql`
  and `.down.sql` (style of `cloud/000102_add_product_available_to_agent.*`).
- New `backend/internal/domain/aggregate/shared/channel_identity.go` with `NewChannelIdentity`,
  plus a `_test.go`. Remove `whatsapp_user_id.go` and its test.
- `backend/internal/domain/dto/contact.go`: `ChannelIdentity`.

### §2 Contacts
- `backend/internal/domain/dto/contact.go:41-58`: `Contact.Identities`, `ContactTouch.Identity`;
  `CustomerIdentity`.
- `backend/internal/domain/aggregate/contact/contact.go:15-36`: carry identities; `Touch` fills a
  null phone and adds an identity for a channel the contact lacks.
- `backend/internal/domain/ports/contact_repository.go:11-24`: `FindByIdentity` replaces
  `FindByWhatsAppUserID`.
- `backend/internal/platform/postgres/repository/contact_repository.go`: identity model and
  table, `Create` / `Update` / reads per D4.
- `backend/internal/domain/service/contact_service.go:31-55`: `Touch` per D4.

### §3 Reservations service and HTTP
- `backend/internal/domain/dto/reservation.go`: `ContactPhone *string`, `ContactIdentities`,
  `CustomerIdentity` on create and cancel, `IdentityChannel` / `IdentityID` on the query,
  `Identity` on the filter.
- `backend/internal/domain/aggregate/reservation/reservation.go`: `contactPhone *string`,
  `contactIdentities`, `BelongsTo(who)`.
- `backend/internal/domain/service/reservation_service.go`: `Create`, `CancelByCustomer`,
  `listFilter`.
- `backend/internal/platform/postgres/repository/reservation_repository.go`: `*string` phone, the
  identity `EXISTS` filter, identities loaded for the returned rows.
- `backend/internal/platform/handler/reservation_handler.go`: list query and cancel per D6.
- `backend/docs/api/reservations.md`, `backend/docs/examples/curl-examples.md`.

### §4 MCP tools
- `backend/internal/platform/mcpserver/tools_customer.go`: `customerChannelHeader`,
  `customerUserIDHeader`, `customerIdentity`.
- `backend/internal/platform/mcpserver/tools_customer_reservations.go`.
- `backend/docs/mcp-server.md`: document both headers and the phone rule.

### §5 Events
- `backend/internal/domain/dto/domain_events.go:49-57, 66-75`: `omitempty`.
- `backend/internal/domain/service/marketing_event_service.go:73-110`: skip per D8.
- `backend/internal/domain/service/testdata/marketing_events/reservation_confirmed_no_phone.json`.

### §6 Frontend
- `frontend/types/reservation.ts:29, 54`
- `frontend/components/reservations/CreateReservationModal.tsx:11, 24, 36, 62, 116-121`
- `frontend/components/reservations/ReservationsPageClient.tsx:379, 383, 448`
- `frontend/lib/reservations/reservations.ts:151-153`, plus a test at `reservations.test.ts`
