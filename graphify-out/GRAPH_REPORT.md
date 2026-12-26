# Graph Report - movie_reservation_system  (2026-12-26)

## Corpus Check
- 151 files · ~86,759 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 6 file(s) not represented in the graph (top: (none) 4, .sample 1, .lock 1)

## Summary
- 1499 nodes · 3897 edges · 73 communities (65 shown, 8 thin omitted)
- Extraction: 92% EXTRACTED · 8% INFERRED · 0% AMBIGUOUS · INFERRED: 317 edges (avg confidence: 0.84)
- Token cost: 0 input · 0 output

## Community Hubs (Navigation)
- Backend Wiring and Integration Tests
- Commerce Routes and Context
- Planning and Operations Docs
- HTTP Errors and Validation
- Commerce Database Schema
- OpenAPI Package Dependencies
- Frontend Package Dependencies
- Razorpay Gateway and Fixtures
- Frontend APIs and Contracts
- Inventory and Scheduling Tests
- Welcome Email Package
- Reservations and Seat Expiry
- Identity and Role Changes
- Owner and Admin Dashboards
- HTTP Handler Infrastructure
- Backend Development Tasks
- Frontend Lint Dependencies
- Email TypeScript Configuration
- OpenAPI TypeScript Configuration
- Zod TypeScript Configuration
- Discovery and Seat Selection
- Health and Operations Contracts
- Middleware and Request Context
- Turbo Workspace Tasks
- PostgreSQL Test Infrastructure
- Admission and Recovery Tests
- Customer App and Booking
- Frontend Application TypeScript
- Workspace Package Scripts
- Zod Package Dependencies
- Payment Outcomes and Cancellations
- Pull Request CI Workflow
- Go Linter Settings
- Database and Notification Logging
- Discovery Queries and Pagination
- Checkout and Payment Status
- Frontend Tooling TypeScript
- Payment Inbox and Reconciliation
- Frontend Component Settings
- Job Claims and Scheduling
- Discovery API Contract
- Server and Handler Construction
- Runtime and Database Configuration
- Observability and Retry Settings
- OpenAPI Document Generation
- Workspace Build Scripts
- Worker Lifecycle and Drain
- New Relic Request Tracing
- Go Linter Rules
- Vite and Tailwind Configuration
- Commerce API Contract
- Frontend HTML and Bootstrap
- Go Lint Execution
- Go Module Allowlist
- Gocritic Configuration
- Govet Configuration
- Background Job Database Schema
- Base Models and Identifiers
- Frontend Class Utilities
- Frontend TypeScript References
- PostgreSQL Query Tracing
- Function Length Linter
- Lint Suppression Rules
- Seat Conflict Representation
- Cyclomatic Complexity Linter
- Logging Linter Rules
- Single Parameter Linter
- SQL Row Error Linter
- API Query Keys
- Backend Module Identity

## God Nodes (most connected - your core abstractions)
1. `Server` - 37 edges
2. `NewRouter()` - 33 edges
3. `AuthService` - 27 edges
4. `TestCommerceRecoveryAndAdmission()` - 27 edges
5. `TestInventoryReservationDiscovery()` - 24 edges
6. `compilerOptions` - 23 edges
7. `protectedSubject()` - 22 edges
8. `compilerOptions` - 22 edges
9. `compilerOptions` - 22 edges
10. `Inventory` - 21 edges

## Surprising Connections (you probably didn't know these)
- `Welcome Email HTML Template` --semantically_similar_to--> `WelcomeEmail()`  [INFERRED] [semantically similar]
  apps/backend/templates/emails/welcome.html → packages/emails/src/templates/welcome.tsx
- `Token Fenced Job Leases` --conceptually_related_to--> `Claim()`  [INFERRED]
  docs/plans/2026-12-21-1536-feat-movie-reservation-system-plan.md → apps/backend/internal/lib/job/store.go
- `Separate Worker Pools` --conceptually_related_to--> `Workers`  [INFERRED]
  docs/plans/2026-12-21-1536-feat-movie-reservation-system-plan.md → apps/backend/internal/lib/job/worker.go
- `Asynchronous Show Cancellation` --conceptually_related_to--> `Admission`  [INFERRED]
  docs/plans/2026-12-21-1536-feat-movie-reservation-system-plan.md → apps/backend/internal/service/admission.go
- `One Online Group QR` --conceptually_related_to--> `Admission`  [INFERRED]
  docs/plans/2026-12-21-1536-feat-movie-reservation-system-plan.md → apps/backend/internal/service/admission.go

## Import Cycles
- 2-file cycle: `apps/backend/internal/handler/admission.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/handler/admission.go`
- 2-file cycle: `apps/backend/internal/handler/clerk.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/handler/clerk.go`
- 2-file cycle: `apps/backend/internal/handler/handlers.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/handler/handlers.go`
- 2-file cycle: `apps/backend/internal/handler/inventory.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/handler/inventory.go`
- 2-file cycle: `apps/backend/internal/handler/owner_applications.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/handler/owner_applications.go`
- 2-file cycle: `apps/backend/internal/handler/payments.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/handler/payments.go`
- 2-file cycle: `apps/backend/internal/router/health_test.go -> apps/backend/internal/router/integration_test.go -> apps/backend/internal/router/health_test.go`
- 2-file cycle: `apps/backend/internal/router/integration_test.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/integration_test.go`
- 2-file cycle: `apps/backend/internal/router/router.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/router.go`
- 3-file cycle: `apps/backend/internal/lib/job/integration_test.go -> apps/backend/internal/testing/helpers.go -> apps/backend/internal/server/server.go -> apps/backend/internal/lib/job/integration_test.go`
- 3-file cycle: `apps/backend/internal/lib/job/integration_test.go -> apps/backend/internal/testing/server.go -> apps/backend/internal/server/server.go -> apps/backend/internal/lib/job/integration_test.go`
- 3-file cycle: `apps/backend/internal/handler/admission.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/health_test.go -> apps/backend/internal/handler/admission.go`
- 3-file cycle: `apps/backend/internal/handler/clerk.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/health_test.go -> apps/backend/internal/handler/clerk.go`
- 3-file cycle: `apps/backend/internal/handler/handlers.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/health_test.go -> apps/backend/internal/handler/handlers.go`
- 3-file cycle: `apps/backend/internal/handler/inventory.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/health_test.go -> apps/backend/internal/handler/inventory.go`
- 3-file cycle: `apps/backend/internal/handler/owner_applications.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/health_test.go -> apps/backend/internal/handler/owner_applications.go`
- 3-file cycle: `apps/backend/internal/handler/payments.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/health_test.go -> apps/backend/internal/handler/payments.go`
- 3-file cycle: `apps/backend/internal/router/health_test.go -> apps/backend/internal/router/integration_test.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/health_test.go`
- 3-file cycle: `apps/backend/internal/router/health_test.go -> apps/backend/internal/router/router.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/health_test.go`
- 3-file cycle: `apps/backend/internal/handler/handlers.go -> apps/backend/internal/service/integration_test.go -> apps/backend/internal/router/integration_test.go -> apps/backend/internal/handler/handlers.go`

## Communities (73 total, 8 thin omitted)

### Community 0 - "Backend Wiring and Integration Tests"
Cohesion: 0.09
Nodes (10): privateDatabaseLogsKey, quietDatabaseLogsKey, PaginatedResponse, collection, CheckoutRefund, CheckoutStatus, event, OwnerCinema (+2 more)

### Community 1 - "Commerce Routes and Context"
Cohesion: 0.07
Nodes (28): protectedSubject(), discoveryResponse(), pagination(), positive(), bindInventory(), inventoryID(), inventoryResponse(), ownerApplicationError() (+20 more)

### Community 2 - "Planning and Operations Docs"
Cohesion: 0.06
Nodes (48): Background Jobs, Clean Architecture, Clerk Integration, Clerk Session and Venue Checks, Commerce Recovery Suite, Docker Integration Tests, Echo v4, Independent Notification Retries (+40 more)

### Community 3 - "HTTP Errors and Validation"
Cohesion: 0.06
Nodes (30): MakeUpperCaseWithUnderscores(), NewBadRequestError(), NewForbiddenError(), NewInternalServerError(), NewNotFoundError(), NewUnauthorizedError(), ValidationError(), MapCode() (+22 more)

### Community 4 - "Commerce Database Schema"
Cohesion: 0.08
Nodes (43): applications_review, audit_actor, audit_logs, cinemas, open_application, owner_applications, privilege_guard, users (+35 more)

### Community 5 - "OpenAPI Package Dependencies"
Cohesion: 0.06
Nodes (42): author, default, types, dependencies, @anatine/zod-openapi@^2.2.7, @mrs/zod@workspace:*, ts-pattern@^5.7.0, @ts-rest/core@^3.52.1 (+34 more)

### Community 6 - "Frontend Package Dependencies"
Cohesion: 0.07
Nodes (41): dependencies, axios@^1.11.0, class-variance-authority@^0.7.1, @clerk/react@^6.22.4, @hookform/resolvers@^5.2.1, lucide-react@^0.536.0, @mrs/openapi@workspace:*, @mrs/zod@workspace:* (+33 more)

### Community 7 - "Razorpay Gateway and Fixtures"
Cohesion: 0.11
Nodes (12): NewRazorpay(), readCollection(), TestRazorpayTestModeAdapter(), Charge, fixtureTransport, Gateway, Order, Razorpay (+4 more)

### Community 8 - "Frontend APIs and Contracts"
Cohesion: 0.11
Nodes (23): Headers, TApiClient, TRequests, Page, API_URL, CLERK_PUBLISHABLE_KEY, ENV, envVarsSchema (+15 more)

### Community 9 - "Inventory and Scheduling Tests"
Cohesion: 0.16
Nodes (13): Audit(), requireMovie(), TestInventoryReservationDiscovery(), NewInventory(), savePrices(), Movie, Provider, TMDB (+5 more)

### Community 10 - "Welcome Email Package"
Cohesion: 0.07
Nodes (30): Dashboard Link, First Name Personalization, Support Link, Welcome Email HTML Template, author, dependencies, react@~19.1.4, react-dom@~19.1.4 (+22 more)

### Community 11 - "Reservations and Seat Expiry"
Cohesion: 0.10
Nodes (19): SeatMap(), LatestOwnerApplication(), ExpireOwners(), FindOwners(), LockOwners(), LockSeats(), ReadHold(), checkCooldown() (+11 more)

### Community 12 - "Identity and Role Changes"
Cohesion: 0.17
Nodes (13): Guard(), HasSuper(), Principal(), scanPrincipal(), Scope(), requireSuper(), role(), syncRoles() (+5 more)

### Community 13 - "Owner and Admin Dashboards"
Cohesion: 0.13
Nodes (26): operationError(), useOperations(), AdminDashboard(), importMovie(), previewMovie(), CinemaSetup(), createCinema(), OwnerApplication() (+18 more)

### Community 14 - "HTTP Handler Infrastructure"
Cohesion: 0.15
Nodes (12): Handle(), HandleFile(), HandleNoContent(), handleRequest(), WithTraceContext(), FileResponseHandler, Handler, HandlerFunc (+4 more)

### Community 15 - "Backend Development Tasks"
Cohesion: 0.07
Nodes (28): cmds, desc, internal, silent, cmds, desc, silent, cmds (+20 more)

### Community 16 - "Frontend Lint Dependencies"
Cohesion: 0.08
Nodes (27): devDependencies, eslint@^9.30.1, @eslint/js@^9.30.1, eslint-plugin-react-hooks@^5.2.0, eslint-plugin-react-refresh@^0.4.20, globals@^16.3.0, prettier@^3.6.2, @trivago/prettier-plugin-sort-imports@^5.2.2 (+19 more)

### Community 17 - "Email TypeScript Configuration"
Cohesion: 0.07
Nodes (26): compilerOptions, allowJs, baseUrl, composite, declaration, declarationMap, esModuleInterop, isolatedModules (+18 more)

### Community 18 - "OpenAPI TypeScript Configuration"
Cohesion: 0.08
Nodes (25): compilerOptions, allowJs, baseUrl, composite, declaration, declarationMap, esModuleInterop, isolatedModules (+17 more)

### Community 19 - "Zod TypeScript Configuration"
Cohesion: 0.08
Nodes (25): compilerOptions, allowJs, baseUrl, composite, declaration, declarationMap, esModuleInterop, isolatedModules (+17 more)

### Community 20 - "Discovery and Seat Selection"
Cohesion: 0.17
Nodes (17): formatMoney(), discoveryApi, ScreeningFilters, screeningHref(), ScreeningPage, screeningsHref(), SeatMap, Show (+9 more)

### Community 21 - "Health and Operations Contracts"
Cohesion: 0.09
Nodes (18): c, healthContract, responses, c, cinema, error, errors, id (+10 more)

### Community 22 - "Middleware and Request Context"
Cohesion: 0.13
Nodes (12): NewAuthMiddleware(), GetLogger(), GetUserID(), NewContextEnhancer(), NewGlobalMiddlewares(), NewMiddlewares(), NewRateLimitMiddleware(), AuthMiddleware (+4 more)

### Community 23 - "Turbo Workspace Tasks"
Cohesion: 0.08
Nodes (23): dependsOn, env, inputs, outputs, cache, cache, persistent, dependsOn (+15 more)

### Community 24 - "PostgreSQL Test Infrastructure"
Cohesion: 0.14
Nodes (20): TestShutdownAndOutage(), check(), TestProbeCapacity(), TestStartup(), TestPostgres(), TestVerifierAssignmentsLockByTarget(), TestScreeningTime(), screeningTime() (+12 more)

### Community 25 - "Admission and Recovery Tests"
Cohesion: 0.15
Nodes (15): WithPrivateDatabaseLogs(), ReadPrincipal(), SetLockTimeout(), lockShow(), NewAdmission(), NewAuthService(), leaseJob(), TestCommerceRecoveryAndAdmission() (+7 more)

### Community 26 - "Customer App and Booking"
Cohesion: 0.16
Nodes (14): useCommerce(), App(), bookingJourney(), Shell(), SignedInPage(), SignIn(), WithAccount(), Bookings() (+6 more)

### Community 27 - "Frontend Application TypeScript"
Cohesion: 0.09
Nodes (22): compilerOptions, allowImportingTsExtensions, baseUrl, erasableSyntaxOnly, jsx, lib, module, moduleDetection (+14 more)

### Community 28 - "Workspace Package Scripts"
Cohesion: 0.10
Nodes (22): devDependencies, rimraf@^6.0.1, turbo@^2.5.5, typescript@^5.8.3, engines, node, typescript, name (+14 more)

### Community 29 - "Zod Package Dependencies"
Cohesion: 0.10
Nodes (22): author, dependencies, zod@^3.24.2, description, devDependencies, concurrently@^9.1.2, tsc-alias@^1.8.12, typescript@^5.8.2 (+14 more)

### Community 30 - "Payment Outcomes and Cancellations"
Cohesion: 0.17
Nodes (12): AttachOrder(), Attempt(), LockPaymentReservation(), readAttempt(), UnresolvedAttempt(), cancelFundedBooking(), confirmBooking(), enqueueBookingNotice() (+4 more)

### Community 31 - "Pull Request CI Workflow"
Cohesion: 0.12
Nodes (19): defaults, runs-on, steps, run, jobs, backend, workspace, name (+11 more)

### Community 32 - "Go Linter Settings"
Cohesion: 0.11
Nodes (19): check-type-assertions, check, exclude, default-signifies-exhaustive, min-complexity, settings, ignored-functions, max-func-lines (+11 more)

### Community 33 - "Database and Notification Logging"
Cohesion: 0.14
Nodes (10): New(), NewClient(), GetPgxTraceLogLevel(), NewPgxLogger(), FilterPgxLogs(), TestFilterPgxLogs(), commerceNotice(), Database (+2 more)

### Community 34 - "Discovery Queries and Pagination"
Cohesion: 0.21
Nodes (15): Dead(), Cinemas(), literalPattern(), Movies(), pageOf(), Shows(), PendingOwnerApplications(), DBTX (+7 more)

### Community 35 - "Checkout and Payment Status"
Cohesion: 0.14
Nodes (15): checkoutLink(), CheckoutResult, CheckoutStatus(), read(), schedule(), Hold, loadRazorpay(), RazorpayConstructor (+7 more)

### Community 36 - "Frontend Tooling TypeScript"
Cohesion: 0.11
Nodes (18): compilerOptions, allowImportingTsExtensions, erasableSyntaxOnly, lib, module, moduleDetection, moduleResolution, noEmit (+10 more)

### Community 37 - "Payment Inbox and Reconciliation"
Cohesion: 0.23
Nodes (10): Razorpay(), Finish(), TestPaymentLeaseAfterProcessKill(), recordRefund(), refundState(), markPaymentEvent(), Job, Mutation (+2 more)

### Community 38 - "Frontend Component Settings"
Cohesion: 0.11
Nodes (17): aliases, components, hooks, lib, ui, utils, iconLibrary, rsc (+9 more)

### Community 39 - "Job Claims and Scheduling"
Cohesion: 0.18
Nodes (10): Clerk(), TestQueue(), Claim(), Enqueue(), EnqueueAfter(), Purge(), Receive(), WithQuietDatabaseLogs() (+2 more)

### Community 40 - "Discovery API Contract"
Cohesion: 0.12
Nodes (15): amount, c, cinema, date, discoveryContract, error, errors, id (+7 more)

### Community 41 - "Server and Handler Construction"
Cohesion: 0.21
Nodes (9): main(), NewHandler(), NewHandlers(), NewHealthHandler(), NewOpenAPIHandler(), NewRepositories(), New(), Repositories (+1 more)

### Community 42 - "Runtime and Database Configuration"
Cohesion: 0.24
Nodes (9): LoadConfig(), dsn(), Migrate(), AuthConfig, Config, DatabaseConfig, IntegrationConfig, Primary (+1 more)

### Community 43 - "Observability and Retry Settings"
Cohesion: 0.19
Nodes (9): DefaultObservabilityConfig(), retry(), TestJitter(), NewLoggerWithService(), HealthChecksConfig, LoggingConfig, NewRelicConfig, ObservabilityConfig (+1 more)

### Community 44 - "OpenAPI Document Generation"
Cohesion: 0.20
Nodes (8): filePaths, filteredDoc, formattedDoc, hasSecurity(), OpenAPI, OperationMapper, operationMapper(), SecurityRequirementObject

### Community 45 - "Workspace Build Scripts"
Cohesion: 0.18
Nodes (11): scripts, build, clean, dev, format, format:fix, lint, lint:fix (+3 more)

### Community 46 - "Worker Lifecycle and Drain"
Cohesion: 0.24
Nodes (4): TestDrain(), Separate Worker Pools, Handler, Workers

### Community 47 - "New Relic Request Tracing"
Cohesion: 0.31
Nodes (4): NewLoggerService(), NewTracingMiddleware(), LoggerService, TracingMiddleware

### Community 48 - "Go Linter Rules"
Cohesion: 0.25
Nodes (8): rules, linters, default, enable, exclusions, linters, path, source

### Community 49 - "Vite and Tailwind Configuration"
Cohesion: 0.25
Nodes (6): @tailwindcss/vite@^4.1.11, vite@^7.0.4, @vitejs/plugin-react@^4.6.0, @tailwindcss/vite, vite, @vitejs/plugin-react

### Community 50 - "Commerce API Contract"
Cohesion: 0.25
Nodes (7): c, error, errors, hold, id, resource, seat

### Community 51 - "Frontend HTML and Bootstrap"
Cohesion: 0.29
Nodes (4): Frontend HTML Entry Point, Inter Web Font, React Root Element, Frontend README

### Community 52 - "Go Lint Execution"
Cohesion: 0.33
Nodes (5): issues, max-same-issues, run, timeout, version

### Community 53 - "Go Module Allowlist"
Cohesion: 0.33
Nodes (6): modules, blocked, github.com/gofrs/uuid, github.com/golang/protobuf, github.com/satori/go.uuid, gomodguard

### Community 54 - "Gocritic Configuration"
Cohesion: 0.33
Nodes (6): paramsOnly, settings, captLocal, gocritic, underef, skipRecvDeref

### Community 55 - "Govet Configuration"
Cohesion: 0.33
Nodes (6): disable, enable-all, settings, govet, shadow, strict

### Community 56 - "Background Job Database Schema"
Cohesion: 0.53
Nodes (5): background_jobs, jobs_cleanup, jobs_due, jobs_expired, webhook_events

### Community 57 - "Base Models and Identifiers"
Cohesion: 0.33
Nodes (5): AssertValidUUID(), Base, BaseWithCreatedAt, BaseWithId, BaseWithUpdatedAt

### Community 58 - "Frontend Class Utilities"
Cohesion: 0.33
Nodes (4): clsx@^2.1.1, tailwind-merge@^3.3.1, clsx, tailwind-merge

### Community 59 - "Frontend TypeScript References"
Cohesion: 0.33
Nodes (5): compilerOptions, baseUrl, paths, files, references

### Community 61 - "Function Length Linter"
Cohesion: 0.50
Nodes (4): ignore-comments, lines, statements, funlen

### Community 62 - "Lint Suppression Rules"
Cohesion: 0.50
Nodes (4): allow-no-explanation, require-explanation, require-specific, nolintlint

### Community 63 - "Seat Conflict Representation"
Cohesion: 0.50
Nodes (3): Map, Seat, InventoryConflict

### Community 64 - "Cyclomatic Complexity Linter"
Cohesion: 0.67
Nodes (3): max-complexity, package-average, cyclop

### Community 65 - "Logging Linter Rules"
Cohesion: 0.67
Nodes (3): sloglint, context, no-global

## Knowledge Gaps
- **24 isolated node(s):** `github.com/harmansingh16/mrs`, `Clean Architecture`, `Echo v4`, `PostgreSQL and Tern`, `Clerk Integration` (+19 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 482 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **8 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Movie Reservation System Plan` connect `Planning and Operations Docs` to `Customer App and Booking`, `Worker Lifecycle and Drain`?**
  _High betweenness centrality (0.233) - this node is a cross-community bridge._
- **What connects `github.com/harmansingh16/mrs`, `Clean Architecture`, `Echo v4` to the rest of the system?**
  _24 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `Backend Wiring and Integration Tests` be split into smaller, more focused modules?**
  _Cohesion score 0.09160376479358867 - nodes in this community are weakly interconnected._
- **Why does `Customer Booking Pages` connect `Customer App and Booking` to `Planning and Operations Docs`?**
  _High betweenness centrality (0.217) - this node is a cross-community bridge._
- **Should `Commerce Routes and Context` be split into smaller, more focused modules?**
  _Cohesion score 0.0730593607305936 - nodes in this community are weakly interconnected._
- **Why does `App()` connect `Customer App and Booking` to `Frontend HTML and Bootstrap`?**
  _High betweenness centrality (0.217) - this node is a cross-community bridge._
- **Should `Planning and Operations Docs` be split into smaller, more focused modules?**
  _Cohesion score 0.05868118572292801 - nodes in this community are weakly interconnected._

## Extraction Notes

The scan includes the current working tree, including uncommitted code and documentation. The six documents were extracted in the host session. Graphify recorded 0 provider API tokens. Separate host token usage for semantic extraction was unavailable.

The raw extraction diagnostic flagged 529 edges with endpoints missing from the raw node list and 80 relationships that can collapse in the undirected graph. Graphify resolves some references during the build. Consult the source when precise call sites or relation types matter.

The SQL parser indexed the schema-bearing migrations. The baseline migration contains only placeholder statements.

`graphify-out/` is in the Git working tree and appears in `git status`. See the [Graphify team workflows guide](https://docs.graphify.com/guides/team-workflows) for options on ignoring generated files or sharing selected outputs.
