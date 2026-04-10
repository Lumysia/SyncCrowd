# SyncCrowd

SyncCrowd is a distributed crowdsourcing task platform built with Go. Multiple independent services coordinate over HTTP with PostgreSQL as shared durable state.

Requesters publish tasks. Workers claim and complete them. The system ensures that concurrent claims are resolved safely, failed workers do not leave tasks stuck, and all behavior is observable.

## Architecture

The system consists of six components:

| Component | Role | Port |
|---|---|---|
| **Frontend** | Browser-based demo UI with requester/worker emulators | 8088 |
| **Gateway** | Public API, authentication, authorization, request forwarding, demo endpoints | 8080 |
| **Task Service** | Task lifecycle: create, claim, submit, review | 8081 |
| **Worker Service** | Worker-facing operations: heartbeat, task browsing, claim/submit forwarding | 8082 |
| **Dispatcher** | Automatic task assignment to active workers | — |
| **Reaper** | Background process that recovers expired task leases | — |
| **PostgreSQL** | Shared durable state for users, tasks, and leases | 5432 |

### Communication Flow

```
Browser → Frontend (nginx) → Gateway → Task Service
                                   → Worker Service → Task Service
Dispatcher → PostgreSQL (direct)
Reaper → PostgreSQL (direct)
```

All external requests enter through the gateway. Internal services communicate over HTTP with identity propagation (`X-User-ID`, `X-User-Role`, `X-Request-ID`) and a shared service secret (`X-Service-Secret`). The dispatcher automatically assigns open tasks to active workers based on recent heartbeat activity.

## Key Features

### Concurrency-Safe Task Claiming

Multiple workers can attempt to claim the same task simultaneously. Correctness is enforced in PostgreSQL using a conditional `UPDATE` — only tasks in `open` status can transition to `claimed`. Competing requests receive `409 Conflict`.

### Automatic Task Dispatch

The dispatcher service automatically assigns open tasks to active workers. Workers are considered active if they've sent a heartbeat within the configured activity window (default: 45 seconds). The dispatcher runs on a configurable interval (default: 3 seconds) and assigns tasks to workers with no currently claimed tasks, using PostgreSQL's `FOR UPDATE SKIP LOCKED` to prevent race conditions.

### Lease-Based Failure Recovery

When a worker claims a task, a lease deadline is set. Workers extend the lease by sending periodic heartbeats. If a worker disappears and the lease expires, the reaper automatically reopens the task for reassignment.

### Role-Based Access Control

Tokens contain user identity and role. The gateway enforces role checks before forwarding requests, and downstream services re-verify roles as a defense-in-depth measure.

### Observability

- Structured JSON logs with request ID, method, path, status, and duration
- Request ID propagation across all service hops
- Per-service `/healthz` and `/debug/metrics` endpoints
- Live database state snapshot via the task-service metrics endpoint
- Browser-based frontend with real-time task status charts and worker inspection

## Quick Start

```bash
docker compose up --build
```

The frontend is available at `http://localhost:8088`.

The gateway is available at `http://localhost:8080`.

The frontend includes requester and worker emulators for testing the system without manual API calls. See [Frontend Documentation](docs/frontend.md) for details on using the emulators and understanding the dispatcher behavior.

## Task Lifecycle

1. Requester registers and creates a task → status: `open`
2. Worker registers and sends heartbeat to become active
3. Dispatcher automatically assigns open tasks to active workers → status: `claimed`
   - Workers can also manually claim tasks via the API
4. Worker sends heartbeats to maintain the lease
5. Worker submits a result → status: `submitted`
6. Requester approves or rejects → status: `approved` or `rejected`
7. If the worker disappears, the reaper resets the task → status: `open`

## API Overview

### Public Endpoints (Gateway :8080)

| Method | Path | Role | Description |
|---|---|---|---|
| POST | `/v1/requesters/register` | — | Register a requester |
| POST | `/v1/workers/register` | — | Register a worker |
| POST | `/v1/requesters/login` | — | Login as requester |
| POST | `/v1/workers/login` | — | Login as worker |
| POST | `/v1/tasks` | requester | Create a task |
| GET | `/v1/tasks/mine` | requester | List my tasks |
| POST | `/v1/tasks/{id}/approve` | requester | Approve a submitted task |
| POST | `/v1/tasks/{id}/reject` | requester | Reject a submitted task |
| GET | `/v1/worker/tasks/open` | worker | List open tasks |
| GET | `/v1/worker/tasks/mine` | worker | List my claimed/submitted tasks |
| POST | `/v1/worker/tasks/{id}/claim` | worker | Claim a task |
| POST | `/v1/worker/tasks/{id}/submit` | worker | Submit a result |
| POST | `/v1/worker/heartbeat` | worker | Send heartbeat |

### Demo Endpoints (Gateway :8080)

| Method | Path | Description |
|---|---|---|
| GET | `/v1/demo/workers` | List active workers with task counts |
| GET | `/v1/demo/workers/{id}` | Get tasks for a specific worker |

These demo endpoints are used by the frontend's worker emulator to inspect worker state without requiring worker authentication.

### Observability Endpoints (All Services)

| Method | Path | Description |
|---|---|---|
| GET | `/healthz` | Health check |
| GET | `/debug/metrics` | Request counts, route usage, status codes, uptime |

## Technology Stack

- **Language**: Go
- **Database**: PostgreSQL 17
- **Containerization**: Docker Compose
- **Authentication**: Custom HMAC-SHA256 signed tokens
- **Password Hashing**: bcrypt (cost 12)

## Project Structure

```
cmd/
  gateway/          Public API gateway
  task-service/     Task lifecycle service
  worker-service/   Worker-facing service
  reaper/           Lease recovery background process
  dispatcher/       Automatic task assignment service
internal/
  model/            Domain types (User, Task, Session, WorkerSummary)
  platform/
    auth/           Token generation and password hashing
    config/         Environment-based configuration
    database/       PostgreSQL connection and migrations
    httpx/          HTTP helpers, CORS, request ID propagation
    logging/        Structured JSON logger
    observability/  In-memory metrics collector
    server/         Graceful HTTP server
  service/
    gateway/        Gateway handlers and middleware
    taskservice/    Task-service handlers
    workerservice/  Worker-service handlers
    dispatcher/     Automatic task dispatch logic
    reaper/         Lease recovery logic
  store/            Database access layer
frontend/
  index.html        Browser-based demo UI
  css/
    styles.css      Frontend styles
  js/
    app.js          Frontend application logic
  Dockerfile        Frontend containerization
  nginx.conf        nginx configuration
migrations/
  001_init.sql      Database schema
docs/
  frontend.md       Frontend and emulator documentation
  dispatcher.md     Dispatcher behavior and configuration
```

## License

See [LICENSE](LICENSE).
