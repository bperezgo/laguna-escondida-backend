# Spec Delta

## MODIFIED Requirements

### Requirement: The agent can list what is for sale

`list_menu` SHALL return the products a customer can order: sellable, composite, and products that are both sellable and ingredients, and only those with `available_to_agent: true`. It SHALL NOT return ingredient-only products or products not available to the agent. Each entry SHALL include the product id, name, category, description, total price with taxes, and whether it has side-dish options. A plate SHALL be reported as having side-dish options when it has option slots. `list_menu` SHALL build the menu from a single product-list request to the backend, with no per-product option lookups.

`get_side_dish_options` SHALL return, for one product id, its option slots in order, each with its name and its choices (choice id, name, and which one is the default), and no quantities. A product without slots SHALL return an empty list. A product not available to the agent SHALL fail as not found.

The tool's description SHALL tell the agent that a plate is served with each slot's default unless the customer asks for a change, and that only the listed choices can be ordered; anything else can only be passed on as a note for staff to confirm.

#### Scenario: Ingredients are hidden

- **WHEN** `list_menu` is called while the catalog contains a dish and a raw ingredient
- **THEN** the dish is listed and the ingredient is not

#### Scenario: Products not sold by the agent are hidden

- **WHEN** `list_menu` is called while the catalog contains a bandeja with `available_to_agent: true` and a limonada by the glass with `available_to_agent: false`
- **THEN** the bandeja is listed and the limonada is not

#### Scenario: One backend call builds the menu

- **WHEN** `list_menu` is called while the catalog contains two composite plates, one with option slots
- **THEN** the MCP server makes exactly one request to the backend, and the plate with slots is reported with side-dish options and the other without

#### Scenario: The tilapia's options

- **WHEN** `get_side_dish_options` is called for a tilapia with the slots "Arroz", "Acompañante" and "Ensalada"
- **THEN** the tool returns the three slots with their choice ids and names and the default of each marked, and no quantities

#### Scenario: A drink has nothing to choose

- **WHEN** `get_side_dish_options` is called for a soda
- **THEN** the tool returns an empty list of slots

## ADDED Requirements

### Requirement: The agent role reads only products available to it

When the caller acts only as the agent, the backend SHALL return only products with `available_to_agent: true` from `GET /api/products`, and SHALL answer `404` (`Product not found`) for `GET /api/products/:id` and `GET /api/products/:id/option-slots` on a hidden product, exactly as for a product that does not exist. Any other caller, including one with the agent role plus another role, SHALL see every product.

#### Scenario: The agent's product list omits hidden products

- **WHEN** an agent-only caller lists products in an organization with one available and one hidden product
- **THEN** the response contains only the available product

#### Scenario: A hidden product reads as not found for the agent

- **WHEN** an agent-only caller requests `GET /api/products/:id` or `GET /api/products/:id/option-slots` for a hidden product
- **THEN** the backend answers `404` with `Product not found`

#### Scenario: Staff still see hidden products

- **WHEN** a manager lists products in an organization with one available and one hidden product
- **THEN** the response contains both, each with its `available_to_agent` value

#### Scenario: Another organization's product

- **WHEN** an agent-only caller requests `GET /api/products/:id` for a product of another organization
- **THEN** the backend answers `404` with `Product not found`

### Requirement: The product list says which products have option slots

Every product list response SHALL include `has_option_slots` for each product: `true` when the product has at least one live option slot, otherwise `false`.

#### Scenario: The list says which products have option slots

- **WHEN** a manager lists products and one composite has two live option slots and another has none
- **THEN** the first reads with `has_option_slots: true` and the second with `has_option_slots: false`

### Requirement: Agent orders cannot include products hidden from the agent

When the caller acts only as the agent, creating an order (`POST /api/orders`) or replacing an order's lines (`PUT /api/orders/:id`) with any line whose product has `available_to_agent: false` SHALL be refused with `422` and code `PRODUCT_NOT_AVAILABLE_TO_AGENT`, and SHALL change nothing. This holds even for an order created before the product was hidden. Staff orders SHALL NOT be affected.

#### Scenario: The agent orders a hidden product

- **WHEN** an agent-only caller creates a takeaway order with a line for a hidden product
- **THEN** the backend answers `422` with code `PRODUCT_NOT_AVAILABLE_TO_AGENT` and no order exists

#### Scenario: The agent changes an order to include a hidden product

- **WHEN** an agent-only caller replaces the lines of its own unpaid order with a line for a hidden product
- **THEN** the backend answers `422` with code `PRODUCT_NOT_AVAILABLE_TO_AGENT` and the order keeps its previous lines

#### Scenario: Staff can still order a hidden product

- **WHEN** a manager creates a dine-in order with a line for a hidden product
- **THEN** the order is created

### Requirement: The customer tools explain a hidden-product refusal

`create_delivery_order` and `update_my_order` SHALL turn a `PRODUCT_NOT_AVAILABLE_TO_AGENT` refusal into a tool error saying that a product in the order is not offered for takeaway or delivery, that no order was created or changed, and to call `list_menu` and offer something from it.

#### Scenario: The tool explains the refusal

- **WHEN** `create_delivery_order` is called with a product id the backend refuses with `PRODUCT_NOT_AVAILABLE_TO_AGENT`
- **THEN** the tool fails with a message saying a product is not offered for takeaway or delivery and to use `list_menu`, and not with "outside delivery zone"
