# product-agent-availability Specification

## Purpose

Decides, per product, whether the customer-facing agent may offer and sell it. Staff curate this so the agent's menu holds only what the restaurant sells for takeaway and delivery.

## Requirements

### Requirement: Every product says whether the agent may sell it

Every product SHALL carry `available_to_agent`, a boolean that is never null. A product created without the field SHALL be available to the agent, whether it is created on its own, in bulk or through the catalog import. Products that existed before this capability SHALL be available to the agent. Product reads (`GET /api/products` and `GET /api/products/:id`) SHALL return the field.

#### Scenario: Existing products stay on the agent's menu

- **WHEN** the change is deployed to an organization with existing products
- **THEN** every existing product reads with `available_to_agent: true`

#### Scenario: A new product defaults to available

- **WHEN** a manager creates a product without `available_to_agent`
- **THEN** the product reads with `available_to_agent: true`

#### Scenario: A product created hidden

- **WHEN** a manager creates a product with `available_to_agent: false`
- **THEN** the product reads with `available_to_agent: false`

### Requirement: Staff change the flag by updating the product

`PUT /api/products/:id` SHALL accept an optional `available_to_agent`. When it is present, the product SHALL take that value. When it is absent, the product SHALL keep its current value. Only callers allowed to update products SHALL change it. The agent role SHALL NOT, since it cannot update products.

#### Scenario: Switching a product off

- **WHEN** a manager updates an available product with `available_to_agent: false`
- **THEN** the product reads with `available_to_agent: false`

#### Scenario: An update without the field keeps the value

- **WHEN** a manager updates the price of a product with `available_to_agent: false` and does not send the field
- **THEN** the product still reads with `available_to_agent: false`

#### Scenario: The agent cannot change the flag

- **WHEN** a caller with only the agent role sends `PUT /api/products/:id` with `available_to_agent: false`
- **THEN** the request is refused with `403` and the product is unchanged

### Requirement: The product form shows the flag in the cloud when the plan has agents

The cloud product form SHALL show a checkbox, "Disponible para el agente (domicilios y para llevar)", checked by default for a new product and showing the stored value for an existing one. The form SHALL send the checkbox's value as `available_to_agent` on create and update. The form SHALL NOT show the checkbox on an edge box or when the organization's plan does not include agents. In those cases it SHALL NOT send the field.

#### Scenario: Editing in the cloud

- **WHEN** a manager on a plan with agents opens the form for a product with `available_to_agent: false`
- **THEN** the checkbox is shown unchecked, and saving the form after checking it stores `available_to_agent: true`

#### Scenario: No checkbox on the edge

- **WHEN** the product form opens on an edge box
- **THEN** the checkbox is not shown and saving sends no `available_to_agent`

### Requirement: The flag travels to edge boxes

The products sync pull SHALL carry `available_to_agent`. An edge box SHALL store the value it receives. When a product payload has no `available_to_agent` (a cloud older than this change), the edge SHALL store `true`. Edge boxes SHALL NOT use the flag for anything.

#### Scenario: A hidden product reaches the edge hidden

- **WHEN** an edge box pulls a product the cloud has with `available_to_agent: false`
- **THEN** the edge stores that product with `available_to_agent: false`

#### Scenario: An older cloud's payload

- **WHEN** an edge box pulls a product payload with no `available_to_agent`
- **THEN** the edge stores that product with `available_to_agent: true`
