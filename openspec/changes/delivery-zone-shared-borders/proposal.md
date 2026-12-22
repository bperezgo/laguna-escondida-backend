# Proposal

## Why

Adding a delivery zone next to an existing one is hard. The map editor can draw a polygon and move its pins, but it cannot reuse a neighbor's border, so the staff trace it by eye or edit GeoJSON by hand. Nothing detects the resulting overlaps, and since zones carry fees an overlap charges the wrong one silently: the oldest zone wins. The immediate case is a second zone in Marinilla sharing one side with the current one.

## What Changes

- **Reuse a border.** For a new zone, the user picks the first and last pin of a stretch of another zone's border. The editor adds every pin in between with the same coordinates, the user can switch to the other way around, then clicks the remaining corners and closes the shape.
- **Snap to neighbors.** While drawing or moving pins, they stick to the other zones' pins and borders.
- **Show overlaps.** The area shared with another active zone is painted red, and the zone cannot be saved while it is there.
- **Refuse overlaps in the API.** Creating, redrawing or activating a zone that overlaps another active zone fails with `DELIVERY_ZONE_OVERLAP`. This also covers zones created through the MCP tools. **BREAKING** for a caller that relied on overlapping active zones.
- **Limit a boundary to 2000 positions**, because the overlap check's cost grows with them.

Not included: cutting a zone automatically against its neighbors, duplicating a zone, moving a shared border in both zones at once, and warning about gaps between zones.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `delivery-zones`: active zones may not overlap; boundaries have a maximum size; the editor reuses, snaps to and checks against neighboring borders.

## Impact

- **API:** `POST` and `PUT /api/delivery-zones` gain one error code. Requests and responses keep their shape.
- **Data:** no migration. Zones that already overlap keep working, with the oldest winning, and can still be renamed or repriced.
- **Dependencies:** none added.
- **Existing tests:** the zone service's constructor changes, so its tests need a mechanical update. No assertion changes.
- **Trust boundary:** yes. It alters a tenant-scoped write that is also reachable through MCP tools. Roles and permissions are unchanged.

**Touches:** `backend/internal/domain/aggregate/delivery_zone/`, `backend/internal/domain/service/delivery_zone_service.go`, `backend/internal/domain/ports/delivery_zone_repository.go`, `backend/internal/platform/postgres/repository/delivery_zone_repository.go`, `backend/internal/platform/handler/delivery_zone_handler.go`, `backend/internal/platform/mcpserver/tools_delivery_zones.go`, `backend/internal/bootstrap/cloud.go`, `backend/docs/api/delivery-zones.md`, `frontend/components/delivery-zones/`, `frontend/lib/deliveryZones/`.

**Depends on:** none.
