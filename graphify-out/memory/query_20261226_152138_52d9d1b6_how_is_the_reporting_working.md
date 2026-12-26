---
type: "query"
date: "2026-12-26T15:21:38.782588+00:00"
question: "how is the reporting working"
contributor: "graphify"
outcome: "dead_end"
source_nodes: ["U10 Reports and instrumentation"]
---

# Q: how is the reporting working

## Answer

Expanded from graph vocabulary: reports, owner, cinema, admin, payment, refund. The current main checkout index gives U10 Reports and instrumentation at the project plan (L541); it predates the implementation. Verified local codex/backend-reporting commit 064da4c separately. Authenticated owner and admin report routes run scoped PostgreSQL queries in one repeatable-read transaction. Cinema dates use local timezone and platform dates use UTC. Attendance uses show start and excludes cancelled shows; financial events use their own dates, and current outstanding refunds are separate. For implementation questions use the reporting branch files until its graph is indexed.

## Outcome

- Signal: dead_end

## Source Nodes

- U10 Reports and instrumentation