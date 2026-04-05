# SyncCrowd Architecture and Boundaries

## System topology

SyncCrowd is intentionally small, but it is still a true distributed system: multiple independently started Go services coordinate over HTTP while sharing PostgreSQL as durable state.

### Runtime components

- [`gateway`](../cmd/gateway/main.go): public edge API, authentication, authorization, and request forwarding.
- [`task-service`](../cmd/task-service/main.go): authoritative task lifecycle state machine.
- [`worker-service`](../cmd/worker-service/main.go): worker heartbeat handling and worker-facing task operations.
- [`reaper`](../cmd/reaper/main.go): background recovery loop for expired task leases.
- [`postgres`](../docker-compose.yml): shared durable system of record.

## Communication paths

### External client paths

1. Clients call [`gateway`](../internal/service/gateway/service.go).
2. [`gateway`](../internal/service/gateway/service.go) validates JWTs, enforces roles, and forwards internal requests.
3. Requesters interact with task APIs; workers interact with worker APIs.

### Internal service-to-service paths

- [`gateway`](../internal/service/gateway/service.go) -> [`task-service`](../internal/service/taskservice/service.go)
  - create task
  - list requester tasks
  - approve/reject submitted tasks
- [`gateway`](../internal/service/gateway/service.go) -> [`worker-service`](../internal/service/workerservice/service.go)
  - heartbeat
  - list open tasks
  - claim task
  - submit task result
- [`worker-service`](../internal/service/workerservice/service.go) -> [`task-service`](../internal/service/taskservice/service.go)
  - list open tasks
  - claim task
  - submit task result
- [`reaper`](../internal/service/reaper/service.go) -> [`store`](../internal/store/store.go)
  - release expired claims

### Data path summary

- Authentication state is stateless JWT verification at [`gateway.requireRole()`](../internal/service/gateway/service.go:243).
- Durable business state lives in PostgreSQL via [`store.Store`](../internal/store/store.go:24).
- Claim exclusivity is enforced in the database by a single conditional [`UPDATE`](../internal/store/store.go:119), not by in-memory locks.

## Trust boundaries

### Boundary 1: Internet -> gateway

This is the highest-risk boundary.

- Untrusted inputs: JSON bodies, bearer tokens, path parameters.
- Protections:
  - strict JSON decoding in [`httpx.DecodeJSON()`](../internal/platform/httpx/httpx.go:33)
  - credential and task payload validation in [`gateway`](../internal/service/gateway/service.go)
  - JWT parsing and role checks in [`gateway.requireRole()`](../internal/service/gateway/service.go:243)
  - per-request correlation via `X-Request-ID`

### Boundary 2: gateway -> internal services

This boundary is semi-trusted and protected by a shared secret.

- Internal requests include [`X-Service-Secret`](../internal/platform/httpx/httpx.go:14), user identity, role, and propagated request ID.
- [`task-service.requireInternal()`](../internal/service/taskservice/service.go:178) and [`worker-service.requireInternal()`](../internal/service/workerservice/service.go:131) reject missing or incorrect secrets.
- Risk: a leaked shared secret would allow direct internal API access; this is acceptable for the course MVP but should be replaced by mTLS or signed service identity in production.

### Boundary 3: services -> PostgreSQL

- PostgreSQL is the source of truth for users, tasks, leases, submissions, and reviews.
- The main correctness boundary is transactional database state, especially the atomic claim operation in [`store.ClaimTask()`](../internal/store/store.go:119).

## Concurrency model

### HTTP concurrency

Each service uses Go's standard [`net/http`](https://pkg.go.dev/net/http) server, so requests are handled concurrently.

### Consistency-critical concurrency

The most important race is two workers attempting to claim the same open task.

- Correctness does **not** rely on the gateway or worker-service serializing requests.
- Correctness is pushed into PostgreSQL with a conditional update in [`store.ClaimTask()`](../internal/store/store.go:119): only rows still in `open` state transition to `claimed`.
- This creates the course-relevant evidence point that the system uses durable-state arbitration rather than process-local locking.

### Lease concurrency

- Worker heartbeats extend claim deadlines in [`store.TouchWorkerAndExtendClaims()`](../internal/store/store.go:183).
- [`reaper.Run()`](../internal/service/reaper/service.go:21) concurrently scans for expired claims and reopens them via [`store.ReleaseExpiredClaims()`](../internal/store/store.go:207).
- This creates a deliberate failure-recovery boundary: a worker can disappear without manual intervention.

## Failure boundaries

### Gateway failure

- Public entrypoint becomes unavailable.
- Internal services and database state remain intact.
- In-flight client requests fail fast; no queueing or retry layer is present.

### Worker-service failure

- Worker-facing operations fail.
- Existing task state remains durable in PostgreSQL.
- Heartbeats stop being forwarded, so claims eventually expire and are recoverable by the reaper.

### Task-service failure

- Task creation, claiming, submission, and review stop.
- Gateway and worker-service remain up but dependent requests fail with service-unavailable responses.

### Reaper failure

- Existing claims are not immediately released when workers disappear.
- System safety is preserved, but liveness degrades because tasks can remain stuck in `claimed` state longer than intended.

### PostgreSQL failure

- This is the main shared dependency.
- Most write paths fail closed with `503`-style responses.
- No alternative storage path exists, so correctness is preserved by refusing to proceed.

## Observability-relevant design notes

The repository now exposes lightweight but demonstrable observability artifacts:

- correlation/request ID propagation across service hops
- structured request completion logs with method, path, status, duration, and request ID
- per-service debug metrics endpoint at [`GET /debug/metrics`](../internal/service/gateway/service.go:64)
- task-service state snapshot at [`store.SystemStats()`](../internal/store/store.go:222)

These additions make it easier to defend architectural claims with evidence during demos instead of relying on narrative only.
