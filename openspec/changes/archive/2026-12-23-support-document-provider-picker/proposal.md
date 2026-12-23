# Proposal

## Why

Every month the same few providers need a new support document (documento soporte), and each time the user has to look up their document number, type, name and email again, although earlier documents already hold that data. The form offers no way to reuse it.

## What Changes

- The support document form lists the providers used in the organization's previous support documents. Clicking the number or name field opens the list, and typing filters it by that field.
- Selecting a provider fills in number, document type, name and email. All four stay editable, and a new provider can still be typed by hand.
- A new read endpoint, `GET /api/support-documents/providers`, returns each provider once with the data from their latest document, most recently used first. Numbers that differ only in dots, spaces or dashes count as the same provider.
- `backend/docs/api/support-documents.md` gains the endpoint, and its outdated `items` fields (`product_id`) are corrected to `description` and `price`.

**Not included:** copying items, quantities, prices or the payment code from an earlier document; using the suppliers (Proveedores) list; a page to edit or delete saved providers; merging a NIT saved with its check digit and without it; an MCP tool for the new endpoint.

## Capabilities

### New Capabilities

- `support-documents`: how support documents reuse provider data: which providers are offered, whose data they carry, who can read them, and how the form uses them.

### Modified Capabilities

None. `organization-plans` already gates every route under `/api/support-documents`, so the new endpoint inherits the e-invoicing plan requirement.

## Impact

- **Backend**: one read endpoint through the existing support document port, repository, service and handler. No migration.
- **Frontend**: one proxy route, one API call, and a picker used by two fields of the form.
- **Trust boundaries touched**: roles and tenant (organization) scoping, because the endpoint returns providers' personal data (name, document number, email). No other trust boundary changes.
- **Release**: cloud only. The edge binary serves no support document routes.

Touches: `backend/internal/domain/{dto/support_document.go,ports/support_document_repository.go,service/support_document_service.go}`, `backend/internal/platform/{postgres/repository/support_document_repository.go,handler/support_document_handler.go}`, `backend/internal/bootstrap/routes_cloud.go`, `backend/test/acceptance/supportdocuments/`, `backend/docs/`, `frontend/components/support-documents/`, `frontend/lib/supportDocuments/`, `frontend/lib/api/support-documents.ts`, `frontend/app/api/support-documents/providers/`.

Depends on: none. `dian-direct-einvoice` also plans to edit `support_document_service.go`; whichever merges second rebases.
