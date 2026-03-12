# TDD-2: SyncCrowd Technical Design Document - Robustness

**Project:** SyncCrowd - Distributed Crowdsourcing Task Platform  
**Course:** ENGR6710G - Distributed Systems  
**Version:** 1.0  
**Last Updated:** March 2026  
**Parent Document:** [TDD-0-Master](TDD-0-Master.md)

---

## 1. Failure & Resilience

This section addresses the **Failure & Resilience** course pillar, documenting how the system detects, handles, and recovers from failures.

### 1.1 Failure Matrix

| Failure Scenario | Detection Mechanism | Recovery Action | Data Impact |
|------------------|--------------------|-----------------|-------------|
| **Worker Crash During Task Execution** | Heartbeat timeout - Worker fails to send heartbeat within 30s interval | Task status reset to Available; Task reassignment triggered via TaskReassigned event; Worker status set to Offline | No data loss - task state persisted in PostgreSQL; in-progress work lost but recoverable |
| **Network Timeout** | gRPC call exceeds configured deadline - 5s for reads, 10s for writes | Retry with exponential backoff - 3 attempts with 1s, 2s, 4s delays; Circuit breaker opens after 5 consecutive failures | Request may be retried; idempotent operations ensure consistency |
| **Service Restart** | Health check endpoint returns non-200 or timeout | Container orchestrator restarts service; Service reads last state from PostgreSQL; Event stream replay from last ACK | No data loss - state in PostgreSQL; events in Redis Streams preserved |
| **Database Connection Failure** | Connection pool exhaustion; SQL driver returns connection error | Circuit breaker opens; Retry connection with backoff; Fail-fast with 503 Service Unavailable | In-flight transactions rolled back; committed data preserved |
| **Message Broker Failure** | Redis XADD/XREAD returns connection error; Ping timeout | Circuit breaker opens; Events buffered in memory queue - max 1000 events; Retry with backoff | Events may be delayed; no loss if service memory preserved; potential loss on service crash |

### 1.2 Resilience Patterns

| Pattern | Implementation | Use Case |
|---------|---------------|----------|
| **Retry with Exponential Backoff** | Go library: `github.com/sethvargo/go-retry`; Base delay: 1s; Max delay: 30s; Max attempts: 3 | Transient network failures, temporary database connection issues |
| **Circuit Breaker** | Go library: `github.com/sony/gobreaker`; Open threshold: 5 failures; Half-open requests: 1; Timeout: 30s | Preventing cascade failures when downstream service is unhealthy |
| **Timeout Configuration** | gRPC deadlines via `context.WithTimeout`; Read operations: 5s; Write operations: 10s; Long-polling: 30s | Preventing resource exhaustion from hanging requests |
| **Task Reassignment on Worker Failure** | Background goroutine monitors worker heartbeats; On timeout: UPDATE task SET status=Available WHERE assigned_to=?; Publish TaskReassigned event | Ensuring tasks are not stuck when workers fail |
| **Health Checks** | HTTP GET `/health` endpoint; Checks: database ping, Redis ping, service readiness; Response: 200 OK or 503 with details | Container orchestration, load balancer health verification |
| **Graceful Shutdown** | SIGTERM handler; Stop accepting new requests; Wait for in-flight requests with 30s timeout; Close connections | Service restarts and deployments without request loss |

### 1.3 Failure Recovery Flow Diagrams

#### 1.3.1 Worker Crash Detection and Task Reassignment

```mermaid
sequenceDiagram
    participant W as Worker
    participant WS as Worker Service
    participant HB as Heartbeat Monitor
    participant TS as Task Service
    participant DB as PostgreSQL
    participant RS as Redis Streams

    Note over W,RS: Normal Operation
    W->>WS: Heartbeat - every 30s
    WS->>DB: UPDATE worker SET last_heartbeat=NOW
    DB-->>WS: OK

    Note over W,RS: Worker Crashes
    W--xWS: Connection lost
    
    loop Every 10s - Heartbeat Check
        HB->>DB: SELECT workers WHERE last_heartbeat < NOW - 60s
        DB-->>HB: List of timed-out workers
    end

    Note over W,RS: Detection and Recovery
    HB->>WS: Notify worker timeout
    WS->>DB: UPDATE worker SET status=offline
    WS->>TS: ReleaseWorkerTasks RPC
    activate TS
    TS->>DB: SELECT tasks WHERE assigned_to=worker_id AND status IN [claimed, in_progress]
    DB-->>TS: Tasks to reassign
    loop For each task
        TS->>DB: UPDATE task SET status=available, assigned_to=NULL
        TS->>RS: XADD task_reassigned event
    end
    TS-->>WS: Tasks released
    deactivate TS
    RS-->>WS: Event published
```

#### 1.3.2 Service Restart Recovery Flow

```mermaid
sequenceDiagram
    participant ORCH as Container Orchestrator
    participant SVC as Service Instance
    participant DB as PostgreSQL
    participant RS as Redis Streams
    participant PROM as Prometheus

    Note over ORCH,PROM: Service Health Failure
    ORCH->>SVC: GET /health
    SVC--xorCH: Timeout or Error
    ORCH->>ORCH: Mark service unhealthy

    Note over ORCH,PROM: Graceful Shutdown Attempt
    ORCH->>SVC: SIGTERM
    SVC->>SVC: Stop accepting connections
    SVC->>SVC: Wait for in-flight requests
    SVC->>DB: Close connection pool
    SVC->>RS: Close stream consumers
    SVC-->>ORCH: Exit 0

    Note over ORCH,PROM: Service Restart
    ORCH->>SVC: Start new instance
    activate SVC
    SVC->>DB: Initialize connection pool
    SVC->>RS: Join consumer groups
    SVC->>RS: Resume from last ACK position
    SVC->>PROM: Register metrics
    SVC->>SVC: Mark as ready

    Note over ORCH,PROM: Health Check Success
    ORCH->>SVC: GET /health
    SVC-->>ORCH: 200 OK - all checks passed
    deactivate SVC
```

---

## 2. Security & Trust

This section addresses the **Security & Trust** course pillar, documenting authentication, authorization, and trust boundaries.

### 2.1 Trust Boundaries Diagram

```mermaid
flowchart TB
    subgraph EXTERNAL[External Zone - Public Internet]
        REQ[Requester Client]
        WRK[Worker Client]
        ATT[Attacker]
    end

    subgraph DMZ[DMZ - API Gateway]
        GW[API Gateway]
        RL[Rate Limiter]
        AUTH[JWT Validator]
    end

    subgraph INTERNAL[Internal Zone - Services]
        TS[Task Service]
        WS[Worker Service]
        NS[Notification Service]
    end

    subgraph DATA[Data Zone - Protected]
        DB[(PostgreSQL)]
        RS[Redis Streams]
        CACHE[Redis Cache]
    end

    REQ -->|HTTPS| GW
    WRK -->|HTTPS| GW
    ATT -.->|Blocked| GW

    GW --> RL
    RL --> AUTH
    AUTH -->|gRPC mTLS| TS
    AUTH -->|gRPC mTLS| WS

    TS -->|SQL TLS| DB
    WS -->|SQL TLS| DB
    TS <-->|Redis Protocol| RS
    WS <-->|Redis Protocol| RS
    GW -->|Redis Protocol| CACHE

    style EXTERNAL fill:#ffcccc
    style DMZ fill:#ffffcc
    style INTERNAL fill:#ccffcc
    style DATA fill:#ccccff
```

### 2.2 Authentication & Authorization

| Actor | Authentication Method | Permissions | Token Lifetime |
|-------|----------------------|-------------|----------------|
| **Requester** | JWT signed with RS256; Claims: sub, email, role=requester | Create tasks; View own tasks; Approve/reject results; View worker profiles | Access token: 15 min; Refresh token: 7 days |
| **Worker** | JWT signed with RS256; Claims: sub, email, role=worker, worker_id | Register profile; View available tasks; Claim tasks; Submit results; View own earnings | Access token: 15 min; Refresh token: 7 days |
| **Admin** | JWT signed with RS256; Claims: sub, email, role=admin | All requester and worker permissions; View all tasks; Manage users; View system metrics | Access token: 15 min; Refresh token: 24 hours |
| **Service-to-Service** | mTLS with mutual certificate verification; Service identity in certificate CN | Internal gRPC calls; Database access; Message broker access | Certificate rotation: 30 days |

### 2.3 Input Validation Rules

| Input Field | Validation Rules | Error Response |
|-------------|-----------------|----------------|
| **Task Title** | Required; Length: 3-255 characters; No HTML tags; No SQL special characters | 400 Bad Request: `{"error": "invalid_title", "message": "Title must be 3-255 characters"}` |
| **Task Description** | Required; Length: 10-10000 characters; No script tags; Sanitized HTML allowed | 400 Bad Request: `{"error": "invalid_description", "message": "Description must be 10-10000 characters"}` |
| **Task Reward** | Required; Decimal with 2 places; Range: 0.01-10000.00; Must be positive | 400 Bad Request: `{"error": "invalid_reward", "message": "Reward must be between 0.01 and 10000.00"}` |
| **Task Deadline** | Optional; ISO 8601 format; Must be future date; Max 1 year ahead | 400 Bad Request: `{"error": "invalid_deadline", "message": "Deadline must be a future date"}` |
| **Worker Name** | Required; Length: 2-100 characters; Alphanumeric with spaces and hyphens | 400 Bad Request: `{"error": "invalid_name", "message": "Name must be 2-100 characters"}` |
| **Worker Email** | Required; Valid email format; Max 255 characters; Unique in system | 400 Bad Request: `{"error": "invalid_email", "message": "Invalid email format"}` or 409 Conflict |
| **Worker Skills** | Optional; Array of strings; Each skill: 1-50 characters; Max 20 skills | 400 Bad Request: `{"error": "invalid_skills", "message": "Each skill must be 1-50 characters, max 20 skills"}` |
| **Task Claim Request** | Valid task_id UUID; Worker must be in available status; Task must be in available status | 400 Bad Request: `{"error": "claim_failed", "message": "Task not available for claim"}` |
| **Result Submission Data** | Required; JSON object; Max size: 1MB; No executable content; Valid JSON structure | 400 Bad Request: `{"error": "invalid_result", "message": "Result data must be valid JSON under 1MB"}` |

### 2.4 Security Headers and Rate Limiting

| Protection | Configuration | Scope |
|------------|--------------|-------|
| **CORS** | Allowed origins: configured frontend domains; Methods: GET, POST, PUT, DELETE; Credentials: enabled; Max age: 3600s | API Gateway - all REST endpoints |
| **Rate Limiting - Anonymous** | 20 requests per minute per IP; Sliding window algorithm; Redis-backed counter | API Gateway - unauthenticated endpoints |
| **Rate Limiting - Authenticated** | 100 requests per minute per user; Sliding window algorithm; Redis-backed counter | API Gateway - authenticated endpoints |
| **Rate Limiting - Task Claims** | 10 claims per minute per worker; Prevents task hoarding | API Gateway - POST /tasks/{id}/claim |
| **JWT Validation** | Algorithm: RS256; Verify signature with public key; Verify exp, iat claims; Verify issuer | API Gateway - all authenticated endpoints |
| **HTTPS** | TLS 1.2 minimum; Strong cipher suites; HSTS header: max-age=31536000 | API Gateway - external facing |
| **Input Sanitization** | HTML escape for text fields; JSON schema validation; SQL parameterized queries | All services - all inputs |
| **Request Size Limit** | Max request body: 2MB; Max header size: 8KB | API Gateway - all endpoints |

---

## 3. Observability

This section addresses the **Observability** course pillar, documenting logging, metrics, and health checks.

### 3.1 Logging Strategy

| Log Level | Events | Format | Destination |
|-----------|--------|--------|-------------|
| **DEBUG** | Detailed request/response bodies; Internal state transitions; Development diagnostics | JSON: `{"timestamp": "ISO8601", "level": "DEBUG", "service": "name", "message": "...", "context": {...}}` | Console - development only |
| **INFO** | Service startup/shutdown; Task lifecycle events; Worker registration/disconnection; Successful operations | JSON: `{"timestamp": "ISO8601", "level": "INFO", "service": "name", "event": "type", "correlation_id": "uuid", ...}` | Console + file - all environments |
| **WARN** | Retry attempts; Circuit breaker state changes; Deprecated API usage; Resource approaching limits | JSON: `{"timestamp": "ISO8601", "level": "WARN", "service": "name", "warning": "...", "recommendation": "..."}` | Console + file - all environments |
| **ERROR** | Failed operations; Exception stack traces; External service failures; Validation failures | JSON: `{"timestamp": "ISO8601", "level": "ERROR", "service": "name", "error": "message", "stack": "...", "correlation_id": "uuid"}` | Console + file + alerting |
| **FATAL** | Unrecoverable errors; Service crash; Critical resource exhaustion | JSON: `{"timestamp": "ISO8601", "level": "FATAL", "service": "name", "error": "...", "exit_code": N}` | Console + file + immediate alert |

#### 3.1.1 Key Events to Log

| Event Category | Specific Events | Log Level | Fields |
|----------------|-----------------|-----------|--------|
| **Service Lifecycle** | Startup, shutdown, config reload | INFO | service, version, config_hash |
| **Task Lifecycle** | Created, claimed, submitted, approved, rejected, expired | INFO | task_id, status, worker_id, requester_id, correlation_id |
| **Worker Lifecycle** | Registration, status change, disconnection, timeout | INFO | worker_id, status, last_heartbeat, correlation_id |
| **Authentication** | Login success, login failure, token refresh, token invalid | INFO/WARN | user_id, ip, user_agent, reason |
| **Rate Limiting** | Limit exceeded | WARN | ip, user_id, endpoint, limit, current_count |
| **Circuit Breaker** | Open, half-open, close | WARN | service, target, failure_count |
| **Database** | Connection acquired, connection lost, query timeout | WARN/ERROR | pool_size, wait_time, query_hash |
| **External Calls** | gRPC call success, gRPC call failure, timeout | INFO/ERROR | target_service, method, duration_ms, status_code |

### 3.2 Metrics Collection

| Metric Name | Type | Description | Alert Threshold |
|-------------|------|-------------|-----------------|
| `http_requests_total` | Counter | Total HTTP requests by method, endpoint, status | N/A - used for rate calculation |
| `http_request_duration_seconds` | Histogram | Request latency distribution | p99 > 500ms for 5 min |
| `grpc_requests_total` | Counter | Total gRPC requests by service, method, status | N/A |
| `grpc_request_duration_seconds` | Histogram | gRPC call latency distribution | p99 > 200ms for 5 min |
| `tasks_created_total` | Counter | Total tasks created | N/A |
| `tasks_completed_total` | Counter | Total tasks completed | N/A |
| `tasks_claimed_active` | Gauge | Currently claimed tasks | N/A |
| `tasks_available_active` | Gauge | Currently available tasks | Alert if > 1000 for 10 min |
| `workers_registered_total` | Counter | Total worker registrations | N/A |
| `workers_active` | Gauge | Currently active workers | Alert if < 5 for demo |
| `workers_busy` | Gauge | Workers currently processing tasks | N/A |
| `database_connections_active` | Gauge | Active database connections | Alert if > 80% of pool |
| `database_query_duration_seconds` | Histogram | Database query latency | p99 > 100ms for 5 min |
| `redis_stream_lag` | Gauge | Event stream processing lag in messages | Alert if > 100 messages |
| `circuit_breaker_state` | Gauge | Circuit breaker state: 0=closed, 1=open, 2=half-open | Alert if open for > 1 min |
| `error_rate` | Gauge | Error rate as percentage of total requests | Alert if > 5% for 5 min |

#### 3.2.1 Prometheus Metrics Configuration

```yaml
# Example Prometheus scrape configuration
scrape_interval: 15s
evaluation_interval: 15s

scrape_configs:
  - job_name: 'api-gateway'
    static_configs:
      - targets: ['api-gateway:8080']
    metrics_path: '/metrics'
  
  - job_name: 'task-service'
    static_configs:
      - targets: ['task-service:9090']
  
  - job_name: 'worker-service'
    static_configs:
      - targets: ['worker-service:9090']
  
  - job_name: 'redis'
    static_configs:
      - targets: ['redis-exporter:9121']
  
  - job_name: 'postgres'
    static_configs:
      - targets: ['postgres-exporter:9187']
```

### 3.3 Health Check Endpoints

| Service | Endpoint | Checks | Response |
|---------|----------|--------|----------|
| **API Gateway** | `GET /health` | Service running; Redis cache connection | `{"status": "healthy", "checks": {"cache": "ok"}, "timestamp": "..."}` |
| **API Gateway** | `GET /health/ready` | All health checks + downstream services reachable | `{"status": "ready", "services": {"task-service": "ok", "worker-service": "ok"}}` |
| **Task Service** | `GET /health` | Service running; Database connection; Redis Streams connection | `{"status": "healthy", "checks": {"database": "ok", "redis": "ok"}}` |
| **Task Service** | `GET /health/ready` | All checks + able to process requests | `{"status": "ready"}` |
| **Worker Service** | `GET /health` | Service running; Database connection; Redis Streams connection | `{"status": "healthy", "checks": {"database": "ok", "redis": "ok"}}` |
| **Worker Service** | `GET /health/ready` | All checks + able to process requests | `{"status": "ready"}` |
| **Redis** | `GET /health` via redis-cli | PING command response | `PONG` |
| **PostgreSQL** | TCP check or `SELECT 1` | Database accepts connections and queries | Result: 1 |

#### 3.3.1 Health Check Response Codes

| Status Code | Condition | Container Action |
|-------------|-----------|------------------|
| 200 OK | All checks passed | Continue serving traffic |
| 503 Service Unavailable | One or more checks failed | Remove from load balancer; trigger restart if persistent |

### 3.4 Monitoring Architecture

```mermaid
flowchart TB
    subgraph Services
        GW[API Gateway]
        TS[Task Service]
        WS[Worker Service]
        NS[Notification Service]
    end

    subgraph Metrics Pipeline
        PROM[Prometheus]
        ALERT[Alertmanager]
        GRAF[Grafana]
    end

    subgraph Logging Pipeline
        LOGS[JSON Log Files]
        AGG[Log Aggregator - Optional]
    end

    subgraph Data Layer
        DB[(PostgreSQL)]
        RS[Redis]
    end

    GW -->|Metrics - :8080/metrics| PROM
    TS -->|Metrics - :9090/metrics| PROM
    WS -->|Metrics - :9090/metrics| PROM
    NS -->|Metrics - :9090/metrics| PROM

    DB -->|Metrics via exporter| PROM
    RS -->|Metrics via exporter| PROM

    PROM -->|Alerts| ALERT
    PROM -->|Dashboards| GRAF

    GW -->|JSON Logs| LOGS
    TS -->|JSON Logs| LOGS
    WS -->|JSON Logs| LOGS
    NS -->|JSON Logs| LOGS

    LOGS --> AGG

    style PROM fill:#e74c3c,color:#fff
    style GRAF fill:#f39c12,color:#fff
    style ALERT fill:#e74c3c,color:#fff
```

---

## 4. Evaluation Plan

This section documents how the system will be evaluated for performance, reliability, and correctness.

### 4.1 Performance Metrics

| Metric | Measurement Method | Target | Tools |
|--------|-------------------|--------|-------|
| **Task Claim Latency** | Time from claim request to confirmation | p99 < 100ms | Prometheus histogram, k6 load test |
| **Task Creation Latency** | Time from POST to response | p99 < 200ms | Prometheus histogram, k6 load test |
| **Result Submission Latency** | Time from submit to confirmation | p99 < 150ms | Prometheus histogram, k6 load test |
| **Throughput - Task Operations** | Tasks created/claimed/completed per minute | > 100 tasks/min | Prometheus counter rate, k6 |
| **Concurrent Workers** | Simultaneous active worker connections | > 100 workers | Prometheus gauge, load test |
| **Database Query Latency** | Query execution time | p99 < 50ms | Prometheus histogram, pg_stat_statements |
| **Event Processing Lag** | Messages waiting in stream | < 10 messages | Redis XINFO, custom metric |
| **Error Rate** | Failed requests / total requests | < 1% | Prometheus counter rate |

### 4.2 Test Scenarios

| Scenario | Description | Success Criteria |
|----------|-------------|------------------|
| **Concurrent Task Submission** | 10 requesters submit 100 tasks each simultaneously | All tasks created; no errors; p99 latency < 500ms |
| **Multiple Workers Claiming Tasks** | 50 workers attempt to claim 100 available tasks simultaneously | No double-claims; all tasks claimed by exactly one worker; no race conditions |
| **Worker Failure Recovery** | Worker crashes while processing claimed task | Task detected as orphaned within 60s; task reassigned to available worker; no stuck tasks |
| **Service Restart** | Task Service restarted during active operations | In-flight requests complete or fail gracefully; service recovers within 30s; no data loss |
| **Database Connection Failure** | PostgreSQL becomes temporarily unavailable | Circuit breaker opens; requests fail fast with 503; service recovers when DB returns |
| **Load Test - Normal Operation** | 100 concurrent users performing mixed operations for 10 minutes | Error rate < 1%; p99 latency < 500ms; no memory leaks; stable resource usage |
| **Load Test - Peak Traffic** | 500 concurrent users for 2 minutes | System remains responsive; graceful degradation if limits exceeded |
| **End-to-End Task Flow** | Complete task lifecycle from creation to completion | All state transitions correct; notifications sent; rewards calculated correctly |

### 4.3 Failure Injection Tests

| Test | Injection Method | Expected Behavior | Verification |
|------|------------------|-------------------|--------------|
| **Worker Heartbeat Timeout** | Stop worker process without graceful shutdown | Task reassigned within 60s | Check task status changed to available |
| **Network Partition** | Block traffic between services using iptables | Circuit breaker opens; requests fail with appropriate error | Check circuit breaker metrics |
| **Database Timeout** | Add artificial delay to PostgreSQL queries | Requests timeout; circuit breaker activates | Check timeout metrics and logs |
| **Redis Failure** | Stop Redis container | Events buffered; service continues with degraded functionality | Check logs for fallback behavior |
| **Memory Pressure** | Limit container memory and generate load | Service handles OOM gracefully; restarts without data loss | Check container restart count |

---

## 5. Course Pillars Coverage

### 5.1 Failure & Resilience

| Requirement | Coverage |
|-------------|----------|
| 3+ failure scenarios documented | 5 scenarios in Failure Matrix - Section 1.1 |
| Detection mechanisms | Heartbeat monitoring, health checks, timeouts, circuit breakers |
| Recovery actions | Task reassignment, retry with backoff, graceful degradation |
| Data impact analysis | Documented for each failure scenario |

### 5.2 Security & Trust

| Requirement | Coverage |
|-------------|----------|
| Authentication | JWT-based authentication with RS256; mTLS for service-to-service |
| Authorization | Role-based access control - Requester, Worker, Admin |
| Input validation | Comprehensive validation rules for all inputs - Section 2.3 |
| Trust boundaries | Documented in diagram with zones - Section 2.1 |
| Rate limiting | Multiple tiers - anonymous, authenticated, operation-specific |

### 5.3 Observability

| Requirement | Coverage |
|-------------|----------|
| Logging | Structured JSON logging with levels and correlation IDs |
| Metrics | Prometheus metrics for latency, throughput, errors, resources |
| Health checks | Liveness and readiness endpoints for all services |
| Monitoring architecture | Prometheus + Grafana + Alertmanager stack |

---

## 6. Document History

| Version | Date | Author | Changes |
|---------|------|--------|---------|
| 1.0 | March 2026 | Team | Initial robustness document |
