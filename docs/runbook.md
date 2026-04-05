# SyncCrowd Deployment, Operations, and Failure Runbook

## Start the system

### Full stack

```bash
docker compose up --build
```

### Health and debug checks

Once started, verify:

```bash
curl -s http://localhost:8080/healthz
curl -s http://localhost:8081/healthz
curl -s http://localhost:8082/healthz
curl -s http://localhost:8080/debug/metrics | jq
curl -s http://localhost:8081/debug/metrics | jq
curl -s http://localhost:8082/debug/metrics | jq
```

## What to watch during a demo

### Logs

Each HTTP request now emits structured start/complete logs with:

- `requestId`
- `method`
- `path`
- `status`
- `duration`
- `remoteAddr`

This is the easiest way to prove cross-service request flow and to trace one client action through the system.

### Metrics endpoint

[`GET /debug/metrics`](../internal/service/gateway/service.go:64) exposes:

- service identity and uptime
- in-flight request count
- total request count
- per-route hit counts
- per-status-class counts
- for task-service, a live database-backed state snapshot of users/tasks/leases

## Failure demo runbook

### 1. Authentication and authorization guardrails

- Call a protected endpoint without a token.
- Show `401` and matching request log.
- Call a requester-only endpoint using a worker token.
- Show `403` and matching request log.

### 2. Concurrent claim race

- Create one task.
- Use two workers or concurrent curls to claim the same task.
- Expected result: only one successful claim, the other receives conflict.
- Evidence:
  - response payloads
  - structured logs with shared or comparable timestamps
  - task counts visible in task-service debug metrics

### 3. Lease expiry and recovery

- Claim a task.
- Stop sending heartbeat.
- Wait longer than [`CLAIM_LEASE_DURATION`](../internal/platform/config/config.go:48) plus one [`REAPER_INTERVAL`](../internal/platform/config/config.go:49).
- Show the claim reopening in [`task-service`](../internal/service/taskservice/service.go) debug metrics and reaper logs.

### 4. Dependency failure handling

- Stop [`task-service`](../cmd/task-service/main.go) or PostgreSQL.
- Issue a create/claim/list request through [`gateway`](../cmd/gateway/main.go).
- Expected result: the client sees a failure response; the gateway log still records request ID and completion status.

## Operational limitations worth stating explicitly

- Internal service authentication is a static shared secret, not mTLS.
- There is no retry queue or circuit breaker.
- Metrics are in-memory and reset on process restart.
- Debug metrics are intentionally unauthenticated for local demo convenience and should not be exposed publicly in a real deployment.
