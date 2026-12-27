# Orders (Open Bills)

Manages open orders (open bills) — active tabs that can contain products before being paid and converted to a bill.

## Endpoints

| Method | Endpoint                                                     | Description                    |
| ------ | ------------------------------------------------------------ | ------------------------------ |
| POST   | `/api/orders`                                                | Create a new order             |
| GET    | `/api/orders`                                                | List all active orders (filterable) |
| GET    | `/api/orders/closed`                                         | List orders closed today (filterable) |
| GET    | `/api/orders/closed/:id`                                     | Get a closed order with products |
| GET    | `/api/orders/:id`                                            | Get order with products        |
| PUT    | `/api/orders/:id`                                            | Update an order                |
| DELETE | `/api/orders/:id`                                            | Delete (soft) an order         |
| POST   | `/api/orders/pay-order`                                      | Pay and close an order         |
| PUT    | `/api/orders/:id/payment-review`                             | Mark a manual agent order's payment as under review (cloud only) |
| DELETE | `/api/orders/:id/payment-review`                             | Clear that mark (cloud only)   |
| PATCH  | `/api/orders/:id/products/:open_bill_product_id/complete`    | Mark product as completed      |
| PATCH  | `/api/orders/:id/products/:open_bill_product_id/in-progress` | Mark product as in-progress    |
| PATCH  | `/api/orders/:id/products/:open_bill_product_id/uncomplete`  | Revert a product to created    |
| PATCH  | `/api/orders/:id/products/:open_bill_product_id/cancel`      | Cancel a product in the order  |

> **Note:** Paying an order (`POST /api/orders/pay-order`) requires the `orders:pay` permission, which is granted only to **manager** and **admin** roles. Servers can create, update, and cancel product lines, but cannot pay/close a bill.
>
> **Note:** Marking a product **completed** or **in-progress** requires the `orders:complete-product` permission (the kitchen preparation flow), granted to **cooker**, **manager**, and **admin** roles. **Cancelling** a product requires `orders:update` (server, manager, admin) — cookers cannot cancel product lines.

### The agent role

A user whose **only** role is `agent` (the WhatsApp agent's service user) is further limited by the service:

- `POST /api/orders` accepts only `takeaway` and `delivery`. A `dine_in` order (or one without `order_type`) is refused with `403 AGENT_ORDER_TYPE_NOT_ALLOWED`.
- `PUT /api/orders/:id`, `DELETE /api/orders/:id` and `PATCH …/cancel` work only on takeaway and delivery orders **it created**. Any other order is refused with `403 ORDER_NOT_OWNED` and left untouched.
- `POST /api/orders` and `PUT /api/orders/:id` with any line whose product has `available_to_agent: false` (see [products.md](products.md#the-agent-role)) are refused with `422 PRODUCT_NOT_AVAILABLE_TO_AGENT`, and nothing is created or changed. This holds even for an order taken before the product was hidden.

```json
{
  "error": "The agent can only change takeaway and delivery orders it created",
  "code": "ORDER_NOT_OWNED"
}
```

A user with a staff role besides `agent` is not limited.

### Payment links (agent orders)

An order the agent-only user creates is an **agent order**: it is paid through a Wompi payment link, or by staff at the till. Cloud only; staff-created and `dine_in` orders get no link and behave as before.

- **Refused without Wompi.** In an organization without payment links configured (no [Wompi integration](organization-integrations.md), or the cloud has no `INTEGRATION_SECRETS_KEY`), an agent order is refused with `422 PAYMENT_LINKS_NOT_CONFIGURED` and nothing is created. The check runs after validation and the [ordering availability](#ordering-availability) check, before the zone check.
- **One active link per order.** After the order is created, a single-use link for its total is made, expiring `PAYMENT_LINK_TTL` (30 minutes) after the order was created. Its URL is `payment_url` on the create response and on `GET /api/orders/:id` while the order is unpaid. If Wompi fails, the order is still created, without `payment_url`; such an order never expires, and staff pay or void it.
- **A change replaces the link.** `PUT /api/orders/:id` on an order with a link deactivates it and returns a new `payment_url` for the new total, with the **same** expiry. A payment on the old link pays nothing (see [Wompi webhook](./wompi-webhook.md)).
- **Paid by Wompi.** An approved Wompi transaction for the active link and its exact amount pays the order exactly as `pay-order` does: bill, e-invoice, release to the kitchen, `order.paid`.
- **Voiding deactivates the link** (`DELETE /api/orders/:id`).
- **Unpaid orders expire.** A cloud job, every 15 seconds, voids an agent order whose link has expired unpaid, as `DELETE` does (stock returned, `order.cancelled`), with `void_reason: "payment_expired"`, and records `order.expired` for marketing-app. A payment still pending at Wompi holds the order until it resolves.

### Payment strategies (agent orders)

Each organization chooses how its agent orders are paid, in [Payment settings](./payment-settings.md): `wompi` (the link above; the default for an organization that never chose) or `manual`. An agent order records the strategy it was created under as `payment_strategy` and keeps it through its changes, its payment and its expiry, whatever the organization chooses later. Staff-created and `dine_in` orders have none.

A **manual** order:

- **Needs no Wompi.** It is created even when the organization has no Wompi integration. Under `wompi` without one, the order is still refused with `422 PAYMENT_LINKS_NOT_CONFIGURED`.
- **Gets no link.** Its reads carry `payment_instructions` (the organization's *current* transfer instructions) and `payment_under_review` while it is unpaid, and no `payment_url`.
- **Expires on its own window.** `payment_expires_at` is the creation time plus the organization's `manual_window_minutes` at that moment (default 60). A change (`PUT /api/orders/:id`) does not move it. The same job that expires links voids the order after it, as `DELETE` does, with `void_reason: "payment_expired"`, and records `order.expired`.
- **Is paid by staff** with `POST /api/orders/pay-order`, as at the till: the bill is written, the e-invoice queued, the lines released to the kitchen and `order.paid` recorded.
- **Can be marked under review.** While staff check a transfer, `PUT /api/orders/:id/payment-review` marks the order (`payment_under_review: true`) and the expiry job leaves it alone until `DELETE /api/orders/:id/payment-review` clears the mark, it is paid, or it is voided. Both need `orders:pay`, respond `200` with the order (`GET /api/orders/:id` shape), and are idempotent. `404` for an unknown order; `409 PAYMENT_REVIEW_NOT_ALLOWED` for an order that is paid, voided, or not a manual agent order.

| Field | Type | Description |
| ----- | ---- | ----------- |
| `payment_strategy` | string | `manual` or `wompi`; absent on staff and `dine_in` orders |
| `payment_expires_at` | string | RFC 3339; manual orders only: when the order is voided if still unpaid |
| `payment_review_started_at` | string | RFC 3339; manual orders only: when staff marked the payment under review |
| `payment_instructions` | string | Unpaid manual orders only: the organization's transfer instructions |
| `payment_under_review` | boolean | Unpaid manual orders only |

```json
{
  "id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d50",
  "total_amount": "45000",
  "order_type": "takeaway",
  "payment_strategy": "manual",
  "payment_expires_at": "2026-11-24T13:00:00Z",
  "payment_instructions": "Llave Bre-B 3001234567, a nombre de Laguna Escondida SAS",
  "payment_under_review": false
}
```

### Payment QR (wompi agent orders)

An agent order under `wompi` can also be paid with a Bancolombia QR, paid from Bancolombia and Nequi accounts. The link is always created first; the QR is best effort and never the only way to pay.

- **When.** After the link, when the organization's Wompi integration holds the [QR keys](organization-integrations.md) (`qr_enabled`) and the create request has `payment_terms_accepted: true`: the agent's statement that the customer confirmed an order summary showing Wompi's two documents (read them from `payment_terms` in [Organization Settings](organization-settings.md)). Without either, the order has its link only.
- **What the order returns.** `payment_qr_url`: a public image URL (`GET /api/payments/qr/:token`, below). It is absent when the order has no QR, Wompi refused it, or the image has not arrived. Creating the order waits up to `PAYMENT_QR_WAIT` (default 5 seconds) for the image; a late one appears on the next read of the order.
- **A change replaces it.** `PUT /api/orders/:id` retires the active QR and, if the order had one, creates a new one for the new total (new reference, new URL) without the terms being accepted again. The old URL answers `404`.
- **Paying, voiding and expiring retire it.** A QR cannot be cancelled at Wompi, so a payment made on a retired QR pays nothing: it is stored unmatched and logged for staff to refund, like an unmatched link payment.
- **Paid by the QR.** An approved Wompi transaction with no payment link and the reference of the order's active QR, for its exact amount, pays the order as the link does (see [Wompi webhook](./wompi-webhook.md)). A QR transaction that fails (`DECLINED`, `VOIDED`, `ERROR`) retires the QR; the order keeps its link.

| Field | Type | Description |
| ----- | ---- | ----------- |
| `payment_terms_accepted` | boolean | Request, create only: the customer confirmed a summary showing Wompi's terms. Without it no QR is created |
| `payment_qr_url` | string | Response: the active QR's image URL; absent when there is none |

### Get a QR image

```
GET /api/payments/qr/:token
```

**Public, cloud only.** No credentials: WhatsApp fetches it. The token is random (256 bits) and carries no order or organization id. Answers `200` with `image/png` (drawn from the stored QR on each request; nothing is kept as a file, and the response is not cached), and `404` for an unknown token, a retired QR or one that has not arrived. The route does not exist on an edge box.

## Order types: dine-in, takeaway and delivery

Every order has an `order_type`:

| Type       | Meaning                          | Required on create                                          |
| ---------- | -------------------------------- | ----------------------------------------------------------- |
| `dine_in`  | Eaten at the restaurant (default) | Nothing new                                                |
| `takeaway` | Picked up by the customer         | `customer_phone`                                           |
| `delivery` | Taken to the customer             | `customer_phone`, `delivery_address`, `delivery_lat`, `delivery_lng` inside an active [delivery zone](./delivery-zones.md) |

- **Set on create only.** `PUT /api/orders/:id` cannot change the type, contact, address or location; a customer who moved cancels and re-orders.
- **Phones are stored in E.164** (`+573005551234`). Spaces, dashes, dots and parentheses are ignored. A number starting with `+` is read as international; anything else as a number of the configured home region (`PHONE_HOME_REGION`, default Colombia), which also accepts that region's numbers written with the country code but no `+` (`573005551234`). Invalid numbers are rejected with `400 INVALID_PHONE`.
- **The delivery location is the pin, not the address.** `delivery_lat`/`delivery_lng` are decimal degrees (strings, up to 6 decimals). The address is free text for the rider (building, apartment, door) and is never geocoded. The order records the oldest active zone containing the pin; if none contains it, or no zone is active, the order is refused with `422`.
- `delivery_lat`/`delivery_lng` sent with a `dine_in` or `takeaway` order are ignored.
- **Deliveries are cloud only.** The box refuses a `delivery` order with `422 DELIVERY_CLOUD_ONLY` before any zone check, and creates nothing.
- The contact is **not** a fiscal customer: no bill owner is created. Choosing who the invoice is for still happens at `pay-order`.
- Orders replicated from the restaurant (edge) are always `dine_in`.

### Delivery fee

A `delivery` order records the [delivery fee](./delivery-zones.md#delivery-fee) of the zone it is accepted in, with its base, ICO and ICO rate, as they are at that moment.

- **Not taken from the request.** A `delivery_fee` sent on create is ignored; the zone's fee is used. Use [`GET /api/delivery-zones/check`](./delivery-zones.md#check-a-point) to quote it beforehand: it comes from the same zone lookup.
- **Part of the total.** `total_amount` = the lines (`total_price_with_taxes × quantity`) **plus** `delivery_fee`. The Wompi payment link and the paid amount charge that total.
- **Fixed.** Repricing the zone or changing its ICO rate, redrawing it, or replacing the order's lines with `PUT`, never changes it: after an update the total is the new lines plus the recorded fee.
- **Never a line.** It is not in `products`, never reaches a kitchen board, and reserves or consumes no stock.
- **Returned on every order read** (create, update, the active list, a single order, the closed list and a single closed order) as `delivery_fee`, `delivery_fee_base`, `delivery_fee_ico` and `delivery_fee_ico_rate` (strings; the fee includes ICO at that rate, a fraction such as `"0.08"`). Orders that recorded a fee before the rate existed return `"0.08"`. A free zone gives `"delivery_fee": "0"`. `dine_in` and `takeaway` orders have no such fields.
- At payment the fee goes to the bill and the electronic invoice gets a separate "Domicilio" item (see [Invoices → Delivery fee item](./invoices.md#delivery-fee-item)).

### Ordering availability

The organization can pause `delivery` and `takeaway` and give each a weekly schedule (see [Organization Settings](./organization-settings.md)). Creating a `takeaway` or `delivery` order while that type is paused or outside its hours is refused with `422` (`ORDERING_PAUSED` or `OUTSIDE_ORDERING_HOURS`), and nothing is created.

- It applies to every creator, staff and agent alike.
- It runs after the request is validated and, on the box, after `DELIVERY_CLOUD_ONLY`. For a delivery it runs **before** the zone check, so a paused delivery says paused, not outside the zone.
- `dine_in` is never affected, and neither are updating, voiding or paying an order that already exists.
- An organization that never configured anything is always open.

### Held until paid

The lines of an **unpaid** `takeaway` or `delivery` order are **held out of the kitchen**:

- They are not on any kitchen board (SSE feed and "Comandas Listas"), and no live SSE event is sent when such an order is created, edited or deleted.
- `in-progress` and `complete` on them return `409 ORDER_AWAITING_PAYMENT`, whoever calls.
- The order stays editable (`PUT`), its lines cancellable, and it can be deleted (stock returned), like any open order. Stock is reserved at creation, as for any order.

**Paying reports agent orders.** Paying an agent order that has an `origin.channel_id` records `order.paid` for marketing-app in the payment's transaction, whether it is paid in the cloud or the payment arrives from the box through sync (see [marketing events](./marketing-events.md)). Orders taken at the till record nothing.

**Paying releases them.** After `POST /api/orders/pay-order`, the lines appear live on their kitchen boards (an `open_bill_product.created` SSE event per line), and from then on follow the [paid-order lifecycle](#kitchen-lines-after-payment). The kitchen's waiting time (`created_at` on the board) is the **payment instant**, both in the live event and after a reload. `dine_in` is unchanged.

## Kitchen lines after payment

Paying an order (`POST /api/orders/pay-order`) **closes the order but not its kitchen lines**:

- The order leaves the active list (`GET /api/orders`), cannot be edited, re-paid or deleted, and appears in the closed orders of its day. `GET /api/orders/:id` returns `404` for it.
- Its unfinished lines **stay on the kitchen board** (SSE feed and "Comandas Listas") until they are completed or cancelled, exactly like an open order's lines.
- On a paid order's lines, **complete**, **in-progress** and **uncomplete** work as usual (`200`). **Cancel** is refused with `409 Conflict`: the money is already taken, so a refund is a staff decision outside the system.
- A **deleted (voided)** order's lines leave the board, and every line endpoint on it returns `404 Order not found`.
- Every kitchen-feed line (SSE events, `GET /api/open-bill-products/:area/pending` and `/completed`) carries its order's `order_type` (`dine_in`, `takeaway`, `delivery`). The cloud board uses it to offer in-progress/complete on `takeaway` and `delivery` lines, which only exist in the cloud; `dine_in` lines belong to the box and stay read-only there.
- Orders closed before this behavior shipped are treated as voided: their lines do not reappear on the board.

### Line timing

Each line records `started_at` (first set in-progress) and `completed_at` (completed). Completing a line that was never in progress records only `completed_at`. Uncompleting clears `completed_at` (and `started_at` too when the line was in progress). Later edits to the order never move them. The kitchen feed's `completed_at` is the real completion instant. Lines completed before this change fall back to their last update time.

---

## Create Order

`POST /api/orders`

Creates a new open order. Products are optional — an empty order can be created.

The `temporal_identifier` must be unique among **active** orders. An order is active while it is not completed, cancelled, or deleted. Creating an order whose `temporal_identifier` matches an existing active order is rejected with `409 Conflict`. Once an order is completed or cancelled, its `temporal_identifier` may be reused.

### Retrying safely: `X-Idempotency-Key`

Send an optional `X-Idempotency-Key` header (1–255 characters, a fresh UUID per order works well) to make the request safe to retry after a timeout or a dropped connection.

- The **first** request with a key creates the order as usual.
- A **retry** with the same key, same user and same body creates nothing. It returns `201 Created` with the order the first request created, plus the response header `Idempotent-Replayed: true`. The body is the original response, even if the order has changed since.
- If the first request **failed** (any 4xx/5xx), the key is freed, and a retry is processed as a new request.
- Without the header, nothing changes: each request creates an order.

| Status | `code`                            | When                                                                   |
| ------ | --------------------------------- | ---------------------------------------------------------------------- |
| 400    | `INVALID_IDEMPOTENCY_KEY`         | The key is longer than 255 characters                                  |
| 409    | `IDEMPOTENCY_REQUEST_IN_PROGRESS` | A request with this key is still being processed; retry in a few seconds |
| 422    | `IDEMPOTENCY_KEY_REUSED`          | The key was already used by another user or with a different body      |

A request that dies mid-flight holds its key for 2 minutes, after which a retry takes it over. Keys are kept per node (cloud or edge box) and are not synced.

### Request Body

| Field               | Type     | Required | Description                                   |
| ------------------- | -------- | -------- | --------------------------------------------- |
| open_bill_id        | string   | Yes      | UUID for the new order                         |
| temporal_identifier | string   | Yes      | UUID used as a temporary human-readable label; unique among active orders |
| descriptor          | string   | No       | Optional description / table name              |
| products            | array    | No       | List of products to add                        |
| products[].open_bill_product_id | string | Yes | UUID for each line item              |
| products[].product_id           | string | Yes | Product UUID                         |
| products[].quantity             | int    | Yes | Quantity (min 1)                     |
| products[].notes                | string | No  | Optional notes for the item          |
| products[].choices              | array  | No  | For a plate with option slots: choice ids, at most one per slot; an omitted slot takes its default (see [Plate choices](#plate-choices)) |
| order_type          | string | No       | `dine_in` (default), `takeaway` or `delivery` |
| customer_name       | string | No       | Customer name |
| customer_phone      | string | Conditional | Required for `takeaway` and `delivery` from staff; the customer agent may send `customer_identity` instead. Normalized to E.164 |
| customer_identity   | object | Conditional | The guest's user id on a messaging channel: `{"channel": "whatsapp", "id": "CO.1708865504238704"}` (formats in [Reservations → Channel identities](./reservations.md#channel-identities)). Customer agent only; sent by staff it is refused with `customer_phone` required. The order is linked to the contact holding that id, created on first use |
| delivery_address    | string | Conditional | Required for `delivery`; reference for the rider |
| delivery_lat        | string | Conditional | Required for `delivery`; latitude in [-90, 90] |
| delivery_lng        | string | Conditional | Required for `delivery`; longitude in [-180, 180] |
| origin              | object | No       | Where an agent order came from, set by the customer MCP server from the WhatsApp runtime's headers. Fixed at creation; returned on staff reads. See [Reservations → Origin](./reservations.md#origin) |
| origin.channel      | string | No       | Customer agent only: `whatsapp`, `instagram`, `messenger`, `tiktok` or `web`. Taken from `customer_identity` when one is sent, else this value, else `whatsapp`. An unknown value is a `400` naming `origin.channel`. Staff orders have none |
| origin.channel_id   | string | No       | marketing-app channel (≤128); an agent order with one reports `order.paid` / `order.cancelled` to marketing-app ([marketing events](./marketing-events.md)) |
| origin.conversation_id | string | No    | marketing-app conversation (≤128) |
| origin.marketing_contact_id | string | No | Encargado's contact id, a canonical lowercase UUID; a malformed value is dropped, never failing the order |
| origin.attribution  | object | No       | `source`, `ad_id`, `clicked_at`, `campaign_id`, `campaign_name`; an invalid field is dropped, never failing the order |

### Plate choices

A plate with option slots (see [Products API → Plate Option Slots](./products.md#plate-option-slots)) takes `choices`, a list of choice ids. The line resolves to **exactly one choice per slot**: the one sent for that slot, or the slot's default. The server sums the chosen bundles into the line's `side_dishes`, which order reads and the kitchen feed return as the ingredients the line consumes (older orders keep the side dishes they were taken with), and records the resolved choices with the slot and choice names they were taken with. Choices never change the price.

The whole request is rejected with `400`, and nothing is created or changed, when a line:

- sends a choice id that is not a current choice of that plate (a removed choice, or one of another plate);
- sends two choices of one slot, or the same id twice;
- sends `side_dishes` (option slots replaced side dishes; any product);
- sends `choices` for a product without slots.

The rule is the same for staff and the agent. A change the configuration does not allow goes in the line's `notes`, for staff to confirm.

### Example Request

```json
{
  "open_bill_id": "550e8400-e29b-41d4-a716-446655440000",
  "temporal_identifier": "660e8400-e29b-41d4-a716-446655440001",
  "descriptor": "Mesa 5",
  "products": [
    {
      "open_bill_product_id": "770e8400-e29b-41d4-a716-446655440002",
      "product_id": "880e8400-e29b-41d4-a716-446655440003",
      "quantity": 2,
      "notes": "Sin hielo"
    },
    {
      "open_bill_product_id": "770e8400-e29b-41d4-a716-446655440004",
      "product_id": "019a5b00-0000-7000-8000-0000000000f1",
      "quantity": 1,
      "choices": ["019a5b10-0000-7000-8000-000000000b04"]
    }
  ]
}
```

The second line is a tilapia with "Papas": it is served with Arroz blanco (default), Papas and Ensalada (default).

An agent order's response also carries `payment_url`, the link that pays it, when Wompi made one:

```json
{
  "id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d50",
  "total_amount": "45000",
  "status": "created",
  "order_type": "takeaway",
  "customer_phone": "+573005551234",
  "payment_url": "https://checkout.wompi.co/l/3Z0Cfi"
}
```

### Example Response (201 Created)

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "temporal_identifier": "660e8400-e29b-41d4-a716-446655440001",
  "total_amount": "25000",
  "status": "created",
  "descriptor": "Mesa 5",
  "created_at": "2025-06-15T10:30:00Z",
  "updated_at": "2025-06-15T10:30:00Z",
  "order_type": "dine_in"
}
```

### Who needs a phone

| Caller | `takeaway` / `delivery` needs |
| ------ | ----------------------------- |
| Staff  | `customer_phone`; a `customer_identity` alone is refused (`customer_phone`) |
| Customer agent | `customer_phone`, `customer_identity`, or both; with neither it fails naming `customer_phone`, and an invalid identity names `customer_identity.id` |

A guest with only a user id is stored with no phone (never an empty string) and linked through `contact_id`; the order is never created without a phone or a contact.

### Example Request (agent order, guest without a phone)

```json
{
  "open_bill_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d70",
  "temporal_identifier": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d71",
  "order_type": "takeaway",
  "customer_name": "Ana Gómez",
  "customer_identity": { "channel": "whatsapp", "id": "CO.1708865504238704" },
  "origin": { "channel_id": "ch_1", "conversation_id": "conv_9" },
  "products": [
    { "open_bill_product_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d72", "product_id": "PRODUCT_ID", "quantity": 2 }
  ]
}
```

### Example Response (201 Created, agent order)

`contact_id` is the linked contact and `origin.channel` the channel the guest wrote from. The guest's user id is stored but never returned.

```json
{
  "id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d70",
  "temporal_identifier": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d71",
  "total_amount": "40000",
  "status": "created",
  "created_at": "2026-12-12T10:30:00Z",
  "updated_at": "2026-12-12T10:30:00Z",
  "order_type": "takeaway",
  "customer_name": "Ana Gómez",
  "contact_id": "019a1f3c-0000-7000-8000-00000000a001",
  "origin": { "channel": "whatsapp", "channel_id": "ch_1", "conversation_id": "conv_9" },
  "payment_strategy": "wompi"
}
```

### Example Request (Delivery)

```json
{
  "open_bill_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d50",
  "temporal_identifier": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d51",
  "descriptor": "Domicilio Ana",
  "order_type": "delivery",
  "customer_name": "Ana Gómez",
  "customer_phone": "300 555 1234",
  "delivery_address": "Cra 7 # 12-34, Edificio Colón, apto 501",
  "delivery_lat": "4.598100",
  "delivery_lng": "-74.076000",
  "products": [
    {
      "open_bill_product_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d52",
      "product_id": "880e8400-e29b-41d4-a716-446655440003",
      "quantity": 1
    }
  ]
}
```

### Example Response (201 Created, Delivery)

```json
{
  "id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d50",
  "temporal_identifier": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d51",
  "total_amount": "37000",
  "status": "created",
  "descriptor": "Domicilio Ana",
  "created_at": "2026-10-15T12:00:00Z",
  "updated_at": "2026-10-15T12:00:00Z",
  "order_type": "delivery",
  "customer_name": "Ana Gómez",
  "customer_phone": "+573005551234",
  "delivery_address": "Cra 7 # 12-34, Edificio Colón, apto 501",
  "delivery_lat": "4.5981",
  "delivery_lng": "-74.076",
  "delivery_zone_id": "019a0f00-1111-7000-8000-00000000c3e7",
  "delivery_map_url": "https://www.google.com/maps/search/?api=1&query=4.5981,-74.076",
  "delivery_fee": "5000",
  "delivery_fee_base": "4629.63",
  "delivery_fee_ico": "370.37",
  "delivery_fee_ico_rate": "0.08"
}
```

The line is worth `32000`; `total_amount` adds zone Centro's `5000` fee.

### Error Responses

**400 Bad Request** — an invalid plate choice; the message names the slot or the unknown choice so it can be relayed to the customer

```json
{
  "error": "invalid plate choice: the \"Acompañante\" slot of Tilapia takes one choice"
}
```

```json
{
  "error": "invalid plate choice: choice 019a5b10-0000-7000-8000-000000000b05 is not an option of Tilapia"
}
```

```json
{
  "error": "side dishes are no longer offered; send the plate's choices"
}
```

**400 Bad Request** — invalid `order_type`, a missing contact/location field, or an invalid phone or location. The `code` names the problem.

```json
{
  "error": "delivery_address is required for this order type",
  "code": "ORDER_MISSING_FIELD"
}
```

| `code`                            | When                                                          |
| --------------------------------- | ------------------------------------------------------------- |
| `ORDER_INVALID_TYPE`              | `order_type` is not `dine_in`, `takeaway` or `delivery`        |
| `ORDER_MISSING_FIELD`             | `customer_phone` (takeaway/delivery; the agent may send `customer_identity` instead), `delivery_address` or `delivery_lat`/`delivery_lng` (delivery) missing |
| `INVALID_PHONE`                   | `customer_phone` is not a valid number for its country         |
| `ORDER_INVALID_DELIVERY_LOCATION` | `delivery_lat`/`delivery_lng` not numeric or out of range      |
| `VALIDATION_ERROR`                | `origin.channel_id` or `origin.conversation_id` longer than 128 characters, an invalid `customer_identity` (`customer_identity.channel` / `customer_identity.id`), an unknown `origin.channel`, or a takeaway/delivery order with neither phone nor identity (`customer_phone`); `field` names it |

**422 Unprocessable Entity** — a `delivery` order sent to the restaurant's box (edge). Deliveries are taken in the cloud only; `dine_in` and `takeaway` work on both.

```json
{
  "error": "Deliveries are taken in the cloud",
  "code": "DELIVERY_CLOUD_ONLY"
}
```

**422 Unprocessable Entity** — an agent-only caller sent a product that is not available to the agent (see [The agent role](#the-agent-role)); nothing is written

```json
{
  "error": "A product in the order is not offered for takeaway or delivery",
  "code": "PRODUCT_NOT_AVAILABLE_TO_AGENT"
}
```

**422 Unprocessable Entity** — an agent order in an organization without payment links configured (see [Payment links](#payment-links-agent-orders))

```json
{
  "error": "Payment links are not configured for this organization",
  "code": "PAYMENT_LINKS_NOT_CONFIGURED"
}
```

**422 Unprocessable Entity** — the delivery pin is outside every active delivery zone (or no zone is active)

```json
{
  "error": "The delivery location is outside every delivery zone",
  "code": "OUTSIDE_DELIVERY_ZONE"
}
```

**422 Unprocessable Entity** — the order type is paused (see [Ordering availability](#ordering-availability)). `paused_reason` is `null` when none was given.

```json
{
  "error": "Delivery orders are paused",
  "code": "ORDERING_PAUSED",
  "order_type": "delivery",
  "paused_reason": "cocina saturada"
}
```

**422 Unprocessable Entity** — the order type is outside its hours. `next_opens_at` is the next window's opening in the organization's offset, or `null` when none opens within seven days.

```json
{
  "error": "Takeaway orders are outside their hours",
  "code": "OUTSIDE_ORDERING_HOURS",
  "order_type": "takeaway",
  "next_opens_at": "2026-11-02T11:30:00-05:00"
}
```

**404 Not Found** — one or more products do not exist

```json
{
  "error": "One or more products not found"
}
```

**409 Conflict** — an active order already uses this `temporal_identifier`

```json
{
  "error": "An active order with this temporal identifier already exists"
}
```

**500 Internal Server Error** — the order could not be created

```json
{
  "error": "Failed to create order"
}
```

---

## Update Order

`PUT /api/orders/:id`

Updates an existing order's products, description, and/or temporal identifier. Sending an empty `products` array clears all products. Fields `temporal_identifier` and `descriptor` are optional — only sent fields are updated. The order's `order_type`, contact, address, location, zone and delivery fee never change on update; `total_amount` is recomputed as the new lines plus the recorded delivery fee.

### Path Parameters

| Param | Type   | Description       |
| ----- | ------ | ----------------- |
| id    | string | Order UUID        |

### Request Body

| Field               | Type   | Required | Description                                     |
| ------------------- | ------ | -------- | ----------------------------------------------- |
| temporal_identifier | string | No       | New temporal identifier UUID                     |
| descriptor          | string | No       | New description / table name                     |
| products            | array  | No       | Full list of products (replaces existing)        |
| products[].open_bill_product_id | string | Yes | UUID for each line item                |
| products[].product_id           | string | Yes | Product UUID                           |
| products[].quantity             | int    | Yes | Quantity (min 1)                       |
| products[].notes                | string | No  | Optional notes for the item            |
| products[].choices              | array  | No  | Plate choices (same rules as Create). Resend a line's choices to keep them; a line sent without them goes back to the defaults. Changing them returns the old bundles to stock, consumes the new ones and re-notifies the kitchen |

### Example Request

```json
{
  "temporal_identifier": "660e8400-e29b-41d4-a716-446655440099",
  "descriptor": "Mesa 12",
  "products": [
    {
      "open_bill_product_id": "770e8400-e29b-41d4-a716-446655440002",
      "product_id": "880e8400-e29b-41d4-a716-446655440003",
      "quantity": 3,
      "notes": "Con limón"
    }
  ]
}
```

### Example Response (200 OK)

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "temporal_identifier": "660e8400-e29b-41d4-a716-446655440099",
  "total_amount": "37500",
  "status": "created",
  "descriptor": "Mesa 12",
  "created_at": "2025-06-15T10:30:00Z",
  "updated_at": "2025-06-15T10:35:00Z"
}
```

### Error Responses

**400 Bad Request** - Invalid plate choice or a line sending `side_dishes` (same rules and messages as Create), e.g. a choice removed from the plate since the line was taken

```json
{
  "error": "invalid plate choice: choice 019a5b10-0000-7000-8000-000000000b05 is not an option of Tilapia"
}
```

**404 Not Found** - Order not found

```json
{
  "error": "Order not found"
}
```

**404 Not Found** - Product not found

```json
{
  "error": "One or more products not found"
}
```

**422 Unprocessable Entity** — an agent-only caller sent a product that is not available to the agent (see [The agent role](#the-agent-role)); nothing is written

```json
{
  "error": "A product in the order is not offered for takeaway or delivery",
  "code": "PRODUCT_NOT_AVAILABLE_TO_AGENT"
}
```

---

## List All Active Orders

`GET /api/orders`

Returns all open orders that have not been deleted. Without query parameters it returns every active order, as before.

### Query Parameters

| Param          | Type   | Required | Description |
| -------------- | ------ | -------- | ----------- |
| order_type     | string | No       | `dine_in`, `takeaway` or `delivery` |
| customer_phone | string | No       | Any format; normalized like on create, so `300-555-1234` matches `+573005551234` |
| identity_channel | string | No     | `whatsapp`, `instagram`, `messenger`, `tiktok` or `web`; goes with `identity_id` |
| identity_id    | string | No       | Only the orders linked to the contact holding this user id on that channel, e.g. `CO.1708865504238704`. Ignored when `customer_phone` is given |

When several are given an order must match all of them. An invalid value returns `400` (`ORDER_INVALID_TYPE` / `INVALID_PHONE` / `VALIDATION_ERROR`), as does one of `identity_channel` and `identity_id` without the other. A filter that is present but empty (`customer_phone=`, `identity_id=`) is a `400` with `VALIDATION_ERROR` and `field` naming it; it is never read as no filter. Each item carries the order-type fields (`order_type`, and for takeaway/delivery the contact, location, `delivery_zone_id` and `delivery_map_url`).

`GET /api/orders?order_type=delivery` is what a delivery screen polls for unpaid agent orders; pair it with `GET /api/orders/closed?order_type=delivery` for the ones paid and being prepared.

### Example Response (200 OK)

```json
{
  "open_bills": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "temporal_identifier": "660e8400-e29b-41d4-a716-446655440001",
      "total_amount": "25000",
      "status": "created",
      "created_by": {
        "id": "user-uuid",
        "user_name": "admin",
        "name": "Admin User"
      },
      "descriptor": "Mesa 5",
      "created_at": "2025-06-15T10:30:00Z",
      "updated_at": "2025-06-15T10:30:00Z"
    }
  ],
  "total": 1
}
```

---

## List Orders Closed Today

`GET /api/orders/closed`

Returns the orders created during the current business day (America/Bogota) that are closed, paid or voided, most recently closed first. Accepts the same `order_type`, `customer_phone`, `identity_channel` and `identity_id` filters as the active list, with the same `400` for blank or incomplete ones.

Each item has `paid_at` when it was paid; a voided order has none. An agent order voided because nobody paid its link in time has `"void_reason": "payment_expired"`; any other void has no `void_reason`.

### Example Response (200 OK)

```json
{
  "open_bills": [
    {
      "id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d50",
      "temporal_identifier": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d51",
      "total_amount": "32000",
      "status": "created",
      "created_by": { "id": "user-uuid", "user_name": "agente", "name": "WhatsApp Agent" },
      "descriptor": "Domicilio Ana",
      "created_at": "2026-10-15T12:00:00Z",
      "updated_at": "2026-10-15T12:20:00Z",
      "paid_at": "2026-10-15T12:20:00Z",
      "order_type": "delivery",
      "customer_name": "Ana Gómez",
      "customer_phone": "+573005551234",
      "delivery_address": "Cra 7 # 12-34, Edificio Colón, apto 501",
      "delivery_lat": "4.5981",
      "delivery_lng": "-74.076",
      "delivery_zone_id": "019a0f00-1111-7000-8000-00000000c3e7",
      "delivery_map_url": "https://www.google.com/maps/search/?api=1&query=4.5981,-74.076"
    }
  ],
  "total": 1
}
```

`GET /api/orders/closed/:id` returns one closed order with its products (same shape as [Get Order With Products](#get-order-with-products), plus `paid_at` and `void_reason`).

---

## Get Order With Products

`GET /api/orders/:id`

Returns a specific order with its product details.

`products` are sorted by when each line was added, oldest first (ties by line id).

### Path Parameters

| Param | Type   | Description |
| ----- | ------ | ----------- |
| id    | string | Order UUID  |

### Example Response (200 OK)

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "temporal_identifier": "660e8400-e29b-41d4-a716-446655440001",
  "total_amount": "25000",
  "status": "created",
  "created_by": {
    "id": "user-uuid",
    "user_name": "admin",
    "name": "Admin User"
  },
  "descriptor": "Mesa 5",
  "products": [
    {
      "open_bill_product_id": "770e8400-e29b-41d4-a716-446655440002",
      "product": {
        "id": "880e8400-e29b-41d4-a716-446655440003",
        "name": "Limonada",
        "price": "12500"
      },
      "quantity": 2,
      "notes": "Sin hielo",
      "status": "completed",
      "area": "bar",
      "priority": 1,
      "started_at": "2025-06-15T10:32:00Z",
      "completed_at": "2025-06-15T10:41:00Z"
    },
    {
      "open_bill_product_id": "770e8400-e29b-41d4-a716-446655440004",
      "product": {
        "id": "019a5b00-0000-7000-8000-0000000000f1",
        "name": "Tilapia"
      },
      "quantity": 1,
      "status": "created",
      "area": "cocina",
      "priority": 1,
      "side_dishes": [
        { "ingredient_product_id": "019a5b00-0000-7000-8000-0000000000a1", "quantity": 1 },
        { "ingredient_product_id": "019a5b00-0000-7000-8000-0000000000a4", "quantity": 1 },
        { "ingredient_product_id": "019a5b00-0000-7000-8000-0000000000a6", "quantity": 1 }
      ],
      "choices": [
        { "slot_id": "019a5b10-0000-7000-8000-000000000a01", "slot_name": "Arroz", "choice_id": "019a5b10-0000-7000-8000-000000000b01", "choice_name": "Arroz blanco" },
        { "slot_id": "019a5b10-0000-7000-8000-000000000a02", "slot_name": "Acompañante", "choice_id": "019a5b10-0000-7000-8000-000000000b04", "choice_name": "Papas", "is_exception": true },
        { "slot_id": "019a5b10-0000-7000-8000-000000000a03", "slot_name": "Ensalada", "choice_id": "019a5b10-0000-7000-8000-000000000b06", "choice_name": "Ensalada" }
      ]
    }
  ],
  "created_at": "2025-06-15T10:30:00Z",
  "updated_at": "2025-06-15T10:30:00Z"
}
```

An unpaid agent order with an active payment link also carries `"payment_url": "https://checkout.wompi.co/l/…"`.

A line of a plate with slots carries `choices`, one per slot, with the names it was taken with (or last changed with); renaming or removing a choice afterwards does not change them. A choice that was not its slot's default when the line was taken or last changed also carries `"is_exception": true`; the field is present only when true, is decided by the server (a request cannot send it) and stays fixed until the order is next updated, even if the menu's default changes. The closed-order reads and the kitchen feed (`GET /api/open-bill-products/:area/pending` and `/completed`, and the `open_bill_product.created`/`.updated` SSE events) carry the same `choices` array. A line replicated from a node that predates plate choices has none.

---

## Delete Order

`DELETE /api/orders/:id`

Voids an open (unpaid) order: it leaves the active list and its stock is returned. An agent order with an `origin.channel_id` reports `order.cancelled` to marketing-app in the same transaction, and its payment link is deactivated.

### Path Parameters

| Param | Type   | Description |
| ----- | ------ | ----------- |
| id    | string | Order UUID  |

### Example Response (200 OK)

```json
{
  "message": "Order deleted successfully"
}
```

### Error Responses

**404 Not Found** — the id is not an open order: it does not exist, is already voided, or is paid. Nothing changes: no stock is returned and nothing is replicated.

```json
{
  "error": "Order not found"
}
```

**403 Forbidden** — the caller is the agent and the order is not one of its takeaway or delivery orders (`ORDER_NOT_OWNED`, see [The agent role](#the-agent-role)).

---

## Complete Product

`PATCH /api/orders/:id/products/:open_bill_product_id/complete`

Marks a product in the order as completed and records its `completed_at`. Works on open and paid orders (see [Kitchen lines after payment](#kitchen-lines-after-payment)).

**Required permission:** `orders:complete-product` (cooker, manager, admin)

### Path Parameters

| Param                | Type   | Description              |
| -------------------- | ------ | ------------------------ |
| id                   | string | Order UUID               |
| open_bill_product_id | string | Open bill product UUID   |

### Example Response (200 OK)

```json
{
  "message": "Product completed successfully"
}
```

### Error Responses

**404 Not Found** — the order does not exist or was deleted (voided)

```json
{
  "error": "Order not found"
}
```

**409 Conflict** — the product is already completed

```json
{
  "error": "Product is already completed"
}
```

**409 Conflict** — the order is an unpaid takeaway or delivery, held until payment (also returned by `in-progress`)

```json
{
  "error": "The order must be paid before the kitchen can prepare it",
  "code": "ORDER_AWAITING_PAYMENT"
}
```

---

## Set Product In Progress

`PATCH /api/orders/:id/products/:open_bill_product_id/in-progress`

Marks a product as in-progress and records its `started_at` (only the first time). Works on open and paid orders. On an unpaid takeaway or delivery order it returns `409 ORDER_AWAITING_PAYMENT` (see [Held until paid](#held-until-paid)).

**Required permission:** `orders:complete-product` (cooker, manager, admin)

### Path Parameters

| Param                | Type   | Description              |
| -------------------- | ------ | ------------------------ |
| id                   | string | Order UUID               |
| open_bill_product_id | string | Open bill product UUID   |

### Example Response (200 OK)

```json
{
  "message": "Product set to in progress successfully"
}
```

---

## Uncomplete Product

`PATCH /api/orders/:id/products/:open_bill_product_id/uncomplete`

Reverts a completed or in-progress product to `created` (undo a strike-through, or un-pin a line). Clears `completed_at`; also clears `started_at` when the line was in progress. Works on open and paid orders.

**Required permission:** `orders:complete-product` (cooker, manager, admin)

### Path Parameters

| Param                | Type   | Description              |
| -------------------- | ------ | ------------------------ |
| id                   | string | Order UUID               |
| open_bill_product_id | string | Open bill product UUID   |

### Example Response (200 OK)

```json
{
  "message": "Product uncompleted successfully"
}
```

### Error Responses

**409 Conflict** — the product is neither completed nor in progress

```json
{
  "error": "Product is not completed"
}
```

---

## Cancel Product

`PATCH /api/orders/:id/products/:open_bill_product_id/cancel`

Cancels a product in the order. Not allowed once the order is paid.

**Required permission:** `orders:update` (server, manager, admin)

### Path Parameters

| Param                | Type   | Description              |
| -------------------- | ------ | ------------------------ |
| id                   | string | Order UUID               |
| open_bill_product_id | string | Open bill product UUID   |

### Example Response (200 OK)

```json
{
  "message": "Product cancelled successfully"
}
```

### Error Responses

**404 Not Found** — the order does not exist or was deleted (voided)

```json
{
  "error": "Order not found"
}
```

**409 Conflict** — the order is already paid

```json
{
  "error": "A line of a paid order cannot be cancelled"
}
```

**409 Conflict** — the product is completed or already cancelled

```json
{
  "error": "Product cannot be cancelled from current status"
}
```
