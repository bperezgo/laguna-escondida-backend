# support-documents Specification

## Purpose

Lets a user create support documents (documentos soporte) for recurring providers by reusing the provider data already recorded on the organization's earlier documents.

## Requirements

### Requirement: Previous providers can be listed
The system SHALL return the providers recorded on the organization's support documents, each with document number, document type, name and email, ordered from most to least recently used. Deleted documents SHALL NOT contribute providers.

#### Scenario: Providers ordered by last use
- **GIVEN** a document for Ana in October and one for Luis in November
- **WHEN** the providers are requested
- **THEN** the response lists Luis first and Ana second, each with number, type, name and email

#### Scenario: No previous documents
- **WHEN** the organization has no support documents
- **THEN** the response is successful with an empty list

#### Scenario: Deleted document
- **GIVEN** a provider whose only document is deleted
- **WHEN** the providers are requested
- **THEN** that provider is not listed

### Requirement: Each provider is listed once
The system SHALL identify a provider by document type plus document number, ignoring dots, spaces and dashes in the number, and SHALL list each one once with the data exactly as written on their latest document.

#### Scenario: Data changed over time
- **GIVEN** two documents for the same CC with different emails
- **WHEN** the providers are requested
- **THEN** the provider appears once, with the email from the later document

#### Scenario: Number written differently
- **GIVEN** an earlier document for CC `1.020.304` and a later one for CC `1020304`
- **WHEN** the providers are requested
- **THEN** one provider appears, with number `1020304`

#### Scenario: Same number with another type
- **GIVEN** one document for CC `1020304` and one for NIT `1020304`
- **WHEN** the providers are requested
- **THEN** two providers appear

#### Scenario: NIT with and without check digit
- **GIVEN** one document for NIT `900123456-7` and one for NIT `900123456`
- **WHEN** the providers are requested
- **THEN** two providers appear

### Requirement: Only authorized users of the organization read providers
The system SHALL return providers only to an authenticated user allowed to create support documents, and only those of that user's organization.

#### Scenario: Another organization's providers
- **GIVEN** organizations A and B, each with support documents
- **WHEN** a user of A requests the providers
- **THEN** no provider that only B has used is returned

#### Scenario: Role without permission
- **WHEN** a user whose role cannot create support documents requests the providers
- **THEN** the request is refused with 403 and no provider data

#### Scenario: Unauthenticated caller
- **WHEN** the providers are requested without a valid session
- **THEN** the request is refused with 401

### Requirement: The form offers previous providers
The support document form SHALL open the list of previous providers when the user enters or clicks the document number or name field, showing each one's name, type, number and email. Text in the field SHALL filter the list by that field: names ignoring accents and capitals, numbers ignoring dots, spaces and dashes.

#### Scenario: Clicking the empty name field
- **WHEN** the user clicks the empty name field
- **THEN** every previous provider is shown, most recently used first

#### Scenario: Filtering by name
- **GIVEN** a previous provider named `José Peña`
- **WHEN** the user types `jose pena` in the name field
- **THEN** that provider is shown

#### Scenario: Filtering by number
- **GIVEN** a previous provider with number `1.020.304`
- **WHEN** the user types `10203` in the number field
- **THEN** that provider is shown

### Requirement: Selecting a provider fills only their data
Selecting a provider in the form SHALL replace the document number, document type, name and email with that provider's data, leave them editable, and leave the payment code and items unchanged.

#### Scenario: Provider selected
- **GIVEN** a form with a payment code and one item already entered
- **WHEN** the user selects a provider
- **THEN** number, type, name and email are filled in, and the payment code and item are unchanged

#### Scenario: Editing after selecting
- **GIVEN** a selected provider
- **WHEN** the user changes the email and creates the document
- **THEN** the document is created with the changed email

### Requirement: Providers can still be typed by hand
The form SHALL accept a provider typed by hand whether or not the list has a match or could be loaded.

#### Scenario: New provider
- **WHEN** the user types a number and name that match no previous provider
- **THEN** no list is shown and the document can be created with the typed data

#### Scenario: List cannot be loaded
- **WHEN** loading the previous providers fails
- **THEN** the form says the previous providers could not be loaded, and the document can be created by typing the data
