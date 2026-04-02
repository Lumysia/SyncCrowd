# SyncCrowd Evaluation Criteria and Evidence Plan

## Why this document exists

The audit identified a major A+ gap: claims about distributed-systems behavior existed, but evidence artifacts were thin. This document turns system behavior into demonstrable criteria tied directly to repository code and demo outputs.

## Evaluation criteria

### E1. Safety of concurrent claiming

**Question:** Can two workers both acquire the same open task?

**Mechanism under test:** atomic conditional update in [`store.ClaimTask()`](../internal/store/store.go:133).

**Pass condition:** across a burst of concurrent claim attempts for one task, exactly one attempt succeeds.

**Evidence artifacts:**

- focused concurrency unit evidence from [`internal/service/taskservice/service_test.go`](../internal/service/taskservice/service_test.go)
- integration evidence from [`internal/service/gateway/service_test.go`](../internal/service/gateway/service_test.go) showing one winner across gateway → worker-service → task-service-style forwarding
- committed transcript/log/metrics artifacts in [`docs/evidence-artifacts.md`](./evidence-artifacts.md)

### E2. Failure recovery after worker disappearance

**Question:** Does the system recover liveness after a worker stops heartbeating?

**Mechanisms under test:**

- claim deadline extension in [`store.TouchWorkerAndExtendClaims()`](../internal/store/store.go:197)
- expiry recovery in [`store.ReleaseExpiredClaims()`](../internal/store/store.go:221)
- periodic execution in [`reaper.Run()`](../internal/service/reaper/service.go:21)

**Pass condition:** a claimed task returns to `open` after lease expiry when no heartbeat is received.

**Evidence artifacts:**

- focused expiry unit evidence from [`internal/service/taskservice/service_test.go`](../internal/service/taskservice/service_test.go)
- committed reaper/log/metrics snapshots in [`docs/evidence-artifacts.md`](./evidence-artifacts.md)

### E3. Boundary enforcement

**Question:** Are trust boundaries enforced at the API edge and internal service boundary?

**Mechanisms under test:**

- JWT and role enforcement in [`gateway.requireRole()`](../internal/service/gateway/service.go:251)
- internal secret checks in [`task-service.requireInternal()`](../internal/service/taskservice/service.go:190) and [`worker-service.requireInternal()`](../internal/service/workerservice/service.go:140)

**Pass condition:** unauthorized or mis-scoped requests fail with the expected status codes.

**Evidence artifacts:**

- gateway boundary tests in [`internal/service/gateway/service_test.go`](../internal/service/gateway/service_test.go)
- internal-boundary tests in [`internal/service/workerservice/service_test.go`](../internal/service/workerservice/service_test.go)
- committed curl-style transcripts and log examples in [`docs/evidence-artifacts.md`](./evidence-artifacts.md)

### E4. Observability quality

**Question:** Can one user action be traced across services during a live demo?

**Mechanisms under test:**

- request ID extraction/generation in [`httpx`](../internal/platform/httpx/httpx.go)
- propagation in [`gateway.forwardJSON()`](../internal/service/gateway/service.go:274) and [`worker-service.forwardTaskRequest()`](../internal/service/workerservice/service.go:113)
- per-service debug metrics endpoints

**Pass condition:** a single client request produces a stable `requestId` visible in multiple service logs and debug endpoints expose live counters.

**Evidence artifacts:**

- request-ID preservation checks in [`internal/platform/httpx/httpx_test.go`](../internal/platform/httpx/httpx_test.go)
- multi-hop propagation coverage in [`internal/service/gateway/service_test.go`](../internal/service/gateway/service_test.go)
- committed log and metrics snapshots in [`docs/evidence-artifacts.md`](./evidence-artifacts.md)

## Suggested evidence collection sequence

1. Start all services and save `healthz` plus `/debug/metrics` outputs.
2. Run registration/login/create-task flow and capture request IDs from logs.
3. Run concurrent claim demo and save:
   - terminal output
   - task-service `/debug/metrics` before/after
4. Run lease-expiry demo and save:
   - worker heartbeat stop time
   - reaper log entry
   - task-service `/debug/metrics` before/after
5. Run `go test ./...` and keep the output as supporting artifact.

## Current evidence available directly in the repository

- concurrency test: [`internal/service/taskservice/service_test.go`](../internal/service/taskservice/service_test.go)
- gateway validation test: [`internal/service/gateway/service_test.go`](../internal/service/gateway/service_test.go)
- new request-ID and metrics tests: [`internal/platform/httpx/httpx_test.go`](../internal/platform/httpx/httpx_test.go)
- committed demo evidence pack: [`docs/evidence-artifacts.md`](./evidence-artifacts.md)

These artifacts do not replace a live demo, but they materially strengthen the evidence base for A+ rubric evaluation.
