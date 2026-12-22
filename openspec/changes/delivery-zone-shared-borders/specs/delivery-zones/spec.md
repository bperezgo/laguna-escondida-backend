# Spec Delta

## ADDED Requirements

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
