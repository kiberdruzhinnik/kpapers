# Spec Delta

## MODIFIED Requirements

### Requirement: Protect provider downloads
The CLI SHALL use the existing safe download policy for provider files, requiring HTTPS and public destination addresses and validating each redirect destination before connecting. It SHALL return redirects from each HTTP request to the validation loop rather than following them automatically.

#### Scenario: Provider returns a private download destination
- **WHEN** a PDF download URL or redirect resolves to a private or otherwise non-public address
- **THEN** the CLI rejects that download and reports a per-file failure without connecting to that address

#### Scenario: Provider redirects to an allowed public CDN
- **WHEN** a provider-issued HTTPS download URL redirects to another HTTPS destination that resolves to public addresses
- **THEN** the CLI validates the redirect target before connecting, then downloads the PDF from that destination
- **AND** the redirect does not fail because the previous hop's pinned dialer is still active
