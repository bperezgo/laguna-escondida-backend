# Design

## Context

See proposal.md for the motivation. Constraints that shape the approach:

- `support_documents` stores `provider_document_number`, `provider_document_type`, `provider_name` and `provider_email`, all `NOT NULL`. There is no provider table.
- `SupportDocumentRepository.Create` rolls the row back when the e-invoicing provider returns an error, so stored provider data comes from documents that were submitted without error.
- The existing list endpoint omits type and email and is paginated by document, so it can't feed the picker.
- `postgres.TenantDB` applies the organization filter to GORM builder queries only. `Raw` and `Exec` ignore it.
- The frontend test runner (`node --test`) has no DOM, so only `.ts` logic is unit tested.
- `Modal` closes on a native `keydown` Escape listener on `document`.

## Goals / Non-Goals

**Goals:** no migration, no new table; organization filter applied by `TenantDB`; picker logic in pure, tested functions.

**Non-Goals:** a reusable combobox in `components/ui`; server-side search; pagination of providers.

## Decisions

**D1. Derive providers from `support_documents`.** A saved-providers table would need a migration, a backfill and an edit screen for data that already exists. The suppliers table was rejected because its ID and email are optional and it holds suppliers never used in support documents.

**D2. Deduplicate in SQL with `DISTINCT ON`.** The key is `provider_document_type` plus `regexp_replace(provider_document_number, '[.[:space:]-]', '', 'g')`. Within a key, order by `created_at DESC, id DESC`; the first row wins and its number is returned as written. Built with the GORM builder on `TenantDB`, never `Raw`:

```go
const providerNumberKey = `regexp_replace(provider_document_number, '[.[:space:]-]', '', 'g')`

db.Model(&supportDocumentModel{}).
	Select("DISTINCT ON (provider_document_type, " + providerNumberKey + ") " +
		"id, provider_document_number, provider_document_type, provider_name, provider_email, created_at").
	Where("deleted_at IS NULL").
	Order("provider_document_type, " + providerNumberKey + ", created_at DESC, id DESC").
	Find(&docs)
```

`DISTINCT ON` fixes the SQL order, so the repository then sorts `docs` in Go by `CreatedAt` descending, ties by `ID` descending.

**D3. Endpoint contract.** `GET /api/support-documents/providers`, no parameters, permission `support-documents:create` (the only screen that needs it is the create form). 200 body:

```json
{ "providers": [ { "id": "1020304", "document_type": "CC", "name": "Ana Ruiz", "email": "ana@example.com" } ] }
```

It reuses `dto.Provider`, so an entry has the same shape as `provider` in the create request. `providers` is `[]`, never `null`. A failure returns 500 `{"error": "Failed to list support document providers"}`. There is no limit: the list is bounded by the number of distinct providers.

**D4. Filter in the browser.** The list is small, so the form loads it once per opening and filters locally. The form is mounted each time it opens, so a provider added by the previous document is included.

**D5. Matching.** Both fields use "contains". Name: NFD, strip `[\u0300-\u036f]`, lowercase, trim. Number: strip `[.\s-]`. An empty search after that returns the whole list in API order.

**D6. Picker behavior** (`ProviderPickerInput`):

| Event | Result |
|---|---|
| Focus or click | Opens the list |
| List opens or its number of matches changes | Scrolls the Modal body so the list is visible, keeping the field visible when both don't fit |
| Typing | Updates the field, opens the list, clears the highlight |
| No matches, or no providers | No list is rendered |
| ArrowDown / ArrowUp | Opens the list if closed; moves the highlight, wrapping at both ends; calls `scrollIntoView({ block: "nearest" })` on the highlighted option; `preventDefault` |
| Enter with a highlighted option | Selects it; `preventDefault`, so the form isn't submitted |
| Enter without a highlight | Default behavior (submits the form, as today) |
| Escape with the list open | Closes the list only; React `stopPropagation` keeps the event from reaching the Modal's `document` listener |
| Escape with the list closed | Closes the Modal, as today |
| Blur | Closes the list |
| Mouse down on an option | `preventDefault`, so the input keeps focus until the click selects |
| Option selected | Fills the form, closes the list, clears the highlight |

"List open" means it is rendered: opened and with at least one match. ARIA: input `role="combobox"`, `aria-expanded`, `aria-controls`, `aria-autocomplete="list"`, `aria-activedescendant`; list `role="listbox"`; options `role="option"` with `aria-selected`. The input has `autoComplete="off"` so the browser's own suggestions don't cover the list.

**D7. Load failure.** The form logs with `console.error`, keeps an empty list, and shows this helper under the name field: `No se pudieron cargar los proveedores anteriores. Escribe los datos.` A field error takes the helper's place, which `FieldShell` already does.

**D8. Option layout.** First line: name. Second line, muted: `{document_type} {id} · {email}`.

## Implementation Map

### §1 Backend endpoint

| File | Change |
|---|---|
| `backend/internal/domain/dto/support_document.go` | Add `type SupportDocumentProvidersResponse struct { Providers []Provider \`json:"providers"\` }` after `ListSupportDocumentsResponse` |
| `backend/internal/domain/ports/support_document_repository.go` | Add `FindProviders(ctx context.Context) ([]dto.Provider, error)` |
| `backend/internal/domain/ports/mocks/mock_SupportDocumentRepository.go` | Regenerated by `make generate-mocks`, never edited by hand |
| `backend/internal/platform/postgres/repository/support_document_repository.go` | Add `providerNumberKey` and `FindProviders` (D2) after `FindAllByCriteria` |
| `backend/internal/domain/service/support_document_service.go` | Add `ListProviders(ctx context.Context) (*dto.SupportDocumentProvidersResponse, error)` after `ListSupportDocuments`; replaces a nil slice with an empty one and returns repository errors unchanged |
| `backend/internal/platform/handler/support_document_handler.go` | Add `ListSupportDocumentProvidersHandler(c *gin.Context)` after `ListSupportDocumentsHandler`; logs the error and answers per D3 |
| `backend/internal/bootstrap/routes_cloud.go` | Register the GET route after line 109 (`/api/support-documents/export`) with `JWTAuthMiddleware` and `RequirePermission(permissions.SupportDocumentsCreate)` |
| `backend/internal/bootstrap/testdata/routes_cloud.golden` | Add after line 189: `GET /api/support-documents/providers laguna-escondida/backend/internal/platform/handler.(*SupportDocumentHandler).ListSupportDocumentProvidersHandler-fm` |
| `backend/internal/domain/service/support_document_service_test.go` | Add service tests with the existing `createTestSupportDocumentService` |
| `backend/internal/platform/handler/support_document_handler_test.go` | New. Copy the rig (`newNoteRig`, `do`) from `backend/internal/platform/handler/invoice_note_handler_test.go`, renamed `supportDocumentRig`. Handler: `NewSupportDocumentHandler(svc, nil)`, with `svc` built from the three mocks as in `createTestSupportDocumentService`. Register only the new GET, with `JWTAuthMiddleware` and `RequirePermission(permissions.SupportDocumentsCreate)`. Reuse the package constants `noteOrgID` and `noteUserID` |
| `backend/test/acceptance/supportdocuments/providers_test.go` | New. Copy the `cloudGDB` and `pgContainer` variables, `gateEnabled`, `TestMain`, `envOr`, `provision`, the `rig` type and `newRig` (keeping `DBSessionMiddleware` and the organization inserts) from `backend/test/acceptance/catalogimport/catalog_import_test.go`; database `laguna_accept_support_documents`. Replace the catalog wiring with `repository.NewSupportDocumentRepository(cloudGDB, nil)`, `service.NewSupportDocumentService(nil, repo, nil)` and `handler.NewSupportDocumentHandler(svc, nil)`: this read never calls the nil clients. Replace the request helper with `get(orgID string) *httptest.ResponseRecorder`, which signs a `permissions.RoleAdmin` token. Seed rows with SQL that sets `organization_id`, `provider_document_number`, `provider_document_type`, `provider_name`, `provider_email`, `total_amount`, `vat`, `ico`, `tip` (all four amounts `0`), `created_at`, and `deleted_at` for the deleted case |
| `backend/docs/api/support-documents.md` | Endpoint row and section (D3, 401, 403, 500); correct the create `items` table and example to `quantity` (int), `description` (string, at least 5 characters) and `price` (decimal) |
| `backend/docs/examples/curl-examples.md` | Add `## Support Documents (cloud only)` before `## Invoice Notes (cloud only)`, with one request to the new endpoint |

### §2 Frontend picker

| File | Change |
|---|---|
| `frontend/types/support-document.ts` | Add `export interface SupportDocumentProvidersResponse { providers: Provider[] }` |
| `frontend/lib/supportDocuments/providers.ts` | New, pure. Import the type as `import type { Provider } from "../../types/support-document.ts"` (`node --test` can't resolve `@/`). `type ProviderSearchField = "id" \| "name"`; `filterProviders(providers: readonly Provider[], field: ProviderSearchField, text: string): Provider[]`; `nextHighlight(current: number, key: "ArrowDown" \| "ArrowUp", count: number): number` (`-1` means none; from `-1`, down gives `0` and up gives `count - 1`; returns `-1` when `count` is `0`) |
| `frontend/lib/supportDocuments/providers.test.ts` | New. Copy the style of `frontend/lib/products/sku.test.ts`; import with the `.ts` extension |
| `frontend/app/api/support-documents/providers/route.ts` | New. Copy `GET` from `frontend/app/api/support-documents/route.ts` without query parameters; backend path `/support-documents/providers`; fallback message `Failed to fetch support document providers` |
| `frontend/lib/api/support-documents.ts` | Add `getProviders(): Promise<SupportDocumentProvidersResponse>` to `supportDocumentsApi` |
| `frontend/components/support-documents/ProviderPickerInput.tsx` | New. Props: `label: string`, `value: string`, `field: ProviderSearchField`, `providers: readonly Provider[]`, `onChange: (value: string) => void`, `onSelect: (provider: Provider) => void`, `error?: string`, `helper?: string`, `placeholder?: string`. Wraps `Input` from `@/components/ui` (props in `frontend/components/ui/Field.tsx`). No existing combobox to copy; D6 and D8 define it |
| `frontend/components/support-documents/ProviderPickerInput.module.css` | New. Copy `.root`, `.menu` and `.item` from `frontend/components/layout/UserMenu.module.css`. Changes to `.menu`: `left: 0` instead of `right: 0`, `top: calc(100% + 4px)` (below the helper or error text, which is inside the wrapper), `width: max(100%, 280px)`, no `min-width`, `max-height: 240px`, `overflow-y: auto`, `z-index: 10`. `.item` stacks its two lines (`flex-direction: column; align-items: flex-start; gap: 2px`); the second line is 13px `var(--color-text-secondary)`. Hovered and highlighted options both use `var(--color-surface-hover)` |
| `frontend/components/support-documents/SupportDocumentForm.tsx` | Load providers in a mount effect; replace the `Número de Documento *` and `Nombre *` inputs with `ProviderPickerInput`; add `handleSelectProvider(provider: Provider)`, which sets the four provider fields and clears the `provider.*` errors |

### §3 Security review

Inputs: the branch's diff against `main` and the Security section below. Skill: `~/.claude/skills/security-audit/SKILL.md`.

### Local setup for task 2.6

The e-invoicing service is a local stub, so the check creates no document at LaFactura and needs no sandbox numbering range.

- **Stub**: a throwaway Node script outside the repo, listening on `127.0.0.1:9099`. It answers every POST with 200 and `{"invoiceResult":{"status":{"code":200,"text":"OK"},"documento":{"tascode":"<unique per request>","CUDS":"stub"}}}`.
- **Database**: a throwaway `postgres:16-alpine` container on `127.0.0.1:5434`, because port 5432 is the marketing app's database.
- **Backend**: `make run-cloud`, with these set on the command line, where they win over `backend/.env`: `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD` and the `DB_MIGRATION_*` equivalents for the container; `PORT=8080`; `PUBLIC_API_URL=http://localhost:8080`; a throwaway `ADMIN_API_KEY`; `ELECTRONIC_INVOICE_URL=http://127.0.0.1:9099`, with dummy `ELECTRONIC_INVOICE_USER` and `ELECTRONIC_INVOICE_PASSWORD`.
- **Organization**: created with the admin key as in `backend/docs/api/organizations.md`, on the `einvoicing` plan, with support document prefix `DSM`, plus an admin user.
- **Frontend**: `NEXT_PUBLIC_API_URL=http://localhost:8080/api pnpm dev`.
- **Data**: create six providers through the form, so the list is longer than 240px.

## Security

Attack classes considered (DATA-ISOLATION-AND-LIFECYCLE): missing tenant enforcement, policy and query disagreement, soft-delete bypass, enumeration. (CLIENT-SIDE): stored XSS.

| Lower-trust principal | Controls | Control and where | Protected | If it fails |
|---|---|---|---|---|
| User of another organization | A valid token for their own organization; the request takes no parameters | `postgres.TenantDB` in `SupportDocumentRepository.FindProviders`, from the token's organization | Providers' names, document numbers and emails | One restaurant reads another's personal data |
| User of the same organization without the permission | A valid token | `RequirePermission(SupportDocumentsCreate)` in `routes_cloud.go` | The same data | Staff such as cooks read providers' personal data |
| Unauthenticated caller | The request | `JWTAuthMiddleware` in `routes_cloud.go` | The same data | Public exposure |
| Organization on a plan without e-invoicing | A valid token | Prefix rule in `backend/internal/domain/plans/plans.go`; `TestStarterPlan_RefusedOnlyOnNonCoreRoutes` covers new routes automatically | Paid feature | Unpaid access |
| User who typed a provider's name | Stored text shown to other users | React text rendering; no `dangerouslySetInnerHTML` | Other users' sessions | Stored XSS |

The query contains no user input. No fact outside the repo needs validation.

## Risks / Trade-offs

- [A typo in the latest document is offered next month] → The fields stay editable, and the corrected document becomes the latest.
- [A NIT saved with and without its check digit appears twice] → Accepted: guessing which digit is the check digit could merge two providers.
- [`DISTINCT ON` reads all of the organization's documents] → `idx_support_documents_org` narrows it to one organization, at a few documents a month.
- [The list could be clipped by the Modal's scrolling body] → Its height is capped at 240px, and opening it scrolls the body until it is visible (D6); checked in the browser in task 2.6.

## Migration Plan

No schema change. Ship in one PR with a `cloud/vX.Y.Z` release of backend and web. Rolling back is redeploying the previous version; if only the backend is older, the form falls back to typing by hand (D7).
