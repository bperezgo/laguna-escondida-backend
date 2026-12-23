# Verification: support-document-provider-picker

Commit `2a87945` · base `origin/main` (`c135213`, same as the remote's `main`) · 2026-12-23

## Verdict
Ready for human review: the backend is proven by tests over a real Postgres, but the form's behavior has no automated test; I checked it once in a headless browser against a stub API and it passed. Scenarios 10 proven, 4 weak,
3 missing. Tasks 13/13 checked, 0 false claims. Checks: all green.

## Read these yourself
1. `backend/internal/bootstrap/routes_cloud.go`: line 110. No test pins the permission on the real route. The 403 test registers its own copy of the route, and the golden file records only the final handler. It reads `SupportDocumentsCreate` today, but a wrong permission here would not fail a test.
2. `backend/internal/platform/postgres/repository/support_document_repository.go`: lines 279-313. This query returns personal data. Check that it starts from `TenantDB` and that the `DISTINCT ON` key matches the start of `Order`.
3. `frontend/components/support-documents/ProviderPickerInput.tsx`: the whole file. Focus, blur, Escape and scroll logic with no automated test. Escape relies on React's `stopPropagation` running before the Modal's `document` listener.
4. `frontend/components/support-documents/SupportDocumentForm.tsx`: lines 72-86 and 213-228. Loading, failure and selection, also with no automated test.
5. `backend/docs/api/support-documents.md`: the API contract. The create `items` fields were corrected as well as the new endpoint added.

`scripts/risk-areas.sh` also flagged `routes_cloud.golden`, `dto/support_document.go`, `ports/support_document_repository.go` and its mock. They are small additions, and the mock is identical to a fresh regeneration.

## Scenarios → tests
"Browser: passed" means my one-off check (see Checks run). It is not in the repo, so it doesn't change the rating. Backend acceptance tests are in `backend/test/acceptance/supportdocuments/providers_test.go`, handler tests in `backend/internal/platform/handler/support_document_handler_test.go`, and frontend tests in `frontend/lib/supportDocuments/providers.test.ts`.

| Scenario | Rating | Test | Assertion on THEN |
|---|---|---|---|
| support-documents: Providers ordered by last use | proven | `providers_test.go:173` TestProviders_OrderedByLastUse | `assert.Equal(t, []dto.Provider{luis, ana}, r.providers(r.orgA))` |
| support-documents: No previous documents | proven | `providers_test.go:181` TestProviders_Empty | `assert.JSONEq(t, `{"providers":[]}`, rec.Body.String())`, after requiring 200 |
| support-documents: Deleted document | proven | `providers_test.go:190` TestProviders_DeletedDocumentExcluded | `assert.Equal(t, []dto.Provider{luis}, r.providers(r.orgA))` |
| support-documents: Data changed over time | proven | `providers_test.go:198` TestProviders_LatestDataWins | `assert.Equal(t, []dto.Provider{updated}, r.providers(r.orgA))` |
| support-documents: Number written differently | proven | `providers_test.go:208` TestProviders_NumberPunctuationIgnored | `assert.Equal(t, []dto.Provider{ana}, r.providers(r.orgA))`; also covers spaces and dashes |
| support-documents: Same number with another type | proven | `providers_test.go:220` TestProviders_TypeSeparates | `assert.Equal(t, []dto.Provider{nit, ana}, r.providers(r.orgA))` |
| support-documents: NIT with and without check digit | proven | `providers_test.go:230` TestProviders_CheckDigitSeparates | `assert.Equal(t, []dto.Provider{without, with}, r.providers(r.orgA))` |
| support-documents: Another organization's providers | proven | `providers_test.go:241` TestProviders_OtherOrganizationExcluded | `assert.Equal(t, []dto.Provider{ana}, r.providers(r.orgA))`, and the reverse for B |
| support-documents: Role without permission | proven | `support_document_handler_test.go:76` TestListSupportDocumentProviders_Forbidden | `assert.Equal(t, http.StatusForbidden, rec.Code)` and `r.repo.AssertNotCalled(t, "FindProviders", mock.Anything)`; on the test's own route, not the one in `routes_cloud.go` |
| support-documents: Unauthenticated caller | proven | `support_document_handler_test.go:85` TestListSupportDocumentProviders_Unauthenticated | `assert.Equal(t, http.StatusUnauthorized, r.getProviders(t, 0).Code)` and repository not called; same limit, and only a missing token is tried |
| support-documents: Clicking the empty name field | weak | `providers.test.ts:11` empty search returns every provider in order | `assert.deepEqual(filterProviders(all, "name", ""), all)` checks the filter, not that a click opens the list. Browser: passed |
| support-documents: Filtering by name | weak | `providers.test.ts:18` name search ignores accents and capitals | `assert.deepEqual(filterProviders(all, "name", "jose pena"), [jose])` checks the filter, not what is shown. Browser: passed |
| support-documents: Filtering by number | weak | `providers.test.ts:23` number search ignores punctuation | `assert.deepEqual(filterProviders(all, "id", "10203"), [jose])` checks the filter, not what is shown. Browser: passed |
| support-documents: Provider selected | missing | none | No test selects a provider in the form. Browser: passed with mouse and keyboard |
| support-documents: Editing after selecting | missing | none | No test submits the form. Browser: passed, the request carried the changed email |
| support-documents: New provider | weak | `providers.test.ts:36` no match returns an empty list | `assert.deepEqual(filterProviders(all, "name", "zzz"), [])`; hiding the list and creating the document are untested. Browser: passed |
| support-documents: List cannot be loaded | missing | none | No test covers the failure message. Browser: passed, message shown and document submitted |

## Task claims
Paths are shortened to the file name where the Implementation Map in design.md gives the full path.

| Task | Code | Verify | Result |
|---|---|---|---|
| 1.1 | `support_document_service_test.go:181`, `support_document_handler_test.go:54`, `providers_test.go:173` | `go vet` fails only on undefined names | unverified: a state before the code existed, and the branch is one commit. All 16 named tests exist |
| 1.2 | `support_document.go:93`, `ports/support_document_repository.go:14`, `repository/support_document_repository.go:282` | build passes, mock contains `FindProviders` | ran, passed; mocks regenerated in a scratch copy are identical |
| 1.3 | `support_document_service.go:89`, `support_document_handler.go:109` | service, handler and acceptance tests | ran, passed |
| 1.4 | `routes_cloud.go:110`, `routes_cloud.golden:190` | the two bootstrap tests | ran, passed |
| 1.5 | `docs/api/support-documents.md:165`, `curl-examples.md:1661` | the two `grep -c` commands | ran, passed (0; 2 and 1) |
| 1.6 | whole backend | `make lint`, `make test` | ran, passed |
| 2.1 | `providers.test.ts:11` | test fails because `providers.ts` is absent | unverified: a state before the code existed. All six named tests exist |
| 2.2 | `types/support-document.ts:18`, `providers.ts:15` | `node --test` on the file | ran, passed (6 of 6) |
| 2.3 | `app/api/support-documents/providers/route.ts:6`, `lib/api/support-documents.ts:41` | `tsc --noEmit` | ran, passed |
| 2.4 | `ProviderPickerInput.tsx:25`, `ProviderPickerInput.module.css` | `tsc --noEmit`, `pnpm lint` | ran, passed |
| 2.5 | `SupportDocumentForm.tsx:72`, `:213`, `:364`, `:400` | `tsc`, lint, test, build | ran, passed |
| 2.6 | same form | browser checklist at 1280px and 375px with the real backend and an e-invoicing stub | unverified as written: I ran every item of the checklist, all passed, but against a stub of the whole API and not the real backend. The author's own run left no evidence |
| 3.1 | `support_document_repository.go:283` (TenantDB), `routes_cloud.go:110` (JWT and permission), `plans.go:46` (plan prefix), `ProviderPickerInput.tsx:131` (plain React text) | each Security row confirmed in the diff | unverified that the skill was run, as it left no record. I confirmed the five rows by reading; organization, 401 and plan also have passing tests |

## Test integrity
- `backend/internal/bootstrap/testdata/routes_cloud.golden:190`: one line added for the new route — justified by the Implementation Map §1 and task 1.4.
- `backend/internal/domain/ports/mocks/mock_SupportDocumentRepository.go`: `FindProviders` added by the generator — justified by task 1.2.
- `backend/internal/platform/handler/support_document_handler_test.go`: new file, uses `mock.Anything` for the context argument only — not a widened matcher, no existing test changed.
- `backend/test/acceptance/supportdocuments/providers_test.go`: new file with a `t.Skip` when `RUN_ACCEPTANCE_TESTS` is not `true` — the same opt-in gate as the other acceptance suites. It ran here and was not skipped.

No deleted tests, changed expected values or loosened assertions.

## Checks run
The working tree had one uncommitted tracked change, `docs/FACTURACION_ELECTRONICA_DIAN.md`, which no check reads.

- `go -C backend build ./...` (from the repo root): passed
- `make -C backend lint` (from the repo root): passed, 0 issues, including the tenant scope check
- `go -C backend test -count=1` on bootstrap, domain, handler and repository packages (from the repo root): passed
- `make -C backend test` (from the repo root): passed, 4531 tests, 374 skipped
- `make -C backend test-acceptance DB_HOST=` (from the repo root): passed, including the 8 `TestProviders_*`
- `pnpm -C frontend exec tsc --noEmit` (from the repo root): passed
- `pnpm -C frontend lint` (from the repo root): passed, 0 errors and 71 warnings; the one in a changed file, `SupportDocumentForm.tsx:199`, is on a line this change didn't touch
- `pnpm -C frontend test` (from the repo root): passed, 625 tests
- `pnpm -C frontend build` (from the repo root): passed
- One-off browser check, not in the repo (production build, headless Chromium, stub API): passed, 20 checks at 1280px and the same 20 at 375px. A first run stopped at 375px because my script clicked a button covered by the open list; I made it leave the field first.

## Flow from the code
```
User          Form / Picker              Next route           Gin router + handler        Service            Repository / Postgres
 | open form      |                          |                        |                       |                       |
 |--------------->| mount effect             |                        |                       |                       |
 |                |  SupportDocumentForm.tsx:72                       |                       |                       |
 |                |--getProviders----------->|                        |                       |                       |
 |                |  lib/api/support-documents.ts:41                  |                       |                       |
 |                |                          |--GET with the token--->|                       |                       |
 |                |                          |  providers/route.ts:7  | JWT, then create permission                   |
 |                |                          |                        |  routes_cloud.go:110  |                       |
 |                |                          |                        |--ListProviders------->|                       |
 |                |                          |                        |  support_document_handler.go:110              |
 |                |                          |                        |                       |--FindProviders------->|
 |                |                          |                        |                       |  support_document_service.go:90
 |                |                          |                        |                       |                       | TenantDB filter
 |                |                          |                        |                       |                       |  support_document_repository.go:283
 |                |                          |                        |                       |                       | DISTINCT ON, not deleted
 |                |                          |                        |                       |                       |  :288-293
 |                |                          |                        |                       |                       | sort latest first
 |                |                          |                        |                       |                       |  :298
 |                |                          |                        |                       |<--[]dto.Provider------|
 |                |                          |                        |<--nil becomes []------|                       |
 |                |                          |                        |  support_document_service.go:94               |
 |                |<--200 {"providers": []}--|<-----------------------|                       |                       |
 |                | setProviders :77, or on failure setProvidersFailed :81                    |                       |
 | click or type  |                          |                        |                       |                       |
 |--------------->| filterProviders, open list                        |                       |                       |
 |                |  ProviderPickerInput.tsx:43, :104                 |                       |                       |
 | pick an option |                          |                        |                       |                       |
 |--------------->| handleSelectProvider fills four fields            |                       |                       |
 |                |  SupportDocumentForm.tsx:213                      |                       |                       |
```

Differs from design.md:
- Added and not in D6: the list has `tabIndex={-1}` and an `aria-label`. Harmless; a code comment explains the first.
- No decision D1-D8 is broken.

## Out of plan
- Changed files no task covers: none.
- Tasks with no code: none.
- Open questions in design.md: none.
- Accepted in design.md, still true in the code: a NIT saved with and without its check digit appears twice.
- Uncommitted or untracked files that are not part of this branch's commit: `docs/FACTURACION_ELECTRONICA_DIAN.md`, `STUCK_UPDATE_GUIDE.md`, `openspec/changes/dian-direct-einvoice/`, `openspec/changes/tips/`. Keep them out of the PR.
