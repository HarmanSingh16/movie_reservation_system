---
title: App-wide Navigation and Entry Flow - Plan
type: feat
date: 2026-12-26
topic: app-wide-navigation
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---
# App-wide Navigation and Entry Flow - Plan

## Goal Capsule

**Objective** Guests can decide whether a screening has suitable seats, customers can reach their tickets quickly, and staff can go straight to the tools they need, including cinema and platform reports.

**Product authority** This plan governs app-wide landing, navigation visibility, sign-in return, and workspace entry. The [Movie Reservation System plan](2026-12-21-1536-feat-movie-reservation-system-plan.md) governs booking, admission, permissions, and reporting calculations.

**Means** Reuse the existing browser destinations, Clerk account controls, and public seat map. Use server-owned reads for current workspace access and ticket shortcut eligibility (KTD1–KTD5).

**Delivery** Four PRs cover public entry, customer navigation, staff workspaces, and dashboard reporting. Implement dashboard reporting on `codex/backend-reporting`. Verify the changes locally.

[Implementation units](#implementation-units) · [Verification](#verification-contract) · [Definition of done](#definition-of-done)

---

## Product Contract

### Summary

The customer site serves guests and signed-in customers, including staff visiting to book tickets. A separate staff workspace provides role-specific navigation and a direct route into operations.

### Problem Frame

The current header puts booking history, cinema ownership, and role-specific tools alongside public discovery. A staff member opening the public site may be booking a movie or starting work. A customer at the cinema may only need to pull up a ticket. Each needs an entry point that reflects the task at hand.

### Key Decisions

- **Public sign-in stays in the customer experience.** Governs R1, R4. (session-settled: user-directed — chosen over automatic workspace redirection or a chooser after public sign-in: a staff member may be visiting to book tickets.)
- **Staff entry lives in the account menu and in direct links.** Governs R10, R11. (session-settled: user-directed — chosen over a public header or footer link: staff can reach work without exposing staff entry in public navigation.)
- **The general staff entry remembers the last workspace.** Governs R13–R16. (session-settled: user-directed — chosen over a chooser on every visit or a fixed primary workspace: repeat visits open the most recently used work area.)
- **Sign-in starts at the first attempt to select a seat.** Governs R2, R3. (session-settled: user-directed — chosen over gating the seat map or waiting until checkout: guests can inspect seats together before signing in.)
- **Upcoming tickets get a header shortcut.** Governs R6–R8. (session-settled: user-directed — chosen over a permanent booking-history link or account-menu-only access: customers can reach tickets quickly at the cinema.)
- **Prospective owners start from their account menu.** Governs R9. (session-settled: user-directed — chosen over a public footer or direct-link-only entry: signed-in customers can start an application and find its status in the same place.)

### Actors

- A1. **Guest** browses movies and screenings before signing in.
- A2. **Signed-in customer** books seats, opens tickets, reviews booking history, and can apply for cinema ownership.
- A3. **Staff member** uses an authorized workspace as an owner, ticket verifier, admin, or super admin. Staff can also use the customer site as A2.

### Requirements

**Customer site and sign-in**

- R1. Open screening discovery for guests and signed-in users who visit the public homepage, including general sign-in started there by staff.
- R2. Let guests open a screening and inspect seat availability and prices on its seat map.
- R3. Prompt a guest to sign in when they first try to select an available seat. Return them to the same screening with refreshed availability and let them select a seat after sign-in.
- R4. Return users who sign in from a specific customer page or protected customer link to that destination, subject to access. Keep a guest on their current public page if they dismiss sign-in.
- R5. Provide discovery navigation and sign-in or sign-up for guests. Show the account menu to signed-in users in place of the guest authentication actions.
- R6. Include **Booking history** in the signed-in account menu, regardless of whether the customer has an upcoming ticket.
- R7. A confirmed booking for an active screening qualifies for the header shortcut while its ticket is valid and unused and the screening's admission window has yet to close. When exactly one booking qualifies, show **View ticket** and link directly to it, including after showtime while admission remains open.
- R8. Show **Upcoming tickets** in place of **View ticket** when several bookings qualify under R7. Count all qualifying bookings and order them by showtime, independently of booking-history pagination. Omit the header shortcut when none qualify.
- R9. Give signed-in customers with no owner application an **Apply for cinema ownership** entry in the account menu, except when they already have owner access. After submission, use **Owner application** to open the current status and any available action under the existing application policy.

**Staff entry and access**

- R10. Show **Staff workspace** in the customer account menu only for users with access to at least one staff workspace. Keep role-specific navigation within the staff area.
- R11. Support direct workspace links for bookmarks and invitations, including existing staff links as pages move. If sign-in is needed, return the user to the requested in-app destination and evaluate access there.
- R12. Use current local roles and venue assignments to decide which workspaces and destinations to show. If access is denied, show an access message and a way back to the customer site. An owner with active access and no assigned cinema can still open the owner workspace and see that no cinema is assigned.
- R13. Send users with exactly one accessible workspace straight to it from the general staff entry.
- R14. For users with multiple accessible workspaces, open the last-used workspace from the general staff entry. Show a chooser limited to accessible workspaces on the first visit or if the remembered workspace is no longer accessible.
- R15. Honor a link to a specific authorized workspace ahead of the remembered choice.
- R16. Let staff switch between accessible workspaces at any time from the staff navigation when more than one is available.
- R17. Show owner, admission, or admin navigation according to the active workspace. Super admins use the admin workspace with their additional authorized actions.
- R18. Provide **Browse movies** in the staff workspace to return to public discovery in the same signed-in session.

**Dashboard reporting**

- R19. Show cinema reports on the owner dashboard for the selected assigned cinema. Show platform-wide reports on the admin dashboard for admins and super admins.
- R20. Give both dashboards an accessible start and end date picker. Show the applicable reporting timezone and let staff apply a date range or correct invalid dates.
- R21. Show capacity, booked seats, admitted seats, sales, collections, completed refunds, net collections, and current outstanding refunds. Present financial figures by currency and label outstanding refunds as a current balance across dates.
- R22. Distinguish loading, empty, request failure, and access denial. Clear obsolete data when the account, cinema, or applied date range changes.

### Navigation visibility

| User state | Public landing or transition | Customer header | Account menu or workspace entry |
|---|---|---|---|
| Guest | Discovery or the linked public screening | Discovery, sign in, sign up | Sign-in prompt on seat selection (R1–R5) |
| Customer without a usable upcoming ticket | Discovery or the requested customer page | Discovery and account | Booking history and owner application when applicable (R4–R9) |
| Customer with one usable upcoming ticket | Discovery or the requested customer page | Discovery, account, and **View ticket** | Booking history and owner application when applicable (R6–R9) |
| Customer with several usable upcoming tickets | Discovery or the requested customer page | Discovery, account, and **Upcoming tickets** | Booking history and owner application when applicable (R6–R9) |
| Eligible staff on the customer site | Same landing rules as a customer | Same customer header | **Staff workspace** in addition to customer account entries (R10) |
| Staff in a workspace | Authorized role landing or direct destination | Active workspace navigation and **Browse movies** | Workspace switcher when multiple workspaces are accessible (R11–R18) |

### Key Flows

- F1. **From a showtime link to seat selection.** A guest opens the screening, compares seats and prices, then attempts to select a seat. After sign-in, the screening reloads with current availability. **Covers R2–R4.**
- F2. **From discovery to a ticket.** A customer opens the header shortcut and lands on the ticket or upcoming ticket list according to the number of qualifying bookings. **Covers R6–R8.**
- F3. **From a customer visit to staff work.** A staff member signs in on the public site and stays on the customer side. They enter work through the account menu, reach the appropriate workspace, and can return through **Browse movies**. **Covers R1, R10, R13–R18.**
- F4. **From a staff link to the intended destination.** A signed-out staff member follows a bookmark or invitation and signs in. The app opens the specified destination when access allows it and shows the access state otherwise. **Covers R11, R12, R15.**

```mermaid
flowchart TD
    Public["Public homepage or screening"] --> Customer["Customer site"]
    Customer -->|"First seat selection as guest"| SignIn["Sign in"]
    SignIn --> Seats["Return to the screening"]
    Customer -->|"Staff workspace in account menu"| General["General staff entry"]
    General -->|"One accessible workspace or valid last choice"| Workspace["Role workspace"]
    General -->|"Multiple workspaces and no valid last choice"| Chooser["Choose a workspace"]
    Chooser --> Workspace
    Direct["Staff bookmark or invitation"] --> Access["Sign in if needed and check access"]
    Access -->|"Allowed"| Workspace
    Access -->|"Denied"| Denied["Access message"]
    Workspace -->|"Browse movies"| Customer
```

### Acceptance Examples

| Example | Given and when | Visible result | Covers |
|---|---|---|---|
| AE1. | A guest opens a specific screening and tries to select an available seat. The seat sells during sign-in. | The guest sees the map before sign-in and returns to the same screening afterward. The refreshed map shows the seat as unavailable. | R2–R4 |
| AE2. | A customer has two qualifying bookings, then uses one ticket and later loses eligibility for the remaining booking. | The header first opens the showtime-ordered list, then links directly to the remaining usable ticket, then hides the shortcut. Booking history remains available throughout. | R6–R8 |
| AE3. | A cinema owner signs in from the public homepage and has only owner access. | Discovery stays open. The account menu opens the owner workspace directly, and **Browse movies** returns the owner to discovery while signed in. | R1, R10, R13, R17, R18 |
| AE4. | A user has owner and verifier access. They choose owner on the first visit and later switch to verifier. | The first general entry shows both choices. The next general entry opens the verifier workspace. An authorized owner bookmark still opens owner. | R14–R17 |
| AE5. | Open a bookmarked admission link while signed out. Sign in first as an assigned verifier, then repeat as a customer without staff access. | The verifier reaches admission. The customer sees an access message and return path, and the account menu omits **Staff workspace**. | R10–R12 |
| AE6. | A customer starts an owner application, submits it, and later receives owner access. | The account entry changes from an application action to application status. The staff entry appears when owner access becomes active. | R9, R10 |
| AE7. | A guest opens discovery and completes a general sign-in. | Discovery stays open. The account menu takes the place of **Sign in** and **Sign up**. | R1, R5 |
| AE8. | A customer's only qualifying booking is older than the bookings on the first history page. The screening starts while admission is still open. | **View ticket** opens that ticket before and after showtime. The shortcut disappears when admission closes. | R7, R8 |
| AE9. | An approved owner opens the staff workspace before an admin assigns a cinema. | The owner workspace opens and explains that no cinema is assigned. | R12, R13 |
| AE10. | An owner signs in with verifier saved as their last-used workspace from an earlier visit. Their account now has owner access only. | The general staff entry opens the owner workspace. With one workspace left, there is no switcher. An existing admission bookmark shows the access message. | R11–R16 |
| AE11. | An owner applies a single-day date range, then changes the selected cinema while a report request is pending. | The dashboard shows the selected cinema's data in its local timezone. The earlier request cannot overwrite the new report. An owner with no assigned cinema sees the existing empty assignment state. | R19, R20, R22 |
| AE12. | An admin selects a UTC date range that includes a refund completed after its original sale. Another refund remains unresolved. | The completed refund appears in the selected period. Net may be negative, currencies remain separate, and the outstanding refund is labeled as a current balance. | R19–R21 |
| AE13. | A staff member enters a reversed date range, loses access, or switches accounts while a report is loading. | The picker identifies invalid dates before sending a request. Access denial clears the report, and responses from the previous account cannot populate the current dashboard. | R20, R22 |

### Scope Boundaries

- This plan covers landing pages, global navigation, destination visibility, transitions between the public site and staff workspaces, and the reporting panels on the existing owner and admin dashboards.
- Detailed discovery, checkout and recovery screens, booking management, ownership review, auditorium scheduling, ticket scanning, and admin operations belong to their respective flows.
- Workspace-link handling starts when someone opens the link. Issuing invitations and granting staff access belong to staff administration.
- Reporting uses the existing backend calculations. Exports, additional report dimensions, and deployment are deferred.

<!-- ce-section: work-relationships -->
### How This Work Fits Together

This plan establishes the shared navigation for the broader frontend redesign. Detailed journeys can be explored separately.

- **Customer booking** shares the screening entry and sign-in return defined here. Its seat-selection, checkout, and ticket detail work can build on those transitions.
- **Cinema and staff operations** share the workspace entry, role navigation, and access states defined here. The tasks inside each workspace can be planned separately.

### Sources

- [Movie Reservation System plan](2026-12-21-1536-feat-movie-reservation-system-plan.md#frontend-dashboards-and-pages) for existing journeys, compatibility of customer links, and permissions.
- [Current app shell](../../apps/frontend/src/App.tsx) and [screening page](../../apps/frontend/src/Screening.tsx) for the navigation and seat-map behavior this plan changes.
- The [booking and admission service](../../apps/backend/internal/service/admission.go) separates paged booking history, ticket retrieval, and the configured admission window.

---

## Planning Contract

### Key Technical Decisions

- KTD1. **Centralize destination resolution in the existing frontend shell.** Resolve the surface and destination from the URL before choosing a layout or checking access. Recognize existing screening, reservation status, ticket, bookings, admission, cancellation, owner, admin and application links. Add `/staff` as the general entry, `/admission` as a direct verifier entry and an upcoming view on the booking-history destination. Keep existing entry URLs working, including discovery filter and screening context carried in query parameters. Use the resolved, app-owned destination for Clerk sign-in and sign-up return. **Covers R1, R4, R11, R15, R18.**
- KTD2. **Give the existing seat picker an explicit selection mode.** Keep a single seat-map renderer and public availability request. In guest mode the first eligible seat activation opens sign-in, and checkout is absent. On the transition to authenticated selection, reset local selection and refresh before accepting clicks. An account check in progress or unavailable sign-in leaves the map readable. **Covers R2–R5.**
- KTD3. **Extend the existing Clerk account menu.** Use the installed `UserButton.MenuItems` and `UserButton.Link` exports for app destinations and retain Clerk profile and sign-out controls. Read the existing owner-application status separately from tickets and staff access. While status is unknown, keep Booking history accessible and offer a retry on the application destination. **Covers R5, R6, R9, R10.**
- KTD4. **Query upcoming tickets independently of booking history.** Add a protected, additive `GET /api/v1/bookings/upcoming` in the existing admission service and commerce contract. Filter to the signed-in user's confirmed bookings, scheduled shows, valid unused tickets and server time strictly before admission closes. Use the same configured cutoff as redemption. Include tickets before admission opens, order by screening start then booking ID, and paginate on that pair with the existing bounded-page and account-scoped cursor conventions. A two-row preview establishes zero, one or several without a total count. Return only the booking ID and display metadata needed for navigation, including the server time and close time used to refresh the shortcut. QR credentials stay on the existing ticket read. **Covers R6–R8.**
- KTD5. **Use current local permissions for workspace discovery and entry.** Add a protected, non-cacheable `GET /api/v1/account/workspaces` through the existing auth service and operations contract. Derive the available workspace keys from the local principal and use existing venue scopes for specific destinations. Keep owner eligibility when no cinema is assigned and treat admin plus super-admin as one workspace. Check before mounting staff content, use the same read for the customer account entry, refresh on navigation and focus, and clear affected UI on denial or session change. Protected service reads and mutations continue to enforce authorization independently. **Covers R10–R17.**
- KTD6. **Store the last successful workspace per account in the current browser.** Store only the workspace key and scope the preference to the signed-in account. Use it only after the current access response confirms it is eligible. A specific link wins for that visit and becomes last used only after successful entry. If storage is unavailable, use the chooser for multiple workspaces. **Covers R13–R16.**

- KTD7. **Use the reporting API as the source of dashboard totals.** Reuse the authenticated frontend client and the shared reporting contract. Send the selected owner's cinema ID to the cinema endpoint. Use the platform endpoint in the admin workspace. The picker shows two inclusive calendar dates. Convert the displayed end date to the following calendar day for the API's exclusive `to` value, without shifting dates through UTC. Use the cinema timezone for owners and UTC for admins. Format exact minor-unit strings for display and keep each currency separate. **Covers R19–R22.**

### Routing and state boundaries

| Destination | Source of access or eligibility | Browser behavior |
|---|---|---|
| Public discovery and screening | Public discovery and seat-map routes | Open without a session. Preserve discovery context through Back and sign-in. |
| Existing checkout status, bookings, and ticket links | Existing authenticated commerce handlers | Preserve direct links and their sign-in return. Show the existing unavailable or denied state for inaccessible records. |
| Upcoming ticket list | New upcoming bookings read | Use the same eligibility query as the shortcut. Render a recoverable empty or error state and keep a path to Booking history. |
| Owner application | Existing authenticated status and application handlers | Select label from current application and owner status. Application failure leaves the rest of the account menu usable. |
| General staff entry | Current workspace set and per-account preference | Zero eligible destinations shows access unavailable. One opens directly. With several, open a valid preference or show the chooser. |
| Specific staff link | Current workspace set, then protected destination service checks | Honor the requested destination, including legacy links. Keep denied, loading, and temporary service-failure states distinct. |

The customer shell can render while protected reads are in flight. Key those reads by current account, cancel or ignore obsolete responses, and clear previous-account data on sign-out or account change. Use a single account-scoped ticket preview in the shell. Refresh after known booking changes, on focus and on reaching the earliest displayed close time. Derive each deadline from the server's as-of and close times. Hide the expired shortcut while rechecking the eligible set, and refresh the upcoming list if a ticket becomes unavailable while the customer opens it. A temporary ticket-summary failure leaves Booking history available. For staff, remove a denied destination from the current view and recheck eligibility so the chooser and account menu use the current set.

### Assumptions and dependencies

- Workspace preference is browser-local (KTD6). Cross-device preference sync requires a separate product decision.
- Use the local principal as the authority for workspace eligibility. The current header derives staff visibility from Clerk metadata.
- Verify refresh and direct navigation in the local frontend and backend environment. Preserve existing customer links while adding protected routes.
- Verify existing behavior with missing or pending account provisioning, unconfigured admission policy, and temporarily unavailable protected reads. Surface a recoverable state and avoid inferring eligibility from a failed read.

### Source anchors

- Frontend entry and sign-in return are in `apps/frontend/src/App.tsx`. Screening context is in `apps/frontend/src/api/discovery.ts`. The public seat renderer and authenticated checkout wiring meet in `apps/frontend/src/SeatPicker.tsx`.
- `apps/backend/internal/router/router.go` separates public discovery from authenticated commerce and operations. `apps/backend/internal/service/admission.go` owns history paging, ticket status and the admission cutoff.
- `apps/backend/internal/repository/identity.go`, `apps/backend/internal/model/identity.go`, and `apps/backend/internal/service/access.go` own local principal state, role implication and venue assignments. `apps/backend/internal/service/inventory_dashboard.go` already distinguishes owner access from an empty assigned cinema list.

---

## Implementation Units

### PR1: Public entry and guest seats

**Waits on** No preceding PR. Use the current public seat-map endpoint and existing sign-in entry points.

### U1. Resolve public destinations and support guest seat browsing

- **Goal** Preserve entry URLs and make the public screening usable before sign-in.
- **Requirements** R1–R5.
- **Files** `apps/frontend/src/App.tsx`, `apps/frontend/src/Screening.tsx`, `apps/frontend/src/SeatPicker.tsx`, `apps/frontend/src/api/discovery.ts`. Add a local route module if needed for the shared URL mapping.
- **Approach** Implement the public and existing destination cases of KTD1 and the seat modes in KTD2. Preserve legacy URL precedence and show/filter keys. Resolve the current location for both sign-in and sign-up. Keep checkout and local seat selection behind the authenticated picker mode.
- **Test scenarios** AE1 and AE7. Also exercise direct screening links, browser Back, dismissal, unavailable sign-in, sold-out screening, and a signed-in seat hold through the existing checkout entry.
- **Verification** V1, V4.

### PR2: Customer account and ticket navigation

**Waits on** PR1 merge. The shortcut requires the upcoming tickets API from U2.

### U2. Supply server-owned upcoming ticket eligibility

Backend implementation is tracked in the [master plan's upcoming tickets API](2026-12-21-1536-feat-movie-reservation-system-plan.md#upcoming-tickets-api).

- **Goal** Let the header and upcoming list agree on the same eligible bookings.
- **Requirements** R7, R8.
- **Files** `apps/backend/internal/service/admission.go`, `apps/backend/internal/handler/admission.go`, `apps/backend/internal/router/router.go`, `packages/openapi/src/contracts/commerce.ts`, and generated OpenAPI files. Extend `apps/backend/internal/service/commerce_integration_test.go` and route coverage where appropriate.
- **Approach** Implement KTD4 using the existing booking, reservation, show, and ticket records and authenticated subject. Define one result shape for the preview and the bounded list. Return an empty page for zero eligible tickets and a distinct unavailable response when admission configuration cannot establish eligibility. Preserve existing history and QR routes.
- **Test scenarios** Zero, one, and many results; an eligible booking outside the first history page; tied screening starts across pages; the exact closing boundary; cancelled, redeemed and invalidated tickets; and isolation between accounts.
- **Verification** V2, V3.

### U3. Wire the account menu and upcoming ticket entry

- **Goal** Make booking history, application status, and the right ticket shortcut easy to reach.
- **Requirements** R4–R9.
- **Files** `apps/frontend/src/App.tsx`, `apps/frontend/src/Bookings.tsx`, `apps/frontend/src/api/commerce.ts`, `apps/frontend/src/api/operations.ts`, `apps/frontend/src/operations/OwnerApplications.tsx`, and adjacent navigation styles.
- **Approach** Implement KTD3 and consume U2 for both the header preview and upcoming view. Reuse the existing ticket page and keep the history link independent of preview or application errors. Recompute after change, focus, close-time refresh or account transition. Preserve direct customer links through sign-in.
- **Test scenarios** AE2, AE6, AE7, and AE8. Check that an expired shortcut cannot surface a prior account's data after changing accounts and that booking history remains reachable when the preview fails.
- **Verification** V1, V4.

### PR3: Role workspaces and staff access

**Waits on** PR2 merge for the shared account menu. The workspace entry requires the workspace access API from U4.

### U4. Expose the current workspace set

Backend implementation is tracked in the [master plan's workspace access API](2026-12-21-1536-feat-movie-reservation-system-plan.md#workspace-access-api).

- **Goal** Give the account menu and staff routes a consistent access answer.
- **Requirements** R10, R12–R17.
- **Files** `apps/backend/internal/service/access.go`, existing identity repository and model, `apps/backend/internal/router/router.go`, a staff access handler under `apps/backend/internal/handler`, `packages/openapi/src/contracts/operations.ts`, and generated OpenAPI files. Extend existing router and access integration coverage.
- **Approach** Implement KTD5. Use the authenticated subject to resolve a current, enabled principal. Return only eligible workspace keys and the capability indicators needed by the shell, such as super-admin controls. Keep resource authorization in protected services and prevent caching of the access response. Map provisioning, unauthenticated, denied and temporary failures to distinct responses.
- **Test scenarios** Customer-only, active owner with no cinema, verifier with and without a venue assignment, owner assigned to only one of two venues, admin plus super-admin, and suspended user. Verify that denied reads and writes expose no staff data.
- **Verification** V2, V3, V5.

### U5. Route staff to the workspace, chooser, or access state

- **Goal** Provide direct workspace entry and role switching inside the app.
- **Requirements** R10–R18.
- **Files** `apps/frontend/src/App.tsx`, the shared destination mapping from U1, `apps/frontend/src/api/operations.ts`, `apps/frontend/src/operations/OwnerDashboard.tsx`, `apps/frontend/src/operations/AdminDashboard.tsx`, `apps/frontend/src/TicketAdmission.tsx`, `apps/frontend/src/ShowCancellations.tsx`, and adjacent navigation styles. Add a workspace shell alongside the existing operations components.
- **Approach** Finish KTD1 and consume U4 before mounting a workspace. Move existing role links into the staff layout and preserve their destinations. Implement the general entry, chooser, switcher and **Browse movies** using KTD6. Retain the existing owner and admin dashboard content and verifier admission entry. Handle unavailable access and load errors without sending the user through a sign-in loop.
- **Test scenarios** AE3–AE6 and AE9–AE10. Check direct refresh, legacy links, cancelled sign-in, changing one venue scope while retaining the role, browser Back after denial, a stale remembered workspace with several remaining choices, and sign-out followed by a different staff account.
- **Verification** V1, V4, V5.

### PR4. Dashboard reporting

**Branch** Implement on `codex/backend-reporting`. It contains the reporting API at `064da4c`. Bring in the current owner and admin dashboard code from the application baseline at `e491a84` before wiring the panels. Coordinate shared dashboard edits with U5 when integrating the workspace shell.

### U6. Wire reports into owner and admin dashboards

- **Goal** Let cinema owners and platform admins review reporting totals for a date range from their existing dashboards.
- **Requirements** R19–R22.
- **Files** `apps/frontend/src/operations/OwnerDashboard.tsx`, `apps/frontend/src/operations/AdminDashboard.tsx`, the authenticated frontend API client, and adjacent operations components and styles. Use the types from `packages/openapi/src/contracts/reporting.ts` and expose the reporting contract through the existing package entry in `packages/openapi/src/contracts/index.ts`.
- **Approach** Implement KTD7. Use `GET /api/v1/owner/cinemas/:id/reports` for the selected cinema and `GET /api/v1/admin/reports` for platform totals. Reuse a date range picker and report view across both dashboards. Show the applied dates and timezone with the results. Keep the owner cinema selector and existing dashboard actions available. Cancel or ignore responses from obsolete account, cinema, and date range requests.
- **Test scenarios** AE11–AE13. Verify same-day ranges, inclusive end-date conversion across a month boundary, empty results, retry after a temporary failure, and keyboard interaction with the picker.
- **Verification** V1, V4–V6.

---

## Verification Contract

| Check | When | Evidence |
|---|---|---|
| V1. Frontend build and static checks | Each frontend PR | From repo root run `bun run build`, `bun run typecheck`, and `bun run lint`, matching the PR workflow. |
| V2. Backend regression and integration | PR2 and PR3 | From `apps/backend` run `go test -count=1 ./...`, `go test -race -count=1 ./...`, and `go test -tags=integration -count=1 ./...` with the repo's test database prerequisites. |
| V3. Shared API parity | PR2 and PR3 | From `packages/openapi` run `bun run gen`. Review matching updates to both generated OpenAPI files, then run V1 and V2 against the new contract. |
| V4. Browser journeys | Each PR | Run the mapped acceptance examples in a frontend/backend environment with Clerk test accounts and seeded screenings. Capture pass/fail for guest, customer, owner, verifier, and multi-role paths as they become available. Check keyboard access, focus on transitions, and ticket and account navigation on a phone-sized viewport. |
| V5. Protected route checks | PR2–PR4 | Verify account and venue scope with eligible and ineligible accounts. Open legacy and new direct links and confirm denied requests expose no restricted data or actions. |
| V6. Dashboard report parity | PR4 | In the local test environment, compare dashboard totals with both report responses for seeded owner and admin accounts. Check cinema-local and UTC boundaries, a completed refund in a later period, a current outstanding refund, and account or cinema switches while requests are in flight. |

---

## Definition of Done

- The implemented experience meets R1–R22 and AE1–AE13, with per-PR verification evidence.
- Existing screening, reservation status, ticket, booking, and staff links resolve through sign-in and direct reload where applicable.
- The startup path for the public site works without protected data. Workspace navigation reflects the current access response. Protected services enforce account and venue scope.
- Protected destinations pass local access and direct-load checks. Owner and admin dashboards show totals that match the reporting API for the applied range.
- Generated contracts match both consumers. Remove experimental routes, duplicate menus, and unused scaffolding from the change.
