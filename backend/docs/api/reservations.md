# Reservations API

> **Plan:** in the cloud these routes need the `full` plan; otherwise `403 plan_required`. A suspended organization or an ended trial is refused first. See [Organization access refusals](./auth.md#organization-access-refusals).

Table reservations, from a guest's request to the agent (on WhatsApp, Instagram, Messenger, TikTok or the web chat) or entered by staff. Staff answer requests, and an optional [auto-confirm policy](#auto-confirm-policy) confirms ordinary agent requests at once. There are no tables or time slots; the only capacity check is the policy's daily guest cap.

**Cloud only.** These routes are not served on the box (edge); every one returns `404` there.

## Lifecycle

```
  agent, policy accepts ------------+
  agent, otherwise                  |
       |                            v
       v    staff confirm      staff "visited"
 requested -------------> confirmed ----------------> visited
     |  \                   |   \                     |   ^
     |   \ staff decline    |    \ staff no-show     |   | staff, to correct
     |    v                 |     v                  v   |
     |   declined           |    no_show <------------+---+
     |                      |     ^    staff no-show
     |                      |     | staff no-show, once starts_at has come
     |                      |     +----------------------------- requested
     v                      v
 cancelled (guest/staff)    cancelled (guest/staff)
```

- An `agent` reservation starts as `confirmed` when the organization's [auto-confirm policy](#auto-confirm-policy) accepts it, and as `requested` otherwise, with a `pending_reason`. One entered by staff (`phone`, `walk_in`, `staff`) starts as `confirmed`.
- Only staff say whether a guest came: "visited" from 60 minutes before `starts_at` (also on a `requested` one, for a walk-in), or "no-show". Nothing moves a reservation to `visited` on its own, and the reservations page flags one still unmarked two hours after its start.
- Either mark corrects the other: a `visited` reservation can become `no_show`, and a `no_show` one `visited`, at any time.
- Any other move answers `409 INVALID_RESERVATION_TRANSITION` and changes nothing.
- Each reservation belongs to a [contact](contacts.md), one per phone, created on the guest's first reservation or agent order.

## Statuses and sources

| Status      | Meaning                                                 |
| ----------- | ------------------------------------------------------- |
| `requested` | Asked for through the agent; waiting for staff |
| `confirmed` | Staff confirmed it or entered it themselves, or the auto-confirm policy accepted it |
| `visited`   | Staff marked that the guest came                        |
| `declined`  | Staff turned the request down                           |
| `cancelled` | Cancelled by the guest or by staff (`cancelled_by`)     |
| `no_show`   | The guest did not come                                  |

| Source     | Who creates it                     | Starts as   |
| ---------- | ---------------------------------- | ----------- |
| `agent`    | The customer agent, from any channel | `confirmed` or `requested`, as the [policy](#auto-confirm-policy) decides |
| `phone`    | Staff, for a booking taken by phone | `confirmed` |
| `walk_in`  | Staff, for a guest at the door     | `confirmed` |
| `staff`    | Staff, any other way               | `confirmed` |

## Permissions

| Permission            | Granted to               | Allows                                                    |
| --------------------- | ------------------------ | --------------------------------------------------------- |
| `reservations:read`   | admin, manager, agent    | List and read reservations and contacts                   |
| `reservations:create` | admin, agent             | Create an `agent` request; cancel it for its own guest   |
| `reservations:manage` | admin, manager           | Create a staff reservation; confirm, decline, cancel, visited, no-show |

## Endpoints

| Method | Endpoint                         | Permission                     | Description                          |
| ------ | -------------------------------- | ------------------------------ | ------------------------------------ |
| GET    | `/api/reservations`              | `reservations:read`            | List a day's (or a guest's) reservations |
| GET    | `/api/reservations/:id`          | `reservations:read`            | Get a reservation                    |
| GET    | `/api/reservations/hours`        | `reservations:read` or `:create` | Read the reservation hours         |
| POST   | `/api/reservations`              | `reservations:create` or `:manage` | Create a reservation             |
| POST   | `/api/reservations/:id/confirm`  | `reservations:manage`          | Confirm a request                    |
| POST   | `/api/reservations/:id/decline`  | `reservations:manage`          | Decline a request                    |
| POST   | `/api/reservations/:id/cancel`   | `reservations:create` or `:manage` | Cancel, as staff or for the guest |
| POST   | `/api/reservations/:id/visited`  | `reservations:manage`          | Mark that the guest came             |
| POST   | `/api/reservations/:id/no-show`  | `reservations:manage`          | Mark a no-show                       |
| GET    | `/api/sse/reservations`          | `reservations:manage`          | Stream reservation changes (SSE)     |

---

## The reservation object

| Field                | Type    | Description                                                              |
| -------------------- | ------- | ------------------------------------------------------------------------ |
| id                   | string  | UUID v7                                                                  |
| contact_id           | string  | The guest's contact                                                      |
| contact_phone        | string  | The guest's phone, E.164, or `null` for a guest without one              |
| name                 | string  | The name the table is booked under                                       |
| party_size           | integer | 1–50                                                                     |
| starts_at            | string  | RFC 3339                                                                 |
| notes                | string  | Optional                                                                 |
| source               | string  | `agent`, `phone`, `walk_in` or `staff`                                   |
| status               | string  | See [statuses](#statuses-and-sources)                                    |
| pending_reason       | string  | Only on an `agent` reservation created `requested`: the first [policy](#auto-confirm-policy) rule it failed. Set once and kept after staff answer it |
| decline_reason       | string  | Set when declined with a reason                                          |
| cancelled_by         | string  | `customer` or `staff`, set when cancelled                                |
| visited_at           | string  | When it became `visited`                                                 |
| origin               | object  | Where it came from; `{}` for staff reservations. See [Origin](#origin)  |
| created_at, updated_at | string | RFC 3339                                                                |

### Origin

Set from the agent runtime's headers, never by the model, and never changed afterwards.

| Field                       | Type   | Description                                         |
| --------------------------- | ------ | --------------------------------------------------- |
| channel                     | string | `whatsapp`, `instagram`, `messenger`, `tiktok` or `web`: the channel the guest wrote on. Set on an `agent` reservation only; an agent request without it reads `whatsapp`; a value sent on a staff reservation is ignored |
| channel_id                  | string | marketing-app channel the guest wrote on (≤128)     |
| conversation_id             | string | marketing-app conversation (≤128)                   |
| marketing_contact_id        | string | Encargado's contact id, a canonical lowercase UUID (not the POS `contact_id`) |
| attribution.source          | string | e.g. `meta_ctwa`; `^[a-z0-9_]{1,32}$`               |
| attribution.ad_id           | string | Meta ad id (≤64)                                    |
| attribution.clicked_at      | string | RFC 3339, not more than 5 minutes in the future     |
| attribution.campaign_id     | string | ≤64                                                 |
| attribution.campaign_name   | string | ≤255                                                |

A malformed `marketing_contact_id` is dropped the same way. An invalid attribution field is dropped (and logged) and the reservation is still created. An over-long `channel_id` or `conversation_id` is a `400`. A click identifier (`ctwa_clid` or similar) is ignored if sent and never stored.

---

## List Reservations

```
GET /api/reservations
```

### Query Parameters

| Param  | Type   | Required | Description                                                                 |
| ------ | ------ | -------- | --------------------------------------------------------------------------- |
| date   | string | No       | `YYYY-MM-DD` in the organization's timezone. Default: today, unless `phone`, `identity_channel`/`identity_id` or `from` is given |
| status | string | No       | One status, or several comma-separated: `requested,confirmed`              |
| phone  | string | No       | Only this guest's reservations (national or `+international`)              |
| identity_channel | string | No | `whatsapp`, `instagram`, `messenger`, `tiktok` or `web`; goes with `identity_id` |
| identity_id | string | No     | Only the reservations of the guest with this user id on that channel, e.g. `CO.1708865504238704`. Ignored when `phone` is given |
| from   | string | No       | Only those starting at or after this RFC 3339 time. Without `phone` or an identity, every day from then on; it cannot be combined with `date` |

Ordered by `starts_at`, oldest first, in every status unless filtered. Times in responses are UTC.

To find every request still waiting for staff, whatever its day, ask for `status=requested&from=<start of today>`. Bookings are at most 60 days ahead, so the list stays short.

### Example Response (200 OK)

```json
{
  "reservations": [
    {
      "id": "019a5e1c-7b2e-7c41-9d0a-2f6c1e8b4a10",
      "contact_id": "019a5e1c-7b2d-7f90-a3b1-6e2d4c9f8a01",
      "contact_phone": "+573005559876",
      "name": "Luis",
      "party_size": 4,
      "starts_at": "2026-11-10T00:00:00Z",
      "source": "phone",
      "status": "confirmed",
      "origin": {},
      "created_at": "2026-11-08T20:02:11Z",
      "updated_at": "2026-11-08T20:02:11Z"
    },
    {
      "id": "019a5e1d-0c44-7a8e-b7d2-91f0a6c3e5b2",
      "contact_id": "019a5e1d-0c43-7d15-8e6a-c2b7f4a19d03",
      "contact_phone": "+573005551234",
      "name": "Ana",
      "party_size": 6,
      "starts_at": "2026-11-10T01:00:00Z",
      "source": "agent",
      "status": "requested",
      "pending_reason": "disabled",
      "origin": {
        "channel": "whatsapp",
        "channel_id": "ch_1",
        "conversation_id": "conv_9",
        "attribution": { "source": "meta_ctwa", "ad_id": "120210000000001", "clicked_at": "2026-11-08T14:00:00Z" }
      },
      "created_at": "2026-11-08T20:10:40Z",
      "updated_at": "2026-11-08T20:10:40Z"
    }
  ],
  "total": 2
}
```

### Errors

| Status | Code               | When                                          |
| ------ | ------------------ | --------------------------------------------- |
| 400    | `VALIDATION_ERROR` | `date`, `status`, `phone`, `identity_channel`, `identity_id` or `from` is invalid, one of `identity_channel` and `identity_id` comes without the other, or `from` comes with `date` and no `phone`; `field` names it |
| 403    | —                  | Missing `reservations:read`                   |

---

## Get Reservation

```
GET /api/reservations/:id
```

Returns one [reservation](#the-reservation-object).

### Errors

| Status | Code                    | When                                         |
| ------ | ----------------------- | -------------------------------------------- |
| 404    | `RESERVATION_NOT_FOUND` | No such reservation in this organization     |

---

## Create Reservation

```
POST /api/reservations
```

An `agent` reservation needs `reservations:create` and is stored `confirmed` or `requested` as the [auto-confirm policy](#auto-confirm-policy) decides; the policy never refuses one. Any other source needs `reservations:manage` and is stored as `confirmed`. The guest's contact is created or updated in the same transaction.

### Request Body

| Field          | Type    | Required | Description                                                 |
| -------------- | ------- | -------- | ----------------------------------------------------------- |
| customer_phone | string  | No       | National (read in the home region) or `+international`. Omit or leave empty when the guest gave no number |
| customer_identity | object | No     | The guest's user id on a messaging channel: `{"channel": "whatsapp", "id": "CO.1708865504238704"}`. See [Channel identities](#channel-identities) |
| name           | string  | Yes      | 1–100 characters after trimming                             |
| party_size     | integer | Yes      | 1–50                                                        |
| starts_at      | string  | Yes      | RFC 3339 with offset; in the future, at most 60 days ahead  |
| notes          | string  | No       | At most 500 characters                                      |
| source         | string  | Yes      | `agent`, `phone`, `walk_in` or `staff`. `whatsapp` is still accepted for one release and stored as `agent` |
| origin         | object  | No       | See [Origin](#origin)                                       |

### Example Request (staff)

```json
{
  "customer_phone": "300 555 9876",
  "name": "Luis",
  "party_size": 4,
  "starts_at": "2026-11-09T19:00:00-05:00",
  "notes": "Cumpleaños",
  "source": "phone"
}
```

### Example Response (201 Created)

```json
{
  "id": "019a5e1c-7b2e-7c41-9d0a-2f6c1e8b4a10",
  "contact_id": "019a5e1c-7b2d-7f90-a3b1-6e2d4c9f8a01",
  "contact_phone": "+573005559876",
  "name": "Luis",
  "party_size": 4,
  "starts_at": "2026-11-10T00:00:00Z",
  "notes": "Cumpleaños",
  "source": "phone",
  "status": "confirmed",
  "origin": {},
  "created_at": "2026-11-08T20:02:11Z",
  "updated_at": "2026-11-08T20:02:11Z"
}
```

### Example Request (agent)

```json
{
  "customer_phone": "573005551234",
  "name": "Ana",
  "party_size": 4,
  "starts_at": "2026-11-09T12:00:00-05:00",
  "source": "agent",
  "origin": { "channel": "whatsapp", "channel_id": "ch_1", "conversation_id": "conv_9" }
}
```

### Example Response (201 Created, the policy accepted it)

```json
{
  "id": "019a5e1d-0c44-7a8e-b7d2-91f0a6c3e5b2",
  "contact_id": "019a5e1d-0c43-7d15-8e6a-c2b7f4a19d03",
  "contact_phone": "+573005551234",
  "name": "Ana",
  "party_size": 4,
  "starts_at": "2026-11-09T17:00:00Z",
  "source": "agent",
  "status": "confirmed",
  "origin": { "channel": "whatsapp", "channel_id": "ch_1", "conversation_id": "conv_9" },
  "created_at": "2026-11-08T20:10:40Z",
  "updated_at": "2026-11-08T20:10:40Z"
}
```

The same request for 10 people is stored `"status": "requested"` with `"pending_reason": "party_size"`.

### Guests without a phone

A staff reservation (`phone`, `walk_in`, `staff`) may omit `customer_phone`; each such guest gets a new contact, so two phoneless guests are never merged, and the reservation reads `"contact_phone": null`. An `agent` reservation needs `customer_phone` or a `customer_identity` on any channel: one contact is kept per phone and one per channel and user id, and a later reservation that brings both fills in whichever the contact was missing. Identities are never returned with a reservation.

### Channel identities

A contact holds at most one user id per channel, and an id is only ever matched together with its channel.

| channel | id format | Example |
| ------- | --------- | ------- |
| `whatsapp` | `^[A-Z]{2}\.[A-Za-z0-9.]{1,137}$` (business-scoped user id) | `CO.1708865504238704` |
| `instagram` | `^[0-9]{1,32}$` | `17841400000000000` |
| `messenger` | `^[0-9]{1,32}$` | `6123456789012345` |
| `tiktok` | `^[A-Za-z0-9._:-]{1,140}$` | |
| `web` | `^[A-Za-z0-9._:-]{1,140}$` (the chat widget's session id) | |

The reservation's `origin.channel` is the identity's channel, so an `agent` reservation takes an identity from any channel.

```bash
curl -X POST "$BASE_URL/reservations" -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"name":"Laura","party_size":2,"starts_at":"2026-12-07T20:00:00-05:00","source":"staff"}'
```

```json
{
  "id": "019af1a2-3b4c-7d5e-8f60-718293a4b5c6",
  "contact_id": "019af1a2-3b4b-7c2d-9e1f-a0b1c2d3e4f5",
  "contact_phone": null,
  "name": "Laura",
  "party_size": 2,
  "starts_at": "2026-12-08T01:00:00Z",
  "source": "staff",
  "status": "confirmed",
  "origin": {},
  "created_at": "2026-12-06T18:00:00Z",
  "updated_at": "2026-12-06T18:00:00Z"
}
```

### Errors

| Status | Code               | When                                                         |
| ------ | ------------------ | ------------------------------------------------------------ |
| 400    | `VALIDATION_ERROR` | A field is invalid; `field` names it (e.g. `party_size`, `starts_at`, `origin.channel_id`, `customer_identity.channel`, `customer_identity.id`). An `agent` reservation with neither `customer_phone` nor `customer_identity` names `customer_phone` |
| 403    | —                  | `agent` without `reservations:create`, or another source without `reservations:manage` |
| 422    | `OUTSIDE_RESERVATION_HOURS` | An `agent` request whose `starts_at` is outside a non-empty [reservation schedule](#reservation-hours). Nothing is stored. `next_opens_at` is the next opening within seven days, in the organization's timezone, or `null` |

```json
{ "error": "invalid party_size: must be between 1 and 50", "code": "VALIDATION_ERROR", "field": "party_size" }
```

```json
{ "error": "the reservation is outside the reservation hours", "code": "OUTSIDE_RESERVATION_HOURS", "next_opens_at": "2026-12-19T10:00:00-05:00" }
```

Validation errors win: an invalid `party_size` is answered `400` even when `starts_at` is outside the hours. Staff reservations are never refused for their hour.

---

## Reservation hours

```
GET /api/reservations/hours
```

Returns the weekly windows in which an `agent` request may start, in the organization's timezone. Needs `reservations:read` or `reservations:create`, so the agent's API key can call it. It is scoped to the caller's organization and returns only these two fields.

```json
{
  "timezone": "America/Bogota",
  "schedule": [{ "day": "sat", "opens": "10:00", "closes": "22:00" }]
}
```

An empty `schedule` means any time. A window whose `closes` is before `opens` ends the next day. The window is `[opens, closes)`: the closing minute is outside. The schedule is set through [`PATCH /api/organization/settings`](./organization-settings.md#reservations), whether or not auto-confirm is on.

| Status | When |
| ------ | ---- |
| 401    | No credentials |
| 403    | The caller holds neither `reservations:read` nor `reservations:create` |

---

## Auto-confirm policy

Each organization's `reservations` settings decide whether an `agent` request is confirmed at once. They are set through [`PATCH /api/organization/settings`](./organization-settings.md#reservations), and are off by default. Staff reservations ignore the policy.

An `agent` request is stored `confirmed` when every rule below holds. Otherwise it is stored `requested`, with `pending_reason` set to the first rule that failed, checked in this order:

| `pending_reason`   | The rule that held for a confirmation |
| ------------------ | ------------------------------------- |
| `disabled`         | `auto_confirm_enabled` is `true` |
| `party_size`       | `party_size` is at most `max_party_size` |
| `notice`           | `starts_at` is at least `min_notice_minutes` after now |
| `daily_cap`        | The `party_size` of that day's `confirmed` and `visited` reservations, from every source, plus this one, is at most `daily_guest_cap`. The day is the organization's calendar day of `starts_at` |

An `agent` request outside the [reservation hours](#reservation-hours) is refused before the policy runs, so no rule above looks at the schedule. `outside_schedule` appears only on reservations stored before this change.

Requests for the same organization and day are checked against the cap one at a time, so two concurrent requests never both take the last seats. A requested reservation then follows the [lifecycle](#lifecycle) like any other.

A reservation the policy confirms records **no** `reservation.confirmed` marketing event: the agent has already told the guest in the chat. Staff screens still receive it on [`/api/sse/reservations`](#endpoints). When staff later confirm a `requested` one, the event is recorded as usual.

---

## Confirm, Decline, Cancel, Visited, No-show

```
POST /api/reservations/:id/confirm
POST /api/reservations/:id/decline
POST /api/reservations/:id/cancel
POST /api/reservations/:id/visited
POST /api/reservations/:id/no-show
```

Each returns the updated [reservation](#the-reservation-object).

| Action    | From                                   | Body                                   |
| --------- | -------------------------------------- | -------------------------------------- |
| confirm   | `requested`                            | none                                   |
| decline   | `requested`                            | `{"reason": "Fully booked"}` (optional, ≤255) |
| cancel    | `requested`, `confirmed`               | none as staff; `{"customer_phone": "..."}` or `{"customer_identity": {"channel": "...", "id": "..."}}` for the guest |
| visited   | `requested`, `confirmed`, `no_show`, from 60 minutes before `starts_at` | none |
| no-show   | `confirmed`, `visited`; `requested` once `starts_at` has come | none |

**Cancel** with `reservations:manage` cancels as staff (`cancelled_by: "staff"`). Without it, the body's `customer_phone`, or else its `customer_identity` (channel and id together), must own the reservation (an empty value never matches, so a phoneless staff reservation cannot be cancelled this way), which must be `requested` or `confirmed` and not started; anything else answers `404 RESERVATION_NOT_FOUND`, the same as an unknown id, and changes nothing.

An agent reservation's confirm, decline and cancel each send an event to marketing-app, which messages the guest (see [marketing events](marketing-events.md)). A change made once `starts_at` has come sends nothing: the guest is not told about a booking already over. Visited and no-show send `reservation.visited` and `reservation.no_show` whenever they are marked.

### Example Request (decline)

```json
{ "reason": "Fully booked" }
```

### Example Response (200 OK)

```json
{
  "id": "019a5e1d-0c44-7a8e-b7d2-91f0a6c3e5b2",
  "contact_id": "019a5e1d-0c43-7d15-8e6a-c2b7f4a19d03",
  "contact_phone": "+573005551234",
  "name": "Ana",
  "party_size": 6,
  "starts_at": "2026-11-10T01:00:00Z",
  "source": "agent",
  "status": "declined",
  "decline_reason": "Fully booked",
  "origin": { "channel": "whatsapp", "channel_id": "ch_1", "conversation_id": "conv_9" },
  "created_at": "2026-11-08T20:10:40Z",
  "updated_at": "2026-11-08T20:31:02Z"
}
```

### Errors

| Status | Code                             | When                                                      |
| ------ | -------------------------------- | --------------------------------------------------------- |
| 400    | `VALIDATION_ERROR`               | `reason` too long; guest cancel without `customer_phone` or `customer_identity`  |
| 403    | —                                | Missing the permission                                    |
| 404    | `RESERVATION_NOT_FOUND`          | Unknown id, or not the guest's to cancel                  |
| 409    | `INVALID_RESERVATION_TRANSITION` | Not allowed from the current status                       |

```json
{
  "error": "a declined reservation cannot become confirmed",
  "code": "INVALID_RESERVATION_TRANSITION",
  "from": "declined",
  "to": "confirmed"
}
```

---

## Stream Reservation Changes (SSE)

```
GET /api/sse/reservations
Accept: text/event-stream
```

A [Server-Sent Events](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events) stream for staff screens. Each time a reservation of the caller's organization is created or changes status (staff actions, the guest's request or cancellation), the stream sends a `reservation` event whose data is the whole [reservation](#the-reservation-object). Nothing is sent for other organizations.

The stream opens with a `: connected` comment and sends a `: heartbeat` comment every 15 seconds. It does not replay changes: a screen loads the day with `GET /api/reservations` each time it (re)connects, then applies events by `id`. Delivery is best effort; a screen too slow to read is skipped.

Needs `reservations:manage` (admin, manager). The agent role, which can read reservations, cannot open the stream.

### Example Stream

```
: connected

event: reservation
data: {"id":"019a5e1d-0c44-7a8e-b7d2-91f0a6c3e5b2","contact_id":"019a5e1d-0c43-7d15-8e6a-c2b7f4a19d03","contact_phone":"+573005551234","name":"Ana","party_size":6,"starts_at":"2026-11-10T01:00:00Z","source":"whatsapp","status":"requested","origin":{"channel":"whatsapp","channel_id":"ch_1","conversation_id":"conv_9"},"created_at":"2026-11-09T20:10:40Z","updated_at":"2026-11-09T20:10:40Z"}

: heartbeat
```

### Errors

| Status | Code | When                                    |
| ------ | ---- | --------------------------------------- |
| 401    | —    | Missing or invalid token                |
| 403    | —    | Missing `reservations:manage`           |
| 404    | —    | On the box (edge)                       |
