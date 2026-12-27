# delivery-zones Specification

## Purpose
Defines the areas where the restaurant delivers, as polygons drawn by the staff, so the system can decide whether a customer's location is one the rider is able and allowed to reach before an order is accepted.

## Requirements

### Requirement: A delivery zone is a named polygon

A delivery zone SHALL have a name, a boundary given as a GeoJSON `Polygon` or `MultiPolygon` geometry (coordinates as `[longitude, latitude]`, as GeoJSON defines), and an active flag. A boundary SHALL be rejected with a validation error when it is not one of those two types, when a ring has fewer than four positions, when a ring's first and last positions differ, or when any coordinate is outside the longitude/latitude range. Holes (inner rings) SHALL be honored.

#### Scenario: A valid zone

- **WHEN** a zone "Centro" is created with a closed GeoJSON polygon
- **THEN** it is stored, active, and returned with its boundary unchanged

#### Scenario: An open ring

- **WHEN** a zone is created with a ring whose last position differs from its first
- **THEN** the request fails with a validation error and no zone is stored

#### Scenario: A coordinate out of range

- **WHEN** a zone is created with the position `[-74.08, 95]` (latitude 95)
- **THEN** the request fails with a validation error and no zone is stored

### Requirement: Containment decides whether a point is deliverable

A point SHALL be inside a zone when it lies within the zone's outer boundary and outside all its holes. When several active zones contain the point, the oldest-created one SHALL be the one recorded. Inactive and deleted zones SHALL never contain a point.

#### Scenario: Point in a hole

- **WHEN** a zone's polygon has a hole around a district the rider must not enter, and a point lies in that hole
- **THEN** the point is not inside the zone

#### Scenario: Inactive zone

- **WHEN** a point lies only inside a zone that has been deactivated
- **THEN** the point is not deliverable

### Requirement: Only admins and managers manage zones

Admins and managers SHALL be able to list, create, update (name, boundary, active flag) and delete zones. Deleting SHALL be a soft delete. Every other role, including `agent`, SHALL be refused with HTTP 403 on these operations. Checking whether a point is deliverable (next requirement) SHALL be available to any user allowed to create orders. Changing or deleting a zone SHALL NOT change orders already created in it.

#### Scenario: A manager redraws a zone

- **WHEN** a manager updates the boundary of zone "Centro"
- **THEN** later delivery orders are checked against the new boundary and existing orders keep their recorded zone

#### Scenario: The agent tries to edit a zone

- **WHEN** a user with only the `agent` role updates a zone
- **THEN** the request is refused with HTTP 403 and the zone is unchanged

### Requirement: A point can be checked without creating an order

The system SHALL answer, for a latitude and longitude, whether it lies in an active zone and which one, and, when it does, that zone's delivery fee, without creating anything. The zone and fee reported SHALL be the ones an order created at that point at that moment would record.

#### Scenario: Checking a point

- **WHEN** a point inside zone "Centro" (fee `5000`) is checked
- **THEN** the answer is deliverable, zone "Centro", delivery fee `5000`

#### Scenario: Checking a point in a free zone

- **WHEN** a point inside a zone with fee `0` is checked
- **THEN** the answer is deliverable with delivery fee `0`

#### Scenario: Checking a point outside every zone

- **WHEN** a point outside every active zone is checked
- **THEN** the answer is not deliverable, with no zone and no fee

### Requirement: A delivery zone has a flat delivery fee

A delivery zone SHALL have a delivery fee: one amount charged for every delivery into that zone, in the organization's currency, given as the final price the customer pays with the ICO included. The fee SHALL be zero or positive with at most two decimals; any other value SHALL be rejected with a validation error and nothing SHALL be stored. A zone created without a fee SHALL have fee `0`, which means free delivery.

A delivery zone SHALL have an ICO rate for its fee, given as a fraction (`0.08` means 8%). The rate SHALL be at least `0` and less than `1`, with at most four decimals; any other value SHALL be rejected with a validation error and nothing SHALL be stored. A zone created without a rate SHALL have rate `0.08`.

Alongside the fee the system SHALL store and return its base and ICO amount, derived from the fee at the zone's ICO rate exactly as for a product's price (`base = fee / (1 + rate)` rounded to two decimals, `ico = fee - base`). The fee and the rate SHALL be returned on every zone read.

Admins and managers SHALL be able to set and change the fee and the rate with the zone, under the same permissions as the rest of the zone. Changing either SHALL recompute the zone's base and ICO and SHALL affect only orders created afterwards.

Zones that existed before the fee was introduced SHALL have fee `0`. Zones that existed before the rate was introduced SHALL have rate `0.08`, and their stored base and ICO SHALL be unchanged.

#### Scenario: A zone with a fee

- **WHEN** a manager creates zone "Centro" with fee `5000` and no rate
- **THEN** the zone is stored and returned with fee `5000`, ICO rate `0.08`, base `4629.63` and ICO `370.37`

#### Scenario: A zone with its own rate

- **WHEN** a manager creates zone "Norte" with fee `5000` and rate `0.19`
- **THEN** the zone is stored and returned with ICO rate `0.19`, base `4201.68` and ICO `798.32`

#### Scenario: A zone without a fee

- **WHEN** a zone is created with no fee
- **THEN** it is stored with fee `0`

#### Scenario: A negative fee

- **WHEN** a zone is created or updated with fee `-1000`
- **THEN** the request fails with a validation error and the zone is not created or changed

#### Scenario: An invalid rate

- **WHEN** a zone is created or updated with rate `-0.01`, `1` or `8`
- **THEN** the request fails with a validation error and the zone is not created or changed

#### Scenario: Changing a zone's rate

- **WHEN** zone "Centro" has fee `5000` at rate `0.08` and its rate is changed to `0.19`
- **THEN** the zone returns base `4201.68` and ICO `798.32`, and its fee stays `5000`

#### Scenario: Repricing a zone

- **WHEN** zone "Centro" has fee `5000`, a delivery order is created in it, and the zone's fee is changed to `6000` or its rate to `0.19`
- **THEN** the existing order keeps fee `5000`, its base, its ICO and rate `0.08`, and the next order in "Centro" gets the new values

#### Scenario: The agent tries to change a fee or a rate

- **WHEN** a user with only the `agent` role updates a zone's fee or rate
- **THEN** the request is refused with HTTP 403 and the zone is unchanged

### Requirement: Active zones do not overlap

Creating a zone as active, changing an active zone's boundary, or activating a zone SHALL be refused with a validation error naming the other zone when the zone shares more than 100 square meters with another active zone of the same organization, and nothing SHALL be stored or changed. Sharing pins or a border is not an overlap. A hole is not part of its zone. Inactive and deleted zones SHALL be ignored.

#### Scenario: Two zones share one side

- **WHEN** zone "Centro" is active and a zone is created whose border reuses Centro's pins along one side and lies outside it elsewhere
- **THEN** the zone is created

#### Scenario: A new zone overlaps an active one

- **WHEN** zone "Centro" is active and an active zone covering half of it is created
- **THEN** the request fails with code `DELIVERY_ZONE_OVERLAP`, the message names "Centro", and no zone is stored

#### Scenario: A zone inside another's hole

- **WHEN** zone "Centro" has a hole and an active zone is created exactly filling that hole
- **THEN** the zone is created

#### Scenario: A rounding sliver

- **WHEN** a zone is created that shares about 62 square meters with an active zone because its border was rounded
- **THEN** the zone is created

#### Scenario: Redrawing into a neighbor

- **WHEN** an active zone's boundary is changed so that it covers part of another active zone
- **THEN** the request fails with code `DELIVERY_ZONE_OVERLAP` and the zone keeps its previous boundary

#### Scenario: Activating an overlapping draft

- **WHEN** an inactive zone that overlaps the active zone "Centro" is created and later activated
- **THEN** the creation succeeds, the activation fails with code `DELIVERY_ZONE_OVERLAP`, and the zone stays inactive

#### Scenario: Another organization's zone

- **WHEN** organization A has an active zone and organization B creates an active zone with the same boundary
- **THEN** organization B's zone is created, and nothing about organization A's zone is revealed

#### Scenario: Two overlapping zones created at once

- **WHEN** two requests of the same organization create active zones that overlap each other at the same moment
- **THEN** exactly one is stored and the other fails with code `DELIVERY_ZONE_OVERLAP`

#### Scenario: The agent tries to create a zone

- **WHEN** a user with only the `agent` role creates a zone that overlaps an active one
- **THEN** the request is refused with HTTP 403 and the response names no zone

### Requirement: Zones that already overlap stay editable

A zone that already overlaps another active zone SHALL accept changes that neither alter its boundary nor activate it, and SHALL always accept being deactivated or deleted.

#### Scenario: Repricing an overlapping zone

- **WHEN** two active zones already overlap and one of them is saved with a new fee and its unchanged boundary
- **THEN** the change is stored

#### Scenario: Deactivating an overlapping zone

- **WHEN** two active zones already overlap and one is deactivated
- **THEN** the change is stored

### Requirement: A boundary has a maximum size

A boundary sent to be stored SHALL have at most 2000 positions across all its rings, and its request body at most 512 KiB. A boundary too intricate to compare with its neighbors SHALL also be refused. In every case the request SHALL fail with HTTP 400 and nothing SHALL be stored.

#### Scenario: Too many positions

- **WHEN** a zone is created with 2001 positions
- **THEN** the request fails with code `DELIVERY_ZONE_INVALID_BOUNDARY` and no zone is stored

#### Scenario: An oversized body

- **WHEN** a zone is created with a request body larger than 512 KiB
- **THEN** the request fails with HTTP 400 and no zone is stored

#### Scenario: Too many crossings

- **WHEN** a zone with fewer than 2000 positions crosses an active zone's border tens of thousands of times
- **THEN** the request fails with code `DELIVERY_ZONE_INVALID_BOUNDARY` and no zone is stored

### Requirement: The editor keeps an oversized boundary visible

When a boundary drawn, traced or pasted in the editor exceeds the maximum number of positions, the editor SHALL keep it on the map, say why it cannot be saved, and prevent saving. A stored zone already over the maximum SHALL stay editable in everything but its boundary.

#### Scenario: Pasting an oversized boundary

- **WHEN** the user pastes a GeoJSON polygon with 2001 positions
- **THEN** it is shown on the map with the reason it cannot be saved, and saving is disabled

#### Scenario: Repricing a stored oversized zone

- **WHEN** a stored zone has more than 2000 positions and the user changes only its fee
- **THEN** the change is stored

### Requirement: The editor reuses another zone's border

When creating a zone, the editor SHALL let the user pick two pins of one ring of an existing zone and SHALL start the new boundary with every pin between them, using identical coordinates. It SHALL propose the shorter way around and let the user switch to the others before adding corners. Pins of several zones at the same place SHALL act as one pin of all of them. The user SHALL then add corners and close the shape, which becomes a normal editable boundary.

#### Scenario: Reusing one side

- **WHEN** the user picks the first and last pin of Marinilla's east side, adds two corners and closes the shape
- **THEN** the new boundary has every Marinilla pin of that side with identical coordinates, followed by the two corners

#### Scenario: Switching side

- **WHEN** the user has picked both pins and switches side
- **THEN** the border runs between the same two pins the other way around

#### Scenario: The second pin is not on the same border

- **WHEN** the user picks a first pin on one zone and then a pin of a different zone
- **THEN** the second pin is not accepted and the user is told to pick a pin of the same border

#### Scenario: A pin shared by two zones

- **WHEN** two zones share a border, and the user picks a pin only the first one has and then a pin both share
- **THEN** the second pin is accepted and the border follows the first zone

#### Scenario: Closing without corners

- **WHEN** the user closes the shape without adding a corner
- **THEN** the shape is not closed and the user is asked to add one

#### Scenario: Pasting while reusing a border

- **WHEN** the user is reusing a border
- **THEN** a pasted GeoJSON cannot be applied until the shape is closed or cancelled

#### Scenario: A shape that crosses itself

- **WHEN** the user closes a shape whose sides cross each other
- **THEN** the shape is not closed and the user is told why

### Requirement: Pins snap to neighboring zones

While a zone is drawn or its pins are moved, a pin brought close to another zone's pin or border SHALL stick to it. The editor SHALL keep the coordinates it receives from a snapped pin without rounding them.

#### Scenario: Moving a pin onto a neighbor's pin

- **WHEN** the user drags a pin of the zone being edited close to a pin of another zone and drops it
- **THEN** both pins are at the same place

### Requirement: The editor shows overlaps before saving

While a zone is edited, the editor SHALL paint the area it shares with each other active zone, name those zones, and prevent saving when the API would refuse the change for that overlap.

#### Scenario: Drawing over a neighbor

- **WHEN** the user draws an active zone that covers part of "Marinilla"
- **THEN** the shared area is painted red, "Marinilla" is named, and the zone cannot be saved

#### Scenario: Correcting the overlap

- **WHEN** the user moves the pins out of "Marinilla"
- **THEN** the red area and the notice disappear and the zone can be saved

#### Scenario: Saving an overlapping draft as inactive

- **WHEN** the user marks the overlapping zone as inactive
- **THEN** the zone can be saved
