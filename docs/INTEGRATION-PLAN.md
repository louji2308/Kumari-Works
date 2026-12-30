# Kumari Works · integration decisions

This summarizes the integrated local design. The original phased plan and decisions are preserved in this file's Git history (including commit `5cc1fcf`) and in [PHASES-3-8-PLAN.md](PHASES-3-8-PLAN.md) and [PHASE-8-PLAN.md](PHASE-8-PLAN.md). Earlier references to a demo profile, CSV-only ingestion and a read-only browser describe historical stages. See the [current handover](HANDOVER.md) for implementation and verification.

## Local design

| Area | Decision |
|---|---|
| Web UI | Render English and Tamil views from the API. Adapt navigation and content to desktop and phone widths. Show stale, loading, empty, permission and offline states. |
| Identity | Use enrolled username, password and authenticator-code sessions locally, with administrator-controlled invitations, enrollment, recovery, suspension/restoration and session revocation. Seeded test credentials support synthetic automation. Authorize each command and enforce resource scope in the backend. |
| Register | Normalize supported snapshots into one register profile and require independent publication review. Direct and automated rejections name the first failing row without echoing row contents; reviewed uploads record per-record issues. Preserve unknowns and provenance. Keep local evidence and verification separate from the imported snapshot. |
| Eligibility and claims | Determine eligibility from published source facts, evidence, supported deterministic rules and reservations. Record custody when files are sent and received. Retain immutable audit history and reject stale writes. |
| Settlements | Compare approved net amounts with matched credits and reversals. Preserve billing coverage when debt reopens. Treat locally entered test events as synthetic. |
| Planning and oversight | Base visit and intervention previews, queues, alerts and reports on current server records and active policy. Approval and publication remain permission-gated commands. |

## Domain boundary for future integrations

- A work may require multiple items, disjoint measured lots, multiple rates or package dependencies. Each approved contract type needs an explicit evaluator and tests against representative records. Unknown or unapproved rules cannot generate a bill.
- Official crosswalks must preserve work, claim, line, stage and transaction identifiers. Prevent locally covered items from counting again when they return through the source. Validate independent review, calendar-derived deadlines, escalation recipients and assignment authority with departmental owners.
- Local synthetic readiness reaches the mobile-width browser. Android, approved access, release infrastructure and the external ML interface have separate milestones in [NEXT.md](NEXT.md) and the [pilot checklist](../backend/docs/gates.md).
