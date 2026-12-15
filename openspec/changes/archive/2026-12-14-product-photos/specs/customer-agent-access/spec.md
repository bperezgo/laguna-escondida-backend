# Spec Delta

## MODIFIED Requirements

### Requirement: The MCP server can run a customer-only toolset

The MCP server SHALL choose its toolset from configuration at startup. With the customer toolset selected it SHALL register only the twelve customer tools listed in the scenario below, and no other tool. With no toolset configured, or the full toolset selected, it SHALL register today's tools plus the delivery-zone management tools and the staff reservation tools, and SHALL NOT register `list_feedback`. An unknown toolset value SHALL stop startup with an error.

The customer toolset SHALL only be served over the authenticated HTTP transport. Startup with the customer toolset on the local stdio transport SHALL fail with an error.

#### Scenario: Customer toolset tool list

- **WHEN** a client lists tools on a server started with the customer toolset
- **THEN** exactly these twelve tools are listed: `list_menu`, `get_side_dish_options`, `get_product_photos`, `get_ordering_availability`, `check_delivery_location`, `create_delivery_order`, `update_my_order`, `cancel_my_order`, `get_my_orders`, `create_my_reservation`, `get_my_reservations`, `cancel_my_reservation`

#### Scenario: A staff tool on the customer server

- **WHEN** a client calls `pay_order` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

#### Scenario: A staff reservation tool on the customer server

- **WHEN** a client calls `confirm_reservation` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

#### Scenario: The removed feedback tool

- **WHEN** a client calls `record_my_feedback` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

#### Scenario: Photo upload is a staff tool

- **WHEN** a client calls `upload_product_photo` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

### Requirement: The agent can list what is for sale

`list_menu` SHALL return the products a customer can order: sellable, composite, and products that are both sellable and ingredients, and only those with `available_to_agent: true`. It SHALL NOT return ingredient-only products or products not available to the agent. Each entry SHALL include the product id, name, category, description, total price with taxes, whether it has side-dish options, and whether it has a photo (`has_photo`). A plate SHALL be reported as having side-dish options when it has option slots. `list_menu` SHALL build the menu from a single product-list request to the backend, with no per-product option lookups.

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

#### Scenario: The menu says which products have a photo

- **WHEN** `list_menu` is called while the catalog contains a bandeja with a photo and a soda without one
- **THEN** the bandeja has `has_photo: true`, the soda has `has_photo: false`, and no entry contains a photo URL

#### Scenario: The tilapia's options

- **WHEN** `get_side_dish_options` is called for a tilapia with the slots "Arroz", "Acompañante" and "Ensalada"
- **THEN** the tool returns the three slots with their choice ids and names and the default of each marked, and no quantities

#### Scenario: A drink has nothing to choose

- **WHEN** `get_side_dish_options` is called for a soda
- **THEN** the tool returns an empty list of slots

## ADDED Requirements

### Requirement: The agent can get a product's photo to send

`get_product_photos` SHALL return, for one product id, `{"photos": [...]}` with one entry per photo, each holding an https `url` to the product's `display` copy and its `expires_at`. The URL SHALL be signed and valid for 15 minutes. A product without a photo SHALL return an empty list. A product not available to the agent, missing, or of another organization SHALL fail as not found.

#### Scenario: The customer asks to see the bandeja

- **WHEN** `get_product_photos` is called for a bandeja with a photo
- **THEN** the tool returns one photo whose `url` is https, points to the `display` copy, and expires 15 minutes after the call

#### Scenario: A product without a photo

- **WHEN** `get_product_photos` is called for a soda with no photo
- **THEN** the tool returns `{"photos": []}`

#### Scenario: A product hidden from the agent

- **WHEN** `get_product_photos` is called for a product with `available_to_agent: false` that has a photo
- **THEN** the call fails as not found and no URL is returned

#### Scenario: Another organization's product

- **WHEN** the customer MCP server acting with organization A's key calls `get_product_photos` for a product of organization B
- **THEN** the call fails as not found and no URL is returned

### Requirement: The photo tool tells the agent the channel sends the image

The description of `get_product_photos` SHALL tell the agent to call it only when the customer asks to see a product, that the channel sends the image to the customer by itself, and that the URL must not be written in the reply.

#### Scenario: The tool's description

- **WHEN** a client lists the tools of the customer toolset
- **THEN** the description of `get_product_photos` says to call it when the customer asks to see a product, that the channel sends the image, and not to write the URL in the reply
