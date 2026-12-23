# Tasks

Backend commands run from `backend/`, frontend commands from `frontend/`. Decisions D1–D8 and the Implementation Map are in design.md.

## 1. Backend: list previous providers

- [x] 1.1 Write the tests listed below.
  - `backend/internal/domain/service/support_document_service_test.go`: `TestSupportDocumentService_ListProviders_Success` (returns the repository's providers in order), `TestSupportDocumentService_ListProviders_Empty` (a nil slice becomes a non-nil empty one), `TestSupportDocumentService_ListProviders_RepositoryError` (the error is returned).
  - `backend/internal/platform/handler/support_document_handler_test.go`: `TestListSupportDocumentProviders_Success` (200 and the D3 body), `TestListSupportDocumentProviders_Empty` (body is `{"providers":[]}`), `TestListSupportDocumentProviders_Forbidden` (`permissions.RoleCooker` gets 403, repository not called), `TestListSupportDocumentProviders_Unauthenticated` (no token gets 401), `TestListSupportDocumentProviders_RepositoryError` (500 and the D3 message).
  - `backend/test/acceptance/supportdocuments/providers_test.go`, over HTTP as `permissions.RoleAdmin`: `TestProviders_OrderedByLastUse`, `TestProviders_Empty`, `TestProviders_DeletedDocumentExcluded`, `TestProviders_LatestDataWins`, `TestProviders_NumberPunctuationIgnored`, `TestProviders_TypeSeparates`, `TestProviders_CheckDigitSeparates`, `TestProviders_OtherOrganizationExcluded`. Each uses the data of the spec scenario it is named after.

  Verify: `go vet ./internal/domain/service ./internal/platform/handler ./test/acceptance/supportdocuments` fails only because `ListProviders`, `FindProviders`, `ListSupportDocumentProvidersHandler` and `SupportDocumentProvidersResponse` are undefined.
- [x] 1.2 Add `SupportDocumentProvidersResponse` to `backend/internal/domain/dto/support_document.go`, `FindProviders` to `backend/internal/domain/ports/support_document_repository.go`, and its implementation to `backend/internal/platform/postgres/repository/support_document_repository.go` (D2). Run `make generate-mocks`. Verify: `go build ./...` passes and `mock_SupportDocumentRepository.go` contains `FindProviders`.
- [x] 1.3 Add `ListProviders` to `backend/internal/domain/service/support_document_service.go` and `ListSupportDocumentProvidersHandler` to `backend/internal/platform/handler/support_document_handler.go` (D3). Verify: `go test ./internal/domain/service -run ListProviders`, `go test ./internal/platform/handler -run TestListSupportDocumentProviders` and `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/supportdocuments/... -count=1` pass.
- [x] 1.4 Register the route in `backend/internal/bootstrap/routes_cloud.go` and add its line to `backend/internal/bootstrap/testdata/routes_cloud.golden`. Verify: `go test ./internal/bootstrap -run 'TestRoutes_MatchGolden|TestStarterPlan_RefusedOnlyOnNonCoreRoutes'` passes.
- [x] 1.5 Update `backend/docs/api/support-documents.md` and `backend/docs/examples/curl-examples.md` as the Implementation Map says. Verify: `grep -c product_id docs/api/support-documents.md` prints `0`, and `grep -c support-documents/providers docs/api/support-documents.md docs/examples/curl-examples.md` prints at least `1` for each file.
- [x] 1.6 Run the full backend checks. Verify: `make lint` and `make test` exit 0.

## 2. Frontend: provider picker

- [x] 2.1 Write `frontend/lib/supportDocuments/providers.test.ts` with these tests: `empty search returns every provider in order`, `name search ignores accents and capitals` (`jose pena` finds `José Peña`), `number search ignores punctuation` (`10203` finds `1.020.304`, and `1.020` finds `1020304`), `each field searches only itself`, `no match returns an empty list`, `highlight wraps and handles an empty list` (every `nextHighlight` case in the Implementation Map). Verify: `node --test lib/supportDocuments/providers.test.ts` fails because `providers.ts` does not exist.
- [x] 2.2 Add `SupportDocumentProvidersResponse` to `frontend/types/support-document.ts` and create `frontend/lib/supportDocuments/providers.ts` (D5). Verify: `node --test lib/supportDocuments/providers.test.ts` passes.
- [x] 2.3 Create `frontend/app/api/support-documents/providers/route.ts` and add `getProviders` to `frontend/lib/api/support-documents.ts`. Verify: `pnpm exec tsc --noEmit` passes.
- [x] 2.4 Create `frontend/components/support-documents/ProviderPickerInput.tsx` and `ProviderPickerInput.module.css` (D6, D8). Verify: `pnpm exec tsc --noEmit` and `pnpm lint` pass.
- [x] 2.5 Use the picker in `frontend/components/support-documents/SupportDocumentForm.tsx` for the number and name fields, with loading, selection and the failure helper (D4, D7). Verify: `pnpm exec tsc --noEmit`, `pnpm lint`, `pnpm test` and `pnpm build` pass.
- [x] 2.6 Check the form in a browser with the setup in design.md "Local setup for task 2.6". The e-invoicing URL must be the local stub, never LaFactura. Verify each of these, at 1280px and 375px wide:
  - clicking the empty name field shows every provider, not cut off, most recent first;
  - selecting one with the mouse, and one with the arrows and Enter, fills the four fields and leaves the payment code and an entered item unchanged;
  - moving down with the arrows past the visible options scrolls the highlighted one into view;
  - Escape closes the list and not the form, and a second Escape closes the form;
  - changing the email after selecting creates the document with the changed email, which the next opening of the form offers;
  - a provider that matches nothing shows no list and can be submitted;
  - with the providers request blocked in the browser's developer tools, the D7 message appears and the document can be created by hand.

## 3. Security review

- [x] 3.1 Run the security-audit skill in guidance mode over the change's diff against design.md "Security", and fix confirmed findings. Verify: each row of the Security table is confirmed in the diff with its file and line, and anything that needs validation is recorded in design.md.
