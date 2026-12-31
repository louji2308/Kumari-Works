# Register ingestion · kw.csv.v1

Use only fictitious data. The backend validates a complete batch atomically. The shared mapping accepts 1–1,000 complete works and up to 8 MiB per snapshot. See [the CSV template](../examples/works.csv). On direct or automated imports, a rejected batch names the first failing row (by CSV line number with the header as row 1, or by 1-based record number for other formats), for example `Row 5: Amount needs review for precision or range`, and stores nothing without echoing row contents. Fields have a 250-byte limit. Preserve identifiers as text in spreadsheets. Keep a single currency and one item per work. All values on a row need a consistent cut-off. A bill register containing unknown gaps must be marked incomplete.

| Fields | Contract |
|---|---|
| code | Unique, stable work ID across imports, case sensitive |
| name, block, scheme | Work label, block code and scheme code. Use stable codes. The supplied examples use human-readable block strings |
| basis | running, single, milestone. monthly, service, advance and retention are captured as unsupported |
| progressBps, triggerBps | Integer basis points 0–10000. 3500 denotes 35%. Single demands full completion |
| estimatePaise, ratePaise | Integer paise. Positive rate. No rupee symbol or thousands separators |
| capQty | Positive approved cumulative quantity in the specified unit |
| measuredQty | Cumulative measured quantity. Above sanctioned scope requires revision |
| coveredQty | Quantity already billed externally, with no overlap with reservedQty or local converted allocations |
| reservedQty | External quantity in active drafts or submissions, excluding this local system |
| checked | Lowercase true or false for independent verification |
| qc | accepted, missing, rejected or not_required |
| scopeApproved, registerComplete | Lowercase true or false. Both matter even at 100% progress |
| revision | Positive integer per work. Advance for every correction and real refresh |
| agreement, bookRef, unit | Contract ID, measurement reference and fixed unit. Use a distinct synthetic pending marker for missing measurement references in the sample |
| asOf | ISO RFC3339 with offset, e.g. 2026-12-29T10:30:00+05:30. TEST_NOW allowed only in test mode |

Quantities use up to six decimal places, fewer than 10^12 units. Use 0.25 for fractional quantities. Prior plus externally reserved quantity cannot exceed measured quantity. Products must be exact whole paise within 9,007,199,254,740,991. Avoid values near this limit. Portfolio aggregate bounds still require testing.

## Input profiles

CSV, JSON, XML, Excel and database snapshots go through one register parser. The mapping identifier stays `kw.csv.v1` for compatibility. Every work needs all 22 fields. Unknown or duplicate columns are rejected. Names ignore spaces, underscores and case. The aliases `workCode`, `workName`, `agreementRef` and `measurementBook` map to `code`, `name`, `agreement` and `bookRef`. Explicit `progressPercent`, `triggerPercent`, `estimateRupees` and `rateRupees` columns accept at most two decimal places and convert to basis points or paise. Keep measurements in the agreement unit.

| Input | Import format | Payload |
|---|---|---|
| CSV | `csv` | UTF-8, comma separated, one header row. The header determines the column order. |
| JSON | `normalized_json` | One flat object or an array of flat objects. Keep identifiers as text. Use decimal strings for quantities to retain precision. |
| XML | `xml` | UTF-8 `<works>` containing `<work>` elements with one child element per field. No attributes, nested data or custom entities. |
| Excel | `xlsx` | [One literal worksheet](../examples/works.xlsx) with headers in A1–V1. Use text for dates and codes. No formulas, macros or external links. The archive must expand to at most 24 MiB. |

### Input profiles (administrator mapping)

Provider exports rarely use the register headers, units or labels. An administrator maps them with an input profile, which is applied before the canonical rules and never replaces them.

- **Draft and publish.** A data operator (`ingest`) saves a draft with `POST /mappings`. A different officer with `publish` reviews it with `POST /mappings/{id}/review` and quoted `If-Match`. The author cannot publish their own draft. One version per profile code is published at a time, and publishing a new version retires the previous one. Batches keep the profile they were read with, so retiring a profile never changes a batch already reviewed.
- **Use.** `POST /imports` takes an optional `mappingId` naming a published profile. The same bytes cannot be staged under a second profile, and publication re-reads the reviewed bytes with the reviewed profile.
- **Columns** (`columns`): register field to provider header. Headers match ignoring case, spaces and underscores, and a header can serve one field only. `ignore` lists provider columns to drop deliberately. Any other unknown column is still refused.
- **Units** (`scale`): `percent` for progressBps and triggerBps (`35%` or `35` gives 3500), `rupees` for estimatePaise and ratePaise (`₹1,50,000.00` gives 15000000 paise). At most two decimals. Nothing else is scaled.
- **Labels** (`values`): translate provider labels for basis, qc, checked, scopeApproved, registerComplete, unit, scheme and block. Other fields are never translated.
- **Timestamps** (`asOf`): `rfc3339`, `unix`, or a local layout with an IANA zone: `dd/mm/yyyy hh:mm`, `dd-mm-yyyy hh:mm`, `yyyy-mm-dd hh:mm`, and the same with seconds. The value is stored with its offset.
- **No guessing.** A mapped column that is missing from a record stays empty and is reported as missing information. A value that cannot be converted exactly is refused with its row number.
- **Size.** CSV, JSON and XML accept up to 64 columns, so ignored columns fit. Excel reads literal cells A to V only.

### Reviewed upload

In **Data sources**, sign in as `data` and choose a file. Check the preview and any issues. **Missing information** indicates a required field is absent, blank or null, including omitted trailing CSV fields. **Invalid data** covers malformed input, duplicates, invalid quantities and revision conflicts. Row numbers count records from one. Row zero identifies a file error. One issue per affected record is shown. Correct the file and stage a new batch. All publication is atomic.

A different officer (`pd`) opens the review queue, checks the first ten canonical records and the original bytes, then publishes the checksum. The API rechecks the digest, the version and the latest source state. Repeating an identical upload finds the existing batch. Downloaded files contain original, untrusted bytes. Restrict uploads to synthetic files from trusted operators.

For an authenticated event sender, use the same API. Reserve an import with `POST /artifacts` and the exact MIME, length and SHA-256. Upload via `PUT /artifacts/{id}/content` or the resumable chunks endpoint. Call `POST /imports` with register `sourceId`, `artifactId`, `mappingVersion` and the format above. Read `resourceIds[0]` from the job. Use `GET /imports/{id}` and its `/issues` endpoint for review. A separate publisher sends the preview checksum to `POST /imports/{id}/commit` with quoted `If-Match`. Each write requires a stable UUID idempotency key. See [the executable journey](../tests/journey.py).

### Configured snapshots

The worker trusts a configured snapshot as the upstream authority. It publishes validated snapshots directly. Use reviewed uploads for inputs needing approval. Retain the original bytes with the uploaded artifact or successful automated batch.

- Set `KW_SOURCE_FILE` to a supported file. Run `kw sync` for an immediate pull or `kw worker` for periodic reads. With no source configured, a sync request is refused with 409 and the scheduled worker does nothing. The register is not degraded. The development compose file loads the bundled synthetic register only in its one-time initializer, so later changes come from reviewed uploads.
- Set `KW_SOURCE_URL` to a configured HTTPS GET endpoint to override the file. The service can pass a bearer credential via `KW_SOURCE_TOKEN`. Test mode also accepts a local HTTP feed on 127.0.0.1. Run `python scripts/mock-source.py examples/works.csv` and select `http://127.0.0.1:8090/snapshot.csv` in a native test process.
- For PostgreSQL, supply a PostgreSQL URI in `KW_SOURCE_URL` via private runtime configuration. The source account needs SELECT on a dedicated view `public.kumari_register` with a `code` column and the remaining register fields above. Map the source schema in that view. The adapter uses a fixed ordered query, a read-only session, a ten-second timeout and verified TLS (`sslmode=verify-full` outside local tests). It reads at most 1,001 rows to detect oversize exports. A database export in any supported file format also works.

### Scheduled connectors

Administrators with publish authority create connectors in the desktop Data integration section, or with `POST /connectors`. The worker runs each enabled connector on its own interval (5 minutes to 7 days). Each run applies the published input profile named by the connector's key, and records the last attempt, the last success and a fixed error code. Nothing from a connector's address or file content is stored in the error text.

- `https_feed`: an HTTPS address with no credentials and no query string. The optional bearer comes from `KW_SOURCE_TOKEN`.
- `file_drop`: one file name inside `KW_SOURCE_DIR`, ending csv, json, xml or xlsx. Only regular files are read, up to 8 MiB.
- `postgres_view`: the view configured in `KW_SOURCE_DATABASE_URL`. A connector of this kind takes no address.

An outage (`FEED_UNAVAILABLE`) degrades the register as the configured source does, and the last-known-good works stay in place. A missing file (`FILE_MISSING`) or an unconfigured connector (`NOT_CONFIGURED`) records only its own code and leaves the register alone. Rejected data (`SOURCE_REJECTED`) puts the register in conflict until a valid snapshot arrives. A connector whose profile is no longer published records `NO_PROFILE` and applies nothing. Connectors never retire works that a later snapshot leaves out. Run now queues the connector for the next worker pass, and `kw connectors` runs every due connector once.

## Refresh and reconciliation

A repeated snapshot is a no-op. A new revision is mandatory for changed fields, including a fresh timestamp. Preserve agreement, rate, unit, basis, block, scheme, trigger and cap text exactly on refresh. For example, changing 1000 to 1000.0 may require independent review. A replay of a previously accepted automated snapshot skips its older, already processed records after a reviewed correction. A newly encountered revision regression fails validation. A valid partial feed cannot prove completeness. Keep one authoritative import path per environment to prevent stale file replay after a manual commit.

For a real connector, agree on endpoint access, ownership, cut-off, stable keys, pagination, cancellations, revised sanctions, matching between external and local bill lines, and a daily total reconciliation. Preserve original source versions separately from reviewed projections. Never invent a missing bill or turn an absent field into zero.

## Feed outages, freshness and provisional eligibility

These rules apply to the register feed (`kw.csv.v1`). Database migration `005_feed_state.sql` adds the state.

- **Feed outage** (the source cannot be fetched, or returns a non-200 status). The register status becomes `degraded`. Its last good snapshots are kept. The import cursor and the freshness watermark do not move. The feed reports a fixed `lastErrorCode` (`FEED_UNAVAILABLE`); no URL or response body is stored or logged.
- **Rejected data** (the feed is reachable but the content fails validation, or a revision or scope rule is broken). This is a conflict. The register status becomes `conflict` and eligibility is suppressed for every work at once. A valid snapshot clears it. An outage never sets `conflict`.
- **Freshness.** A work's watermark is its snapshot `asOf`. The limit is `runtime.freshness_hours` (default 48, range 1 to 168), set with `kw freshness <hours>`. The value is pending TNRD validation.
  - Inside the limit while the register is `degraded`: state `eligible_provisional`, `provisional: true`. Value is reported as `provisionalUnbilledPaise`, apart from `unbilledPaise`.
  - Outside the limit: state `uncertain`. Current eligibility is suppressed. Earlier decisions are kept with `current = false`.
  - Conflict or incomplete register: `uncertain` at once, whatever the age.
- **Authority.** While the register is not `current`, these are refused with 409 CONFLICT, "Source revalidation required": claim reservation, claim submission, revision, approval. Cancel and reject still work. Eligibility states other than `eligible_unbilled` are not accepted by these steps either.
- **Replay does not renew freshness.** An identical snapshot is skipped, so its `asOf` stays where it was. A changed row needs a newer revision and carries its own watermark. A replay of the same file during an expired period leaves eligibility suppressed.
- **Recovery.** Any successful apply clears `degraded` and `conflict`, then re-evaluates every work. Restoring confirmed eligibility needs a successful validation and a watermark inside the limit.
- **Feed listing** (`/sources`). `state` is `degraded` or `conflict` first, then `stale` when the register's watermark is outside the limit, then the stored status. `cursor` is the hash of the last applied file. `degradedSince` and `lastErrorCode` show the current outage.

Tested by `tests/recovery.py`: outage, provisional value kept apart, cursor unchanged, freshness expiry after a 7-day clock move, replay during expiry, restoration by a newer revision, and rejected data as conflict.

## Local verification overlay

Local measurement checks are kept apart from the register. Migration `006_verification.sql` adds an append-only table, `verifications`. Each row is one officer's check of one measurement. It records the scope fingerprint, unit, quantity, evidence ids and evidence digest, the register revision, the officer, the time and the reason.

- **The register is never written by a local check.** Before this change a check copied its quantity into the register snapshot. That is no longer done. Only a source revision changes register values.
- **Imports never touch verification history.** Rows are added by checks and are never changed or removed. A trigger refuses UPDATE, DELETE and TRUNCATE. `db/check.sql` tests this.
- **A check is current when all of these still hold:** the latest decision for that measurement is `verified`; the scope fingerprint (code, block, scheme, agreement, unit, cap, basis) is unchanged; the unit is unchanged; the quantity equals the register's measured quantity; the evidence digest (ids, revisions and states) is unchanged.
- **Unchanged fields keep checks.** A new revision that changes only other fields, such as the name, keeps the check.
- **Changed quantity, scope, unit or evidence need a new check.** The work shows `verification_pending`. A decided measurement takes another check only when its verification no longer matches the register.
- **No double counting.** Quantity always comes from the register's measured quantity. A local check adds no quantity. It only confirms the register's figure.
- **Register flag.** The register's `checked` value counts only while the work has no local verification history. After that, the local record decides.
- **Quarantine.** When the register says `checked` and an officer rejects the measurement, a conflict is opened. The work shows `disputed` and is suppressed until the conflict is resolved against the current source reference. Resolution does not change the rejected record.
- **Concurrency.** Every write takes the global advisory lock and the measurement's version (`If-Match`). Of two concurrent checks on one measurement, one succeeds and the other returns 412.
- **Independence.** The person who entered a measurement cannot check it. Two checks of the same measurement are not allowed unless the earlier one is stale.

Tested by `tests/journey.py`, in the closing "Local verification overlay" block: an unchanged-scope revision keeps the check; a changed quantity requires reverification; a rejection against the register flag is quarantined and resolved; a current verification cannot be overwritten; and two concurrent checks produce one success. The append-only guard is tested by `db/check.sql`.

Not covered: contradictions between two officers' checks of the same revision. The API does not allow a second check while the first is current, so that case cannot arise through the API. Authority rules for each step are fixed in code and still need department approval.
