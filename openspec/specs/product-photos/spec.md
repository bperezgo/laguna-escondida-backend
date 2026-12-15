# product-photos Specification

## Purpose

A product's single photo: how staff upload and remove it, the copies the backend keeps, how the cloud and the edge box serve it, how it reaches edge boxes, and where the waiter's order screen shows it.

## Requirements

### Requirement: Staff upload one photo per product in the cloud

The cloud SHALL accept a photo for a live product of the caller's organization from a caller with the product-update permission, as a multipart field `photo`. A new upload SHALL replace the product's previous photo. The response SHALL be the product, with `photo_key` set. Edge boxes SHALL NOT accept photo uploads.

#### Scenario: Staff add a photo

- **WHEN** an admin uploads a 2 MB JPEG for the product "Bandeja paisa"
- **THEN** the response is 200 with the product, its `photo_key` is set, and `GET /api/products/:id` returns the same `photo_key`

#### Scenario: A new photo replaces the old one

- **WHEN** an admin uploads a different JPEG for a product that already has a photo
- **THEN** the product's `photo_key` changes to the new photo's key

#### Scenario: The agent role cannot upload

- **WHEN** a caller whose only role is the agent uploads a photo for a product
- **THEN** the response is 403 and the product's `photo_key` is unchanged

#### Scenario: Another organization's product

- **WHEN** an admin of organization A uploads a photo for a product of organization B
- **THEN** the response is 404 `Product not found` and organization B's product is unchanged

#### Scenario: A deleted product

- **WHEN** an admin uploads a photo for a soft-deleted product
- **THEN** the response is 404 `Product not found`

#### Scenario: Unauthenticated upload

- **WHEN** a request without a valid session uploads a photo
- **THEN** the response is 401 and nothing is stored

### Requirement: Only JPEG or PNG photos within limits are accepted

The backend SHALL decide a photo's type from its bytes, never from the file name or declared content type, and SHALL accept only JPEG and PNG. It SHALL refuse a file over 5 MB (5,242,880 bytes), a picture over 8000 pixels on a side or over 40 megapixels, and a file it cannot decode, storing nothing and leaving the product unchanged in every case.

#### Scenario: Too large a file

- **WHEN** an admin uploads a 6 MB JPEG
- **THEN** the response is 413 with code `PHOTO_TOO_LARGE`

#### Scenario: A PDF renamed to .jpg

- **WHEN** an admin uploads a PDF named `plato.jpg` with content type `image/jpeg`
- **THEN** the response is 415 with code `PHOTO_UNSUPPORTED_TYPE`

#### Scenario: A HEIC photo from a phone

- **WHEN** an admin uploads a HEIC file
- **THEN** the response is 415 with code `PHOTO_UNSUPPORTED_TYPE`

#### Scenario: A truncated JPEG

- **WHEN** an admin uploads a file that starts like a JPEG but cannot be decoded
- **THEN** the response is 422 with code `PHOTO_UNREADABLE`

#### Scenario: An oversized picture in a small file

- **WHEN** an admin uploads a 300 KB PNG whose header declares 20000 x 20000 pixels
- **THEN** the response is 422 with code `PHOTO_DIMENSIONS_TOO_LARGE`, and the picture is never decoded in full

#### Scenario: No file

- **WHEN** an admin sends the upload with no `photo` field
- **THEN** the response is 400 and the product is unchanged

### Requirement: The backend keeps two resized JPEG copies

For each accepted photo the backend SHALL store a `display` copy that fits within 1080 x 1080 pixels and a `thumb` copy that fits within 480 x 480 pixels, both JPEG. It SHALL keep the aspect ratio, never enlarge, apply the camera's orientation, put transparent areas on white, and carry no metadata from the original. `photo_key` SHALL be the lowercase hex SHA-256 of the uploaded bytes.

#### Scenario: A large phone photo

- **WHEN** an admin uploads a 4032 x 3024 JPEG
- **THEN** the `display` copy is 1080 x 810 and the `thumb` copy is 480 x 360

#### Scenario: A small photo is not enlarged

- **WHEN** an admin uploads a 400 x 300 PNG
- **THEN** both copies are 400 x 300 JPEGs

#### Scenario: A photo taken in portrait

- **WHEN** an admin uploads a 4032 x 3024 JPEG whose EXIF orientation says to rotate 90 degrees
- **THEN** the `display` copy is 810 x 1080

#### Scenario: Location data is removed

- **WHEN** an admin uploads a JPEG with GPS coordinates in its EXIF data
- **THEN** neither resized copy contains EXIF data

#### Scenario: The same file twice

- **WHEN** an admin uploads the same file for two products
- **THEN** both products have the same `photo_key`

### Requirement: The cloud keeps the original upload and never serves it

For each accepted photo the cloud SHALL also store the uploaded bytes unchanged as the `original`. Edge boxes SHALL NOT receive it, and no endpoint or MCP tool SHALL return it.

#### Scenario: The original is kept but never served

- **WHEN** an admin uploads a 4032 x 3024 JPEG
- **THEN** the cloud stores those exact bytes as the `original`, and no staff, agent or box endpoint returns them

### Requirement: Staff remove a product's photo in the cloud

The cloud SHALL let a caller with the product-update permission remove a live product's photo. The product's `photo_key` SHALL become null. Removing from a product with no photo SHALL succeed and change nothing.

#### Scenario: Staff remove the photo

- **WHEN** an admin removes the photo of a product that has one
- **THEN** the response is 204 and the product's `photo_key` is null

#### Scenario: The agent role cannot remove

- **WHEN** a caller whose only role is the agent removes a product's photo
- **THEN** the response is 403 and the product's `photo_key` is unchanged

### Requirement: Product reads report the photo key

`GET /api/products` and `GET /api/products/:id` SHALL include `photo_key` on every product, null when the product has no photo. Changing other product fields SHALL NOT change `photo_key`.

#### Scenario: A product without a photo

- **WHEN** staff list products and one has never had a photo
- **THEN** that product has `photo_key: null`

#### Scenario: Editing the price keeps the photo

- **WHEN** an admin updates the price of a product that has a photo
- **THEN** the product's `photo_key` is unchanged

### Requirement: Staff screens load the thumbnail from one URL

`GET /api/products/:id/photo` SHALL require a session with the product-read permission and SHALL answer for a product of the caller's organization only. In the cloud it SHALL redirect to a signed URL of the `thumb` copy that is valid for 15 minutes. On the edge box it SHALL return the `thumb` copy from the box's disk as `image/jpeg`. A product with no photo, or whose thumbnail the box has not downloaded yet, SHALL answer 404.

#### Scenario: The cloud redirects to the thumbnail

- **WHEN** a waiter's browser requests the photo of a product with a photo in the cloud
- **THEN** the response is 302 to a signed https URL of the `thumb` copy that expires in 15 minutes

#### Scenario: The box serves it from disk

- **WHEN** a waiter's browser requests the photo of a product whose thumbnail the box has downloaded
- **THEN** the response is 200 `image/jpeg` with the thumbnail's bytes, and it is served without internet

#### Scenario: Not downloaded yet

- **WHEN** a waiter's browser on the box requests the photo of a product whose thumbnail the box has not downloaded
- **THEN** the response is 404

#### Scenario: No session

- **WHEN** a request without a session asks for a product's photo
- **THEN** the response is 401

#### Scenario: Another organization's product photo

- **WHEN** a waiter of organization A requests the photo of a product of organization B
- **THEN** the response is 404

### Requirement: Edge boxes keep their own copy of each thumbnail

Edge boxes SHALL receive `photo_key` with the product sync pull. The box SHALL download every missing thumbnail of its live products from the cloud with its node key, at most 50 per run, on a schedule separate from the product sync. It SHALL delete thumbnails no live product uses. A failed download SHALL NOT stop product sync and SHALL be retried on the next run.

#### Scenario: A new photo reaches the box

- **WHEN** an admin uploads a photo in the cloud, then the box runs its product sync and its photo download
- **THEN** the box's product has the new `photo_key` and the box serves its thumbnail from disk

#### Scenario: The cloud is unreachable

- **WHEN** the box's photo download runs while the cloud is unreachable
- **THEN** product sync and order taking keep working, thumbnails already on disk keep being served, and the download is retried on the next run

#### Scenario: A removed photo is deleted from the box

- **WHEN** an admin removes a product's photo and no other live product uses that `photo_key`
- **THEN** after the box's next product sync and photo download, the thumbnail file is gone from the box

#### Scenario: An older box ignores the field

- **WHEN** a box released before this change pulls products that have `photo_key`
- **THEN** the pull succeeds and the products sync as before

### Requirement: The cloud gives a box only its own organization's thumbnails

`GET /api/sync/product-photos/:photo_key` SHALL require a valid node id and node key. It SHALL return the `thumb` copy as `image/jpeg` only when a live product of the node's organization has that `photo_key`, and SHALL answer 404 for any other key, including a malformed one.

#### Scenario: The box downloads its thumbnail

- **WHEN** a box of organization A requests a `photo_key` used by one of A's live products
- **THEN** the response is 200 `image/jpeg` with the thumbnail

#### Scenario: Another organization's photo

- **WHEN** a box of organization A requests a `photo_key` used only by organization B's products
- **THEN** the response is 404 and no bytes are returned

#### Scenario: A wrong node key

- **WHEN** a request for a thumbnail carries a wrong node key
- **THEN** the response is 401 and no bytes are returned

#### Scenario: A malformed key

- **WHEN** a box requests `../../other-org/products/x/thumb.jpg` as the photo key
- **THEN** the response is 404 and storage is not read

### Requirement: The waiter's desktop order screen shows the photo

On the create-order and edit-order screens at desktop width, each product card in the left menu panel SHALL show the product's photo above its name when the product has a `photo_key`. A card whose photo fails to load SHALL show no image and keep its text. Phone layouts and the order lines SHALL show no photo.

#### Scenario: A product with a photo on desktop

- **WHEN** a waiter opens the create-order screen at desktop width and "Bandeja paisa" has a photo
- **THEN** its card in the left panel shows the photo above the name and price

#### Scenario: On a phone

- **WHEN** a waiter opens the create-order screen at phone width
- **THEN** no product card shows a photo

#### Scenario: The thumbnail is missing on the box

- **WHEN** the box has not downloaded a product's thumbnail yet
- **THEN** that card shows its category, name and price with no broken image

### Requirement: The product form uploads and removes the photo in the cloud

The cloud product form SHALL let staff choose a JPEG or PNG photo, see the current one, and remove it, and SHALL save the photo after the product itself. It SHALL refuse a file over 5 MB before sending it. The edge box's product form SHALL NOT offer photo controls.

#### Scenario: Choosing a photo on a new product

- **WHEN** staff create a product and choose a photo in the form
- **THEN** the product is created, then its photo is uploaded, and the product list shows its `photo_key`

#### Scenario: A file too large in the form

- **WHEN** staff choose a 7 MB file in the product form
- **THEN** the form shows "La foto supera 5 MB" and sends nothing

#### Scenario: A refused upload after the product saved

- **WHEN** the product saves but the backend refuses the photo with `PHOTO_UNSUPPORTED_TYPE`
- **THEN** the form shows "La foto debe ser JPG o PNG" and the product keeps its saved fields
