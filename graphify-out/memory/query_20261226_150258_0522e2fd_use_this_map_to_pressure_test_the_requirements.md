---
type: "query"
date: "2026-12-26T15:02:58.595430+00:00"
question: "Use this map to pressure test the requirements"
contributor: "graphify"
outcome: "useful"
source_nodes: ["apps_backend_internal_repository_discovery_seatmap", "service_authservice_ownerapplicationstatus", "service_admission_bookings", "service_admission_redeem", "apps_frontend_src_app_withaccount"]
---

# Q: Use this map to pressure test the requirements

## Answer

Expanded graph terms: screening, seat, map, booking, ticket, admission, account, role, owner, access. Verified the public seat map route and authenticated reservation, paged booking history versus ticket validity and admission timing, and the distinction between owner workspace access and cinema assignment. Clarified app-wide navigation requirements for ticket shortcuts across history pages and showtime, legacy staff links, current access after role changes, and approved owners awaiting assignment. The existing active-session revocation decision remains a release dependency.

## Outcome

- Signal: useful

## Source Nodes

- apps_backend_internal_repository_discovery_seatmap
- service_authservice_ownerapplicationstatus
- service_admission_bookings
- service_admission_redeem
- apps_frontend_src_app_withaccount