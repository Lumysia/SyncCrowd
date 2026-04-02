# SyncCrowd

SyncCrowd is a simplified distributed crowdsourcing MVP designed for a distributed systems course demo. The system runs as multiple independent Go services communicating over HTTP with PostgreSQL as durable state.

## A+-Readiness Documentation

- [`docs/architecture.md`](docs/architecture.md): project-specific architecture, communication paths, trust boundaries, concurrency model, and failure boundaries
- [`docs/runbook.md`](docs/runbook.md): deployment/runbook guidance plus failure-demo steps
- [`docs/evaluation.md`](docs/evaluation.md): measurable evaluation criteria and evidence plan tied to code and tests
- [`docs/evidence-artifacts.md`](docs/evidence-artifacts.md): committed request/response transcripts, representative log lines, `/debug/metrics` snapshots, and explicit rubric tie-ins

## Components

- [`gateway`](cmd/gateway/main.go): public API, authentication, role enforcement, request forwarding
- [`task-service`](cmd/task-service/main.go): requester task lifecycle, atomic claiming, result review
- [`worker-service`](cmd/worker-service/main.go): worker heartbeats, task browsing, claim and submit forwarding
- [`reaper`](cmd/reaper/main.go): background lease expiry and task release
- [`postgres`](docker-compose.yml): durable shared state

## Core Behaviors

- Requesters can register, log in, create tasks, and approve or reject results.
- Workers can register, log in, send heartbeats, view open tasks, claim work, and submit results.
- Atomic claiming is enforced in PostgreSQL with a single conditional update so two workers cannot claim the same task.
- Expired worker leases are released by the reaper and can be reassigned.
- Validation rejects malformed input and unauthorized role usage.
- All services expose JSON structured logs, [`/healthz`](cmd/gateway/main.go), and lightweight debug metrics at [`/debug/metrics`](internal/service/gateway/service.go:64).

## Quick Start

```bash
docker compose up --build
```

The public API is exposed through [`gateway`](cmd/gateway/main.go) on `http://localhost:8080`.

Useful observability endpoints for demos:

```bash
curl -s http://localhost:8080/debug/metrics | jq
curl -s http://localhost:8081/debug/metrics | jq
curl -s http://localhost:8082/debug/metrics | jq
```

## Example Flow

Register requester:

```bash
curl -s http://localhost:8080/v1/requesters/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"requester@example.com","password":"Password123!"}'
```

Register worker:

```bash
curl -s http://localhost:8080/v1/workers/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"worker@example.com","password":"Password123!"}'
```

Create task with requester token:

```bash
curl -s http://localhost:8080/v1/tasks \
  -H 'Authorization: Bearer REQUESTER_TOKEN' \
  -H 'Content-Type: application/json' \
  -d '{"title":"Label image","payload":"cat-or-dog"}'
```

Worker heartbeat:

```bash
curl -s http://localhost:8080/v1/worker/heartbeat \
  -H 'Authorization: Bearer WORKER_TOKEN' \
  -H 'Content-Type: application/json' \
  -d '{}'
```

Claim task:

```bash
curl -s -X POST http://localhost:8080/v1/worker/tasks/TASK_ID/claim \
  -H 'Authorization: Bearer WORKER_TOKEN'
```

## Local Development

Run PostgreSQL only:

```bash
docker compose up postgres -d
```

Run tests:

```bash
go test ./...
```

Run a single service locally:

```bash
DATABASE_URL=postgres://syncrowd:syncrowd@localhost:5432/syncrowd?sslmode=disable \
JWT_SECRET=syncrowd-development-secret \
SERVICE_SHARED_SECRET=syncrowd-internal-secret \
TASK_SERVICE_URL=http://localhost:8081 \
WORKER_SERVICE_URL=http://localhost:8082 \
HTTP_ADDR=:8080 \
go run ./cmd/gateway
```

Equivalent commands exist for [`task-service`](cmd/task-service/main.go), [`worker-service`](cmd/worker-service/main.go), and [`reaper`](cmd/reaper/main.go).

## Devcontainer Quickstart Demo

1. Open the repository in VS Code and choose **Reopen in Container**.
2. Wait for the [`postCreateCommand`](.devcontainer/devcontainer.json) to finish downloading Go modules into workspace-local caches.

3. In four terminals inside the container, run the services:

```bash
HTTP_ADDR=:8081 SERVICE_NAME=task-service go run ./cmd/task-service
```

```bash
HTTP_ADDR=:8082 SERVICE_NAME=worker-service TASK_SERVICE_URL=http://localhost:8081 go run ./cmd/worker-service
```

```bash
HTTP_ADDR=:8080 SERVICE_NAME=gateway TASK_SERVICE_URL=http://localhost:8081 WORKER_SERVICE_URL=http://localhost:8082 go run ./cmd/gateway
```

```bash
SERVICE_NAME=reaper go run ./cmd/reaper
```

4. Verify health endpoints:

```bash
curl -s http://localhost:8080/healthz
curl -s http://localhost:8081/healthz
curl -s http://localhost:8082/healthz
```

5. Run tests in the devcontainer:

```bash
go test ./...
```

## A+-Oriented Demo Flow

1. Read [`docs/architecture.md`](docs/architecture.md) to frame the communication and trust boundaries.
2. Start the stack and capture baseline outputs from each [`/debug/metrics`](internal/service/gateway/service.go:64) endpoint.
3. Run the happy path:
   - register requester
   - register worker
   - create task
   - heartbeat
   - list open tasks
   - claim
   - submit
   - approve/reject
4. While running the happy path, show that the same `X-Request-ID` appears in logs across service hops.
5. Run the two strongest failure-oriented demos:
   - concurrent claim race
   - lease expiry and reaper recovery
6. Use [`docs/evaluation.md`](docs/evaluation.md) to map each demo to an explicit pass/fail criterion and evidence artifact.
7. Open [`docs/evidence-artifacts.md`](docs/evidence-artifacts.md) during the re-audit to show committed examples of transcripts, logs, metrics snapshots, wrong-role rejection, and request-ID propagation.

Fastest demo path in the devcontainer:
- register a requester through [`POST /v1/requesters/register`](internal/service/gateway/service.go:58)
- register a worker through [`POST /v1/workers/register`](internal/service/gateway/service.go:58)
- create a task through [`POST /v1/tasks`](internal/service/gateway/service.go:108)
- send heartbeat through [`POST /v1/worker/heartbeat`](internal/service/gateway/service.go:177)
- list open tasks through [`GET /v1/worker/tasks/open`](internal/service/gateway/service.go:166)
- claim through [`POST /v1/worker/tasks/{id}/claim`](internal/service/gateway/service.go:190)
- submit through [`POST /v1/worker/tasks/{id}/submit`](internal/service/gateway/service.go:190)
- approve or reject through [`POST /v1/tasks/{id}/approve`](internal/service/gateway/service.go:153) or [`POST /v1/tasks/{id}/reject`](internal/service/gateway/service.go:153)

## Failure Behaviors to Demo

- Concurrent claim race: multiple workers attempt to claim the same task and only one succeeds.
- Lease expiry: stop heartbeats and wait for [`reaper`](cmd/reaper/main.go) to release the task.
- Malformed input rejection: send invalid email, weak password, empty title, or oversized payload.
- Dependency unavailability: stop [`task-service`](cmd/task-service/main.go) or PostgreSQL and show fail-closed behavior plus request-ID-linked logs.

## Evidence Artifacts in the Repository

- [`docs/architecture.md`](docs/architecture.md)
- [`docs/runbook.md`](docs/runbook.md)
- [`docs/evaluation.md`](docs/evaluation.md)
- [`docs/evidence-artifacts.md`](docs/evidence-artifacts.md)
- [`internal/platform/httpx/httpx_test.go`](internal/platform/httpx/httpx_test.go)
- [`internal/service/gateway/service_test.go`](internal/service/gateway/service_test.go)
- [`internal/service/taskservice/service_test.go`](internal/service/taskservice/service_test.go)

## Repository Layout

- [`cmd/`](cmd)
- [`internal/model`](internal/model)
- [`internal/platform`](internal/platform)
- [`internal/service`](internal/service)
- [`internal/store`](internal/store)
- [`migrations`](migrations)
