# Remaining work

The local English/Tamil web app and Go/PostgreSQL stack support synthetic register review, work and officer monitoring, billing eligibility, claim custody, district planning, policy review, settlements and reporting. Start with the [README](../README.md) and the [handover](HANDOVER.md) to run and verify the app.

| Scope | Remaining work |
|---|---|
| Android | Package the web assets and shared client with Capacitor. Verify reachable API configuration, WebView CORS, native sign-in, permission handling, offline account isolation, interrupted upload and retry behavior on physical devices. |
| Departmental pilot | Obtain approved TNRD access and sample exports, validate the authority matrix and calendars, reconcile source and financial records, and review Tamil terminology with native speakers. The [pilot gates](../backend/docs/gates.md) detail acceptance evidence. |
| Operational infrastructure | Establish authorized hosting and identity, private evidence storage and scanning, tested backups and recovery, notification delivery, monitoring, and capacity checks. |
| Additional business cases | Derive eligible contract bases, package and line rules, deductions and advanced settlement options from approved departmental terms and representative records. |
| External ML | Treat future ML as a separate advisory integration when an external service and a reviewed interface are available. Eligibility, authorization, approvals and financial records remain governed by the app's deterministic rules. |

The current handover covers local synthetic use. Android packaging, deployment, live departmental connections and ML integration are later work.
