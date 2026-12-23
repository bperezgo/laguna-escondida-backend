# Delivery Zones API

> **Plan:** in the cloud these routes need the `full` plan; otherwise `403 plan_required`. A suspended organization or an ended trial is refused first. See [Organization access refusals](./auth.md#organization-access-refusals).

Define the areas where the restaurant delivers. A `delivery` order is accepted only when its pin falls inside an **active** zone (see [Orders → Order types](./orders.md#order-types-dine-in-takeaway-and-delivery)). No active zone means no delivery is accepted.

**Cloud only.** These routes exist only in the cloud binary; on the edge binary they return `404`.

## Endpoints

| Method | Endpoint                         | Description                          | Permission               |
| ------ | -------------------------------- | ------------------------------------ | ------------------------ |
| GET    | `/api/delivery-zones`            | List zones (active and inactive)     | `delivery-zones:read`    |
| POST   | `/api/delivery-zones`            | Create a zone                        | `delivery-zones:manage`  |
| PUT    | `/api/delivery-zones/:id`        | Update name, boundary, active flag, fee or ICO rate | `delivery-zones:manage`  |
| DELETE | `/api/delivery-zones/:id`        | Delete (soft) a zone                 | `delivery-zones:manage`  |
| GET    | `/api/delivery-zones/check`      | Is a point deliverable, where, and for what fee? | `orders:create`          |

`delivery-zones:read` and `delivery-zones:manage` are granted to **admin** and **manager**. Every other role, including `agent`, gets `403` on list/create/update/delete. Checking a point is open to anyone who can create orders.

## Delivery fee

Every zone has a flat `delivery_fee`: one amount charged on every delivery into it, in COP, given as the **final price with ICO included** (like a product's `total_price_with_taxes`). `0` means free delivery; a zone created without a fee has fee `0`, and so do zones that existed before fees were added.

- The fee is sent as a **string**, like other numeric request fields: `"5000"`. It must be `0` or more with at most 2 decimals; anything else is refused with `400 DELIVERY_ZONE_INVALID_FEE` and nothing is stored.
- Every zone also has a `delivery_fee_ico_rate`: the ICO rate of its fee, as a **fraction** (`"0.08"` = 8%), like a product's `ico`. It must be at least `0` and less than `1`, with at most 4 decimals; anything else (including a percent such as `"8"`) is refused with `400 DELIVERY_ZONE_INVALID_ICO_RATE` and nothing is stored. A zone created without a rate gets `0.08`, and so do zones that existed before the rate was added (their base and ICO are unchanged).
- The server derives and returns its base and ICO at the zone's rate: `delivery_fee_base = round(fee / (1 + rate), 2)` and `delivery_fee_ico = fee − base`, so base + ICO always equals the fee. `5000` at `0.08` → `4629.63` + `370.37`; at `0.19` → `4201.68` + `798.32`.
- Changing either the fee or the rate recomputes the zone's base and ICO. Sending only one keeps the other.
- A delivery order **records** its zone's fee, base, ICO and rate when it is created (see [Orders → Delivery fee](./orders.md#delivery-fee)). Changing a zone's fee or rate affects only orders created afterwards.
- The fee is invoiced as its own "Domicilio" line taxed with ICO at the rate the order recorded (see [Invoices → Delivery fee item](./invoices.md#delivery-fee-item)).

## Boundary format (GeoJSON)

`boundary` is a GeoJSON **geometry** object, either a `Polygon` or a `MultiPolygon`:

```json
{
  "type": "Polygon",
  "coordinates": [
    [[-74.10, 4.58], [-74.06, 4.58], [-74.06, 4.62], [-74.10, 4.62], [-74.10, 4.58]],
    [[-74.085, 4.595], [-74.075, 4.595], [-74.075, 4.605], [-74.085, 4.605], [-74.085, 4.595]]
  ]
}
```

- The first ring is the outer boundary; any further ring is a **hole** (an area inside the zone the rider must not enter). A point in a hole is not deliverable.
- A `MultiPolygon` is several such polygons; a point inside any of them (and outside its holes) is deliverable.
- Every ring needs **at least 4 positions** and must be **closed**: its last position equals its first.

> ⚠️ **Positions are `[longitude, latitude]`**, the GeoJSON order — the opposite of how maps usually show them. Bogotá is about `[-74.08, 4.60]`, not `[4.60, -74.08]`. Out-of-range values (latitude beyond ±90, longitude beyond ±180) are rejected, but a swapped pair is often still in range and silently puts the zone somewhere else on Earth, refusing every delivery. **After uploading a zone, always check it with the restaurant's own location** (see [Check a Point](#check-a-point)).

### Drawing a zone in geojson.io

1. Open <https://geojson.io>, find the area, and draw it with the polygon tool (click the corners, then click the first corner to close it).
2. To cut out a district, draw it as a second polygon and move its coordinates into the first polygon's `coordinates` array as an extra ring.
3. In the JSON panel on the right, copy the `geometry` object of the feature (the `{"type": "Polygon", "coordinates": ...}` part) — **not** the whole `FeatureCollection`.
4. Send it as `boundary` in `POST /api/delivery-zones`, then check the restaurant's own pin.

Zones drawn in Google My Maps or QGIS work too: export to KML, convert to GeoJSON, and take the geometry.

## Zones do not overlap

Two **active** zones of a restaurant cannot share area. Creating a zone as active, changing an active zone's boundary, or activating a zone is refused with `400 DELIVERY_ZONE_OVERLAP` when it shares more than 100 m² with another active zone, and nothing is stored or changed. The error names the oldest such zone and the shared area.

- Sharing pins or a side is not an overlap. To put a zone next to another, copy the neighbor's exact positions along the shared side. The 100 m² tolerance only absorbs coordinates rounded elsewhere.
- A hole is not part of its zone, so another zone may fill it.
- Inactive and deleted zones are ignored: an overlapping zone can be saved with `"active": false`.
- Zones that already overlap keep working. A change that neither alters the boundary nor activates the zone (name, fee, rate, deactivation) and deleting are always accepted.
- Changing a shared border later takes **two edits**: shrink one zone first, then grow the other. Addresses in between are not deliverable until the second save.

## Size limits

- A boundary has at most **2000** positions across all its rings, closing positions included. Zones already stored with more keep delivering and can be changed in everything but their boundary.
- The request body of Create and Update is at most **512 KiB**.
- A boundary too intricate to compare with the other active zones is refused.

---

## List Zones

`GET /api/delivery-zones`

Returns every non-deleted zone, oldest first.

### Example Response (200 OK)

```json
{
  "delivery_zones": [
    {
      "id": "019a0f00-1111-7000-8000-00000000c3e7",
      "name": "Centro",
      "boundary": {
        "type": "Polygon",
        "coordinates": [[[-74.10, 4.58], [-74.06, 4.58], [-74.06, 4.62], [-74.10, 4.62], [-74.10, 4.58]]]
      },
      "active": true,
      "delivery_fee": "5000",
      "delivery_fee_base": "4629.63",
      "delivery_fee_ico": "370.37",
      "delivery_fee_ico_rate": "0.08",
      "created_at": "2026-10-15T09:00:00Z",
      "updated_at": "2026-10-15T09:00:00Z"
    }
  ]
}
```

---

## Create Zone

`POST /api/delivery-zones`

### Request Body

| Field    | Type    | Required | Description |
| -------- | ------- | -------- | ----------- |
| name     | string  | Yes      | 1–100 characters |
| boundary | object  | Yes      | GeoJSON `Polygon` or `MultiPolygon` geometry, `[lng, lat]` positions |
| active   | boolean | No       | Defaults to `true` |
| delivery_fee | string | No    | Fee per delivery in COP, ICO included, `0` or more with at most 2 decimals. Defaults to `"0"` (free) |
| delivery_fee_ico_rate | string | No | ICO rate of the fee as a fraction, `0` ≤ rate < `1`, at most 4 decimals. Defaults to `"0.08"` |

### Example Request

```json
{
  "name": "Centro",
  "boundary": {
    "type": "Polygon",
    "coordinates": [[[-74.10, 4.58], [-74.06, 4.58], [-74.06, 4.62], [-74.10, 4.62], [-74.10, 4.58]]]
  },
  "delivery_fee": "5000",
  "delivery_fee_ico_rate": "0.08"
}
```

### Example Response (201 Created)

The created zone, same shape as a list item.

### Error Responses

**400 Bad Request** — invalid name or boundary, or an overlap with an active zone

```json
{
  "error": "boundary must be a GeoJSON Polygon or MultiPolygon with [lng, lat] positions: a ring's first and last positions must be equal",
  "code": "DELIVERY_ZONE_INVALID_BOUNDARY"
}
```

| `code`                           | When |
| -------------------------------- | ---- |
| `DELIVERY_ZONE_INVALID_NAME`     | Name empty or longer than 100 characters |
| `DELIVERY_ZONE_INVALID_BOUNDARY` | Not a `Polygon`/`MultiPolygon`, a ring with fewer than 4 positions, an open ring, a coordinate out of range, more than 2000 positions, or an outline too complex to compare with the other zones |
| `DELIVERY_ZONE_OVERLAP`          | The zone is active and shares more than 100 m² with another active zone (see [Zones do not overlap](#zones-do-not-overlap)) |
| `DELIVERY_ZONE_INVALID_FEE`      | `delivery_fee` negative, not a number, or with more than 2 decimals |
| `DELIVERY_ZONE_INVALID_ICO_RATE` | `delivery_fee_ico_rate` negative, `1` or more, not a number, or with more than 4 decimals |

```json
{
  "error": "delivery_fee must be a number >= 0 with at most 2 decimals",
  "code": "DELIVERY_ZONE_INVALID_FEE",
  "field": "-1000"
}
```

```json
{
  "error": "delivery_fee_ico_rate must be a fraction >= 0 and < 1 (0.08 = 8%) with at most 4 decimals",
  "code": "DELIVERY_ZONE_INVALID_ICO_RATE",
  "field": "8"
}
```

```json
{
  "error": "the zone overlaps the active zone \"Centro\" by 9881781 m²; active zones cannot overlap",
  "code": "DELIVERY_ZONE_OVERLAP"
}
```

A body over 512 KiB is refused with no `code`:

```json
{
  "error": "Invalid request body"
}
```

**403 Forbidden** — the caller lacks `delivery-zones:manage`

---

## Update Zone

`PUT /api/delivery-zones/:id`

Every field is optional; only sent fields change. Redrawing, repricing or deactivating a zone affects **later** delivery orders only: existing orders keep the zone, the fee and the ICO rate they were accepted with. Deactivating every zone stops new deliveries without a deploy.

### Example Request

```json
{
  "active": false
}
```

```json
{
  "delivery_fee": "6000"
}
```

```json
{
  "delivery_fee_ico_rate": "0.19"
}
```

Changing only the rate of a `5000` zone to `0.19` returns base `4201.68` and ICO `798.32`; its fee stays `5000`.

### Example Response (200 OK)

The updated zone.

### Error Responses

**400 Bad Request** — invalid name, boundary, fee or ICO rate, an overlap with an active zone, or a body over 512 KiB (same codes and messages as Create). For example, activating or redrawing a zone over "Centro":

```json
{
  "error": "the zone overlaps the active zone \"Centro\" by 9881781 m²; active zones cannot overlap",
  "code": "DELIVERY_ZONE_OVERLAP"
}
```

**403 Forbidden** — the caller lacks `delivery-zones:manage` (an `agent` cannot change a fee or a rate)

**404 Not Found** — the zone does not exist or was deleted

```json
{
  "error": "Delivery zone not found"
}
```

---

## Delete Zone

`DELETE /api/delivery-zones/:id`

Soft-deletes the zone. Orders already recorded in it are unchanged.

### Example Response (200 OK)

```json
{
  "message": "Delivery zone deleted successfully"
}
```

**404 Not Found** — the zone does not exist or was already deleted

---

## Check a Point

`GET /api/delivery-zones/check?lat=<latitude>&lng=<longitude>`

Answers whether a point is inside an active zone and, if so, that zone's delivery fee, without creating anything. Active zones cannot overlap, but if several contain it (zones that already overlapped, or a shared border), the oldest one is reported — the same zone and fee an order created there at that moment would record, so staff and the agent can quote the fee before taking the order.

### Query Parameters

| Param | Type   | Required | Description |
| ----- | ------ | -------- | ----------- |
| lat   | number | Yes      | Latitude, decimal degrees in [-90, 90] |
| lng   | number | Yes      | Longitude, decimal degrees in [-180, 180] |

### Example Response (200 OK, deliverable)

```json
{
  "deliverable": true,
  "zone_id": "019a0f00-1111-7000-8000-00000000c3e7",
  "zone_name": "Centro",
  "delivery_fee": "5000"
}
```

A free zone answers `"delivery_fee": "0"`.

### Example Response (200 OK, not deliverable)

No zone and no fee:

```json
{
  "deliverable": false
}
```

### Error Responses

**400 Bad Request** — `lat`/`lng` missing, not numbers, or out of range

```json
{
  "error": "lat and lng query parameters must be decimal degrees"
}
```
