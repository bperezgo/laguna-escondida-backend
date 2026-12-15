# organization-sign-in Specification

## Purpose
Lets a person sign in to the organization they belong to without naming it: in the cloud by a globally unique email, which identifies the organization, and on an edge box by username in the box's own organization. Organizations sharing one deployment can reuse the same usernames without being able to sign in to each other.

## Requirements

### Requirement: Every user belongs to exactly one organization

A user SHALL belong to exactly one organization, fixed when the user is created. A username SHALL be unique within its organization; the same username MAY exist in different organizations. After the migration, every existing user SHALL belong to Laguna (`bb0cad3e-be13-4bad-9a37-bba9525bfece`).

#### Scenario: Same username in two organizations

- **WHEN** organization A has a user `cajero1` and a user `cajero1` is created in organization B
- **THEN** the user is created
- **AND** each `cajero1` signs in only on its own organization's edge box, with its own password

#### Scenario: Duplicate username in one organization

- **WHEN** a user `cajero1` is created in an organization that already has a `cajero1`
- **THEN** the request is rejected with `409 Conflict` and nothing is stored

#### Scenario: Existing users after the migration

- **WHEN** the migration has run on a database with existing users
- **THEN** every existing user belongs to Laguna and signs in on Laguna's edge box with their current username and password
- **AND** an existing user with a cloud role signs in to the cloud once an email has been set for them

### Requirement: Users are created in an organization the caller is entitled to

A user created by a signed-in user SHALL belong to the creator's organization, regardless of any organization named in the request. A user created with the admin API key SHALL name its organization by slug; this is possible only in the cloud, because an edge box does not accept the admin API key.

#### Scenario: Manager creates a user

- **WHEN** a signed-in user of organization A with `users:create` creates a user
- **THEN** the new user belongs to organization A

#### Scenario: Bootstrap user without an organization in the cloud

- **WHEN** `POST /api/users` is called with the admin API key in the cloud and the body names no organization
- **THEN** the request is rejected with `400 Bad Request` and nothing is stored

#### Scenario: Bootstrap user for an unknown organization

- **WHEN** `POST /api/users` is called with the admin API key in the cloud naming a slug that does not exist
- **THEN** the request is rejected with `404 Not Found` and nothing is stored

#### Scenario: Admin key on an edge box

- **WHEN** `POST /api/users` is called on an edge box with an admin API key and no user token
- **THEN** no user is created

### Requirement: Users have a globally unique email

A user MAY have an `email`. An email SHALL be unique across all organizations, compared case-insensitively, and SHALL be stored lowercased and trimmed. The email SHALL be set when a user is created or updated in the cloud, SHALL be returned with the user, and SHALL NOT be sent to edge boxes.
- A user holding the admin, accountant, agent or courier role SHALL have an email.
- A manager MAY have none, which makes them a box-only manager, like the box user created at signup.
- A user holding only floor roles (server, cooker) MAY have none.
- A user without an email SHALL NOT sign in to the cloud.

#### Scenario: Create a manager with an email

- **WHEN** `POST /api/admin/users` is called with `email: "Ana@Example.com"` and the manager role
- **THEN** the user is created with `email: "ana@example.com"`

#### Scenario: Cloud role without an email

- **WHEN** a user is created, or updated to hold the admin, accountant, agent or courier role, without an email
- **THEN** the request is rejected with `400 Bad Request` and nothing is stored

#### Scenario: Manager without an email

- **WHEN** a user is created with only the manager role and no email
- **THEN** the user is created
- **AND** it signs in on the organization's box with its username and password
- **AND** it cannot sign in to the cloud

#### Scenario: Floor staff without an email

- **WHEN** a user is created with only the server role and no email
- **THEN** the user is created

#### Scenario: Email taken in another organization

- **WHEN** organization B creates a user with `email: "ana@example.com"` and a user of organization A already has `ANA@example.com`
- **THEN** the request is rejected with `409 Conflict` and nothing is stored

#### Scenario: Email is not synced

- **WHEN** an edge box pulls a user who has an email
- **THEN** the pulled user carries no email

#### Scenario: Courier without an email

- **WHEN** a user is created with only the courier role and no email
- **THEN** the request is rejected with `400 Bad Request` and nothing is stored

### Requirement: Cloud sign-in uses email

In the cloud, `POST /api/auth/signin` SHALL take `email` and `password`. The organization SHALL be the user's own. The organization SHALL be active, or in a trial that has not expired.

#### Scenario: Successful sign-in in the cloud

- **WHEN** `POST /api/auth/signin` is called in the cloud with `{"email": "ana@example.com", "password": "<correct>"}` for a manager of Laguna
- **THEN** the response is `200 OK` with a token for that user in Laguna
- **AND** the response body has the same fields as before this change

#### Scenario: Email in a different case

- **WHEN** the same manager signs in with `"email": "ANA@Example.com "`
- **THEN** the response is `200 OK`

#### Scenario: Missing email in the cloud

- **WHEN** `POST /api/auth/signin` is called in the cloud without `email`
- **THEN** the response is `400 Bad Request`

#### Scenario: Organization in its trial

- **WHEN** the admin of an organization created by signup 5 days ago signs in with a correct email and password
- **THEN** the response is `200 OK`

### Requirement: Only cloud roles sign in to the cloud

In the cloud, sign-in SHALL succeed only for a user holding at least one cloud role: admin, manager, accountant, agent or courier. A user holding only floor roles (server, cooker) SHALL be rejected with the opaque `401`.

#### Scenario: Server signs in to the cloud

- **WHEN** a user whose only role is server signs in to the cloud with a correct email and password
- **THEN** the response is `401 Unauthorized` with `{"error": "Invalid email or password"}`

#### Scenario: Agent service user signs in to the cloud

- **WHEN** a user holding the agent role signs in to the cloud with a correct email and password
- **THEN** the response is `200 OK`

#### Scenario: Courier signs in to the cloud

- **WHEN** a user holding the courier role signs in to the cloud with a correct email and password
- **THEN** the response is `200 OK`

### Requirement: Edge sign-in uses the box's organization

On an edge box, `POST /api/auth/signin` SHALL take `username` and `password` and SHALL sign the user in to the box's organization. Any role MAY sign in on the box.

#### Scenario: Successful sign-in on the edge

- **WHEN** `POST /api/auth/signin` is called on an edge box with `{"username": "cajero1", "password": "<correct>"}`
- **THEN** the user is signed in to the box's organization

#### Scenario: Missing username on the edge

- **WHEN** `POST /api/auth/signin` is called on an edge box without `username`
- **THEN** the response is `400 Bad Request`

### Requirement: Sign-in context is public

`GET /api/auth/context` SHALL require no authentication. In the cloud it SHALL return `{"mode": "cloud"}`. On an edge box it SHALL return `{"mode": "edge", "organization": {"name": "<the box's organization name>"}, "users_ready": <bool>, "sync": <state or null>}`.
- `users_ready` SHALL be `true` when the box has at least one active, undeleted user of its organization, and `false` otherwise. It SHALL be computed from the box's own database, so it does not depend on the cloud being reachable.
- `sync` SHALL be `null` when `users_ready` is `true`. Otherwise it SHALL be one of:
  - `waiting`: the last pull succeeded, or none has finished yet
  - `offline`: the last pull could not reach the cloud
  - `failed`: the last pull reached the cloud but its data could not be applied on the box
  - `replaced` or `suspended`: the cloud refused the box, as in `sync_blocked`
- When the box's organization cannot be read, the response SHALL still be `200 OK` with `mode`, `users_ready` and `sync`, and without `organization`.
- It SHALL NOT return any other organization or user data: no user counts, usernames, error messages, cloud addresses or timestamps.

#### Scenario: Context in the cloud

- **WHEN** `GET /api/auth/context` is called in the cloud without a token
- **THEN** the response is `200 OK` with exactly `{"mode": "cloud"}`

#### Scenario: Context on an edge box

- **WHEN** `GET /api/auth/context` is called on Laguna's edge box without a token, and the box has active users
- **THEN** the response is `200 OK` with `{"mode": "edge", "organization": {"name": "Laguna Escondida"}, "users_ready": true, "sync": null}`

#### Scenario: Fresh box still waiting for its users

- **WHEN** the context is called on a box with no users whose last pull succeeded
- **THEN** the response has `users_ready: false` and `sync: "waiting"`

#### Scenario: Fresh box whose pulls fail on the box

- **WHEN** the context is called on a box with no users whose last pull reached the cloud but failed to apply (for example a foreign-key violation)
- **THEN** the response has `users_ready: false` and `sync: "failed"`
- **AND** the body contains no error text, table or constraint name

#### Scenario: Fresh box without internet

- **WHEN** the context is called on a box with no users whose last pull could not reach the cloud
- **THEN** the response has `users_ready: false` and `sync: "offline"`

#### Scenario: Box with users and no internet

- **WHEN** the context is called on a box that has users and cannot reach the cloud
- **THEN** the response has `users_ready: true` and `sync: null`

#### Scenario: Box without its organization row

- **WHEN** the context is called on a box whose organization row does not exist
- **THEN** the response is `200 OK` with `mode: "edge"`, `users_ready` and `sync`, and no `organization`

#### Scenario: Unauthenticated caller learns nothing about users

- **WHEN** an unauthenticated caller on the LAN calls the context on a box with several users
- **THEN** the body has `users_ready: true` and contains no count, username, name or role of any user

### Requirement: Sign-in failures are opaque in each mode

In the cloud, an unknown email, a suspended organization, an inactive user, a user without a cloud role and a wrong password SHALL all return `401 Unauthorized` with `{"error": "Invalid email or password"}`. On an edge box, an unknown username, an inactive user and a wrong password SHALL all return `401 Unauthorized` with `{"error": "Invalid username or password"}`. The response SHALL NOT reveal which emails, usernames or organizations exist. The specific reason SHALL be logged server-side.

There are three exceptions, all in the cloud, and all only when the email and password are correct and the user is active and holds a cloud role. That way the person learns to wait or to contact us rather than retrying their password. The same applies to a Google sign-in whose account matches such a user.
- When the organization is `pending`, the response SHALL be `403 Forbidden` with `{"error": "Approval pending", "code": "pending_approval"}` and no sign-in token. When the user holds the admin role, the body SHALL also carry `setup_token`, a setup token for that admin (see `signup-billing-setup`). For any other user it SHALL NOT.
- When the organization's trial has expired, the response SHALL be `403 Forbidden` with `{"error": "Trial ended", "code": "trial_expired"}` and no sign-in token.
- When the organization is unpaid (see `organization-plans`), the response SHALL be `403 Forbidden` with `{"error": "Payment required", "code": "payment_required"}` and no sign-in token.

In the last two cases, when the user holds the admin role, the body SHALL also carry `setup_token`, a setup token for that admin, which the recovery routes accept (see `subscription-management`). For any other user it SHALL NOT.

#### Scenario: Unknown email

- **WHEN** cloud sign-in uses an email no user has
- **THEN** the response is `401 Unauthorized` with `{"error": "Invalid email or password"}`

#### Scenario: Suspended organization

- **WHEN** a user of an organization whose status is `suspended` signs in to the cloud with a correct email and password
- **THEN** the response is `401 Unauthorized` with `{"error": "Invalid email or password"}`

#### Scenario: Pending organization with the correct password

- **WHEN** an admin with a password, of an organization whose status is `pending`, signs in with a correct email and password
- **THEN** the response is `403 Forbidden` with code `pending_approval`, a setup token and no sign-in token

#### Scenario: Pending organization, not an admin

- **WHEN** a manager of a `pending` organization signs in with a correct email and password
- **THEN** the response is `403 Forbidden` with code `pending_approval` and no setup token

#### Scenario: Pending organization with a wrong password

- **WHEN** someone signs in with that user's email and a wrong password
- **THEN** the response is `401 Unauthorized` with `{"error": "Invalid email or password"}`

#### Scenario: Expired trial with the correct password

- **WHEN** the admin of an organization whose trial ended yesterday signs in with a correct email and password
- **THEN** the response is `403 Forbidden` with code `trial_expired`, a setup token and no sign-in token

#### Scenario: Unpaid organization with the correct password

- **WHEN** the admin of an organization that stopped after three failed renewals signs in with a correct email and password
- **THEN** the response is `403 Forbidden` with code `payment_required`, a setup token and no sign-in token

#### Scenario: Unpaid organization, not an admin

- **WHEN** a manager of that organization signs in with a correct email and password
- **THEN** the response is `403 Forbidden` with code `payment_required` and no setup token

#### Scenario: Expired trial with a wrong password

- **WHEN** someone signs in with that admin's email and a wrong password
- **THEN** the response is `401 Unauthorized` with `{"error": "Invalid email or password"}`

#### Scenario: Username of another organization

- **WHEN** sign-in on organization A's edge box uses the username and password of a user who exists only in organization B
- **THEN** the response is `401 Unauthorized` with `{"error": "Invalid username or password"}`

### Requirement: The token carries the organization

A token issued at sign-in SHALL carry the user's organization id as the claim `org_id`. Any request presenting a token without `org_id` SHALL be rejected with `401 Unauthorized`, so tokens issued before this change stop working and their holders must sign in again.

#### Scenario: Token claims

- **WHEN** a user of Laguna signs in
- **THEN** the token's claims include `org_id: "bb0cad3e-be13-4bad-9a37-bba9525bfece"` alongside `user_id`, `username`, `role_ids` and `permissions`

#### Scenario: Token issued before the change

- **WHEN** a request presents a valid, unexpired token that has no `org_id`
- **THEN** the response is `401 Unauthorized`

### Requirement: The current user's organization comes from the token

`GET /api/auth/me` SHALL return the organization named by the token's `org_id`, with the same response shape as before this change.

#### Scenario: Two organizations' users

- **WHEN** a user of organization B calls `GET /api/auth/me`
- **THEN** the `organization` object is organization B's, not Laguna's

### Requirement: Cloud sign-in with Google

In the cloud, `POST /api/auth/google` SHALL take a Google ID token. It SHALL sign in the user whose email equals the token's email.
- **Token checks:** the token SHALL be accepted only when Google's signature is valid, its audience is the cloud's configured Google client id, it is unexpired, and its email is marked verified by Google.
- **Response:** on success, the same `200` body as `POST /api/auth/signin`.
- **Failures:** an invalid token, an unknown email, a suspended organization, an inactive user and a user without a cloud role SHALL all return `401 Unauthorized` with `{"error": "Google sign-in failed"}`. A pending organization, an expired trial and an unpaid organization follow the exceptions in "Sign-in failures are opaque in each mode", setup token included.
- **Who can use it:** any user with an email, whichever way they signed up or were invited, so a person who set a password may also use Google with the same email.
- **Edge:** the route SHALL NOT exist on an edge box. Edge sign-in stays username and password.

#### Scenario: Google sign-in of a Google signup

- **WHEN** the admin who signed up with Google, whose trial has been started, calls `POST /api/auth/google` with a valid ID token for their email
- **THEN** the response is `200 OK` with a token for that admin

#### Scenario: Google sign-in before the trial starts

- **WHEN** the admin who signed up with Google calls `POST /api/auth/google` while their organization is `pending`
- **THEN** the response is `403 Forbidden` with code `pending_approval`, a setup token and no sign-in token

#### Scenario: Password user signs in with Google

- **WHEN** a manager who set a password signs in with a Google account of the same, Google-verified email
- **THEN** the response is `200 OK`

#### Scenario: Unverified Google email

- **WHEN** the ID token's email is not marked verified by Google
- **THEN** the response is `401 Unauthorized` with `{"error": "Google sign-in failed"}`

#### Scenario: No account

- **WHEN** the token's email belongs to no user
- **THEN** the response is `401 Unauthorized` with `{"error": "Google sign-in failed"}`

#### Scenario: Edge box

- **WHEN** `POST /api/auth/google` is called on an edge box
- **THEN** the route is not found

### Requirement: The box's sign-in page waits for the first user

On an edge box, while the sign-in context reports `users_ready: false`, the sign-in page SHALL show a waiting screen instead of the sign-in form. The screen SHALL say "Esperando a que lleguen los usuarios desde la nube…" and SHALL give guidance that depends on `sync`:
- `waiting`: the users arrive within a minute or two; if it takes longer, check that a box user exists in the cloud under Usuarios
- `offline`: the box has no internet connection; check the network
- `failed`: the box could not receive the data from the cloud; contact support, and the logs are in `C:\kuentapos\logs`
- `replaced` or `suspended`: the same reason the POS already shows for that state

The page SHALL check the context again at most every 5 seconds and SHALL switch to the form by itself when `users_ready` becomes `true`. The waiting screen SHALL offer a link that shows the form anyway.

The page SHALL show the form when `users_ready` is `true`, when the response has no `users_ready` (a cloud, or a box running an older release), or when the context cannot be read. It SHALL NOT show the waiting screen in the cloud.

#### Scenario: First user arrives while the page is open

- **WHEN** the sign-in page on a fresh box shows the waiting screen and the box's next pull brings its first user
- **THEN** within 5 seconds of the context reporting `users_ready: true`, the page shows the sign-in form without a reload

#### Scenario: Pull failing on a fresh box

- **WHEN** the context reports `users_ready: false` and `sync: "failed"`
- **THEN** the waiting screen says the box could not receive the data from the cloud, tells the person to contact support, and names `C:\kuentapos\logs`
- **AND** it does not say that the password is wrong or that there is no internet

#### Scenario: Box with users goes offline

- **WHEN** a box with users loses its internet connection and the sign-in page is opened
- **THEN** the sign-in form is shown

#### Scenario: Context unreadable

- **WHEN** `GET /api/auth/context` fails or answers `404`
- **THEN** the sign-in form is shown

#### Scenario: Show the form anyway

- **WHEN** the waiting screen is shown and the person chooses to show the form anyway
- **THEN** the sign-in form is shown, and signing in behaves as before this change

#### Scenario: Cloud sign-in page

- **WHEN** the sign-in page is opened in the cloud
- **THEN** the cloud sign-in form is shown and no waiting screen appears
