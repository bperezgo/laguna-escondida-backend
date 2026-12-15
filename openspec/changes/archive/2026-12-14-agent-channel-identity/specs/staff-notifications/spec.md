# Spec Delta

## MODIFIED Requirements

### Requirement: The events and their conditions

The system SHALL notify these events, all in the cloud:

| Event | When | Conditions |
|---|---|---|
| `order.created` | an order is created in the cloud | `order_types` |
| `order.paid` | an order is paid in the cloud | `order_types` |
| `reservation.requested` | a reservation is created `requested` | `sources`, `min_party_size` |
| `reservation.confirmed` | a reservation becomes `confirmed`, at creation or by a transition | `sources`, `confirmed_by`, `min_party_size` |

- `order_types` takes values from `dine_in`, `takeaway` and `delivery`.
- `sources` takes values from the reservation sources (`agent`, `phone`, `walk_in`, `staff`). A rule saved with `whatsapp` before this change SHALL match as `agent`, whatever the channel. No condition SHALL depend on the channel.
- `confirmed_by` takes `staff` or `auto`. An agent reservation stored
  `confirmed` at creation is `auto`; any other confirmation is `staff`.
- `min_party_size` is a positive integer.

A rule SHALL match when every condition it sets holds. A list matches when
it contains the event's value, an empty or missing list matches any value,
and `min_party_size` matches a party at least that large. Orders replicated
from the edge box SHALL NOT produce events.

#### Scenario: A paid takeaway against a delivery rule

- **WHEN** a takeaway order is paid and the only rule is `order.paid` with `order_types: ["delivery"]`
- **THEN** no notification is recorded

#### Scenario: An auto-confirmed reservation

- **WHEN** an agent reservation is stored `confirmed` by the auto-confirm policy and a rule is `reservation.confirmed` with `confirmed_by: ["auto"]`
- **THEN** one notification is recorded for that rule's channel

#### Scenario: A large party waiting for staff

- **WHEN** a reservation for 10 is created `requested` and a rule is `reservation.requested` with `min_party_size: 8`
- **THEN** one notification is recorded

#### Scenario: A rule without conditions

- **WHEN** a dine-in order is created in the cloud and a rule is `order.created` with no conditions
- **THEN** one notification is recorded

#### Scenario: An Instagram reservation against an agent rule

- **WHEN** the agent creates a `requested` reservation from `instagram` and a rule is `reservation.requested` with `sources: ["agent"]`
- **THEN** one notification is recorded

#### Scenario: A rule saved before this change

- **WHEN** a rule saved with `sources: ["whatsapp"]` exists and the agent creates a `requested` reservation from `messenger`
- **THEN** one notification is recorded, and the rule reads back with `sources: ["agent"]`

#### Scenario: A rule with an unknown source

- **WHEN** an admin saves a `reservation.requested` rule with `sources: ["instagram"]`
- **THEN** the request fails with a validation error and nothing is saved

### Requirement: Messages have a fixed layout per event

Each notification SHALL be sent as one message. The message SHALL start
with the rule's `title_prefix`, if any, followed by the event's title. Its
fields SHALL be:

- Orders: a short order reference (the last 6 characters of its id), order type, total in the organization's currency,
  customer name and phone when known ("Sin teléfono" for a takeaway or delivery order without one), "Agente · <canal>" for an agent order, delivery zone for deliveries, and the
  time.
- Reservations: guest name, party size, date and time, and source, an agent reservation's source reading "Agente · <canal>". A
  `requested` reservation also shows its pending reason.

Text SHALL be in Spanish, and times SHALL be in the organization's
timezone. A title prefix such as `<@&123>` SHALL reach the channel
unchanged, so a Discord role mention pings that role.

#### Scenario: A paid delivery with a role mention

- **WHEN** a delivery order of 58,000 COP is paid and the matching rule has `title_prefix` `<@&987>`
- **THEN** the message starts with `<@&987>`, the role is pinged, and the message shows the total, the customer and the zone

#### Scenario: A reservation over the party limit

- **WHEN** an agent reservation from WhatsApp for 10 is stored `requested` with pending reason `party_size`
- **THEN** the message shows the guest, 10 people, the date and time, "Agente · WhatsApp" as the source, and the reason

#### Scenario: A paid agent order without a phone

- **WHEN** an agent takeaway order from Instagram with no phone is paid and a rule matches
- **THEN** the message shows "Sin teléfono" and "Agente · Instagram"

### Requirement: The Notificaciones page shows channels with their rules

`/ajustes/notificaciones` SHALL list the organization's channels. Each one
SHALL show its name, type, enabled state and webhook hint, with its rules
nested under it. Each rule SHALL show its event, its conditions, its
expiry and its enabled state, all with Spanish labels:

- events: `order.created` "Pedido creado", `order.paid` "Pedido pagado",
  `reservation.requested` "Reserva por confirmar", `reservation.confirmed`
  "Reserva confirmada"
- `order_types`: "En mesa", "Para llevar", "Domicilio"
- `sources`: "Agente", "Teléfono", "Sin reserva", "Personal"
- `confirmed_by`: "Por el personal", "Automáticamente"
- `min_party_size`: "Mínimo de personas"

The page SHALL NOT display a webhook URL, only its hint. When the server
answers `503 NOTIFICATIONS_DISABLED`, the page SHALL say that
notifications are not enabled on this server and SHALL offer no form.

#### Scenario: A channel with two rules

- **WHEN** an admin opens the page with a "Domicilios" channel that has an `order.paid` rule for `delivery` and a `reservation.requested` rule for `agent` with `min_party_size` 6
- **THEN** "Domicilios" shows `••••1234` and, under it, "Pedido pagado · Domicilio" and "Reserva por confirmar · Agente · Mínimo de personas: 6"

#### Scenario: No channels yet

- **WHEN** an admin opens the page and the organization has no channels
- **THEN** the page says there are no channels and offers to add one

#### Scenario: Server without a notification key

- **WHEN** the cloud runs without `NOTIFICATION_SECRETS_KEY`
- **THEN** the page says notifications are not enabled on this server and offers no form
