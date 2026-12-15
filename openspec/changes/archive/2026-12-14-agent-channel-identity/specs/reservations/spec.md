# Spec Delta

## RENAMED Requirements

- FROM: `### Requirement: A WhatsApp request that meets the policy is confirmed at once`
- TO: `### Requirement: An agent request that meets the policy is confirmed at once`

## MODIFIED Requirements

### Requirement: A reservation records who, how many, when and from where

A reservation SHALL have an id, its contact, a `name` (1–100 characters after trimming), a `party_size` (integer 1–50), a `starts_at` (date and time with offset), optional `notes` (at most 500 characters), a `source` saying who entered it (`agent`, `phone`, `walk_in` or `staff`), a status, and `created_at` and `updated_at`. An `agent` reservation SHALL also record in its origin the channel the guest wrote on (`whatsapp`, `instagram`, `messenger`, `tiktok` or `web`), returned as `origin.channel`; a staff-entered one SHALL have none. `starts_at` SHALL be in the future and at most 60 days ahead when the reservation is created. Invalid input SHALL be rejected with a validation error that names the field, storing nothing.

#### Scenario: Party size too large

- **WHEN** a reservation is created with `party_size` 80
- **THEN** the request fails with a validation error naming `party_size` and nothing is stored

#### Scenario: Time in the past

- **WHEN** a reservation is created with a `starts_at` one hour ago
- **THEN** the request fails with a validation error naming `starts_at`

#### Scenario: An agent reservation from Messenger

- **WHEN** a reservation is created with `source` `agent` and `customer_identity` `{"channel":"messenger","id":"6123456789012345"}`
- **THEN** it is stored with `source` `agent` and `origin.channel` `messenger`

#### Scenario: An agent reservation with only a phone

- **WHEN** a reservation is created with `source` `agent`, phone `+573005551234` and no identity
- **THEN** it is stored with `origin.channel` `whatsapp`

#### Scenario: Existing WhatsApp reservations

- **WHEN** reservations stored with `source` `whatsapp` before this change are read
- **THEN** each is returned with `source` `agent` and `origin.channel` `whatsapp`

#### Scenario: An older runtime still sends whatsapp

- **WHEN** during the release after this change a reservation is created with `source` `whatsapp`
- **THEN** it is stored with `source` `agent` and `origin.channel` `whatsapp`

#### Scenario: An unknown source

- **WHEN** a reservation is created with `source` `instagram`
- **THEN** the request fails with a validation error naming `source` and nothing is stored

#### Scenario: The agent role creates an agent reservation

- **WHEN** a caller with `reservations:create` and without `reservations:manage` creates a reservation with `source` `agent`
- **THEN** it is stored, as a `whatsapp` reservation was before this change

#### Scenario: The agent role cannot enter a staff reservation

- **WHEN** a caller with `reservations:create` and without `reservations:manage` creates a reservation with `source` `phone`
- **THEN** the response is `403` and nothing is stored

### Requirement: An agent request that meets the policy is confirmed at once

When a reservation with `source` `agent` is created, from any channel, the system SHALL
store it `confirmed` if all of these hold. Otherwise it SHALL store it
`requested`, with a `pending_reason` naming the first rule that failed, in
this order:

1. `disabled`: the policy is enabled.
2. `party_size`: `party_size` is at most `max_party_size`.
3. `notice`: `starts_at` is at least `min_notice_minutes` after now.
4. `outside_schedule`: `starts_at` falls inside the schedule, or the schedule
   is empty. It is read in the organization's timezone.
5. `daily_cap`: the guests of that day's `confirmed` and `visited`
   reservations, of every source, plus this `party_size`, are at most
   `daily_guest_cap`. The day is the organization's calendar day.

The policy SHALL be the same for every channel. It SHALL NOT refuse a reservation, and a `requested` one SHALL follow
the existing transitions. Reservations for the same organization and day
SHALL be checked against the cap one at a time, so concurrent requests never
confirm more guests than the cap. Staff-created reservations SHALL be
unaffected and SHALL keep being stored `confirmed`. They do count toward the
cap.

#### Scenario: An ordinary table

- **WHEN** the policy is enabled with the defaults and a cap of 120, 40 guests are already confirmed for tomorrow, and the agent requests a table for 4 tomorrow at noon
- **THEN** the reservation is stored `confirmed`

#### Scenario: The same table from Instagram

- **WHEN** under the same policy the agent requests a table for 4 tomorrow at noon from `instagram`
- **THEN** the reservation is stored `confirmed`

#### Scenario: A large party

- **WHEN** the agent requests a table for 10 under the same policy
- **THEN** the reservation is stored `requested` with `pending_reason` `party_size`

#### Scenario: Too little notice

- **WHEN** the agent requests a table starting in 90 minutes
- **THEN** the reservation is stored `requested` with `pending_reason` `notice`

#### Scenario: The day is full

- **WHEN** 118 guests are confirmed for Saturday, the cap is 120, and the agent requests a table for 4 on Saturday
- **THEN** the reservation is stored `requested` with `pending_reason` `daily_cap`

#### Scenario: Two requests for the last seats

- **WHEN** 116 guests are confirmed for Saturday, the cap is 120, and two requests for 4 arrive at the same moment
- **THEN** exactly one is `confirmed` and the other is `requested` with `pending_reason` `daily_cap`

#### Scenario: Auto-confirm is off

- **WHEN** the organization never enabled the policy and the agent requests a table
- **THEN** the reservation is stored `requested` with `pending_reason` `disabled`

## ADDED Requirements

### Requirement: Staff see an agent reservation's channel

Wherever staff see a reservation's source, an `agent` reservation SHALL read "Agente · <canal>", where the channel label is "WhatsApp", "Instagram", "Messenger", "TikTok" or "Web". The staff sources SHALL keep their current labels. The auto-confirm settings SHALL describe the policy as applying to the agent's reservations, not to WhatsApp's.

#### Scenario: Tonight's list

- **WHEN** a manager opens tonight's reservations, with one booked by the agent on Instagram and one entered by phone
- **THEN** the first shows "Agente · Instagram" and the second "Teléfono"

#### Scenario: A reservation from before this change

- **WHEN** a manager opens a reservation the agent took on WhatsApp before this change
- **THEN** it shows "Agente · WhatsApp"
