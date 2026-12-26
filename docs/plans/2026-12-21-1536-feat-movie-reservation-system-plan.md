****---
title: Movie Reservation System - Plan
type: feat
date: 2026-12-21
topic: movie-reservation-system
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---
# Movie Reservation System - Plan

## Goal Capsule

**Objective** Customers can book seats together and enter a screening once, even when other customers compete for those seats or the application restarts during payment. Cinema operators can account for every ticket, charge and refund.

**Means** A React client, one Go backend instance, PostgreSQL and recoverable background work.

**Product authority** The approved first release below covers the reservation lifecycle and the cinema, administration and reporting operations that support it.

**Authority** The Product Contract governs customer outcomes. The Planning Contract governs implementation. Stop affected work if a change would relax inventory, financial or authorization guarantees.

**Execution** Four proposed sequential PRs. The implementer owns code, tests and release evidence. The operator triggers deployment.

[Technical design](#planning-contract) · [Frontend dashboards and pages](#frontend-dashboards-and-pages) · [Work breakdown](#implementation-units) · [Verification](#verification-contract) · [Completion criteria](#definition-of-done)

---

## Product Contract

### Summary

Customers will search for screenings, hold seats at checkout, pay and receive one group ticket. Cinema owners will manage inventory and resolve disruptions. Administrators will govern access and investigate exceptions.

### Problem Frame

Two customers can see the last seat at the same time. A payment provider can accept a charge just before the application crashes, then report success after another customer has booked the seat. The project must demonstrate that ownership stays unambiguous and that every charge remains traceable through recovery.

### Actors

- A1. **Customer** Browses screenings, books seats and manages personal bookings.
- A2. **Ticket verifier** Checks admission for assigned cinemas.
- A3. **Cinema owner** Manages approved cinemas, their shows, staff access and reports while retaining customer privileges.
- A4. **Admin** Manages platform operations, including the catalogue, cinemas, owners, users and booking investigations.
- A5. **Super admin** Holds admin privileges and controls administrator access and platform configuration.

### Requirements

**Identity and permissions**

- R1. Provide signup and login through Clerk. The application verifies the external identity and applies current local permissions on every protected operation.
- R2. A signed-in customer can apply for ownership. An admin can approve, reject, suspend or reinstate access. Rejected applicants can reapply.
- R3. Restrict owners to their own cinemas and verifiers to assigned venues.
- R4. Admins can manage users and cinemas, investigate bookings, view platform statistics and inspect audit history.
- R5. Only super admins can grant or revoke administrator access and change platform configuration. Preserve at least one super admin under concurrent changes.
- R6. Record the actor, time, affected resource and change for privileged actions, including owner decisions, role changes and layout changes.

**Catalogue, screens and discovery**

- R7. Admins can preview, import and manually refresh permitted metadata from TMDB or an equivalent provider. Prevent duplicate imports and preserve scheduled screenings during refresh.
- R8. Serve discovery and booking from local records during metadata provider outages.
- R9. Owners can define screens with custom rows, seat numbers, gaps, aisles and categories. Each layout edit creates a new version for newly scheduled shows.
- R10. Each show retains its assigned layout version. A physical seat has independent availability at each screening.
- R11. Owners enter start and end times, including any required turnaround time. Accept overnight shows with a positive duration and reject starts in the past.
- R12. Prevent overlapping shows on the same screen, including simultaneous scheduling attempts. Different screens can run concurrently.
- R13. Support case-insensitive substring searches on movie titles with city, cinema, genre, language, date, time, price and minimum available seat filters.
- R14. Paginate results and support ordering by popularity, release date and price. An available count does not promise adjacent seats.
  Display each show's available seat count as of the query time. Apply the minimum seat filter before pagination using the same availability rules as the seat map.
- R15. Load a seat map on opening a show and on manual refresh. Local selections confer no ownership.

**Reservation and pricing**

- R16. At authenticated checkout, reserve all requested seats together for five minutes. A seat for one screening can have at most one active reservation or valid booking.
- R17. On conflict, return the conflicting seats and refreshed availability. Retain still-valid selections locally without holding any seats.
- R18. Owners set prices by category per show. Calculate totals on the server using exact monetary arithmetic and show any changed price before payment.
- R19. Freeze each seat price and the total at successful reservation. Preserve the purchase amounts through price changes and refunds.
- R20. Apply deadlines using server time. Reclaim expired inventory during booking even when cleanup workers are unavailable. Delayed cleanup must respect newer ownership and payment deadlines.
- R21. Enforce seat limits, per-user active reservation limits per show, booking rate limits and abandonment cooldowns under concurrent requests. Exclude genuine payment failures from abandonment counts.
- R22. Bound concurrent booking work and waiting requests. Return retry guidance on overload while keeping discovery, existing bookings and payment status accessible.

**Payments and recovery**

- R23. Use Razorpay Test Mode for checkout, verification and refunds with [automatic capture](https://razorpay.com/docs/payments/payments/capture-settings/) for orders. Treat authorization as pending. Confirm a booking only after verifying capture against the expected order, amount and currency and checking eligibility under R27.
- R24. Payment started before hold expiry grants one bounded extension. Repeated submissions cannot restart that clock.
- R25. Permit one unresolved attempt per reservation. Reuse the attempt for duplicate submissions. A definitive failure permits a fresh attempt only while checkout time remains.
- R26. When the payment deadline passes with an unknown result, protect inventory for one bounded reconciliation window. During that window, check the provider and resolve the outcome.
- R27. Confirm only while the reservation still owns the seats and the show remains active. A definitive failure during final reconciliation releases the seats.
- R28. At the final deadline release unresolved inventory and continue financial reconciliation independently. Refund a late success without disturbing a subsequent owner.
- R29. Match every successful charge to one confirmed purchase or a tracked refund. Refund any extra successful charge. Duplicate or reordered notifications cannot repeat a financial effect or reverse a settled outcome.
  Each booking permanently identifies the verified payment attempt that funded its reservation. A reservation can produce at most one booking and an attempt can fund at most one booking. Cancellation refunds the funding charge.
- R30. Track pending, completed and failed refunds. Retry recoverable failures within configured limits and surface unresolved cases for admin investigation. Never refund more than the amount collected per charge.
  Create one full refund obligation per affected charge and its processing job in the same transaction that cancels the booking or identifies a refundable charge. For show cancellations, apply this rule within each booking batch. Financial workers contact Razorpay after commit and reconcile uncertain outcomes before retrying.

**Admission and disruption**

- R31. Provide booking history, payment and refund status, a confirmation email and one opaque QR code per confirmed group booking.
  After checkout, poll the backend for the signed-in customer's reservation status until a result is available or polling times out. On timeout, show a pending result with a link the customer can revisit before a booking exists. Verified Razorpay webhooks and reconciliation determine the outcome independently of the browser.
- R32. Verify the cinema, show, admission window and booking validity online. Admit the group once. Concurrent scans, cancellation and redemption must produce a single valid outcome.
- R33. Before a configurable cutoff, customers can cancel an entire unredeemed booking. Invalidate admission and release all booked seats together, then process a full refund asynchronously.
- R34. A scheduled show keeps its full seat list even if the owner publishes a different layout before the first sale.
- R35. Each confirmed booking retains the exact seats recorded at checkout.
- R36. Preserve the original reservation seats and their prices in booking history after cancellation and resale.
- R37. Show cancellation immediately blocks new reservations, confirmations and admission, even before individual bookings have been processed.
- R38. Resolve outstanding holds and payments, cancel affected bookings, refund charges and notify customers asynchronously. Show owners progress and outstanding exceptions.

**Durability and reporting**

- R39. Commit required background work alongside each business change. Recover unfinished work after a restart and track independent actions separately so an email retry cannot repeat a refund.
- R40. Report exact sales, occupancy, attendance, payment totals, pending refunds and completed refunds from PostgreSQL. Scope owner reports by cinema and provide platform-wide access to admins.
  Keep payment and refund states independent. A refund preserves the original collection outcome and references the specific charge it reverses. Derive net collections per currency by subtracting completed refunds from successful charges. Show outstanding refund obligations separately.
- R41. Use New Relic for logs, metrics, traces, alerts and trends such as conversion, abandonment and payment failures. Correlate operations without exposing secrets, ticket credentials or sensitive payment data.
- R42. Record request latency, throughput, errors, lock waits, connection pressure, rejected bookings, worker lag, memory and goroutine counts during reproducible load tests.

**Operational readiness**

- R43. Keep `GET /health/live` responsive without calling dependencies. Serve `GET /health/ready` with 200 only after initialization, while PostgreSQL responds within a bounded timeout and shutdown has not begun. Otherwise return 503 while reachable. Preserve `/status` for compatibility and omit internal error details from public responses.
- R44. Keep probes outside ordinary request admission limits. Outages of Razorpay, email or New Relic alone must not take unrelated operations offline.
- R45. On SIGINT or SIGTERM, withdraw readiness and stop admission, polling and scheduled work. Drain active requests and jobs before closing PostgreSQL and flushing telemetry within one configurable shutdown budget, initially 30 seconds. Recover unfinished work under R39.

### Key Flows

- F1. **Publish inventory.** An approved owner chooses a locally imported film, a screen layout, times and prices. Customers discover the show once scheduling succeeds. **Covers R2, R7–R14, R18.**
- F2. **Checkout.** Two customers may select the same seat. The winner sees the reserved total. The other customer can revise the group without losing unaffected selections. **Covers R15–R22.**
- F3. **Resolve a payment.** A timeout leaves the charge uncertain. The final deadline ends seat protection even if the provider is still unreachable. **Covers R23–R30.**

```mermaid
stateDiagram-v2
    [*] --> Held : Checkout succeeds
    Held --> Released : Hold expires
    Held --> Pending : Start payment
    Pending --> Held : Failed with checkout time left
    Pending --> Released : Failed without time left
    Pending --> Confirmed : Success while eligible
    Pending --> Reconciling : Unknown at payment deadline
    Reconciling --> Confirmed : Success while eligible
    Reconciling --> Released : Failure or final deadline
    Confirmed --> Redeemed : Valid scan
    Confirmed --> Cancelled : Full cancellation
```

The diagram follows seat ownership during an active show. A retry retains its existing deadline. Show cancellation overrides every open path under R37. After release, financial recovery continues under R28–R30.

- F4. **Cancel a screening.** Close admission immediately and track refunds and notices independently. **Covers R37–R39.**
- F5. **Reconcile a report.** An admin investigating a payment failure trend follows the affected booking into its charge and refund history. Owners see only their cinema's records. **Covers R3, R30, R40–R41.**

### Acceptance Examples

The counts below describe test inputs. They make no throughput claims.

| Example | Exercise | Observable result | Covers |
|---|---|---|---|
| AE1. | Send 1,000 eligible requests for the last seat with no other owner. | Exactly one hold succeeds. No waiting request can acquire the same seat during that hold. | R16, R22 |
| AE2. | Race A3–A4 against A4–A5. | The losing request owns neither seat. Its uncontested seat remains selectable. | R16–R17 |
| AE3. | Pause cleanup, pass a hold deadline, rebook and restart cleanup. | The second customer keeps the seat. | R20, R39 |
| AE4. | Change a price after selection, then again after the hold. | The customer sees the first change before payment. The second leaves the held price intact. | R18–R19 |
| AE5. | Submit Pay repeatedly, deliver a failure, retry successfully and replay old notifications. | Two logical attempts produce one confirmed booking at the agreed price. | R24–R25, R29 |
| AE6. | Keep a charge unknown beyond both deadlines, resell the seat and deliver late success twice. | The new owner keeps the seat. The first charge has one full refund obligation. | R26–R30 |
| AE7. | Crash after the provider accepts a refund but before the worker records completion. | Recovery accounts for the existing refund. Retrying an email causes no second payout. | R30, R39 |
| AE8. | Scan one valid QR concurrently at 1,000 gates, then repeat with a fresh booking racing cancellation. | One admission in the first run. In the second run, either cancellation or admission wins. | R31–R33 |
| AE9. | Cancel a show while a charge is pending and stop workers halfway through refunds. | No new admission or confirmation succeeds. On restart, progress accounts for every affected booking and charge. | R28, R37–R39 |
| AE10. | Two concurrent requests schedule overlapping intervals on the same authorized screen, including midnight. | Only one succeeds. The same interval on another free screen remains valid. | R11–R12 |
| AE11. | Schedule a show with layout V1. Publish V2 with a different row count before any sales, then schedule a second show using V2. | The first show still offers every V1 seat. Only the second uses V2. | R9–R10, R34 |
| AE12. | As an owner, request another cinema's reports and attempt to change its inventory. | Both requests are denied without disclosing restricted data or changing inventory. | R1–R4, R40 |
| AE13. | Submit concurrent holds near a user's limit, then process a declined payment. | Limits hold across requests and the decline does not count as abandonment. | R21 |
| AE14. | Interrupt telemetry while processing a sale and refund. | The exact report still matches the charge and refund records. | R40–R41 |
| AE15. | Refresh movie metadata and publish a new layout after booking. | Existing show times, seat assignments and historical prices remain unchanged. | R7–R10, R19, R35 |
| AE16. | Receive authorization, then a matching capture while the hold and show remain valid. | Authorization issues no ticket. Verified capture confirms one booking and issues one group ticket. | R23, R27, R31 |
| AE17. | Let polling time out, close the browser and deliver a verified capture within seat protection. | The timeout leaves payment pending. The customer receives confirmation and can reopen the status link to view the ticket. | R23, R27, R31 |
| AE18. | Pause financial workers and cancel a paid booking. Restart workers after checking the customer's refund status. | The cancellation immediately shows one pending refund with one durable job. Workers resume that same obligation. | R30, R33, R39 |
| AE19. | Confirm a ₹900 booking with attempt 901. A distinct ₹900 capture arrives for attempt 902 on the same reservation. | Refund 902 only. The booking stays valid and linked to 901. Both charges remain successful. Gross collections are ₹1,800, completed refunds ₹900 and net collections ₹900. | R29–R30, R40 |
| AE20. | Cancel the eligible booking from AE19 after the duplicate refund completes. | Refund 901 exactly once. The refund for 902 stays unchanged. Net collections reach zero when both refunds complete. | R29–R30, R33, R40 |
| AE21. | Pause cleanup with three seats available and one held. Search for at least four seats before and after the hold expires without extension. | The show is initially excluded. After expiry it appears with four available seats and the seat map agrees, even before cleanup runs. | R13–R15, R20 |
| AE22. | Saturate ordinary admission slots, then disconnect PostgreSQL and restore it. | Liveness remains 200. Readiness returns 503 during the outage and recovers without a restart. Public responses contain no database error text. | R43–R44 |
| AE23. | Send SIGTERM during checkout and an active job. | Readiness withdraws before draining. No new job is claimed. Committed work survives restart if the deadline interrupts processing. | R39, R45 |

### Success Criteria

- Exercise business rules with unit tests, real PostgreSQL integration tests, Go race detection and concurrent end-to-end scenarios. Verify persisted outcomes after each run.
- Exercise checkout and refunds end to end through the gateway sandbox. For failure cases the provider cannot trigger, test local recovery by delaying processing or replaying verified events. Distinguish these tests from sandbox results.
- Interrupt the application, workers and database access during processing. After recovery, account for every charge and outstanding task.
- Reproduce a sellout under increasing load. Report the workload, hardware, latency percentiles, throughput, rejections and resource use alongside a zero-oversell check. Separate expected conflicts from server errors.
- Measure when backpressure activates and verify unrelated reads remain usable. Set performance targets from the measured baseline.

### Key Decisions

- Atomic checkout (session-settled: user-directed — chosen over holding seats on selection because browsing leaves inventory available).
- One payment extension (session-settled: user-directed — chosen over strict expiry during payment because protects customers who started on time).
- Lazy expiry plus cleanup (session-settled: user-directed — chosen over worker-only release because worker downtime cannot strand seats).
- Bounded reconciliation (session-settled: user-directed — chosen over indefinite holds because limits the impact of a gateway outage).
- Sequential attempts (session-settled: user-directed — chosen over concurrent attempts because reduces duplicate charges).
- Single Go instance (session-settled: user-directed — chosen over multiple instances because isolates concurrency problems before scaling out).
- Bounded admission (session-settled: user-directed — chosen over a virtual waiting room because limits resource use without queue management).
- Full cancellation (session-settled: user-directed — chosen over partial cancellation because keeps one refund decision per booking).
- One external gateway (session-settled: user-directed — chosen over maintaining a separate payment simulator to keep the integration focused on one provider).
- Store the funding attempt in `bookings.payment_attempt_id` as a required, unique foreign key (session-settled: user-directed — chosen over inferring the charge from payment history so late captures cannot change which charge a cancellation refunds).
- PostgreSQL transactional outbox and polling workers (session-settled: user-directed — chosen over a message broker because keeps durable work in the same database).
- Manual seat refresh (session-settled: user-directed — chosen over live updates because checkout resolves conflicts).
- Booking limits and cooldowns (session-settled: user-directed — chosen over size limits alone because discourages repeated abandoned holds).
- One online group QR (session-settled: user-directed — chosen over per-seat tickets because simplifies admission at the cost of separate arrival).
- Manual show times (session-settled: user-directed — chosen over calculated durations because owners control turnaround).
- Asynchronous show cancellation (session-settled: user-directed — chosen over synchronous bulk refunds because closes sales immediately).
- Concurrency, load and failure tests (session-settled: user-directed — chosen over functional checks alone because demonstrates recovery under pressure).
- Owner applications (session-settled: user-directed — chosen over unrestricted self-service because admins control venue access).
- Two admin levels (session-settled: user-directed — chosen over equal admin privileges because limits who can grant authority).
- Versioned layouts (session-settled: user-directed — chosen over permanently fixed screens because owners can change seating for new shows).
- Fixed booking assignments (session-settled: user-directed — chosen over manual reassignment because scheduled shows keep their original inventory).
- Category pricing (session-settled: user-directed — chosen over one price per show because reflects seat differences).
- External authentication (session-settled: user-directed — chosen over local sessions because leaves application permissions under local control).
- Selective import (session-settled: user-directed — chosen over continuous catalogue sync because limits upstream dependencies).
- Use PostgreSQL `ILIKE` for title searches (session-settled: user-directed — chosen over hybrid search to keep the initial implementation simple).
- **8.2 — Live availability aggregation.** Compute available seats at query time from inventory ownership and reservation protection deadlines (session-settled: user-directed — chosen over stored show counters so expired holds count immediately without worker updates).
- **8.3 — Query-driven indexing.** Design performance indexes around known query patterns (session-settled: user-directed — chosen over minimal or aggressive indexing to balance read latency and write cost). Validate candidates on realistic data with `EXPLAIN (ANALYZE, BUFFERS)` and measure write throughput before and after indexing.
- New Relic trends and PostgreSQL reports (session-settled: user-approved — chosen over a dedicated analytics pipeline because keeps exact financial records independent of telemetry).

### Dependencies and Assumptions

The initial release uses React, Go and PostgreSQL. Clerk supplies identity, the catalogue provider supplies permitted metadata, and an email provider delivers confirmations and disruption notices. [Razorpay Orders](https://razorpay.com/docs/payments/orders/) can group multiple attempts under one order. Exercise [test webhooks](https://razorpay.com/docs/webhooks/validate-test/) separately from local recovery tests.

**Configurable proposals** Start with up to two extra payment minutes, six seats per hold and one active reservation per customer per show. Try a 15-minute cooldown after three abandonments in a rolling 30-minute window. These are tuning proposals. The five-minute base hold is agreed.

### Scope Boundaries

Defer multi-instance and multi-region operation, microservices, Redis, external brokers, live seat updates, virtual waiting rooms and dedicated search or analytics infrastructure. Exclude partial cancellations, dynamic pricing, offline scans, automatic seat allocation and live-money processing from this release. Per-show seat removal, broken-seat handling, seat reassignment and immediate revocation of already-issued Clerk sessions are outside project scope.

### Outstanding Questions

#### Parked features

- **Decision 8.1 — Hybrid movie search (option 4).** Revisit PostgreSQL full-text search for metadata and `pg_trgm` for typo-tolerant title matching, with combined relevance ranking.

**Planning assumptions** Use the existing Resend integration for email. Verify the sender and delivery settings before external testing. The proposed operating limits below are initial test settings. Hosting vendors and production credentials remain outside this plan.

---

## Planning Contract

### High-level design

Keep one backend process. A customer request can succeed without waiting for an email or a refund. The transaction that accepts an obligation also stores the work required to finish it.

```mermaid
flowchart LR
  UI[React client] --> API[Echo handlers]
  API --> S[Go services]
  S --> R[Repositories]
  R --> DB[(PostgreSQL)]
  S -->|After commit| RP[Razorpay Test Mode]
  RP --> W[Verified webhooks]
  CL[Clerk] --> W
  W -->|Inbox and jobs| DB
  DB -->|Leased work| P[Worker pools]
  P --> S
  P --> Mail[Resend]
```

**Repository baseline.** The Go entry point currently migrates at non-local startup. The server constructs Redis and Asynq clients, and closes PostgreSQL before stopping jobs. The React client prepends `/api` even to the health contract while Echo serves `/status` at the root. The frontend build installs dependencies and requires a local environment file. U1 removes these assumptions before CI runs.

### Key Technical Decisions

- KTD1. Extend the handler, service, repository and model packages in place. Use parameterized SQL with pgx v5 and Tern. The service owns begin, rollback and commit. Pass the same explicit DBTX executor to every repository call in a transaction. Require a transaction for locking methods and never fall back to the pool. (session-settled: user-directed — chosen over restructuring and generated queries to retain the existing layers and direct SQL control)
- KTD2. Use BIGINT identity keys, Go int64, composite junction keys, UTC timestamps and integer minor units with explicit currency. Proposed wire format: serialize all BIGINT identifiers as decimal strings at the JavaScript boundary to avoid precision loss. Use PostgreSQL ENUMs mirrored by Go constants. Go validates transitions under lock. (session-settled: user-directed — chosen over UUID keys, floating-point prices and trigger-based lifecycle rules to keep identities compact and transitions testable)
- KTD3. Materialize inventory at scheduling. Derive occupancy from its reservation reference and deadline. One immutable selection serves both hold history and booking entitlement. (session-settled: user-directed — chosen over sparse allocations and duplicated seat states to enable row locks without synchronizing multiple status fields)
- KTD4. Use Read Committed with pessimistic locking for writes, Repeatable Read for consistent multi-query reports and stronger isolation only for a demonstrated invariant. Bound lock waits and enforce deterministic ordering. Roll back on timeout, deadlock or serialization failure. No generic automatic transaction retries. (session-settled: user-directed — chosen over optimistic updates and generalized retries to make contention explicit)
- KTD5. Use business constraints for request deduplication. A lost checkout response can be recovered through the caller's active reservation. Never promise HTTP response replay. (session-settled: user-directed — chosen over an API idempotency table to avoid storing client responses)
- KTD6. One shared pgx pool, global nonblocking admission middleware, per-workload buffered channels and in-memory token buckets keyed by IP and authenticated user. Limiters expire when idle. (session-settled: user-directed — chosen over separate pools and adaptive admission to keep capacity control local)
- KTD7. Commit reference-only jobs in PostgreSQL with the originating write. Use fixed leases without heartbeats. Reclaim expired work with a new token. (session-settled: user-directed — fixed leases and a transactional job queue chosen over heartbeat renewal and message brokers to keep recovery database-backed)
- KTD8. Razorpay Test Mode is the sole gateway. Persist before synchronous initiation, accept verified webhooks through an inbox, and reconcile independently of browser polling. (session-settled: user-directed — chosen over a custom simulator and inline webhook processing to exercise real checkout and recover asynchronously)
- KTD9. Provision local identities through verified Clerk webhooks only. Store roles as a PostgreSQL ENUM array, publish server-managed Clerk claims, check permissions in services and scope SQL by ownership. (session-settled: user-directed — chosen over request-time provisioning and permission tables for a fixed role set)
- KTD10. Keep ts-rest and Zod authoritative. Test the generated OpenAPI contract against Echo. Use resource routes with explicit actions, direct JSON success bodies and standardized errors. (session-settled: user-directed — chosen over backend-generated contracts and universal envelopes to reuse the React client)
- KTD11. Instrument directly with the New Relic Go agent, Echo middleware, pgx tracer and Zerolog. Record business events after commit. (session-settled: user-directed — chosen over a new telemetry abstraction to extend the integrated stack)
- KTD12. Combine real PostgreSQL isolation, synchronized Go tests, native benchmarks, k6 and code-level plus infrastructure failure injection. (session-settled: user-directed — chosen over one test environment to cover both business races and process recovery)
- KTD13. Use static React hosting, one long-running Go container and managed PostgreSQL. Run a dedicated migration command before manually triggered deployments. (session-settled: user-directed — chosen over startup migrations and automatic deployment for explicit release control)

### Data model and integrity

Each unit introduces its tables through new ordered Tern migrations. Keep provider IDs distinct from local keys. Use non-cascading references for financial and booking history. Test ENUM array encoding on every pooled connection.

| Records | Identity and constraints | Important access paths |
|---|---|---|
| users, owner applications, verifier assignments, audit logs | Unique Clerk ID, roles default to CUSTOMER, unique user and venue assignment, retain identity tombstones | Application status, actor and timestamp |
| cinemas, screens, seat layouts, seats, categories | Owner and venue foreign keys, unique layout version per screen and seat label per version | Screen and selected layout |
| movies, genres, languages and link tables | Unique provider and external movie ID, composite membership keys | Case-insensitive title match and filter joins |
| shows, show pricing | Screen, pinned layout, start before end, one price per show and category | Movie and start time, screen schedule |
| show_seats | Primary key (show_id, seat_id), nullable reservation_id. Composite references through layout_id enforce matching show and seat layouts. Reference reservation by show and ID. | Seat locks, reverse reservation lookup |
| reservations, reservation_seats | User, show, state, original hold and effective protection deadlines, immutable price lines keyed by reservation and seat | Partial unique (user_id, show_id) for HELD, PAYMENT_PENDING and RECONCILING. Index outstanding deadlines separately. |
| payments, payment_attempts | Unique reservation per payment, unique gateway order, distinct provider payment IDs, at most one unresolved local attempt per payment | Payment history, uncertain outcomes and next checks |
| bookings, tickets, refunds | Unique reservation and unique funding attempt per booking. One ticket per booking, unique opaque token. Unique full refund per charge. | Customer history via reservations, refund status, admission lookup |
| webhook_events, background_jobs | Unique provider and event ID. Unique job type and deterministic operation key. | Pending due times and expired leases by category, completed-job retention |

Validate the chain from booking through funding attempt and payment to the same reservation while locked. Reject mismatches before insert. Use checked arithmetic, nonnegative amounts and like-currency totals. Preserve a successful charge independently of the booking and refund lifecycle.

### Transaction rules

1. Discover required IDs without taking locks. For inventory changes acquire locks in order: show, user, reservation, show seats, payment, attempt, booking, ticket, refund. Within each class sort by stable ID. Skip resources the operation does not touch. Acquire the needed strength initially.
2. Normal inventory writes share the show lock. Show cancellation and price edits take it exclusively. Serialize reservation creation for a given user. Lock relevant reservations before inventory, including prior owners and any active hold for this user and show.
3. Re-read ownership and evaluate server time after waiting. If discovery is stale, roll back and return a recoverable conflict. Never acquire an earlier lock out of order. Compute availability against one instant per read. A deadline is expired at equality.
4. Before inserting a replacement, transition any logically expired active row so the partial unique index admits the new row. Clear only inventory still pointing to that old reservation. Include all affected seats in the ordered lock set. Cleanup discovers candidates separately and rechecks the same predicates under lock.
5. Commit all requested seats and price lines or none. A failed group request must leave no new reservation, partial ownership or job. Reload conflicts after rollback. Start external work only after commit.
6. For simultaneous operations, the committed winner determines the next legal transition. Serialize cancellation and redemption on the booking. After a show cancellation commits, prevent further reservation, confirmation and redemption even if batch workers are down.

### State transitions and ownership

| Lifecycle | Allowed changes | Guard |
|---|---|---|
| Reservation | Follow F3 and the checkout diagram. Allow early release on show cancellation. | CONVERTED, EXPIRED and RELEASED never reopen. |
| Payment | PENDING to PAID on verified capture, or FAILED when no further attempt is possible. Track later financial evidence separately. | Refunds leave collection history intact. |
| Attempt | INITIATED to PENDING, UNKNOWN, SUCCEEDED or FAILED. Pending and unknown attempts may resolve. | Ignore stale regressions. Reconcile conflicting terminal evidence before applying a correction. |
| Refund | PENDING to PROCESSING, then confirmed success, pending confirmation, reconciliation or review. | Only a verified successful refund reduces outstanding liability. |
| Booking and ticket | CONFIRMED booking issues one VALID ticket. Cancellation invalidates it. Redemption makes it REDEEMED. | A redeemed ticket blocks customer cancellation. Validate the assigned venue, show and admission window on every scan. |
| Show | SCHEDULED to CANCELLED or COMPLETED. | Stop accepting sales when the show starts. Use configured venue times and convert timestamps to UTC. |
| Owner application | PENDING to APPROVED or REJECTED. Reapplication starts a new review. | Suspension and reinstatement affect owner access separately from application history. |

### Payment and job recovery

| Situation | Action |
|---|---|
| First Pay request | Lock eligible hold, create payment and attempt, record stable receipt, establish deadlines once and schedule reconciliation in one transaction. Commit before calling Razorpay. |
| Retry or lost response | Return the unresolved attempt. Recover the order by stored ID or [receipt lookup](https://razorpay.com/docs/api/orders/fetch-all/). Never blindly create a second order. Only a definitive failure permits another attempt within remaining time. |
| Browser completes checkout | Poll the authenticated reservation status every two seconds for ten seconds, then every five seconds up to thirty seconds. After that retain a pending link. Never issue a ticket from client input. |
| Provider callback | Verify original bytes before parsing. In one transaction deduplicate the event and schedule processing by inbox ID. Acknowledge only after commit. A duplicate receives success once the event is durable. Reject invalid signatures. |
| Verified capture | Normalize gateway replies, inbox events and reconciliation results through one Go transition path. Lock and verify order, charge identity, amount, currency, deadline, active show and all seats. Commit successful attempt, paid obligation, converted reservation, booking, ticket and confirmation job together. |
| Additional or late capture | Record the charge even when booking is impossible. Create its refund and job atomically. Distinguish a repeated event for the same charge from a distinct charge. Preserve contradictory evidence for reconciliation. |
| Uncertain charge | Check the provider about every 15 seconds during protection, including a check near the deadline. A pending reply reschedules work without spending the failure budget. Scan for stranded attempts and refunds every five minutes in batches of 100. Surface DEAD jobs for review. |
| Refund response lost | Use the persistent refund identity to check provider results before resubmission. When the outcome cannot be established, escalate for review and preserve the liability. A worker lease cannot guarantee one external effect. |

The proposed checkout clock starts at the five-minute hold. A timely first initiation allows up to two additional minutes. Reserve one further minute for an unresolved result. Persist absolute boundaries when protection starts. Compute the effective window even if a worker has not yet recorded RECONCILING. A definitive failure during normal payment returns to HELD only with time remaining and never resets the extension. Late notifications cannot revive ownership.

**Queue protocol.** Store job type, category, operation key, reference-only JSONB, status, attempts, next run, lease token, lease expiry, sanitized error and completion time. Use PENDING, PROCESSING, RETRY_PENDING, COMPLETED and DEAD. Claim one due or abandoned job per available worker with ordered `FOR UPDATE SKIP LOCKED`. Commit the fresh token and deadline before external work. For completion, rescheduling or failure, require the current unexpired token and verify affected rows. Fence dependent business writes in the same transaction. Stop stale workers and reconcile any external effect.

Use financial, operations and notification pools. Route Clerk synchronization and cancellation batches through operations. Prioritize deadline-sensitive reconciliation and payment webhooks within financial work while checking refund backlog age. Reschedule recurring work on its existing row. Apply full jitter between zero and the lesser of five minutes and five seconds doubled per retry. Start with five total attempts. Move permanent or exhausted work to DEAD and audit manual requeues. Remove only completed jobs in batches after 30 days. Recheck durable business records after deduplication keys expire. Preserve notification completion markers and document that ambiguous external delivery can still cause duplicate email.

### API and capacity conventions

| Surface | Routes under `/api/v1` | Rules |
|---|---|---|
| Discovery | `GET /movies`, `/cinemas`, `/shows`, `/shows/{id}/seats` | Offset pagination. Apply filters before slicing. Return availability and current price. |
| Checkout | `POST /reservations`, `GET /reservations/{id}/status`, `POST /reservations/{id}/payments` | Authenticated owner only. Recover an active hold by show. Never authorize from a caller-supplied user ID. |
| After purchase | `GET /bookings`, `GET /bookings/{id}/ticket`, `POST /bookings/{id}/cancel`, `POST /tickets/redeem` | Cursor history, ownership and venue checks. Keep QR secrets outside URLs and logs. |
| Operations | Cinema, screen, layout, price and show resources, `POST /shows/{id}/cancel`, `GET /shows/{id}/cancellation-status` | Scope every lookup and mutation. Return 202 for accepted bulk work. |
| Administration | Owner applications, role changes, catalogue imports, reports, audit and dead-job retry actions | Offset applications. Cursor financial, job and audit histories. Restrict sensitive actions by role. |
| Integrations | `POST /webhooks/clerk`, `POST /webhooks/razorpay` | Authenticate provider signatures separately from customer sessions. |

Use snake_case, direct resource responses, and `items` with `pagination` for collections. Start at 20 items, cap at 100. Allowlist sorting and append a stable ID tie-breaker. Bind opaque validated cursors to sort and filters. Map errors to stable code, message, status, request ID, optional field errors and safe details. Distinguish 409 inventory conflicts, 422 invalid selections, 429 rate or cooldown limits and 503 overload or transient lock contention. Return retry guidance where safe. Never retry a financial mutation just because a response is missing.

**Initial experiment settings.** Global limit 500 in-flight requests, shared database pool 50, buffered channels for 25 reservation, 10 payment and 3 report operations. Run 2 financial, 1 operations and 2 notification workers. Start with a 500 ms admission wait, two-second reservation request deadline and 300 ms seat lock timeout. Use 200 ms for ticket locks, 500 ms for financial and cancellation locks and one second for show cancellation. Do not hold a database connection while waiting for admission. Global capacity does not reserve room for reads. Measure mixed-load starvation before claiming R22.

Use a 30-second lease and 20-second execution budget including at most ten seconds per provider request. Back off empty polls with jitter from 250 ms to five seconds and reset after a successful claim. These are tuning inputs, not measured results.

### Frontend dashboards and pages

The customer site serves discovery and booking. The owner and admin workspaces open on dashboards that link to the work each role can do. Verifiers open directly to admission. Super admins use the admin workspace with additional navigation for administrator access and platform settings.

The paths below are proposed browser routes. Keep existing query links for selected screenings, checkout status, tickets, booking history, admission and screening cancellations working as pages move. Use Clerk for sign-in and sign-up. Carry the chosen screening or requested protected page through sign-in. Use role and cinema scope to present navigation, and enforce permissions in the backend on every protected read or action. A bookmarked page must handle an access denial.

#### Public site and customer account

| Page | Proposed route | What the user can do | Delivery |
|---|---|---|---|
| Screenings | `/` | Browse and filter films and showtimes. Compare cinemas, times, prices and availability. | Existing. U6 |
| Screening and seats | `/screenings/:showId` | View the chosen screening, sign in before picking seats, refresh availability and review the estimate. | Existing via query link. U5–U6 |
| Checkout and confirmation | `/checkout/:reservationId` | Review the hold and server total, pay, reopen status and follow the confirmed booking to its ticket. Show pending, incomplete and expired states on this page. | Existing checkout summary and status. U7–U8 |
| Booking history | `/account/bookings` | Review personal bookings with seat and price snapshots, payment and refund status, and eligible cancellation. Use this as the customer account landing page. | Existing via query link. U9 |
| Booking detail and ticket | `/account/bookings/:bookingId` | Review one booking, see cancellation and refund status, and present the single group QR when valid. | Ticket exists. Detail view still needed. U9 |
| Cinema ownership application | `/account/owner-application` | Apply, check application status and reapply after rejection. Approved users can enter the owner workspace. | Planned. U3 |

#### Cinema owner workspace

| Page | Proposed route | What the owner can do | Delivery |
|---|---|---|---|
| Owner dashboard | `/owner` | Pick an assigned cinema, see upcoming screenings and active cancellations, and open scheduling or reports. If approval is current and no cinema is assigned, show that state. | Cinema selection and upcoming screenings exist. Cancellation and report summaries remain planned. U3–U4, U9–U10 |
| Cinemas and screens | `/owner/cinemas/:cinemaId/screens` | Browse screens at the selected cinema, see current layout versions and create a screen. | Screen creation and layout selection exist in the dashboard. Dedicated page planned. U4 |
| Seat layout editor | `/owner/cinemas/:cinemaId/screens/:screenId/layout` | Define rows, labels, gaps, aisles and price categories. Review and publish a new version for future screenings. See which version is already in use. | Starter layout exists in the dashboard. Full editor planned. U4 |
| Screenings | `/owner/cinemas/:cinemaId/screenings` | Browse scheduled and cancelled shows. Filter by date and screen and open a show or start scheduling. | Planned. U4, U9 |
| Schedule a screening | `/owner/cinemas/:cinemaId/screenings/new` | Pick an imported film, a screen and a published layout. Enter local start and end times, set each category price, resolve overlap feedback and publish. | Exists in the dashboard. U4 |
| Screening details | `/owner/cinemas/:cinemaId/screenings/:showId` | Review the pinned layout and current inventory, update prices for future reservations, or confirm cancellation and monitor holds, bookings, refunds and exceptions. | Cancellation and progress exist via query link. Full detail planned. U4, U9 |
| Staff access | `/owner/cinemas/:cinemaId/staff` | Assign or remove ticket verifiers for this cinema and see current assignments. | Planned. U3 |
| Cinema reports | `/owner/cinemas/:cinemaId/reports` | Review sales, occupancy, attendance, payments and refunds by date range in the cinema's local time. | Planned. U10 |

#### Ticket verifier workspace

| Page | Proposed route | What the verifier can do | Delivery |
|---|---|---|---|
| Admission | `/admission` | Choose an assigned cinema and screening, scan a group QR and see the online result. Indicate admitted, already used, ineligible or unable to verify when the API can safely distinguish those outcomes. | Basic code entry exists. Assigned-show picker and scanner interface planned. U3, U9 |

#### Admin and super admin workspace

| Page | Proposed route | What the operator can do | Delivery |
|---|---|---|---|
| Admin dashboard | `/admin` | See owner applications awaiting review, platform totals and unresolved refund or job exceptions. Open the relevant queue from each count. | Movie import and cinema setup exist. Overview and queues remain planned. U3–U4, U10 |
| Movie catalogue | `/admin/movies`, `/admin/movies/:movieId` | Browse local movies, inspect imported metadata and refresh an existing record without losing scheduled screenings. | Planned. U4 |
| Add movie | `/admin/movies/import` | Enter a TMDB ID, preview the metadata and confirm import. Link to the local record if it already exists. | Preview and import exist in the dashboard. Link depends on the catalogue page. U4 |
| Owner applications | `/admin/owner-applications`, `/admin/owner-applications/:applicationId` | Review pending applications and approve or reject them. Suspend or reinstate owner access and see decision history. | Planned. U3 |
| Cinema management | `/admin/cinemas`, `/admin/cinemas/:cinemaId` | Create a cinema, set its name, city and time zone, associate its approved owner, and inspect its screens and status. | Creation exists in the dashboard. List and detail pages planned. U3–U4 |
| User management | `/admin/users`, `/admin/users/:userId` | Find accounts, review roles and current access, and suspend or reinstate users within the operator's authority. | Planned. U3 |
| Booking investigations | `/admin/bookings`, `/admin/bookings/:bookingId` | Find bookings and trace the associated seat hold, charge attempts, admission, cancellation and refund history. Show unresolved settlement for review. | Planned. U8–U10 |
| Platform reports | `/admin/reports` | Review exact sales, occupancy, attendance, payment and refund totals across cinemas. Use UTC reporting dates. | Planned. U10 |
| Audit history | `/admin/audit` | Filter privileged actions and inspect actor, time, affected record and recorded change. Link to the related record when access permits. | Planned. U3, U10 |
| Failed jobs | `/admin/jobs`, `/admin/jobs/:jobId` | Review exhausted background jobs and use the audited requeue action where permitted. | Planned. U2–U3, U10 |
| Administrator access | `/admin/access` | As a super admin, grant or revoke administrator roles. Show a clear result when the backend blocks removal of the last super admin. | Planned. U3 |
| Platform settings | `/admin/settings` | As a super admin, review and update the supported platform settings once their storage and validation rules are settled. | Planned. U3 and the relevant policy unit |

#### Navigation, dependencies and verification

- Use cinema names, screening times, film titles and booking identifiers where operators need to find and confirm a record. Keep cinema scope visible on every owner and verifier screen. Recheck the current selection when switching cinema or losing access.
- Use Inter and red primary actions throughout. Use cinema black and a cobalt-to-violet discovery header for browsing, with light pages for tickets, account management and staff dashboards. Keep navigation, filters and tables compact for operational work. Make admission usable on a phone. Give each filtered list loading, empty and retry states, and each protected page a path back after access is denied.
- Connect U3 to applications, assignments and administrator access. Connect U4 to catalogue import, cinema setup, layout publishing and scheduling. Connect U5–U9 to the existing booking, payment, ticket and cancellation screens. Connect U10 to dashboards, reports, audit reads and failed-job review. Expose missing authenticated routes and typed contracts in their respective units. The first U4 dashboard workflow uses registered admin inventory and owner scheduling routes.
- Verify the full handoff with role-scoped accounts. A customer applies, an admin approves the owner and imports a movie, the owner publishes a screening, a customer books, and a verifier admits the group. Check direct links after sign-in, cross-cinema access denial, cancellation progress, report totals and the last-super-admin rule. Use existing tests for the concurrent and financial outcomes behind those pages.

### Assumptions and decision gates

- **Provider feasibility.** Validate [Clerk claim refresh](https://clerk.com/docs/guides/sessions/force-token-refresh), [Razorpay order attempts](https://razorpay.com/docs/payments/orders/) and [webhook verification](https://razorpay.com/docs/webhooks/validate-test/) using test accounts. Verify how a local initiation maps to each distinct provider charge and how lost refund responses are queried. Keep unknown outcomes recoverable.
- **Policy inputs.** Use INR for test fixtures. Make customer cancellation cutoff and QR admission bounds relative to the scheduled screening configurable. Require explicit values before opening sales. Test just before, exactly at and just after each boundary. Proposed reporting convention uses cinema-local calendar days for owner reports and UTC for platform reports, with each captured charge and completed refund counted on its own event date.
- **Operations.** Validate managed PostgreSQL extension privileges before using a range exclusion constraint. If unavailable, serialize scheduling on the screen and check overlap within that transaction. Use a disposable environment for fault testing. No high-volume traffic against external providers.

---

## Implementation Units

Deliver in dependency order. Each feature unit includes its Tern changes, Go layers, route registration, shared schemas, client integration and tests as applicable. Paths below identify primary edit locations, including proposed new files. Build the verification harness incrementally from U1.

Implement the [workspace access API](#workspace-access-api) and [upcoming tickets API](#upcoming-tickets-api) together with the remaining backend work. Both can use the existing identity and admission services, and neither depends on the browser navigation changes. Use the same backend integration and OpenAPI verification for both endpoints.

| Unit | Outcome | Primary files | Depends on |
|---|---|---|---|
| [U1](#u1-foundation-and-contracts) | Foundation and contracts | `apps/backend/cmd/mrs/main.go`, `apps/backend/internal/server` | — |
| [U2](#u2-durable-background-work) | Durable background work | `apps/backend/internal/lib/job`, `apps/backend/internal/database/migrations` | U1 |
| [U3](#u3-identity-and-tenant-boundaries) | Identity and tenant boundaries | `apps/backend/internal/middleware`, `apps/backend/internal/service/auth.go` | U2 |
| [U4](#u4-catalogue-and-screening-inventory) | Catalogue and screening inventory | `apps/backend/internal/database/migrations`, `apps/backend/internal/lib` | U3 |
| [U5](#u5-atomic-reservation-engine) | Atomic reservation engine | `apps/backend/internal/service`, `apps/backend/internal/repository` | U4 |
| [U6](#u6-discovery-and-seat-maps) | Discovery and seat maps | `apps/backend/internal/repository`, `apps/backend/internal/handler` | U4, U5 |
| [U7](#u7-checkout-and-inbox) | Checkout and inbox | `apps/backend/internal/lib/payment`, `apps/backend/internal/handler` | U2, U5, U6 |
| [U8](#u8-settlement-and-refunds) | Settlement and refunds | `apps/backend/internal/service`, `apps/backend/internal/repository` | U7 |
| [U9](#u9-admission-and-cancellations) | Admission and cancellations | `apps/backend/internal/service`, `apps/backend/internal/repository` | U8 |
| [U10](#u10-reports-and-instrumentation) | Reports and instrumentation | `apps/backend/internal/logger`, `apps/backend/internal/middleware/tracing.go` | U9 |
| [U11](#u11-reliability-and-load-evidence) | Reliability and load evidence | `apps/backend/internal/testing`, `apps/backend/tests` | U6, U10 |
| [U12](#u12-release-and-recovery) | Release and recovery | `apps/backend/Dockerfile`, `compose.yaml` | U11 |

### PR 1 — Runtime and identity

**Waits on** No preceding PR.

### U1. Foundation and contracts

- **Goal** Run the service without Redis and publish one coherent API contract.
- **Requirements** R22, R39, R43–R45
- **Files** `apps/backend/cmd/mrs/main.go`, `apps/backend/internal/server`, `apps/backend/internal/database`, `apps/backend/internal/config`, `apps/backend/internal/router`, `apps/frontend/src/api`, `packages/openapi`, `packages/zod`
- **Approach** Remove Redis, Asynq and startup migration wiring, including config, email callers, test setup and dependencies. Expose serve and migrate up commands using embedded Tern files. Introduce DBTX, pool settings, shutdown signals and readiness state. Keep system paths outside /api/v1. Remove the frontend build’s install step and reliance on .env.local. Add PR checks for the workspace and backend. Fix the frontend double-prefix risk and check the contracts export path against compiled output.
- **Test scenarios** Start with PostgreSQL alone. Probe during startup, disconnect and reconnect the database and issue SIGTERM under load.
- **Verification** AE22–AE23. Compare the health contract including 503 against live Echo responses. Run the lifecycle suite again after U2.


### U2. Durable background work

- **Goal** Recover committed work after process failure.
- **Requirements** R30, R38–R39, R45
- **Files** `apps/backend/internal/lib/job`, `apps/backend/internal/database/migrations`, `apps/backend/internal/repository`, `apps/backend/internal/testing`
- **Approach** Implement the shared inbox, job schema, independent category pools and lease protocol. Add Tern migrations, atomic enqueue and claim, token-fenced updates, bounded retention, dead-job inspection and a scheduler that stops claiming before draining.
- **Test scenarios** Race two claims, expire a lease, attempt stale completion, exhaust retries and kill a worker after commit. Test retention with an older completed job and an unresolved one.
- **Verification** AE7, AE18, AE23. Verify one current owner, no lost work and no accepted stale completion. Repeat provider-specific cases after U8.


### U3. Identity and tenant boundaries

- **Goal** Provision Clerk users and isolate privileged actions.
- **Requirements** R1–R6
- **Files** `apps/backend/internal/middleware`, `apps/backend/internal/service/auth.go`, `apps/backend/internal/repository`, `apps/backend/internal/handler`, `apps/frontend/src`
- **Approach** Persist signed identity events before dispatch. Upsert by Clerk ID, handle replay and tombstones, preserve local roles, return ACCOUNT_PROVISIONING_PENDING before creation. Implement owner applications, verifier assignments, admin review, super admin grants and audit entries. Serialize last-super-admin changes on a common guard. Bootstrap the first super admin through a restricted operator action on a verified local identity. Check the principal’s current tenant scope in the same transaction as privileged mutations.
- **Test scenarios** Deliver profile updates out of order, replay creation after deletion, attempt cross-venue mutations and revoke two super admins concurrently.
- **Verification** AE12. Verify preserved financial references, role restrictions, one remaining super admin and audit records.

#### Workspace access API

- **Contract** Add authenticated, non-cacheable `GET /api/v1/account/workspaces` to the shared operations contract. Resolve the authenticated subject to a current, enabled local principal. Return only the eligible workspace keys and capabilities the client needs, including whether super-admin actions are available.
- **Eligibility** An active owner qualifies even with zero assigned cinemas. A verifier qualifies only with a current venue assignment. Admin and super-admin access share a single workspace. A customer with no staff access receives an empty set. Distinguish an unauthenticated request, pending account provisioning, denied access and a temporary service failure. Protected services continue to check permission and venue scope for every resource read and mutation.
- **Files** Reuse `apps/backend/internal/service/access.go` and the identity repository and model. Add a handler under `apps/backend/internal/handler`, register it in `apps/backend/internal/router/router.go` and update `packages/openapi/src/contracts/operations.ts` and both generated OpenAPI files.
- **Verification** Extend the router and identity integration tests. Cover customer-only access, an owner with no cinema, an owner scoped to one of two cinemas, a verifier with and without an assignment, combined admin and super-admin access, and a suspended account. Check the distinct error responses, cache policy and denial of out-of-scope reads and writes.

### PR 2 — Cinema inventory and reservations

**Waits on** PR 1 must merge before this group starts. No live deployment is required before merge.

### U4. Catalogue and screening inventory

- **Goal** Publish immutable per-show inventory.
- **Requirements** R7–R12, R18–R19, R34
- **Files** `apps/backend/internal/database/migrations`, `apps/backend/internal/lib`, `apps/backend/internal/repository`, `apps/backend/internal/service`, `apps/frontend/src`
- **Approach** Implement admin metadata preview, deduplicated import and explicit refresh. Create owner-scoped screens and immutable layout revisions. Pin the layout, validate category prices and generate all seat rows in the scheduling transaction. Leave the nullable ownership column empty until U5 adds the reservations table and composite foreign key. Use half-open time ranges and a per-screen exclusion constraint where supported.
- **Test scenarios** Try concurrent overlapping shows, back-to-back screenings, overnight schedules, a refreshed runtime, a provider outage and a new layout before sales.
- **Verification** AE10–AE11, AE15. Compare inventory count and seat IDs against the pinned layout and verify rollback on incomplete pricing.


### U5. Atomic reservation engine

- **Goal** Hold a whole group at one agreed price.
- **Requirements** R16–R22, R24, R34–R36
- **Files** `apps/backend/internal/service`, `apps/backend/internal/repository`, `apps/backend/internal/model`, `apps/backend/internal/middleware`, `apps/frontend/src`
- **Approach** Implement tables and deadlines from KTD2–KTD6. Deduplicate and validate requested IDs, check limits under the user lock, count abandonment by logical deadline even during cleanup outages, and separate provider failures. Persist price snapshots and report changed prices for consent before payment. Add active-hold recovery, local selection retention and expiry cleanup.
- **Test scenarios** Race customers for one seat and overlapping groups. Pause cleanup during expiry and price edits. Verify exact counts and snapshot totals.
- **Verification** AE1–AE4, AE13, AE21. Check committed rows independently of HTTP results. Run direct service races separately from HTTP overload tests.


### U6. Discovery and seat maps

- **Goal** Let customers find screenings and inspect current availability.
- **Requirements** R8, R13–R15, R20
- **Files** `apps/backend/internal/repository`, `apps/backend/internal/handler`, `apps/frontend/src`, `packages/openapi/src/contracts`
- **Approach** Build the title and show filters, escape literal pattern characters, join local metadata, aggregate counts in batches and share the effective availability rule with the seat map. Compute popularity from confirmed sales over a documented period. Exclude cancelled shows. Render selection locally with manual refresh.
- **Test scenarios** Check mixed-case titles, zero availability, ties across pages, a four-seat filter with three available seats, and disconnected metadata service.
- **Verification** AE11, AE15, AE21. Compare filtered pages to the full eligible set. Check query counts as page size grows.

### PR 3 — Payments and admission

**Waits on** PR 2 must merge before this group starts. No live deployment is required before merge.

### U7. Checkout and inbox

- **Goal** Initiate one recoverable Razorpay checkout and persist incoming evidence.
- **Requirements** R23–R29, R31, R39
- **Files** `apps/backend/internal/lib/payment`, `apps/backend/internal/handler`, `apps/backend/internal/service`, `apps/backend/internal/repository`, `apps/frontend/src`
- **Approach** Build the external gateway interface and Test Mode adapter. Store the receipt, payment, unresolved attempt and delayed check together. Invoke the gateway outside the transaction. Wire React Checkout, signed webhook intake, account-scoped status polling and the pending link. Keep public checkout disabled until U8 passes.
- **Test scenarios** Drop the order response, repeat Pay, replay a signed webhook, submit invalid signatures and close the browser before confirmation.
- **Verification** AE5, AE16–AE17. Assert durable inbox receipt precedes acknowledgement. Verify a pending order can be found after restart.


### U8. Settlement and refunds

- **Goal** Convert a valid capture once and account for every other charge.
- **Requirements** R23–R31, R35–R36, R39
- **Files** `apps/backend/internal/service`, `apps/backend/internal/repository`, `apps/backend/internal/lib/payment`, `apps/backend/internal/lib/email`, `apps/backend/internal/database/migrations`
- **Approach** Share one Go outcome handler across synchronous replies, inbox and safety scans. Implement the payment and job recovery table, permanent funding link, opaque ticket generation, confirmation email and durable refund obligations. Use a stable per-charge operation key. Preserve uncertain and exhausted outcomes for review.
- **Test scenarios** Reorder callbacks, verify amount mismatch, race expiry with capture, lose refund acknowledgement and restart. Repeat a successful charge with a different external ID.
- **Verification** AE5–AE7, AE16–AE20. Compare provider evidence, accepted charge, ticket, job identities and net collections after recovery.


### U9. Admission and cancellations

- **Goal** Admit each group once and unwind cancellations safely.
- **Requirements** R31–R39
- **Files** `apps/backend/internal/service`, `apps/backend/internal/repository`, `apps/backend/internal/handler`, `apps/frontend/src`
- **Approach** Add booking history, venue-scoped QR scanning and full customer cancellation. Lock affected records before validating state and timing. Cancel a show under exclusive lock, then process holds, uncertain charges and bookings in separate passes. Commit 25 records per batch with a stable cursor and reschedule the same job without spending retries. Report processing and settlement separately.
- **Test scenarios** Race 1,000 scans and then scan against cancellation. Stop midway through cancellation and replay the last batch. Keep a gateway response pending across the show cancellation.
- **Verification** AE8–AE9, AE18, AE20. Verify ticket invalidation, conditional seat release, no duplicate refund and correct operator progress.

#### Upcoming tickets API

- **Contract** Add authenticated `GET /api/v1/bookings/upcoming` to the shared commerce contract. Use one response shape for the two-row preview and the paginated list. Include the booking ID, display metadata, server time and admission closing time. A successful query with no eligible bookings returns an empty page. Return a distinct unavailable response when admission configuration cannot establish eligibility. QR credentials remain on the existing ticket endpoint, and booking history remains independently paginated.
- **Eligibility and paging** Query the signed-in customer's confirmed bookings for scheduled screenings with valid, unused tickets. Use the same configured closing cutoff as redemption. Include tickets before admission opens and after showtime while server time is strictly before closing. Sort by screening start and booking ID. Apply the existing bounded page size and account-scoped cursor conventions to that pair. The two-row preview can distinguish zero, one and several eligible tickets without a total count.
- **Files** Extend `apps/backend/internal/service/admission.go`, `apps/backend/internal/handler/admission.go`, `apps/backend/internal/router/router.go` and `packages/openapi/src/contracts/commerce.ts`. Regenerate both OpenAPI files.
- **Verification** Extend commerce and router integration tests. Cover zero, one and many results, eligibility beyond the first history page, tied screening starts across pages, the closing boundary, cancelled bookings and screenings, redeemed or invalidated tickets, unconfigured admission policy and account isolation. Verify that the history and QR endpoints still work.

### PR 4 — Reporting and release

**Waits on** PR 3 must merge before this group starts. No live deployment is required before merge.

### U10. Reports and instrumentation

- **Goal** Give owners exact reports and operators actionable diagnostics.
- **Requirements** R4, R6, R30, R38, R40–R42
- **Files** `apps/backend/internal/logger`, `apps/backend/internal/middleware/tracing.go`, `apps/backend/internal/service`, `apps/backend/internal/repository`, `apps/frontend/src`
- **Approach** Implement scoped financial, occupancy and attendance queries. Protect against join multiplication by aggregating charge and refund IDs independently. Expose reviewed retry actions with audit history. Trace worker transactions, gateway latency and inbox delay. Alert on unresolved financial work, dead jobs, backlog age and lock timeouts. Exclude secrets and high-cardinality metric names.
- **Test scenarios** Test a refund in a later reporting period, cross-owner reads, outage of telemetry and pending liabilities.
- **Verification** AE12, AE14, AE19–AE20. Reconcile each report to base records. Inspect redacted telemetry with forwarding on and off.


### U11. Reliability and load evidence

- **Goal** Demonstrate correctness and locate saturation.
- **Requirements** R1–R45
- **Files** `apps/backend/internal/testing`, `apps/backend/tests`, `tests/load`, `packages/openapi`
- **Approach** Build isolated PostgreSQL fixtures, synchronized races, worker restart and proxy fault suites, Go benchmarks and k6 scenarios. Exercise the release build with real commits. Capture query plans for search, inventory, worker claims and financial history.
- **Test scenarios** Run the full acceptance matrix with database interruption, stalled workers, overloaded admission, delayed payment outcomes and unavailable email.
- **Verification** AE1–AE23 and the workspace and upcoming-ticket API scenarios in U3 and U9. Publish the evidence specified in the Verification Contract with any failed invariants and affected operations.


### U12. Release and recovery

- **Goal** Deliver a reproducible, operator-triggered release.
- **Requirements** R22, R39, R41–R45
- **Files** `apps/backend/Dockerfile`, `compose.yaml`, `apps/frontend/package.json`, `.github/workflows`, `README.md`
- **Approach** Implement the release sequence below. Use a multi-stage image containing the runtime assets, static OpenAPI files and email templates. Configure local Compose and validate the clean CI build. Document environment keys without secrets.
- **Test scenarios** Rehearse a failed migration, an unready replacement, compatible image rollback, termination with pending jobs and capacity pressure.
- **Verification** AE7, AE9, AE22–AE23. Demonstrate a staging release and recovery, preserving prior committed data.

---

## Verification Contract

### Pull request checks

Use the repository's pinned Bun version at the root and Go toolchain from `apps/backend/go.mod`. Run backend commands from `apps/backend`. Add the named suites and CI jobs in their owning units. Commands below are intended checks, not results.

| Check | Invocation or procedure | Pass condition |
|---|---|---|
| Dependencies | `bun install --frozen-lockfile` and `go mod verify` | Reproducible installs without lockfile edits |
| Workspace | `bun run build`, `bun run typecheck`, `bun run lint` | Shared packages compile before consumers. No local secret file required. |
| Contract | From `packages/openapi` run `bun run gen`. From root run `git diff --exit-code -- packages/openapi/openapi.json apps/backend/static/openapi.json` | Both generated files match. Contract tests compare methods, paths, validation, response codes, JSON shapes and paging against the actual server. |
| Backend | `gofmt -l .` on owned Go sources, `go vet ./...`, `golangci-lint run`, `govulncheck ./...`, `go build ./...` | No formatting drift, build failures or unresolved actionable findings |
| Functional | `go test -count=1 ./...` and `go test -race -count=1 ./...` | Business rules and small synchronized contention tests pass without races |
| Integration | `go test -tags=integration -count=1 ./...` with Docker | Fresh migrations and upgrades from previous release succeed. Actual test counts are nonzero. No silent skips for unavailable dependencies. |
| Image | From root run `docker build -f apps/backend/Dockerfile -t movie-backend:test .` | Serve and migration commands run from the same image |

### Recovery and performance evidence

Use rollback fixtures for single-transaction tests. Give each multi-connection suite an isolated database in a shared Testcontainers PostgreSQL instance. Seed committed records before releasing the goroutine start barrier. Wait for all results with deadlines, record every unexpected error and inspect final state using a fresh connection. Keep the database running across backend restarts. A simultaneous start does not guarantee every interleaving, so repeat contention cases and report the run count.

- **Concurrency.** Verify AE1–AE4, AE8, AE10–AE13 and AE21. Confirm there are no overlapping valid seat owners, no partial groups and no expired owner displacing a newer one. Distinguish expected conflicts from lock timeouts and rejected requests.
- **Recovery.** Run a dedicated `go test -tags=integration,recovery -count=1 ./...` suite. Inject controlled failures at commit and external-response boundaries, use Toxiproxy for database delays and disconnects, and kill disposable processes during active leases. Verify AE5–AE7, AE9 and AE14–AE20. Separate replay evidence from Razorpay Test Mode receipts. Never use production tokens or live charges.
- **Performance.** Run `go test -run '^$' -bench=. -benchmem ./...` and `k6 run tests/load/mixed.js` against a dedicated build. Record commit, CPU, memory, PostgreSQL version, pool limits, fixtures and duration. Exercise smoke, baseline, ramp, spike and soak profiles, including 10,000 customer attempts for 200 seats. Stub external traffic at the test boundary and keep sandbox cases separate.
- **Evidence.** Capture R42 measurements and p50, p95 and p99 by operation. Compare query plans before and after candidate indexes. Report read availability under booking contention and whether global admission starves status requests. Any oversell, duplicate admission, lost financial obligation or unauthorized read fails the run regardless of throughput. Establish a baseline before setting formal SLOs.
- **Lifecycle.** Exercise AE22–AE23 with SIGINT, SIGTERM and forced termination. Verify probes bypass overload admission, work stops entering the queue consumers, and telemetry shutdown cannot indefinitely delay exit.

### Deployment and rollback

On a GitHub-hosted repository use Actions, otherwise carry the same stages to the selected CI runner. Run fast checks on pull requests. Schedule the expensive suites separately. Build immutable artifacts tagged with the commit SHA after merge. Deploy only on manual trigger.

1. Validate Test Mode keys, webhook URLs, managed database connectivity, email sender and telemetry redaction. Preserve secrets in the environment's secret store. Verify a restore point before destructive migrations.
2. Run `movie-reservation migrate up` once with migration credentials. Stop on failure. Keep the previous image compatible through additive schema changes, resumable backfills and later column removal.
3. Start `movie-reservation serve` with runtime credentials. Allow the previous process to drain under R45. One instance can have a brief interruption during replacement. Check readiness before routing requests or switching the static frontend.
4. Smoke-test discovery, hold, pending status, signed Test Mode checkout, ticket retrieval and cancellation. Inspect jobs and financial records. On failure restore the compatible application image and frontend, then repair incompatible schema changes forward. Never replay financial work blindly.

---

## Definition of Done

- Each unit has passing evidence for its named scenarios, including linked acceptance examples once dependent units land. Update schemas, contracts and operating instructions with each changed surface.
- R1–R45 and AE1–AE23 pass against the assembled release. Hybrid search stays deferred.
- Both navigation APIs pass the Go regression, race and PostgreSQL integration suites. Regenerate the shared and backend OpenAPI documents and verify the documented responses against the router.
- Verify the cross-role handoff and protected page checks in the [frontend page plan](#frontend-dashboards-and-pages).
- Provide a reproducible demonstration of last-seat contention, expired hold recovery, delayed payment, duplicate charge refund, one-time admission, cancellation during a restart and accurate owner reporting.
- Deliver CI results, representative benchmark output, recovery evidence and a staging deployment and rollback record. Describe any unverified external behaviour explicitly.
- Remove obsolete Redis and Asynq wiring, unused experiments, temporary failure hooks in production builds and test credentials. Keep fault injection isolated to tests.
