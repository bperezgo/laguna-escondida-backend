## MODIFIED Requirements

### Requirement: The agent role can manage orders but not money, kitchen or catalog

The system SHALL provide an `agent` role whose only permissions are reading products, reading ordering availability (`ordering:read`), reading, creating, updating and deleting orders, and reading and creating reservations (`reservations:read`, `reservations:create`). A user holding only the `agent` role SHALL be refused (HTTP 403) on every other protected endpoint, including paying an order, setting a line in progress, completing or uncompleting it, managing delivery zones, changing ordering settings, confirming, declining or marking a reservation visited or no-show, and any product, stock, user, supplier, expense or invoice write.

#### Scenario: The agent creates an order

- **WHEN** a user with only the `agent` role creates an order
- **THEN** the order is created

#### Scenario: The agent tries to pay

- **WHEN** a user with only the `agent` role calls the pay-order endpoint
- **THEN** the request is refused with HTTP 403 and nothing changes

#### Scenario: The agent tries to move a kitchen state

- **WHEN** a user with only the `agent` role completes or sets in progress an order line
- **THEN** the request is refused with HTTP 403 and nothing changes

#### Scenario: The agent reads but cannot change ordering settings

- **WHEN** a user with only the `agent` role reads `GET /api/organization/settings` and then patches it
- **THEN** the read succeeds and the patch is refused with HTTP 403

#### Scenario: The agent tries to confirm a reservation

- **WHEN** a user with only the `agent` role confirms a reservation
- **THEN** the request is refused with HTTP 403 and the reservation stays `requested`

#### Scenario: The agent tries to mark a visit

- **WHEN** a user with only the `agent` role posts `/api/reservations/:id/visited`
- **THEN** the request is refused with HTTP 403 and the reservation is unchanged

### Requirement: The MCP server can run a customer-only toolset

The MCP server SHALL choose its toolset from configuration at startup. With the customer toolset selected it SHALL register only the customer tools (`list_menu`, `get_side_dish_options`, `get_ordering_availability`, `check_delivery_location`, `create_delivery_order`, `update_my_order`, `cancel_my_order`, `get_my_orders`, `create_my_reservation`, `get_my_reservations`, `cancel_my_reservation`) and no other tool. With no toolset configured, or the full toolset selected, it SHALL register today's tools plus the delivery-zone management tools and the staff reservation tools, and SHALL NOT register `list_feedback`. An unknown toolset value SHALL stop startup with an error.

The customer toolset SHALL only be served over the authenticated HTTP transport. Startup with the customer toolset on the local stdio transport SHALL fail with an error.

#### Scenario: Customer toolset tool list

- **WHEN** a client lists tools on a server started with the customer toolset
- **THEN** exactly the eleven customer tools are listed

#### Scenario: A staff tool on the customer server

- **WHEN** a client calls `pay_order` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

#### Scenario: A staff reservation tool on the customer server

- **WHEN** a client calls `confirm_reservation` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

#### Scenario: The removed feedback tool

- **WHEN** a client calls `record_my_feedback` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

### Requirement: Customer tools pass on the origin the runtime supplied

`create_my_reservation` and `create_delivery_order` SHALL read `X-Channel-Id`, `X-Conversation-Id`, `X-Contact-Id`, `X-Attribution-Source`, `X-Attribution-Ad-Id`, `X-Attribution-Clicked-At`, `X-Attribution-Campaign-Id` and `X-Attribution-Campaign-Name` from the incoming MCP request and SHALL send them as the created item's origin, `X-Contact-Id` as `marketing_contact_id`. No customer tool SHALL accept any of these as a tool argument, and no tool response SHALL include them. On `create_delivery_order` every one of these headers SHALL be optional. An `X-Contact-Id` that is not a UUID SHALL be dropped and the item created without it.

#### Scenario: An order from an ad

- **WHEN** `create_delivery_order` is called with `X-Attribution-Source: meta_ctwa` and `X-Attribution-Ad-Id: 120210000000001`
- **THEN** the order is stored with that attribution, and the tool's response does not mention it

#### Scenario: An order before marketing-app sends the headers

- **WHEN** `create_delivery_order` is called with none of these headers
- **THEN** the order is created as today, with no origin

#### Scenario: A reservation with the contact id

- **WHEN** `create_my_reservation` is called with `X-Contact-Id: 7f3a2b1c-0000-4000-8000-000000000001`
- **THEN** the reservation's origin has `marketing_contact_id` `7f3a2b1c-0000-4000-8000-000000000001`, and the tool's response does not mention it

#### Scenario: A malformed contact id

- **WHEN** `create_delivery_order` is called with `X-Contact-Id: '; DROP TABLE contacts;--` or a 300-character value
- **THEN** the order is created with no `marketing_contact_id`

#### Scenario: The contact id as an argument

- **WHEN** a client lists the customer tools and reads their input schemas
- **THEN** no tool has a `marketing_contact_id` or `contact_id` property, so the agent cannot set it

## REMOVED Requirements

### Requirement: The agent records the calling customer's feedback

**Reason**: Encargado records feedback itself, with `record_survey_response` (marketing-app `follow-up-flows`).

**Migration**: marketing-app stops allowing `record_my_feedback` before this change ships. The POS keeps no feedback.
