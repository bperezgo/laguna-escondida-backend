# cURL Examples

Quick copy-paste examples for testing the API.

## Setup

Set your base URL:

```bash
export BASE_URL="http://localhost:8080/api"
```

For admin-only endpoints (e.g. creating users), set the admin API key:

```bash
export ADMIN_API_KEY="your_admin_api_key"
```

---

## Authentication

### Sign-In Context

Which form to show (public, no token): `{"mode":"cloud"}`, or on an edge box
`{"mode":"edge","organization":{"name":"Laguna Escondida"},"users_ready":true,"sync":null}`.
While a new box has no user yet, `users_ready` is `false` and `sync` says why
(`waiting`, `offline`, `failed`, `replaced`, `suspended`).

```bash
curl -s "$BASE_URL/auth/context"
```

### Sign In

In the cloud, with an email (admin, manager, accountant, agent and courier users that have one):

```bash
curl -X POST "$BASE_URL/auth/signin" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "you@example.com",
    "password": "your_password"
  }'
```

On an edge box, with a username (any role; the box's organization is used):

```bash
curl -X POST "$BASE_URL/auth/signin" \
  -H "Content-Type: application/json" \
  -d '{
    "username": "your_username",
    "password": "your_password"
  }'
```

Tokens issued before organizations were added are rejected: sign in again to get one that carries
`org_id`.

Save the token from the response:

```bash
export TOKEN="eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
```

### Get Current User

```bash
curl -X GET "$BASE_URL/auth/me" \
  -H "Authorization: Bearer $TOKEN"
```

Only the organization (its branding, formatting, receipt settings, status, plan and trial end):

```bash
curl -s "$BASE_URL/auth/me" \
  -H "Authorization: Bearer $TOKEN" | jq '.organization'
```

---

## Signup, Google Sign-In and Trials (cloud only)

`$GOOGLE_ID_TOKEN` is the credential Google Identity Services gives the browser.

### Sign In with Google

```bash
curl -X POST "$BASE_URL/auth/google" \
  -H "Content-Type: application/json" \
  -d "{\"id_token\": \"$GOOGLE_ID_TOKEN\"}"
```

### Sign Up a Restaurant

`201` with a setup token for the new admin (no sign-in token), or `200` when the Google email is already registered:

```bash
curl -X POST "$BASE_URL/signup/google" \
  -H "Content-Type: application/json" \
  -d "{\"id_token\": \"$GOOGLE_ID_TOKEN\", \"restaurant_name\": \"Restaurante Doña Rosa\", \"plan\": \"einvoicing\"}"
```

### Plan Prices

```bash
curl -X GET "$BASE_URL/plans"
```

### Billing Setup (pending admin)

`$SETUP_TOKEN` is the `setup_token` of the signup's `201` or of a `403 pending_approval` sign-in.

```bash
# Plan, period and what card entry needs (fresh acceptance tokens on every read)
curl -X GET "$BASE_URL/billing/setup" \
  -H "Authorization: Bearer $SETUP_TOKEN"

# Choose plan and period; the amount comes from the price table
curl -X PUT "$BASE_URL/billing/setup/selection" \
  -H "Authorization: Bearer $SETUP_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"plan": "einvoicing", "period": "annual"}'

# Save a card (Wompi's token, never the card): starts the trial and answers a sign-in
curl -X POST "$BASE_URL/billing/setup/card" \
  -H "Authorization: Bearer $SETUP_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"card_token\": \"$WOMPI_CARD_TOKEN\", \"acceptance_token\": \"$ACCEPTANCE_TOKEN\", \"personal_data_acceptance_token\": \"$PERSONAL_DATA_TOKEN\"}"
```

### Subscription (admin)

`$TOKEN` is a sign-in token of a user with `billing:manage` (the admin role).

```bash
# Plan, period, due date, next charge, card and the charges made
curl -X GET "$BASE_URL/billing" \
  -H "Authorization: Bearer $TOKEN"

# What the browser needs to send a new card to Wompi (fresh acceptance tokens)
curl -X GET "$BASE_URL/billing/card-setup" \
  -H "Authorization: Bearer $TOKEN"

# Replace the saved card; charges at once when the due date has passed unpaid
curl -X PUT "$BASE_URL/billing/card" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"card_token\": \"$WOMPI_CARD_TOKEN\", \"acceptance_token\": \"$ACCEPTANCE_TOKEN\", \"personal_data_acceptance_token\": \"$PERSONAL_DATA_TOKEN\"}"

# Cancel: works until the due date, nothing more is charged
curl -X POST "$BASE_URL/billing/cancel" \
  -H "Authorization: Bearer $TOKEN"

# Resume, while the due date has not passed
curl -X POST "$BASE_URL/billing/resume" \
  -H "Authorization: Bearer $TOKEN"
```

### Recovery (admin of a stopped organization)

`$SETUP_TOKEN` is the `setup_token` of a `403 trial_expired` or `403 payment_required` sign-in.

```bash
# What is owed; once the payment is approved it answers the sign-in body, once
curl -X GET "$BASE_URL/billing/recovery" \
  -H "Authorization: Bearer $SETUP_TOKEN"

# Change plan and period before paying
curl -X PUT "$BASE_URL/billing/recovery/selection" \
  -H "Authorization: Bearer $SETUP_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"plan": "starter", "period": "monthly"}'

# Pay with the saved card
curl -X POST "$BASE_URL/billing/recovery/pay" \
  -H "Authorization: Bearer $SETUP_TOKEN"

# Pay with a new card
curl -X POST "$BASE_URL/billing/recovery/pay" \
  -H "Authorization: Bearer $SETUP_TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"card_token\": \"$WOMPI_CARD_TOKEN\", \"acceptance_token\": \"$ACCEPTANCE_TOKEN\", \"personal_data_acceptance_token\": \"$PERSONAL_DATA_TOKEN\"}"
```

### Approve a Signup (operator)

```bash
# Signups waiting for approval
curl -X GET "$BASE_URL/platform/organizations?status=pending" \
  -H "X-API-Key: $ADMIN_API_KEY"

# Start its 14-day trial (409 not_pending if it isn't pending)
curl -X POST "$BASE_URL/platform/organizations/$ORG_ID/start-trial" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

### Activate, Change the Plan, Extend or Suspend (operator)

```bash
curl -X PATCH "$BASE_URL/platform/organizations/$ORG_ID" \
  -H "X-API-Key: $ADMIN_API_KEY" -H "Content-Type: application/json" \
  -d '{"status": "active", "plan": "einvoicing"}'

curl -X PATCH "$BASE_URL/platform/organizations/$ORG_ID" \
  -H "X-API-Key: $ADMIN_API_KEY" -H "Content-Type: application/json" \
  -d '{"trial_ends_at": "2026-12-31T23:59:59-05:00"}'

curl -X PATCH "$BASE_URL/platform/organizations/$ORG_ID" \
  -H "X-API-Key: $ADMIN_API_KEY" -H "Content-Type: application/json" \
  -d '{"status": "suspended"}'
```

### Invite a Person

```bash
curl -X POST "$BASE_URL/admin/invitations" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"email": "contadora@example.com", "name": "Marta Gómez", "role_ids": [5]}'

curl -s "$BASE_URL/admin/invitations" -H "Authorization: Bearer $TOKEN"
curl -X POST "$BASE_URL/admin/invitations/$INVITATION_ID/link" -H "Authorization: Bearer $TOKEN"
curl -X DELETE "$BASE_URL/admin/invitations/$INVITATION_ID" -H "Authorization: Bearer $TOKEN"
```

### Accept an Invitation

`$INVITE_TOKEN` is the last segment of the link (`…/invitacion/<token>`):

```bash
curl -s "$BASE_URL/invitations/$INVITE_TOKEN"

curl -X POST "$BASE_URL/invitations/$INVITE_TOKEN/accept" \
  -H "Content-Type: application/json" \
  -d '{"password": "una-clave-segura"}'
```

### Install a Box with a Code

```bash
curl -X POST "$BASE_URL/edge/enrollment-codes" -H "Authorization: Bearer $TOKEN"

curl -X POST "$BASE_URL/edge/enroll-with-code" \
  -H "Content-Type: application/json" \
  -d '{"code": "K7F2-9QXM", "name": "Caja principal"}'
```

---

## Users (cloud only)

### Create a User (admin-key bootstrap)

A cloud role (admin, manager, accountant, agent) needs an `email`; it is stored lowercased and must
be unique across all organizations (`409` otherwise). Floor staff (server, cooker) may omit it.

```bash
curl -X POST "$BASE_URL/users" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "organization": "laguna-escondida",
    "username": "ana",
    "name": "Ana",
    "email": "Ana@Example.com",
    "password": "securepassword123",
    "role_ids": [3]
  }'
```

### Set a User's Email

Promoting floor staff to a cloud role needs the email in the same request (`400` otherwise).

```bash
curl -X PUT "$BASE_URL/admin/users/$USER_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "role_ids": [3],
    "email": "cajero1@example.com"
  }'
```

---

## Users

### Create User (admin only)

Uses the admin API key via the `X-API-Key` header, not a JWT. `name` is required, and in the
cloud so is `organization` (the slug), since the admin key belongs to no organization.

```bash
curl -X POST "$BASE_URL/users" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "organization": "laguna-escondida",
    "username": "john_doe",
    "name": "John Doe",
    "password": "securepassword123",
    "role_ids": [2, 3]
  }'
```

---

## Suppliers

### Create Supplier

```bash
curl -X POST "$BASE_URL/suppliers" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Fresh Produce Co.",
    "contact_name": "Juan Garcia",
    "phone": "+57 300 123 4567",
    "email": "juan@freshproduce.com",
    "notes": "Delivers on Mondays and Thursdays"
  }'
```

### List Suppliers

```bash
curl -X GET "$BASE_URL/suppliers" \
  -H "Authorization: Bearer $TOKEN"
```

### Get Supplier

```bash
curl -X GET "$BASE_URL/suppliers/SUPPLIER_ID" \
  -H "Authorization: Bearer $TOKEN"
```

### Update Supplier

```bash
curl -X PUT "$BASE_URL/suppliers/SUPPLIER_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Fresh Produce Co. Updated",
    "contact_name": "Maria Garcia",
    "phone": "+57 300 987 6543",
    "email": "maria@freshproduce.com"
  }'
```

### Delete Supplier

```bash
curl -X DELETE "$BASE_URL/suppliers/SUPPLIER_ID" \
  -H "Authorization: Bearer $TOKEN"
```

---

## Supplier Catalog

### Add Product to Supplier

```bash
curl -X POST "$BASE_URL/suppliers/SUPPLIER_ID/products" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "product_id": "PRODUCT_ID",
    "unit_cost": "2500.00",
    "supplier_sku": "FP-TOM-001"
  }'
```

### Update Product Pricing

```bash
curl -X PUT "$BASE_URL/suppliers/SUPPLIER_ID/products/PRODUCT_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "unit_cost": "2800.00",
    "supplier_sku": "FP-TOM-002"
  }'
```

### Remove Product from Supplier

```bash
curl -X DELETE "$BASE_URL/suppliers/SUPPLIER_ID/products/PRODUCT_ID" \
  -H "Authorization: Bearer $TOKEN"
```

### List Products from Supplier

```bash
curl -X GET "$BASE_URL/suppliers/SUPPLIER_ID/products" \
  -H "Authorization: Bearer $TOKEN"
```

### List Suppliers for Product

```bash
curl -X GET "$BASE_URL/products/PRODUCT_ID/suppliers" \
  -H "Authorization: Bearer $TOKEN"
```

---

## Purchase Entries

### Create Purchase Entry

```bash
curl -X POST "$BASE_URL/purchase-entries" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "supplier_id": "SUPPLIER_ID",
    "invoice_reference": "INV-2024-001",
    "notes": "Weekly produce delivery",
    "items": [
      {
        "product_id": "PRODUCT_ID_1",
        "quantity": "10.5",
        "unit_cost": "2500.00"
      },
      {
        "product_id": "PRODUCT_ID_2",
        "quantity": "20",
        "unit_cost": "1800.00"
      }
    ]
  }'
```

### List All Purchase Entries

```bash
curl -X GET "$BASE_URL/purchase-entries" \
  -H "Authorization: Bearer $TOKEN"
```

### Get Purchase Entry Details

```bash
curl -X GET "$BASE_URL/purchase-entries/ENTRY_ID" \
  -H "Authorization: Bearer $TOKEN"
```

### List Purchase Entries by Supplier

```bash
curl -X GET "$BASE_URL/suppliers/SUPPLIER_ID/purchase-entries" \
  -H "Authorization: Bearer $TOKEN"
```

### Upload Single Document (PDF)

```bash
curl -X POST "$BASE_URL/purchase-entries/ENTRY_ID/documents?file_type=pdf" \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/path/to/invoice.pdf"
```

### Upload Single Document (XML)

```bash
curl -X POST "$BASE_URL/purchase-entries/ENTRY_ID/documents?file_type=xml" \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/path/to/invoice.xml"
```

### Upload ZIP File (Contains PDF + XML)

```bash
curl -X POST "$BASE_URL/purchase-entries/ENTRY_ID/documents" \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/path/to/electronic_invoice.zip"
```

---

## Expenses

### Create Expense

```bash
curl -X POST "$BASE_URL/expenses" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "category_id": "CATEGORY_ID",
    "supplier_id": "SUPPLIER_ID",
    "amount": "500000.00",
    "description": "Monthly building rent - January 2024",
    "reference": "RENT-2024-01"
  }'
```

### List Expenses

```bash
curl -X GET "$BASE_URL/expenses" \
  -H "Authorization: Bearer $TOKEN"
```

### Upload Expense Document (PDF)

```bash
curl -X POST "$BASE_URL/expenses/EXPENSE_ID/documents?category_code=rent&file_type=pdf" \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/path/to/receipt.pdf"
```

### Upload Expense Document (XML)

```bash
curl -X POST "$BASE_URL/expenses/EXPENSE_ID/documents?category_code=rent&file_type=xml" \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/path/to/receipt.xml"
```

### Upload Expense ZIP File (Contains PDF + XML)

```bash
curl -X POST "$BASE_URL/expenses/EXPENSE_ID/documents?category_code=rent" \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/path/to/electronic_invoice.zip"
```

### Export Expenses CSV (all)

```bash
curl -X GET "$BASE_URL/expenses/export" \
  -H "Authorization: Bearer $TOKEN" \
  -o gastos.csv
```

### Export Expenses CSV (filtered by date range)

```bash
curl -X GET "$BASE_URL/expenses/export?start_date=2024-01-01T00:00:00Z&end_date=2024-12-31T23:59:59Z" \
  -H "Authorization: Bearer $TOKEN" \
  -o gastos_2024.csv
```

### Export Expenses CSV (filtered by category)

```bash
curl -X GET "$BASE_URL/expenses/export?category_id=CATEGORY_ID&start_date=2024-01-01T00:00:00Z&end_date=2024-12-31T23:59:59Z" \
  -H "Authorization: Bearer $TOKEN" \
  -o gastos_categoria.csv
```

---

## Products

### Create Sellable Product

```bash
curl -X POST "$BASE_URL/products" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Beer Corona",
    "category": "Beverages",
    "product_type": "SELLABLE",
    "unit_of_measure": "unit",
    "sku": "BEV-CORONA-001",
    "description": "Corona Extra 330ml",
    "total_price_with_taxes": "8000",
    "vat": "19",
    "ico": "8",
    "taxes_format": "percentage"
  }'
```

### Create Ingredient Product

```bash
curl -X POST "$BASE_URL/products" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Tomato",
    "category": "Vegetables",
    "product_type": "INGREDIENT",
    "unit_of_measure": "kg",
    "sku": "VEG-TOM-001",
    "description": "Fresh tomatoes for cooking"
  }'
```

### Bulk Create Products (with supplier linking)

```bash
curl -X POST "$BASE_URL/products/bulk" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "supplier_id": "SUPPLIER_ID",
    "items": [
      {
        "name": "MAIZITOS LIMON 215G",
        "category": "SNACKS",
        "product_type": "SELLABLE",
        "unit_of_measure": "unit",
        "vat": "19",
        "ico": "0",
        "taxes_format": "percentage",
        "sku": "7702914551403",
        "total_price_with_taxes": "6499.78",
        "supplier_sku": "59107"
      },
      {
        "name": "MAIZITOS NATURAL 215G",
        "category": "SNACKS",
        "product_type": "SELLABLE",
        "unit_of_measure": "unit",
        "vat": "19",
        "ico": "0",
        "taxes_format": "percentage",
        "sku": "7702914550505",
        "total_price_with_taxes": "6499.78",
        "supplier_sku": "59109"
      }
    ]
  }'
```

### List Products

```bash
curl -X GET "$BASE_URL/products" \
  -H "Authorization: Bearer $TOKEN"
```

### List Products filtered by type (for order creation)

```bash
curl -X GET "$BASE_URL/products?product_type=SELLABLE,BOTH" \
  -H "Authorization: Bearer $TOKEN"
```

### Get Product

```bash
curl -X GET "$BASE_URL/products/PRODUCT_ID" \
  -H "Authorization: Bearer $TOKEN"
```

### Take a Product off the Agent's Menu (cloud only)

Omitting `available_to_agent` on an update keeps the stored value.

```bash
curl -X PUT "$BASE_URL/products/PRODUCT_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Limonada vaso",
    "category": "Bebidas",
    "product_type": "SELLABLE",
    "unit_of_measure": "unit",
    "sku": "BAR-LIM-VAS",
    "total_price_with_taxes": "5000",
    "vat": "0",
    "ico": "8",
    "taxes_format": "percentage",
    "available_to_agent": false
  }'
```

### Upload a Product Photo (cloud only)

A JPEG or PNG up to 5 MB; it replaces any existing photo.

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" -F photo=@plato.jpg "$BASE_URL/products/PRODUCT_ID/photo"
```

### Get the Photo URL to Send to a Customer (cloud only)

```bash
curl -X GET "$BASE_URL/products/PRODUCT_ID/photo-url" \
  -H "Authorization: Bearer $TOKEN"
```

### Remove a Product Photo (cloud only)

```bash
curl -X DELETE "$BASE_URL/products/PRODUCT_ID/photo" \
  -H "Authorization: Bearer $TOKEN"
```

### Delete Product

```bash
curl -X DELETE "$BASE_URL/products/PRODUCT_ID" \
  -H "Authorization: Bearer $TOKEN"
```

---

## Product Ingredients (Composite Products)

### Create Composite Product

```bash
curl -X POST "$BASE_URL/products" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Fish Plate",
    "category": "Main Dishes",
    "product_type": "COMPOSITE",
    "unit_of_measure": "unit",
    "sku": "DISH-FISH-001",
    "description": "Grilled fish with rice and vegetables",
    "total_price_with_taxes": "35000",
    "vat": "19",
    "ico": "8",
    "taxes_format": "percentage"
  }'
```

### Add Ingredient to Composite Product

```bash
curl -X POST "$BASE_URL/products/COMPOSITE_PRODUCT_ID/ingredients" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "ingredient_product_id": "INGREDIENT_PRODUCT_ID",
    "quantity": "0.5"
  }'
```

### List Ingredients of Composite Product

```bash
curl -X GET "$BASE_URL/products/COMPOSITE_PRODUCT_ID/ingredients" \
  -H "Authorization: Bearer $TOKEN"
```

### Update Ingredient Quantity

```bash
curl -X PUT "$BASE_URL/products/COMPOSITE_PRODUCT_ID/ingredients/INGREDIENT_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "quantity": "0.75"
  }'
```

### Remove Ingredient from Composite Product

```bash
curl -X DELETE "$BASE_URL/products/COMPOSITE_PRODUCT_ID/ingredients/INGREDIENT_ID" \
  -H "Authorization: Bearer $TOKEN"
```

### Configure the Tilapia's Option Slots (cloud only)

Replaces the plate's whole slot list. Resend the ids from the GET to keep them. Keep the choosable parts out of the plate's recipe.

```bash
curl -X PUT "$BASE_URL/products/TILAPIA_ID/option-slots" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "slots": [
      {
        "name": "Arroz",
        "choices": [
          { "name": "Arroz blanco", "is_default": true, "items": [{ "ingredient_product_id": "ARROZ_BLANCO_ID", "quantity": 1 }] },
          { "name": "Arroz de coco", "items": [{ "ingredient_product_id": "ARROZ_COCO_ID", "quantity": 1 }] }
        ]
      },
      {
        "name": "Acompañante",
        "choices": [
          { "name": "Canastas", "is_default": true, "items": [{ "ingredient_product_id": "CANASTA_ID", "quantity": 2 }] },
          { "name": "Papas", "items": [{ "ingredient_product_id": "PAPAS_ID", "quantity": 1 }] },
          { "name": "Patacón", "items": [{ "ingredient_product_id": "PATACON_ID", "quantity": 1 }] }
        ]
      },
      {
        "name": "Ensalada",
        "choices": [
          { "name": "Ensalada", "is_default": true, "items": [{ "ingredient_product_id": "ENSALADA_ID", "quantity": 1 }] },
          { "name": "Canasta extra", "items": [{ "ingredient_product_id": "CANASTA_ID", "quantity": 1 }] }
        ]
      }
    ]
  }'
```

### List the Tilapia's Option Slots

```bash
curl -X GET "$BASE_URL/products/TILAPIA_ID/option-slots" \
  -H "Authorization: Bearer $TOKEN"
```

### Order the Tilapia with "Papas"

Only the Acompañante slot changes; Arroz and Ensalada take their defaults. `PAPAS_CHOICE_ID` is the choice `id` from the list above.

```bash
curl -X POST "$BASE_URL/orders" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "open_bill_id": "550e8400-e29b-41d4-a716-446655440010",
    "temporal_identifier": "660e8400-e29b-41d4-a716-446655440011",
    "descriptor": "Mesa 7",
    "products": [
      {
        "open_bill_product_id": "770e8400-e29b-41d4-a716-446655440012",
        "product_id": "TILAPIA_ID",
        "quantity": 1,
        "choices": ["PAPAS_CHOICE_ID"]
      }
    ]
  }'
```

### Create an Order That Is Safe to Retry

Repeat this exact request with the same key: the second response is the same order, with `Idempotent-Replayed: true`.

```bash
IDEMPOTENCY_KEY=$(uuidgen)

curl -i -X POST "$BASE_URL/orders" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "X-Idempotency-Key: $IDEMPOTENCY_KEY" \
  -d '{
    "open_bill_id": "550e8400-e29b-41d4-a716-446655440000",
    "temporal_identifier": "660e8400-e29b-41d4-a716-446655440001",
    "descriptor": "Mesa 5",
    "products": []
  }'
```

### Complete a Kitchen Line After the Order Was Paid

Paying closes the order, but its kitchen lines keep cooking. The kitchen still completes them:

```bash
# 1. Pay the order (manager/admin)
curl -X POST "$BASE_URL/orders/pay-order" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "order_id": "550e8400-e29b-41d4-a716-446655440000",
    "payment_type": "cash"
  }'

# 2. Complete the line afterwards (cooker/manager/admin) -> 200
curl -X PATCH "$BASE_URL/orders/550e8400-e29b-41d4-a716-446655440000/products/770e8400-e29b-41d4-a716-446655440002/complete" \
  -H "Authorization: Bearer $TOKEN"

# Cancelling a line of a paid order is refused -> 409
curl -X PATCH "$BASE_URL/orders/550e8400-e29b-41d4-a716-446655440000/products/770e8400-e29b-41d4-a716-446655440002/cancel" \
  -H "Authorization: Bearer $TOKEN"
```

### Create a Delivery Order (held until paid)

Requires at least one active delivery zone containing the pin (cloud only, see Delivery Zones below). The phone is normalized to `+573005551234`; an outside pin returns `422 OUTSIDE_DELIVERY_ZONE`, and a paused or closed delivery returns `422 ORDERING_PAUSED` / `OUTSIDE_ORDERING_HOURS` (see Ordering Availability below). Sent to the box instead of the cloud, it returns `422 DELIVERY_CLOUD_ONLY`:

```bash
export EDGE_URL="http://localhost:8082/api"
curl -X POST "$EDGE_URL/orders" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"open_bill_id":"019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d55","temporal_identifier":"019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d56","order_type":"delivery","customer_phone":"300 555 1234","delivery_address":"Cra 7 # 12-34","delivery_lat":"4.598100","delivery_lng":"-74.076000","products":[]}'
# 422 {"error":"Deliveries are taken in the cloud","code":"DELIVERY_CLOUD_ONLY"}
```

Against the cloud:

```bash
curl -X POST "$BASE_URL/orders" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "open_bill_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d50",
    "temporal_identifier": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d51",
    "descriptor": "Domicilio Ana",
    "order_type": "delivery",
    "customer_name": "Ana Gómez",
    "customer_phone": "300 555 1234",
    "delivery_address": "Cra 7 # 12-34, Edificio Colón, apto 501",
    "delivery_lat": "4.598100",
    "delivery_lng": "-74.076000",
    "products": [
      {
        "open_bill_product_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d52",
        "product_id": "PRODUCT_ID",
        "quantity": 1
      }
    ]
  }'
```

### Create a Takeaway Order

```bash
curl -X POST "$BASE_URL/orders" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "open_bill_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d60",
    "temporal_identifier": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d61",
    "order_type": "takeaway",
    "customer_phone": "+34 612 345 678",
    "products": [
      { "open_bill_product_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d62", "product_id": "PRODUCT_ID", "quantity": 2 }
    ]
  }'
```

### Create an Agent Order for a Guest Without a Phone

The customer agent (API key of an agent user) may identify the guest by their messaging user id instead of a phone. The order is linked to that guest's contact and answers `contact_id` and `origin.channel`; the user id itself is never returned. Staff sending only `customer_identity` get `400` naming `customer_phone`:

```bash
curl -X POST "$BASE_URL/orders" \
  -H "Authorization: Bearer $AGENT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "open_bill_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d70",
    "temporal_identifier": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d71",
    "order_type": "takeaway",
    "customer_name": "Ana Gómez",
    "customer_identity": { "channel": "whatsapp", "id": "CO.1708865504238704" },
    "products": [
      { "open_bill_product_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d72", "product_id": "PRODUCT_ID", "quantity": 2 }
    ]
  }'
# 201 {"id":"019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d70","order_type":"takeaway","contact_id":"019a1f3c-0000-7000-8000-00000000a001","origin":{"channel":"whatsapp"},"payment_strategy":"wompi",...}

# That guest's active orders
curl -G "$BASE_URL/orders" -H "Authorization: Bearer $TOKEN" \
  --data-urlencode "identity_channel=whatsapp" --data-urlencode "identity_id=CO.1708865504238704"

# A blank filter is refused, never read as "everything"
curl -G "$BASE_URL/orders" -H "Authorization: Bearer $TOKEN" --data-urlencode "customer_phone="
# 400 {"error":"invalid customer_phone: must not be empty","code":"VALIDATION_ERROR","field":"customer_phone"}
```

### List Delivery Orders (unpaid, and paid today)

```bash
# Unpaid, still active
curl -X GET "$BASE_URL/orders?order_type=delivery" \
  -H "Authorization: Bearer $TOKEN"

# Paid (or voided) today; paid ones carry paid_at
curl -X GET "$BASE_URL/orders/closed?order_type=delivery" \
  -H "Authorization: Bearer $TOKEN"

# One customer's active orders, any phone format (URL-encode the +)
curl -X GET "$BASE_URL/orders?customer_phone=%2B573005551234" \
  -H "Authorization: Bearer $TOKEN"
```

### Release a Held Order to the Kitchen by Paying It

```bash
# Before payment the kitchen cannot start it -> 409 ORDER_AWAITING_PAYMENT
curl -X PATCH "$BASE_URL/orders/019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d50/products/019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d52/in-progress" \
  -H "Authorization: Bearer $TOKEN"

# Paying puts the lines on the kitchen board, waiting time from now
curl -X POST "$BASE_URL/orders/pay-order" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "order_id": "019a1f3c-5b2e-7c41-9a8d-3e6f1b2c4d50",
    "payment_type": "cash"
  }'
```

---

## Catalog Import (cloud only, admin)

Builds a whole catalog from one document. Validate first, then apply with the `digest` the validation returned. See `docs/api/catalog-import.md` for the format.

### Validate a Catalog Document

```bash
cat > catalog.json <<'JSON'
{
  "defaults": { "vat": 0, "ico": 8, "taxes_format": "percentage", "unit_of_measure": "g", "prep_area": "kitchen", "prep_priority": 0 },
  "ingredients": [
    { "ref": "arroz-blanco", "name": "Arroz blanco", "category": "Insumos" },
    { "ref": "arroz-coco", "name": "Arroz de coco", "category": "Insumos" },
    { "ref": "tilapia-cruda", "name": "Tilapia entera", "category": "Insumos", "unit_of_measure": "unit" }
  ],
  "sellables": [
    { "ref": "coca-400", "name": "Coca-Cola 400ml", "category": "Bebidas", "unit_of_measure": "unit", "total_price_with_taxes": 5000, "prep": { "area": "bar" } }
  ],
  "plates": [
    { "ref": "tilapia", "name": "Tilapia frita", "category": "Platos", "unit_of_measure": "unit", "total_price_with_taxes": 32000,
      "recipe": [{ "ingredient": "tilapia-cruda", "quantity": 1 }],
      "slots": [{ "name": "Arroz", "choices": [
        { "name": "Arroz blanco", "default": true, "items": [{ "ingredient": "arroz-blanco", "quantity": 200 }] },
        { "name": "Arroz de coco", "items": [{ "ingredient": "arroz-coco", "quantity": 200 }] }
      ] }] }
  ],
  "opening_stock": [{ "product": "arroz-blanco", "counted": 25000 }]
}
JSON

curl -X POST "$BASE_URL/catalog/import/validate" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @catalog.json
```

### Apply the Validated Document

```bash
DIGEST=$(curl -s -X POST "$BASE_URL/catalog/import/validate" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  --data-binary @catalog.json | jq -r .digest)

jq --arg d "$DIGEST" '. + {expected_digest: $d}' catalog.json | \
  curl -X POST "$BASE_URL/catalog/import" \
    -H "Authorization: Bearer $TOKEN" \
    -H "Content-Type: application/json" \
    --data-binary @-
```

---

## Delivery Zones (cloud only)

### Create a Zone (admin/manager)

Positions are `[longitude, latitude]`.

```bash
curl -X POST "$BASE_URL/delivery-zones" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Centro",
    "boundary": {
      "type": "Polygon",
      "coordinates": [[[-74.10, 4.58], [-74.06, 4.58], [-74.06, 4.62], [-74.10, 4.62], [-74.10, 4.58]]]
    },
    "delivery_fee": "5000",
    "delivery_fee_ico_rate": "0.08"
  }'
```

`delivery_fee` is the final price with ICO included; omit it (or send `"0"`) for free delivery. `delivery_fee_ico_rate` is that ICO as a fraction (`0.08` = 8%); omit it for `0.08`.

### Create a Zone That Overlaps an Active One (refused)

With "Centro" above active, a zone covering half of it is not stored. A neighbor must reuse Centro's exact positions along the shared side.

```bash
curl -X POST "$BASE_URL/delivery-zones" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Oriente",
    "boundary": {
      "type": "Polygon",
      "coordinates": [[[-74.08, 4.58], [-74.04, 4.58], [-74.04, 4.62], [-74.08, 4.62], [-74.08, 4.58]]]
    }
  }'
```

```bash
# 400 {"error":"the zone overlaps the active zone \"Centro\" by 9881781 m²; active zones cannot overlap","code":"DELIVERY_ZONE_OVERLAP"}
```

### Check the Restaurant's Own Pin After Uploading

```bash
curl -X GET "$BASE_URL/delivery-zones/check?lat=4.5981&lng=-74.076" \
  -H "Authorization: Bearer $TOKEN"
```

### List Zones

```bash
curl -X GET "$BASE_URL/delivery-zones" \
  -H "Authorization: Bearer $TOKEN"
```

### Change a Zone's Delivery Fee (only new orders get it)

```bash
curl -X PUT "$BASE_URL/delivery-zones/ZONE_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "delivery_fee": "6000" }'
```

### Change a Zone's ICO Rate (only new orders get it)

```bash
curl -X PUT "$BASE_URL/delivery-zones/ZONE_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "delivery_fee_ico_rate": "0.19" }'
```

### Deactivate a Zone (stops new deliveries there)

```bash
curl -X PUT "$BASE_URL/delivery-zones/ZONE_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "active": false }'
```

### Delete a Zone

```bash
curl -X DELETE "$BASE_URL/delivery-zones/ZONE_ID" \
  -H "Authorization: Bearer $TOKEN"
```

---

## Ordering Availability (cloud only)

Pause and hours for delivery and takeaway. Reading needs `ordering:read` (admin, manager, accountant, agent); pausing needs `ordering:pause` and hours need `ordering:manage` (admin, manager).

### Read Settings and Availability Now

```bash
curl -X GET "$BASE_URL/organization/settings" \
  -H "Authorization: Bearer $TOKEN"
```

### Pause Deliveries During a Rush

```bash
curl -X PATCH "$BASE_URL/organization/settings" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"ordering":{"delivery":{"paused":true,"paused_reason":"cocina saturada"}}}'
```

A delivery order created now is refused:

```bash
# 422 {"error":"Delivery orders are paused","code":"ORDERING_PAUSED","order_type":"delivery","paused_reason":"cocina saturada"}
```

### Resume Deliveries (clears the reason)

```bash
curl -X PATCH "$BASE_URL/organization/settings" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"ordering":{"delivery":{"paused":false}}}'
```

### Set Takeaway Hours (Friday runs past midnight)

```bash
curl -X PATCH "$BASE_URL/organization/settings" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "ordering": {
      "takeaway": {
        "schedule": [
          {"day": "mon", "opens": "11:30", "closes": "22:30"},
          {"day": "fri", "opens": "18:00", "closes": "02:00"}
        ]
      }
    }
  }'
```

A takeaway order outside those hours is refused:

```bash
# 422 {"error":"Takeaway orders are outside their hours","code":"OUTSIDE_ORDERING_HOURS","order_type":"takeaway","next_opens_at":"2026-11-02T11:30:00-05:00"}
```

### Clear the Takeaway Hours (always open)

```bash
curl -X PATCH "$BASE_URL/organization/settings" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"ordering":{"takeaway":{"schedule":[]}}}'
```

### Turn On Reservation Auto-confirm

Needs `settings:reservations:update` (admin, manager). WhatsApp requests for at most 8 people, at least 2 hours ahead, are then confirmed at once while the day has fewer than 120 confirmed guests.

```bash
curl -X PATCH "$BASE_URL/organization/settings" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"reservations":{"auto_confirm_enabled":true,"daily_guest_cap":120}}'
# 200 {..."reservations":{"auto_confirm_enabled":true,"max_party_size":8,"min_notice_minutes":120,"daily_guest_cap":120,"schedule":[]}...}
# Without daily_guest_cap: 400 {"error":"invalid reservations.daily_guest_cap: is required while auto-confirm is enabled","code":"INVALID_SETTINGS","field":"reservations.daily_guest_cap"}
```

### Read Reservation Hours

Needs `reservations:read` or `reservations:create` (the agent's key works). An empty `schedule` means any time.

```bash
curl "$BASE_URL/reservations/hours" \
  -H "Authorization: Bearer $TOKEN"
# 200 {"timezone":"America/Bogota","schedule":[{"day":"sat","opens":"10:00","closes":"22:00"}]}
```

An agent request outside those hours is refused and nothing is stored:

```bash
curl -X POST "$BASE_URL/reservations" \
  -H "Authorization: Bearer $AGENT_KEY" \
  -H "Content-Type: application/json" \
  -d '{"customer_phone":"573005551234","name":"Ana","party_size":4,"starts_at":"2026-12-19T07:00:00-05:00","source":"agent","origin":{"channel_id":"ch_1","conversation_id":"conv_9"}}'
# 422 {"error":"the reservation is outside the reservation hours","code":"OUTSIDE_RESERVATION_HOURS","next_opens_at":"2026-12-19T10:00:00-05:00"}
```

---

## Reservations and Contacts (cloud only)

Reading needs `reservations:read` (admin, manager, agent); confirming, declining, cancelling as staff, visits and no-shows need `reservations:manage` (admin, manager). The agent creates `whatsapp` requests with its organization API key (`reservations:create`). See [reservations](../api/reservations.md) and [contacts](../api/contacts.md).

### Enter a Phone Booking (stored as confirmed)

```bash
curl -X POST "$BASE_URL/reservations" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "customer_phone": "300 555 9876",
    "name": "Luis",
    "party_size": 4,
    "starts_at": "2026-11-09T19:00:00-05:00",
    "notes": "Cumpleaños",
    "source": "phone"
  }'
```

### Enter a Booking Without a Phone

```bash
curl -X POST "$BASE_URL/reservations" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "Laura", "party_size": 2, "starts_at": "2026-12-07T20:00:00-05:00", "source": "staff"}'
# 201 {..."contact_phone":null,..."status":"confirmed"...}
```

### Request a Table for a WhatsApp User Who Hides Their Number

```bash
curl -X POST "$BASE_URL/reservations" \
  -H "Authorization: Bearer $AGENT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"customer_identity": {"channel": "whatsapp", "id": "CO.1708865504238704"}, "name": "Ana", "party_size": 2,
       "starts_at": "2026-12-07T20:00:00-05:00", "source": "agent", "origin": {"channel_id": "ch_1"}}'
# 201 {..."contact_phone":null...}
# List: ?identity_channel=whatsapp&identity_id=CO.1708865504238704&from=...; cancel: {"customer_identity": {"channel": "whatsapp", "id": "..."}}
# Neither customer_phone nor customer_identity: 400 {..."field":"customer_phone"}
# An instagram identity books too: 201 {..."source":"agent","origin":{"channel":"instagram"...}}
```

### Request a Table as the Agent (confirmed or requested, as the policy decides)

```bash
curl -X POST "$BASE_URL/reservations" \
  -H "Authorization: Bearer $AGENT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "customer_phone": "+573005551234",
    "name": "Ana",
    "party_size": 6,
    "starts_at": "2026-11-09T20:00:00-05:00",
    "source": "agent",
    "origin": {
      "channel_id": "ch_1",
      "conversation_id": "conv_9",
      "attribution": {"source": "meta_ctwa", "ad_id": "120210000000001", "clicked_at": "2026-11-08T14:00:00Z"}
    }
  }'
# Policy off: 201 {..."status":"requested","pending_reason":"disabled"...}
# Policy on with the defaults, 6 people tomorrow evening and room that day: 201 {..."status":"confirmed"...}
```

### Tonight's List (in time order, every status)

```bash
curl -X GET "$BASE_URL/reservations?date=2026-11-09" \
  -H "Authorization: Bearer $TOKEN"
```

### Only the Requests Waiting for an Answer

```bash
curl -X GET "$BASE_URL/reservations?date=2026-11-09&status=requested" \
  -H "Authorization: Bearer $TOKEN"
```

### Every Request Still Waiting, Whatever Its Day

```bash
curl -X GET "$BASE_URL/reservations?status=requested&from=2026-11-09T00:00:00-05:00" \
  -H "Authorization: Bearer $TOKEN"
```

### A Guest's Reservations From Yesterday On

```bash
curl -X GET "$BASE_URL/reservations?phone=%2B573005551234&from=2026-11-07T20:00:00-05:00" \
  -H "Authorization: Bearer $TOKEN"
```

### Get a Reservation

```bash
curl -X GET "$BASE_URL/reservations/$RESERVATION_ID" \
  -H "Authorization: Bearer $TOKEN"
```

### Confirm a Request

```bash
curl -X POST "$BASE_URL/reservations/$RESERVATION_ID/confirm" \
  -H "Authorization: Bearer $TOKEN"
```

Confirming it again is refused:

```bash
# 409 {"error":"a confirmed reservation cannot become confirmed","code":"INVALID_RESERVATION_TRANSITION","from":"confirmed","to":"confirmed"}
```

### Decline a Request

```bash
curl -X POST "$BASE_URL/reservations/$RESERVATION_ID/decline" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"reason":"Fully booked"}'
```

### Cancel as Staff

```bash
curl -X POST "$BASE_URL/reservations/$RESERVATION_ID/cancel" \
  -H "Authorization: Bearer $TOKEN"
```

### Cancel for the Guest (agent; another guest's id answers 404)

```bash
curl -X POST "$BASE_URL/reservations/$RESERVATION_ID/cancel" \
  -H "Authorization: Bearer $AGENT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"customer_phone":"+573005551234"}'
```

### Mark a Guest as Arrived (from 60 minutes before the reservation, or to correct a no-show)

```bash
curl -X POST "$BASE_URL/reservations/$RESERVATION_ID/visited" \
  -H "Authorization: Bearer $TOKEN"
```

### Mark a No-show (a confirmed one, an unanswered request once its time came, or to correct a mistaken visit)

```bash
curl -X POST "$BASE_URL/reservations/$RESERVATION_ID/no-show" \
  -H "Authorization: Bearer $TOKEN"
```

### Follow Reservation Changes Live (SSE)

```bash
curl -N "$BASE_URL/sse/reservations" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Accept: text/event-stream"
```

### Search Contacts

```bash
curl -X GET "$BASE_URL/contacts?search=ana&limit=20" \
  -H "Authorization: Bearer $TOKEN"
```

### A Contact's History (reservations)

```bash
curl -X GET "$BASE_URL/contacts/$CONTACT_ID" \
  -H "Authorization: Bearer $TOKEN"
```

---

## Platform Organizations (cloud only, admin API key)

See `docs/api/organizations.md`. New organizations can't be used until tenancy steps 2–4 land.

### Create an Organization (with e-invoicing prefixes)

```bash
curl -X POST "$BASE_URL/platform/organizations" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "El Muelle S.A.S",
    "slug": "el-muelle",
    "display_name": "El Muelle",
    "primary_color": "#0E7C86",
    "einvoicing": { "invoice_prefix": "MUE", "support_document_prefix": "DSM" }
  }'
```

### List Organizations

```bash
curl -X GET "$BASE_URL/platform/organizations" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

### Get an Organization

```bash
curl -X GET "$BASE_URL/platform/organizations/ORG_ID" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

### Update Settings (only the fields sent change; "" clears an optional field)

```bash
curl -X PATCH "$BASE_URL/platform/organizations/ORG_ID" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "ticket_footer": "¡Gracias por su visita!", "logo_url": "" }'
```

### Suspend an Organization (there is no delete)

```bash
curl -X PATCH "$BASE_URL/platform/organizations/ORG_ID" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "status": "suspended" }'
```

### Replace the E-Invoicing Prefixes (only for a new DIAN resolution)

```bash
curl -X PUT "$BASE_URL/platform/organizations/ORG_ID/einvoicing" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "invoice_prefix": "MUE", "support_document_prefix": "DSM" }'
```

### Set the Credit-Note, Debit-Note Prefixes and the Debit-Note Range Key

The PUT replaces the whole set: send every field you want to keep. The note fields are optional and empty by default; see [invoice notes](../api/invoice-notes.md).

```bash
curl -X PUT "$BASE_URL/platform/organizations/ORG_ID/einvoicing" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "invoice_prefix": "MUE",
    "support_document_prefix": "DSM",
    "credit_note_prefix": "NCM",
    "debit_note_prefix": "NDM",
    "debit_note_range_key": "RANGE-KEY-FROM-LAFACTURA"
  }'
```

---

## Organization API Keys (cloud only, admin API key)

See `docs/api/api-keys.md`. A key can be issued only for a user whose only role is `agent`; the plaintext is returned once.

### Issue a Key for the Agent User

```bash
curl -X POST "$BASE_URL/platform/organizations/ORG_ID/api-keys" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "user_id": "AGENT_USER_ID", "name": "whatsapp-agent" }'

# Keep the "key" field of the response, e.g.:
export ORG_API_KEY="lgk_..."
```

### List the Organization's Keys

```bash
curl -X GET "$BASE_URL/platform/organizations/ORG_ID/api-keys" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

### Use a Key (acts as the agent user in its organization)

```bash
curl -X GET "$BASE_URL/products?product_type=SELLABLE,COMPOSITE,BOTH" \
  -H "Authorization: Bearer $ORG_API_KEY"
```

### Revoke a Key (permanent; the next request with it gets 401)

```bash
curl -i -X DELETE "$BASE_URL/platform/organizations/ORG_ID/api-keys/KEY_ID" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

### The Organization's Admin Manages Its Own Keys (sign-in token)

`$TOKEN` is an admin's sign-in token; other roles get `403`. Each key gets its own hidden agent user, which revoking deactivates.

```bash
# Issue: only a name; keep the "key" field of the 201 response
curl -X POST "$BASE_URL/organization/api-keys" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "name": "console-local" }'

# List (newest first, revoked and operator-issued keys included)
curl -X GET "$BASE_URL/organization/api-keys" -H "Authorization: Bearer $TOKEN"

# Revoke (204; 404 for another organization's key)
curl -i -X DELETE "$BASE_URL/organization/api-keys/KEY_ID" -H "Authorization: Bearer $TOKEN"
```

---

## Financial Summary

### Get Financial Summary for a Date Range

```bash
curl -X GET "$BASE_URL/financial/summary?start_date=2024-01-01T00:00:00Z&end_date=2024-12-31T23:59:59Z" \
  -H "Authorization: Bearer $TOKEN"
```

### Get Financial Summary for Current Month

```bash
curl -X GET "$BASE_URL/financial/summary?start_date=2024-06-01T00:00:00Z&end_date=2024-06-30T23:59:59Z" \
  -H "Authorization: Bearer $TOKEN"
```

---

## Invoices

### Create Electronic Invoice (anonymous, cash)

```bash
curl -X POST "$BASE_URL/invoices" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "payment_code": "cash",
    "items": [
      { "product_id": "PRODUCT_ID_1", "quantity": 2 },
      { "product_id": "PRODUCT_ID_2", "quantity": 1 }
    ]
  }'
```

### Create Electronic Invoice (identified customer, credit card)

```bash
curl -X POST "$BASE_URL/invoices" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "payment_code": "credit_card",
    "customer": {
      "id": "1234567890",
      "document_type": "CC",
      "name": "Juan García",
      "email": "juan.garcia@email.com"
    },
    "items": [
      { "product_id": "PRODUCT_ID_1", "quantity": 1 }
    ]
  }'
```

### List Invoices (paginated)

```bash
curl -X GET "$BASE_URL/invoices?page=1&page_size=20" \
  -H "Authorization: Bearer $TOKEN"
```

### List Invoices by Date Range

```bash
curl -X GET "$BASE_URL/invoices?created_at_start=2024-01-01T00:00:00Z&created_at_end=2024-01-31T23:59:59Z" \
  -H "Authorization: Bearer $TOKEN"
```

### List Invoices by Customer Identification

```bash
curl -X GET "$BASE_URL/invoices?national_identification=1234567890" \
  -H "Authorization: Bearer $TOKEN"
```

### Export Invoices CSV (all)

```bash
curl -X GET "$BASE_URL/invoices/export" \
  -H "Authorization: Bearer $TOKEN" \
  -o facturas.csv
```

### Export Invoices CSV (filtered by date range)

```bash
curl -X GET "$BASE_URL/invoices/export?created_at_start=2024-01-01T00:00:00Z&created_at_end=2024-12-31T23:59:59Z" \
  -H "Authorization: Bearer $TOKEN" \
  -o facturas_2024.csv
```

---

## Support Documents (cloud only)

See [support documents](../api/support-documents.md).

### Previous Providers, Most Recently Used First

```bash
curl -X GET "$BASE_URL/support-documents/providers" -H "Authorization: Bearer $ADMIN_TOKEN"
```

## Invoice Notes (cloud only)

Credit notes, debit notes and voids on an accepted electronic invoice. `id` is a UUID the client generates once per note; repeating a request with the same `id` returns the stored note. See [invoice notes](../api/invoice-notes.md).

### The Invoice's Credit Position and Lines

```bash
curl -X GET "$BASE_URL/invoice-notes/invoices/BILL_ID" -H "Authorization: Bearer $TOKEN"
```

### Create a Credit Note (return 1 unit of invoice line 0, plus a free-form line)

```bash
curl -X POST "$BASE_URL/invoice-notes" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "id": "0190a000-0000-7000-8000-0000000000e1",
    "bill_id": "BILL_ID",
    "kind": "credit",
    "discrepancy_code": 1,
    "reason": "Devolución de un plato",
    "lines": [
      { "source_line": 0, "quantity": 1 },
      { "description": "Ajuste", "code": "AJUSTE", "quantity": 1, "unit_price_with_taxes": "5000.00", "vat_rate": "0", "ico_rate": "0.08" }
    ]
  }'
```

### Create a Debit Note

```bash
curl -X POST "$BASE_URL/invoice-notes" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "id": "0190a000-0000-7000-8000-0000000000e3",
    "bill_id": "BILL_ID",
    "kind": "debit",
    "discrepancy_code": 1,
    "reason": "Intereses de mora",
    "lines": [
      { "description": "Intereses", "quantity": 1, "unit_price_with_taxes": "10800", "vat_rate": "0", "ico_rate": "0.08" }
    ]
  }'
```

### Void an Invoice

```bash
curl -X POST "$BASE_URL/invoice-notes/void" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "id": "0190a000-0000-7000-8000-0000000000e2", "bill_id": "BILL_ID", "reason": "Factura emitida por error" }'
```

### List the Notes (all, or one invoice's)

```bash
curl -X GET "$BASE_URL/invoice-notes?page=1&page_size=20" -H "Authorization: Bearer $TOKEN"
curl -X GET "$BASE_URL/invoice-notes?bill_id=BILL_ID" -H "Authorization: Bearer $TOKEN"
```

---

## Purchase Entries with Date Filtering

### List Purchase Entries by Date Range

```bash
curl -X GET "$BASE_URL/purchase-entries?start_date=2024-01-01T00:00:00Z&end_date=2024-12-31T23:59:59Z" \
  -H "Authorization: Bearer $TOKEN"
```

### List Purchase Entries by Supplier and Date Range

```bash
curl -X GET "$BASE_URL/purchase-entries?supplier_id=SUPPLIER_ID&start_date=2024-01-01T00:00:00Z&end_date=2024-06-30T23:59:59Z" \
  -H "Authorization: Bearer $TOKEN"
```

### Export Purchase Entries CSV (all)

```bash
curl -X GET "$BASE_URL/purchase-entries/export" \
  -H "Authorization: Bearer $TOKEN" \
  -o entradas_compra.csv
```

### Export Purchase Entries CSV (filtered by date range)

```bash
curl -X GET "$BASE_URL/purchase-entries/export?start_date=2024-01-01T00:00:00Z&end_date=2024-12-31T23:59:59Z" \
  -H "Authorization: Bearer $TOKEN" \
  -o entradas_compra_2024.csv
```

### Export Purchase Entries CSV (filtered by supplier)

```bash
curl -X GET "$BASE_URL/purchase-entries/export?supplier_id=SUPPLIER_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -o entradas_proveedor.csv
```

---

## Tips

### Pretty Print JSON

Add `| jq` to any command to format the JSON output:

```bash
curl -X GET "$BASE_URL/suppliers" \
  -H "Authorization: Bearer $TOKEN" | jq
```

### Get Only HTTP Status Code

```bash
curl -s -o /dev/null -w "%{http_code}" -X GET "$BASE_URL/suppliers" \
  -H "Authorization: Bearer $TOKEN"
```

---

## Device (Ticket Printing)

> Edge binary only. See `docs/api/device.md`.

### Print a ticket for an open bill

```bash
curl -X POST "$BASE_URL/device/print" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "open_bill_id": "550e8400-e29b-41d4-a716-446655440099",
    "copies": 1
  }'
```

### Print two copies

```bash
curl -X POST "$BASE_URL/device/print" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "open_bill_id": "550e8400-e29b-41d4-a716-446655440099", "copies": 2 }'
```

---

## Edge Box Enrollment

> Cloud binary only. See `docs/api/edge-enrollment.md`. Needs an admin's token.

```bash
curl -X POST "$BASE_URL/edge/enroll" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "Caja principal"}'
```

The `201` body carries `node_id`, `organization_id`, `organization_name`, the one-time `node_key` and `cloud_sync_url`.

Replace the active box (revokes it):

```bash
curl -X POST "$BASE_URL/edge/enroll" \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "PC nuevo", "replace": true}'
```

### See a box's refusal and its Retry-After

A box of a suspended organization pulling with its own key:

```bash
curl -s -i "$BASE_URL/sync/pull" \
  -H "X-Node-ID: $NODE_ID" \
  -H "X-Node-Key: $NODE_SYNC_KEY"
```

```
HTTP/1.1 403 Forbidden
Retry-After: 21600

{"code":"organization_suspended","error":"organization suspended"}
```

`Retry-After` is `NODE_REFUSAL_RETRY_AFTER` in seconds; the box stays quiet that long.

---

## Telemetry Ingest

> Cloud binary only, and only when `TELEMETRY_FORWARD_URL` points at the
> cloud Alloy sidecar. See `docs/api/telemetry.md`. The real client is the edge Alloy
> sidecar — these examples are for smoke-testing the route.

Set the box's own key (returned once by `POST /api/edge/enroll`) and its node id:

```bash
export NODE_SYNC_KEY="lgn_your_box_key"
export NODE_ID="your_node_id"
```

### Relay an OTLP logs export

The body is raw OTLP protobuf, so send it from a file rather than inline. `export.pb` is a
serialized `ExportLogsServiceRequest` (e.g. captured from Alloy, or produced by
`telemetrygen`).

```bash
curl -X POST "$BASE_URL/telemetry/v1/logs" \
  -H "X-Node-ID: $NODE_ID" \
  -H "X-Node-Key: $NODE_SYNC_KEY" \
  -H "Content-Type: application/x-protobuf" \
  --data-binary @export.pb
```

### Relay a gzipped traces export (what Alloy sends)

```bash
gzip -c export.pb | curl -X POST "$BASE_URL/telemetry/v1/traces" \
  -H "X-Node-ID: $NODE_ID" \
  -H "X-Node-Key: $NODE_SYNC_KEY" \
  -H "Content-Type: application/x-protobuf" \
  -H "Content-Encoding: gzip" \
  --data-binary @-
```

### Relay a metrics export

```bash
curl -X POST "$BASE_URL/telemetry/v1/metrics" \
  -H "X-Node-ID: $NODE_ID" \
  -H "X-Node-Key: $NODE_SYNC_KEY" \
  -H "Content-Type: application/x-protobuf" \
  --data-binary @export.pb
```

### Check auth is rejecting a bad node key (expects 429 with Retry-After)

Telemetry refusals are `429`, so Alloy waits out `Retry-After` instead of retrying at once.

```bash
export BAD_NODE_KEY="not-the-real-key"

curl -s -i -X POST "$BASE_URL/telemetry/v1/logs" \
  -H "X-Node-ID: $NODE_ID" \
  -H "X-Node-Key: $BAD_NODE_KEY" \
  -H "Content-Type: application/x-protobuf" \
  --data-binary @export.pb
```

```
HTTP/1.1 429 Too Many Requests
Retry-After: 21600

{"error":"invalid node credentials"}
```

---

## Stock

On-hand is **cloud-owned**. Reads answer on both nodes; every write answers only on the
cloud and returns `404` on an edge node. Point `$BASE_URL` at the cloud for this section.
See `docs/api/stock.md`.

### List stock

```bash
curl -s "$BASE_URL/stock" \
  -H "Authorization: Bearer $TOKEN"
```

### Check how current the cloud's view of the restaurant is

Read this **before** offering a batch count: sales the restaurant has not replicated yet are
missing from the cloud's number and would be subtracted twice by a count taken now.

```bash
curl -s "$BASE_URL/stock/sync-freshness" \
  -H "Authorization: Bearer $TOKEN"
```

```json
{ "last_movement_applied_at": "2026-09-22T18:08:00.048818Z", "staleness_seconds": 154 }
```

Nulls mean *unknown* (the restaurant has never pushed a movement), not "nothing outstanding".

### Create a stock row

```bash
curl -X POST "$BASE_URL/stock" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "product_id": "0192f3a1-4c5e-7b2a-9d8e-1f2a3b4c5d6e",
    "amount": 100
  }'
```

### Adjust on-hand by a signed change

```bash
curl -X PUT "$BASE_URL/stock/0192f3a1-4c5e-7b2a-9d8e-1f2a3b4c5d6e/add-or-decrease" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "change": -15 }'
```

### Record a batch count

The counted amount is converted to a change against the cloud's current on-hand — a count of
`20` against `30` records `-10`, so a sale replicated afterwards still takes effect on top.

```bash
curl -X POST "$BASE_URL/stock/bulk" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "items": [
      { "product_id": "0192f3a1-4c5e-7b2a-9d8e-1f2a3b4c5d6e", "amount": 20 },
      { "product_id": "0192f3a1-4c5e-7b2a-9d8e-1f2a3b4c5d6f", "amount": 8 }
    ]
  }'
```

### Delete a stock row

```bash
curl -X DELETE "$BASE_URL/stock/0192f3a1-4c5e-7b2a-9d8e-1f2a3b4c5d6e" \
  -H "Authorization: Bearer $TOKEN"
```

### Confirm the writes are absent on an edge node (expects 404)

```bash
export EDGE_URL="http://localhost:8082/api"

curl -s -o /dev/null -w "%{http_code}\n" -X POST "$EDGE_URL/stock" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "product_id": "0192f3a1-4c5e-7b2a-9d8e-1f2a3b4c5d6e", "amount": 1 }'
```

### Write opening balances (cutover only, admin key)

Makes every product's amount equal the sum of its movements. Safe to re-run — the second
call reports `"written_balances": 0`. See `docs/playbooks/STOCK_CUTOVER_RUNBOOK.md`.

```bash
curl -X POST "$BASE_URL/stock/opening-balances" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "organization": "laguna-escondida" }'
```

---

## Notification Channels (cloud only)

Needs `NOTIFICATION_SECRETS_KEY` on the cloud; without it every call returns `503 NOTIFICATIONS_DISABLED`.

### Create a Discord channel

```bash
curl -X POST "$BASE_URL/notification-channels" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Domicilios",
    "type": "discord",
    "settings": { "webhook_url": "https://discord.com/api/webhooks/123/abcd1234" }
  }'
```

### List, rename and delete channels

```bash
curl "$BASE_URL/notification-channels" -H "Authorization: Bearer $TOKEN"

curl -X PUT "$BASE_URL/notification-channels/$CHANNEL_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "name": "Cocina" }'

curl -X DELETE "$BASE_URL/notification-channels/$CHANNEL_ID" -H "Authorization: Bearer $TOKEN"
```

### Send a test message (204, or 502 with destination_status)

```bash
curl -i -X POST "$BASE_URL/notification-channels/$CHANNEL_ID/test" \
  -H "Authorization: Bearer $TOKEN"
```

### Notify on paid delivery orders

```bash
curl -X POST "$BASE_URL/notification-rules" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "channel_id": "'"$CHANNEL_ID"'",
    "event": "order.paid",
    "conditions": { "order_types": ["delivery"] }
  }'
```

### List, disable and delete rules

```bash
curl "$BASE_URL/notification-rules?channel_id=$CHANNEL_ID" -H "Authorization: Bearer $TOKEN"

curl -X PUT "$BASE_URL/notification-rules/$RULE_ID" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "enabled": false }'

curl -X DELETE "$BASE_URL/notification-rules/$RULE_ID" -H "Authorization: Bearer $TOKEN"
```

---

## Edge Update (edge node, admin)

### Get update state

```bash
export EDGE_URL="http://localhost:8082/api"

curl "$EDGE_URL/edge/update" \
  -H "Authorization: Bearer $TOKEN"
```

### Request the staged update

```bash
curl -X POST "$EDGE_URL/edge/update" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "version": "v1.0.1" }'
```

---

## Edge Downloads (cloud only)

See `docs/api/edge-downloads.md`. Public, no credential.

### Get the Current Installer's Address

```bash
# 302 with the installer's address in Location; 503 {"error":"installer_unavailable"} when there is none
curl -sS -o /dev/null -D - "$BASE_URL/public/edge/installer"
```

### Download the Installer

```bash
curl -fL -O -J "$BASE_URL/public/edge/installer"
```

---

## Leads (cloud only)

See `docs/api/leads.md`. The public form posts without a credential; the platform routes need the admin API key.

### Submit a Lead (public, no credential)

```bash
curl -X POST "$BASE_URL/public/leads" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Ana Ruiz",
    "restaurant_name": "El Fogón",
    "phone": "300 123 4567",
    "consent": true,
    "utm_source": "facebook",
    "utm_campaign": "lanzamiento",
    "fbclid": "IwAR0abc"
  }'
```

### List Leads (optionally by status)

```bash
curl -X GET "$BASE_URL/platform/leads?status=new&page=1&page_size=20" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

### Get a Lead

```bash
curl -X GET "$BASE_URL/platform/leads/LEAD_ID" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

### Follow a Lead Up (only status and notes change)

```bash
curl -X PATCH "$BASE_URL/platform/leads/LEAD_ID" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "status": "contacted", "notes": "Demo el jueves" }'
```

### Delete a Lead

```bash
curl -X DELETE "$BASE_URL/platform/leads/LEAD_ID" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

---

## Payment Links and the Wompi Webhook (cloud only)

First give the organization its Wompi keys (see `docs/api/organization-integrations.md`). The cloud needs `INTEGRATION_SECRETS_KEY`; against `https://sandbox.wompi.co/v1` only `test` keys are accepted.

```bash
curl -X PUT "$BASE_URL/platform/organizations/ORG_ID/integrations/wompi" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "private_key": "prv_test_your_private_key", "events_secret": "test_events_your_secret" }'

# Read it back: hints and the webhook path, never the secrets
curl -X GET "$BASE_URL/platform/organizations/ORG_ID/integrations" \
  -H "X-API-Key: $ADMIN_API_KEY"

# Turn Wompi off for the organization (its agent orders are refused from then on)
curl -X DELETE "$BASE_URL/platform/organizations/ORG_ID/integrations/wompi" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

The organization's admin can do the same for their own organization with a sign-in token (`integrations:read` / `integrations:manage`, admin only):

```bash
curl -X PUT "$BASE_URL/organization/integrations/wompi" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "private_key": "prv_test_your_private_key", "events_secret": "test_events_your_secret" }'

curl -X GET "$BASE_URL/organization/integrations" \
  -H "Authorization: Bearer $TOKEN"
```

An agent order comes back with `payment_url` (see [Orders → Payment links](../api/orders.md#payment-links-agent-orders)). To play Wompi locally, sign a `transaction.updated` for that link with the events secret you put above and post it. `LINK_ID` is the part of `payment_url` after `/l/`, and `AMOUNT_IN_CENTS` the order's total × 100.

```bash
export ORG_ID="bb0cad3e-be13-4bad-9a37-bba9525bfece"
export EVENTS_SECRET="test_events_your_secret"
export LINK_ID="3Z0Cfi"
export AMOUNT_IN_CENTS=4500000
export TX_ID="local-$(date +%s)"
export TS=$(date +%s)
CHECKSUM=$(printf '%s%s%s%s%s' "$TX_ID" "APPROVED" "$AMOUNT_IN_CENTS" "$TS" "$EVENTS_SECRET" | shasum -a 256 | cut -d' ' -f1)

curl -s -X POST "$BASE_URL/webhooks/wompi/$ORG_ID" \
  -H "Content-Type: application/json" \
  -d '{
    "event": "transaction.updated",
    "data": {"transaction": {"id": "'"$TX_ID"'", "amount_in_cents": '"$AMOUNT_IN_CENTS"', "currency": "COP",
      "payment_method_type": "CARD", "status": "APPROVED", "payment_link_id": "'"$LINK_ID"'"}},
    "environment": "test",
    "signature": {"properties": ["transaction.id", "transaction.status", "transaction.amount_in_cents"], "checksum": "'"$CHECKSUM"'"},
    "timestamp": '"$TS"'
  }'
# {"status":"ok"} — the order is paid and released to the kitchen. A wrong checksum is 401.
```

## Payment Strategies (cloud only)

How WhatsApp orders are paid: `manual` (staff confirm a transfer) or `wompi` (see [Payment settings](../api/payment-settings.md)). Admin only.

```bash
curl -X PUT "$BASE_URL/organization/payment-settings" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "strategy": "manual", "manual_instructions": "Llave Bre-B 3001234567, a nombre de Laguna Escondida SAS", "manual_window_minutes": 60 }'

curl -X GET "$BASE_URL/organization/payment-settings" \
  -H "Authorization: Bearer $TOKEN"
```

Staff check a manual order's transfer, then pay it (`orders:pay`):

```bash
curl -X PUT "$BASE_URL/orders/ORDER_ID/payment-review" -H "Authorization: Bearer $TOKEN"
curl -X DELETE "$BASE_URL/orders/ORDER_ID/payment-review" -H "Authorization: Bearer $TOKEN"
```

The two extra Wompi keys the Bancolombia QR needs go with the integration (optional):

```bash
curl -X PUT "$BASE_URL/organization/integrations/wompi" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "private_key": "prv_test_...", "events_secret": "test_events_...", "public_key": "pub_test_...", "integrity_secret": "test_integrity_..." }'
```

A wompi agent order with a QR is created with the customer's acceptance of Wompi's terms; the response carries `payment_qr_url`, a public image (no credentials) that WhatsApp can fetch:

```bash
curl -X POST "$BASE_URL/orders" \
  -H "Authorization: Bearer $AGENT_KEY" -H "Content-Type: application/json" \
  -d '{ "open_bill_id": "'"$(uuidgen)"'", "temporal_identifier": "'"$(uuidgen)"'", "order_type": "takeaway", "customer_phone": "3005551234",
        "payment_terms_accepted": true,
        "products": [{ "open_bill_product_id": "'"$(uuidgen)"'", "product_id": "PRODUCT_ID", "quantity": 1 }] }'
# {..., "payment_url": "https://checkout.wompi.co/l/3Z0Cfi", "payment_qr_url": "https://api.example.com/api/payments/qr/<token>"}

curl -o qr.png "https://api.example.com/api/payments/qr/<token>"   # 200 image/png; 404 once the order is paid, changed or voided
```

## Marketing-App Signing Secret (cloud only)

Each organization's marketing events are signed with its `marketing_app` integration (see `docs/api/organization-integrations.md` and `docs/api/marketing-events.md`). The cloud needs `INTEGRATION_SECRETS_KEY`.

```bash
# Move an existing secret over (at least 32 characters, no whitespace); marketing-app keeps working unchanged
curl -X PUT "$BASE_URL/platform/organizations/ORG_ID/integrations/marketing_app" \
  -H "X-API-Key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{ "signing_secret": "the-secret-marketing-app-already-holds-for-laguna" }'

# Or generate a new one: the response is the only time it is returned. Paste it on every channel in marketing-app.
curl -X POST "$BASE_URL/platform/organizations/ORG_ID/integrations/marketing_app/secret" \
  -H "X-API-Key: $ADMIN_API_KEY"

# Read it back: the hint, never the secret
curl -X GET "$BASE_URL/platform/organizations/ORG_ID/integrations/marketing_app" \
  -H "X-API-Key: $ADMIN_API_KEY"

# Stop recording events for the organization
curl -X DELETE "$BASE_URL/platform/organizations/ORG_ID/integrations/marketing_app" \
  -H "X-API-Key: $ADMIN_API_KEY"
```

The organization's admin can generate (or rotate) its own with a sign-in token (`integrations:manage`):

```bash
curl -X POST "$BASE_URL/organization/integrations/marketing_app/secret" \
  -H "Authorization: Bearer $TOKEN"
```

To check what marketing-app receives, recompute the signature over the exact body it got with the secret, and compare it with `X-Signature-256`; `X-Channel-Id` equals the body's `channel_id`:

```bash
printf '%s' "$RAW_BODY" | openssl dgst -sha256 -hmac "$SIGNING_SECRET" | sed 's/^.* /sha256=/'
```

## Deliveries (cloud only)

See `docs/api/deliveries.md`. `$TOKEN` is a manager's sign-in token; `$COURIER_TOKEN` a courier's.

```bash
# Dashboard: everything not delivered, plus today's deliveries; filter by status or type
curl -X GET "$BASE_URL/deliveries/orders" -H "Authorization: Bearer $TOKEN"
curl -X GET "$BASE_URL/deliveries/orders?status=out_for_delivery&order_type=delivery" -H "Authorization: Bearer $TOKEN"

# Couriers to assign, and an order's history
curl -X GET "$BASE_URL/deliveries/couriers" -H "Authorization: Bearer $TOKEN"
curl -X GET "$BASE_URL/deliveries/orders/ORDER_ID/history" -H "Authorization: Bearer $TOKEN"

# Dispatch to a courier user, or to a third party by name
curl -X POST "$BASE_URL/deliveries/orders/ORDER_ID/dispatch" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{ "courier_user_id": "COURIER_USER_ID" }'
curl -X POST "$BASE_URL/deliveries/orders/ORDER_ID/dispatch" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{ "courier_name": "Mensajeros Ya" }'

# A takeaway picked up, or a delivery handed over
curl -X POST "$BASE_URL/deliveries/orders/ORDER_ID/deliver" -H "Authorization: Bearer $TOKEN"

# The courier: what to claim and what they carry; claim (no body = themselves); report
curl -X GET "$BASE_URL/deliveries/mine" -H "Authorization: Bearer $COURIER_TOKEN"
curl -X POST "$BASE_URL/deliveries/orders/ORDER_ID/dispatch" -H "Authorization: Bearer $COURIER_TOKEN"
curl -X POST "$BASE_URL/deliveries/orders/ORDER_ID/fail" \
  -H "Authorization: Bearer $COURIER_TOKEN" -H "Content-Type: application/json" \
  -d '{ "reason": "customer_unreachable", "note": "portería no deja subir, no contesta" }'
```
