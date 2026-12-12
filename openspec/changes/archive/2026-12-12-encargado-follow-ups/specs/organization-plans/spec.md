## MODIFIED Requirements

### Requirement: Each plan includes a fixed set of features

An organization's `plan` SHALL be `starter`, `einvoicing` or `full`.

| Feature | Routes | starter | einvoicing | full |
|---|---|---|---|---|
| Core: orders, kitchen, products, stock, suppliers, purchases, expenses, bill owners, users, reports, financial summary, organization settings, box enrollment | every route not listed below | yes | yes | yes |
| E-invoicing | `/api/invoices*`, `/api/support-documents*` | no | yes | yes |
| Customer channels | `/api/reservations*`, `/api/sse/reservations`, `/api/contacts*`, `/api/delivery-zones*`, `/api/deliveries*`, `/api/notification-channels*`, `/api/notification-rules*` | no | no | yes |
| Payments and integrations | `/api/organization/integrations*`, `/api/organization/payment-settings*` | no | no | yes |
| Agents and MCP | `/api/organization/api-keys*`, any request authenticated with an organization API key, any request by a user holding the agent role | no | no | yes |

A request to a feature its organization's plan excludes SHALL answer `403` with `{"error": "...", "code": "plan_required", "required_plan": "<the cheapest plan that includes it>"}`, after authentication and before permission checks.

#### Scenario: Starter reaches invoices

- **WHEN** a manager of a `starter` organization calls `GET /api/invoices`
- **THEN** the response is `403` with code `plan_required` and `required_plan` `einvoicing`

#### Scenario: E-invoicing plan reaches reservations

- **WHEN** a manager of an `einvoicing` organization calls `GET /api/reservations`
- **THEN** the response is `403` with code `plan_required` and `required_plan` `full`

#### Scenario: API key on a non-full plan

- **WHEN** a request with a valid organization API key reaches any route for an `einvoicing` organization
- **THEN** the response is `403` with code `plan_required` and `required_plan` `full`

#### Scenario: Core features on every plan

- **WHEN** a manager of a `starter` organization creates a product
- **THEN** the product is created as today

#### Scenario: Full plan

- **WHEN** a manager of a `full` organization calls any route their permissions allow
- **THEN** no plan check refuses it


#### Scenario: The removed feedback route

- **WHEN** a manager of a `full` organization calls `GET /api/feedback`
- **THEN** the route is not served
