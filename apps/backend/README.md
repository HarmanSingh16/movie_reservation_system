# Movie Reservation System Backend

A production-ready Go backend service built with Echo framework, featuring clean architecture, comprehensive middleware, and modern DevOps practices.

## Architecture Overview

This backend follows clean architecture principles with clear separation of concerns:

```
backend/
├── cmd/mrs/        # Application entry point
├── internal/                  # Private application code
│   ├── config/               # Configuration management
│   ├── database/             # Database connections and migrations
│   ├── handler/              # HTTP request handlers
│   ├── service/              # Business logic layer
│   ├── repository/           # Data access layer
│   ├── model/                # Domain models
│   ├── middleware/           # HTTP middleware
│   ├── lib/                  # Shared libraries
│   └── validation/           # Request validation
├── static/                   # Static files (OpenAPI spec)
├── templates/                # Email templates
└── Taskfile.yml              # Task automation
```

## Features

### Core Framework
- **Echo v4**: High-performance, minimalist web framework
- **Clean Architecture**: Handlers → Services → Repositories → Models
- **Dependency Injection**: Constructor-based DI for testability

### Database
- **PostgreSQL**: Primary database with pgx/v5 driver
- **Migration System**: Tern for schema versioning
- **Connection Pooling**: Optimized for production workloads
- **Transaction Support**: ACID compliance for critical operations

### Authentication & Security
- **Clerk Integration**: Modern authentication service
- **JWT Validation**: Secure token verification
- **Role-Based Access**: Configurable permission system
- **Rate Limiting**: 20 requests/second per IP
- **Security Headers**: XSS, CSRF, and clickjacking protection

### Observability
- **New Relic APM**: Application performance monitoring
- **Structured Logging**: JSON logs with Zerolog
- **Request Tracing**: Distributed tracing support
- **Health Checks**: Readiness and liveness endpoints
- **Custom Metrics**: Business-specific monitoring

### Background Jobs
- **Priority Queues**: Critical, default, and low priority
- **Job Scheduling**: Cron-like task scheduling
- **Retry Logic**: Exponential backoff for failed jobs
- **Job Monitoring**: Real-time job status tracking

### Email Service
- **Resend Integration**: Reliable email delivery
- **HTML Templates**: Beautiful transactional emails
- **Preview Mode**: Test emails in development
- **Batch Sending**: Efficient bulk operations

### API Documentation
- **OpenAPI 3.0**: Complete API specification
- **Swagger UI**: Interactive API explorer
- **Auto-generation**: Code-first approach

## Getting Started

### Prerequisites
- Go 1.24+
- PostgreSQL 16+
- Task (taskfile.dev)

### Installation

1. Install dependencies:
```bash
go mod download
```

2. Set up environment:
```bash
cp .env.sample .env
# Configure your environment variables
```

3. Run migrations:
```bash
task migrations:up
```

4. Start the server:
```bash
task run
```

## Configuration

Configuration is managed through environment variables with the `MRS_` prefix:

- Set `MRS_AUTH.WEBHOOK_SECRET` to the Clerk signing secret for `POST /api/v1/webhooks/clerk`.
- Set `MRS_AUTH.SECRET_KEY` to publish application roles to Clerk metadata.
- After Clerk provisions the operator's identity, run `BOOTSTRAP_CLERK_ID=user_… go run ./cmd/mrs bootstrap-super-admin` from this directory to grant the first super admin role.

## Development

Run the full Docker-backed test suite from this directory with Docker running.

```bash
go test -tags=integration -race -count=1 -p 1 ./...
```

### Available Tasks

```bash
task help                    # Show all available tasks
task run                     # Run the application
task test                    # Run tests
task migrations:new name=X   # Create new migration
task migrations:up           # Apply migrations
task migrations:down         # Rollback last migration
task tidy                    # Format and tidy dependencies
```

### Project Structure

#### Handlers (`internal/handler/`)
HTTP request handlers that:
- Parse and validate requests
- Call appropriate services
- Format responses
- Handle HTTP-specific concerns

#### Services (`internal/service/`)
Business logic layer that:
- Implements use cases
- Orchestrates operations
- Enforces business rules
- Handles transactions

#### Repositories (`internal/repository/`)
Data access layer that:
- Encapsulates database queries
- Provides data mapping
- Handles database-specific logic
- Supports multiple data sources

#### Models (`internal/model/`)
Domain entities that:
- Define core business objects
- Include validation rules
- Remain database-agnostic

#### Middleware (`internal/middleware/`)
Cross-cutting concerns:
- Authentication/Authorization
- Request logging
- Error handling
- Rate limiting
- CORS
- Security headers

### Testing

#### Unit Tests
```bash
go test ./...
```

## Logging

Structured logging with Zerolog:

```go
log.Info().
    Str("user_id", userID).
    Str("action", "login").
    Msg("User logged in successfully")
```

Log levels:
- `debug`: Detailed debugging information
- `info`: General informational messages
- `warn`: Warning messages
- `error`: Error messages
- `fatal`: Fatal errors that cause shutdown

### Production Checklist

- [ ] Set production environment variables
- [ ] Enable SSL/TLS
- [ ] Configure production database
- [ ] Set up monitoring alerts
- [ ] Configure log aggregation
- [ ] Enable rate limiting
- [ ] Set up backup strategy
- [ ] Configure auto-scaling
- [ ] Implement graceful shutdown
- [ ] Set up CI/CD pipeline

## Performance Optimization

### Database
- Connection pooling configured
- Prepared statements for frequent queries
- Indexes on commonly queried fields
- Query optimization with EXPLAIN ANALYZE

### Caching
- In-memory caching for hot data
- HTTP caching headers

### Concurrency
- Goroutine pools for parallel processing
- Context-based cancellation
- Proper mutex usage

## Security Best Practices

1. **Input Validation**: All inputs validated and sanitized
2. **SQL Injection**: Parameterized queries only
3. **XSS Protection**: Output encoding and CSP headers
4. **CSRF Protection**: Token-based protection
5. **Rate Limiting**: Per-IP and per-user limits
6. **Secrets Management**: Environment variables, never in code
7. **HTTPS Only**: Enforce TLS in production
8. **Dependency Scanning**: Regular vulnerability checks

## Contributing

1. Follow Go best practices and idioms
2. Write tests for new features
3. Update documentation
4. Run linters before committing
5. Keep commits atomic and well-described

## License

See the parent project's LICENSE file.

## Phase 3 commerce

Checkout, booking, admission and cancellation routes require a Clerk session
and enforce local account and venue checks.
The OpenAPI document includes the protected routes and signed Razorpay webhook.

Use disposable PostgreSQL for local verification. Apply migrations through 008
with the migration command. Run `go test -tags=integration,recovery -count=1 ./...`
from this directory with Docker available. The recovery-tagged test uses
Toxiproxy to delay and disconnect PostgreSQL, then kills a disposable worker
process with an active inbox lease. Payment and refund response-loss tests use
fixtures at the gateway interface.

Configure the Test Mode key ID, secret and webhook signing secret using the
variables in `.env.sample`. Configure [automatic capture](https://razorpay.com/docs/payments/payments/capture-settings/) in the Test Mode
dashboard and subscribe to `payment.authorized`, `payment.captured`,
`payment.failed` and `order.paid` on `POST /api/v1/webhooks/razorpay`. Use a
separate Test Mode account or isolated inventory for verification. Configure
the admission window and customer cancellation cutoff before enabling sales.

The reservation request budget defaults to two seconds. Set
`MRS_SERVER.RESERVATION_TIMEOUT_SECONDS` between 1 and 15 for environments
with slower PostgreSQL round trips. This setting leaves the seat lock wait
and the hold duration independent of the request budget.

For an ambiguous order response, the worker [looks up the stored receipt](https://razorpay.com/docs/api/orders/fetch-all/).
A missing lookup leaves the attempt unresolved. Seat protection still ends
on schedule. Investigate dead reconciliation jobs and match the receipt against
the provider before requeueing work. Refund processing checks existing refunds
before submission and uses the persisted receipt as the provider idempotency
key. Enable refund resubmission only for a merchant account where Razorpay
supports [idempotent normal refunds](https://razorpay.com/docs/api/refunds/create-normal/#idempotency). Otherwise, ambiguous refund submissions
enter review when the lookup window expires. Review cases retain the original
charge and refund amount. Notification retries are independent of payment
jobs. A lost email acknowledgement can result in duplicate delivery.
