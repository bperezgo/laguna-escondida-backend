# Spec Delta

## MODIFIED Requirements

### Requirement: A contact is one guest phone within an organization

The system SHALL keep at most one contact per organization and E.164 phone, and at most one per organization, channel and channel user id, where the channel is `whatsapp`, `instagram`, `messenger`, `tiktok` or `web`. A contact SHALL hold at most one user id per channel, and a stored phone or user id SHALL never change. Creating a reservation, or an order through the customer agent, for a phone or channel user id with no contact SHALL create one. A reservation with neither SHALL create a new contact without a phone. A contact SHALL have an id, its phone and channel user ids when known, a name, `first_seen_at` and `last_seen_at`. Each later reservation or agent order for the phone or user id SHALL set `last_seen_at`, and SHALL replace the name when it brings a non-empty one. A contact of one organization SHALL never be visible to another.

#### Scenario: First reservation creates the contact

- **WHEN** a reservation is created for phone `+573005551234`, which has no contact
- **THEN** a contact with that phone and the reservation's name exists

#### Scenario: A returning guest

- **WHEN** a second reservation is created for the same phone with name "Ana María"
- **THEN** no new contact is created, and the existing contact's name is "Ana María" and its `last_seen_at` is updated

#### Scenario: Same phone in two restaurants

- **WHEN** organizations A and B each get a reservation from the same phone
- **THEN** each has its own contact, and neither can read the other's

#### Scenario: A guest known only by a channel user id

- **WHEN** two reservations are created for the `whatsapp` user id `CO.1708865504238704` with no phone
- **THEN** one contact with that user id and no phone exists, and both reservations belong to it

#### Scenario: A guest with neither

- **WHEN** staff create two reservations with no phone, for "Laura" and for "Pedro"
- **THEN** each has its own new contact without a phone

#### Scenario: The phone arrives for a known user id

- **WHEN** a contact exists for the `whatsapp` user id `CO.1708865504238704` with no phone, and a reservation is created with that user id and phone `+573005551234`, which no contact holds
- **THEN** the same contact now has phone `+573005551234`

#### Scenario: Same user id in two restaurants

- **WHEN** organizations A and B each get a reservation for the `whatsapp` user id `CO.1708865504238704`
- **THEN** each has its own contact, and neither can read the other's

#### Scenario: The same id on two channels

- **WHEN** a contact holds the `messenger` user id `6123456789012345`, and a contact is touched with the `instagram` user id `6123456789012345`
- **THEN** they are two contacts

#### Scenario: A malformed user id

- **WHEN** a reservation is created with `customer_identity` `{"channel":"whatsapp","id":"CO.<script>"}`
- **THEN** it is refused with a validation error naming `customer_identity.id` and nothing is stored

#### Scenario: An unknown channel

- **WHEN** a reservation is created with `customer_identity` `{"channel":"snapchat","id":"abc"}`
- **THEN** it is refused with a validation error naming `customer_identity.channel` and nothing is stored

### Requirement: Staff manage reservations in the cloud

The cloud SHALL serve, under `/api/reservations`:
- a list filtered by date (in the organization's timezone) and optionally by status, ordered by `starts_at`, each entry including the contact's phone when known (`null` otherwise) and attribution;
- reading one reservation;
- creating one, with `source` `phone`, `walk_in` or `staff`, stored directly as `confirmed`, with or without a phone;
- confirming, declining (with optional reason), cancelling and marking no-show.

Reading SHALL require `reservations:read` and every change SHALL require `reservations:manage`. The edge box SHALL NOT serve these endpoints.

#### Scenario: Tonight's list

- **WHEN** a manager lists reservations for today
- **THEN** the response holds today's reservations in time order, in every state, with each guest's phone, or `null` for a guest without one

#### Scenario: A phone booking entered by staff

- **WHEN** a manager creates a reservation with `source` `phone`
- **THEN** it is stored as `confirmed`

#### Scenario: A booking without a phone

- **WHEN** a manager creates a reservation with `source` `staff`, name "Laura", 2 people and no `customer_phone`
- **THEN** it is stored as `confirmed` and the list shows it with `contact_phone` `null`

#### Scenario: An invalid phone is still refused

- **WHEN** a manager creates a reservation with `customer_phone` `12`
- **THEN** the response is `400` naming `customer_phone` and nothing is stored

#### Scenario: A user without the permission

- **WHEN** a user without `reservations:manage` confirms a reservation
- **THEN** the response is `403` and nothing changes

#### Scenario: On the edge box

- **WHEN** any `/api/reservations` endpoint is called on the edge box
- **THEN** it is not served
