# Changelog

## v0.9.0 — 2026-12-09

- Add typed workspace Setup duplication with signed prepare, commit and status calls. Recover an uncertain commit by replaying the original ticket and exact copy name.

## v0.8.0 — 2026-12-09

- Add `StudioTransferClient.GetStudioSetupScenes` to read the saved default, revision and ordered scene choices with workspace read consent.

## v0.7.0 — 2026-12-08

- Add signed Studio default-scene prepare, status and commit methods with explicit replay. Recognize workspace edit consent in response models.

## v0.6.0

- Add a dedicated Studio draft transfer client. After a lost commit response, check the signed intent status before explicitly replaying the same transfer.

## v0.5.2 — 2026-11-30

- Recognize Studio draft creation and rename in workspace OAuth responses. Ordinary OAuth request scopes remain unchanged.

## v0.5.1 — 2026-11-20

- Recognize explicitly consented `broadcast.get` in MCP metadata and owner grant
  response scope validators. Add the optional typed workspace probe profile so
  strict decoders can retain it without widening ordinary OAuth request scopes.
- Synchronize the canonical workspace-read contract and generated models. MCP
  protocol routes remain excluded from the ordinary REST client. This model
  update does not enable tools, select a workspace or change existing grants.

## v0.5.0 — 2026-11-19

- Preserve existing public generated enum names when new Broadcast metadata
  values collide, with a complete v0.4.0 API compatibility baseline test.

- Add 21 generated REST broadcast operations and shared domain models. Preserve
  signed Setup mutation bytes with explicit raw-body options, null channel
  results and the existing no-automatic-retry policy.

- Add reusable Broadcast Studio SSH command builders for Setup reads and signed
  writes, YouTube lifecycle controls and publisher status/stop. Add bounded
  lifecycle, document and durable-receipt decoders without automatic retries.

## v0.4.0 — 2026-11-02

- Use response-only `OAuthGrantedScope` values for `OAuthGrant.Scopes`, including
  MCP staging and rename scopes. Ordinary authorization request scopes retain
  their existing vocabulary.
- **Source migration:** change grant construction and scope assignments from
  `[]OAuthScope` to `[]OAuthGrantedScope`, update response-scope constants and
  recompile consumers. Grant JSON representations remain unchanged.
- Refresh the pinned canonical contract to 89 REST operations and 111 schemas,
  including safe queue staging and distinct MCP issuer/probe response models.
- Add response decoding, strict scope separation and wire round-trip regressions.
- Update isolated code-generation dependencies while retaining byte-identical
  generated output and the existing SDK runtime dependencies.

## v0.3.1 — 2026-10-26

- Add chainable, value-returning `With...` methods for every generated REST
  query field, including limits, cursors, search terms and asset kinds.

- Use named types for decoder payloads, generated nested objects and union
  discriminators instead of inline structs.

- Add typed query encoding through `Options.Params` and generated operation
  parameters, so callers can use structs instead of constructing query maps.
- Allow resource methods and whole-book iterators to omit unused options. Direct
  calls passing a single options pointer or nil still work; method values must
  now use a variadic `...*Options` function signature.
- Add `PollLiveEventsWithOptions`, defaulting to no cursor and a 25-second wait.
  The existing explicit-cursor polling method remains supported.
- Generate concrete string enums, typed nullable snapshots and empty-object
  request bodies instead of generic maps or interface fields. Code assigning
  variables to enum fields may need conversion to the generated enum type.

## v0.3.0 — 2026-10-20

- Move all resource operations, models, pagination and OAuth APIs from `rest`
  into the root `bibleit` package. Use `bibleit.NewClient(token)` or pass a custom
  HTTP client as its optional second argument. Credential revocation is available
  on the same client; empty credentials allow public discovery.
- Return a distinct `SSHClient` from `NewSSHClient`. Protocol decoders now return
  `CommandResponse`; SSH Live collections use `SSHLiveList`, `SSHLiveStack` and
  `SSHLiveStatistics` to distinguish them from resource models.
- Move contract generation inputs into `contract/` and document `go generate .`.

## v0.2.0 — 2026-10-20

- Add bounded whole-book cursor pagination (default 50, maximum 500) and lazy
  personal/organization Go page iterators for complete-book traversal.
  Detect unsafe traversal and preserve typed invalid, mismatched and stale cursor errors.

- Add personal quota/token metadata, organization directory/application status,
  personal library writes, whole-book reads and installed catalogue resources.
- Add conditional Live settings, statistics, retained-stack and audience-secret
  resource operations and atomic workspace bulk deletion.
- Keep `CreateLive.Name` source-compatible while allowing an omitted name.
- Preserve explicit credential scopes, ETags, native JSON and no mutation retries.
- Replace the Python REST generator with pinned `oapi-codegen` v2.8.0; generate
  OpenAPI 3.1 models and 88 resource-operation bindings from the finalized contract.
- Expose generated enum and union helpers, including typed Live event snapshots.
  Callers accessing former raw union fields should use the generated helpers.
- Preserve legacy SSH Scripture text while exposing optional localized content,
  references and complete source coordinates; reject partial coordinate metadata.
- Reject negative and overflowing retained-stack pop counts; preserve zero as
  the SDK's existing default-count shorthand.


## v0.1.0 — 2026-10-19

- Add the versioned `rest` package with 66 REST bindings, 83 schema models,
  the pinned canonical contract and a reproducible dependency-free generator.
- Preserve Problem Details and response metadata, stream binary transfers,
  forward ETags/idempotency keys, and decode bounded versioned Live event polls.
- Add a separate registered OAuth client for S256 consent URLs, metadata, code
  exchange, refresh rotation and revocation on the website origin.
- Remove the command-style HTTP transport. Command helpers require an explicit
  SSH executor; bearer credential clients only support CLI token revocation.
- Migrate examples and integration tests to REST; retain SSH decoding coverage.

## v0.0.4 — 2026-10-14

- Export `ErrIncompleteTerm` so streaming clients can buffer a multiline Live
  presentation field and retry `ParseRecord` without mistaking it for a failed
  subscription. Existing finite-response decoding remains unchanged.

## v0.0.3 — 2026-10-13

- Remove internal deployment and infrastructure records from public source and history.
- Retract v0.0.1 and v0.0.2 because their cached module archives retain those records.
- Retain the v0.0.2 public API and runtime behavior.

## v0.0.2 — 2026-10-13

- Add read-only organization directory and application status command builders and typed results, pagination cursors, and organization HELP. Retain future states and terminal organization_deleted without an organization ID.
- Organization membership is invitation-only; verification requests remain browser-managed and approval remains in Bibleit admin.

## v0.0.1 — 2026-10-11

Initial Go client release for Bibleit, requiring Go 1.27.1.

- Explicit API-token construction with `bibleit.NewClient(apiToken)` and the fixed
  HTTPS origin `https://bibleit.app`; no endpoint overrides or credential loading.
- Typed identity, API-token metadata, translations and reference catalogues,
  reading/search and Live results, retaining raw records and unknown fields.
- Browser-auth code exchange and credential revocation methods.
- Strict finite-response decoding, contextual requests, bounded request/response
  sizes, disabled redirects and explicit rate-limit/error metadata.

HTTP subscriptions require SSH; OpenSSH execution, streaming, browser opening
and credential persistence belong to the CLI. Requests support quoted whitespace
but reject embedded double quotes and control characters. Live secrets are
server-generated; custom SECRET SET is unsupported. Catalogue verse counts are
the highest source identifier, so omitted verse numbers remain gaps. See README
for the full behavior and current limits.

Historical service deployment evidence is maintained privately. Public client
compatibility fixtures remain in contract/.

This historical release is retracted. Use v0.0.3 or newer from the public module proxy.
