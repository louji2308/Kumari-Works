# Import guide · kw.csv.v1

Use only fictitious data. The backend validates a complete batch atomically. Deliver UTF-8 CSV with one exact header row, 1–1,000 data rows and no blank cells. Fields have a 250-byte limit. Preserve identifiers as text in spreadsheets. Keep a single currency and one item per work. All values on a row need a consistent cut-off. A bill register containing unknown gaps must be marked incomplete.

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

## Three paths

1. In a native test process select KW_SOURCE_FILE. Run kw sync. For a new row clone KW-001 as KW-NEW, update the synthetic work and agreement identifiers, enter 850 for measuredQty and 500 for coveredQty, leave the rate unchanged. Expect an additional ₹4,37,500. Missing rows do not delete prior works.
2. Run `python scripts/mock-source.py examples/works.csv` in a separate terminal on the same host as native kw. Set `KW_SOURCE_URL=http://127.0.0.1:8090/snapshot.csv` and run kw sync or worker. The URL takes precedence over the file. A container's 127.0.0.1 refers to the container, so use the native method for this demo.
3. Use data to reserve an import artifact with MIME text/csv and its exact byte length and SHA-256. PUT bytes or send chunks. POST imports with the register sourceId, artifactId, mappingVersion kw.csv.v1 and format csv. Read resourceIds[0] from the returned job. Inspect the matching import and its issues. Use pd to commit the exact checksum with If-Match. See tests/journey.py for all calls. A malformed batch can fail before preview. The issues route does not produce exhaustive per-cell diagnostics.

For Excel, install scripts/requirements.txt and run `python scripts/xlsx-to-csv.py examples/works.xlsx converted.csv`. Use a fresh output path. The offline helper handles one small, trusted worksheet with literal cells. Use dates as text. Review the converted CSV before uploading. Do not expose this utility as a network endpoint.

## Refresh and reconciliation

A repeated snapshot is a no-op. A new revision is mandatory for changed fields, including a fresh timestamp. Preserve agreement, rate, unit, basis, block, scheme, trigger and cap text exactly on refresh. For example, changing 1000 to 1000.0 may require independent review. A failed worker pull marks the feed conflicted and suppresses eligibility. Restore the last valid feed, then publish corrections with higher revisions. A valid partial feed cannot prove completeness. Keep one authoritative import path per environment to prevent stale file replay after a manual commit.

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
