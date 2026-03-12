# TDD-0: SyncCrowd Technical Design Document - Master

**Project:** SyncCrowd - Distributed Crowdsourcing Task Platform  
**Course:** ENGR6710G - Distributed Systems  
**Version:** 1.0  
**Last Updated:** March 2026

---

## 1. Project Overview

### 1.1 Description

SyncCrowd is a distributed crowdsourcing task platform that enables task requesters to submit tasks and workers to claim, complete, and submit results for rewards. The system demonstrates core distributed systems concepts including concurrent task distribution, fault-tolerant processing, and coordinated multi-service communication.

### 1.2 Key Features

| Feature | Description |
|---------|-------------|
| **Task Posting** | Requesters create tasks with descriptions, rewards, and deadlines |
| **Worker Registration** | Workers register and maintain profiles with skills and reputation |
| **Task Claiming** | Workers browse and claim available tasks with conflict prevention |
| **Result Submission** | Workers submit completed work for requester review |
| **Reward System** | Automatic reward distribution upon task approval |
| **Task Reassignment** | Automatic reassignment on worker failure or timeout |

### 1.3 Target Users

- **Task Requesters**: Users who submit tasks to be completed, set rewards, and approve/reject results
- **Workers**: Users who claim tasks, complete work, and earn rewards upon approval

### 1.4 Why a Distributed Approach

A distributed architecture is essential for SyncCrowd because:

1. **Scalability**: Handle concurrent workers and tasks across multiple service instances
2. **Availability**: Continue operating when individual services fail
3. **Coordination**: Prevent double-claiming of tasks across multiple service nodes
4. **Resilience**: Recover from worker disconnections mid-task with automatic reassignment

---

## 2. Technology Stack

### 2.1 Selected Technologies

| Component | Technology | Justification |
|-----------|------------|---------------|
| **Backend Language** | Go | Excellent concurrency support with goroutines, simple deployment as single binaries, strong standard library for HTTP/gRPC |
| **API Gateway** | Go + Gin | Lightweight, high-performance HTTP router with middleware support |
| **Inter-service Communication** | gRPC | Efficient binary protocol, strongly typed interfaces, built-in streaming support |
| **External API** | REST | Simple client integration, widely understood, good for web/mobile clients |
| **Message Broker** | Redis Streams | Lightweight, simple deployment, adequate for project scale, supports consumer groups |
| **Database** | PostgreSQL | ACID compliance for task/worker state, mature ecosystem, Docker-friendly |
| **Containerization** | Docker + Docker Compose | Simple local deployment, reproducible environments, easy service orchestration |
| **Observability** | Prometheus + Grafana | Industry-standard metrics, pre-built dashboards, simple setup |
| **Logging** | Structured JSON Logging | Machine-parseable, integrates with observability stack |

### 2.2 Technology Diagram

```mermaid
flowchart TB
    subgraph Clients
        R[Requester Client]
        W[Worker Client]
    end

    subgraph Gateway
        GW[API Gateway - Go/Gin]
    end

    subgraph Services
        TS[Task Service - Go]
        WS[Worker Service - Go]
        NS[Notification Service - Go]
    end

    subgraph Infrastructure
        DB[(PostgreSQL)]
        MQ[Redis Streams]
        PROM[Prometheus]
        GRAF[Grafana]
    end

    R -->|REST| GW
    W -->|REST| GW
    GW -->|gRPC| TS
    GW -->|gRPC| WS
    TS -->|gRPC| NS
    WS -->|gRPC| NS
    TS <-->|SQL| DB
    WS <-->|SQL| DB
    TS <-->|Streams| MQ
    WS <-->|Streams| MQ
    GW -->|Metrics| PROM
    TS -->|Metrics| PROM
    WS -->|Metrics| PROM
    PROM -->|Dashboards| GRAF
```

### 2.3 Stack Justification for 3-Person Team

| Concern | Solution |
|---------|----------|
| **Learning Curve** | Go is straightforward to learn; Redis is simpler than Kafka |
| **Deployment Simplicity** | Docker Compose handles all services locally without cloud complexity |
| **Debugging** | Single-language backend reduces context switching |
| **Observability** | Prometheus/Grafana have pre-built Docker images and dashboards |
| **Time Constraints** | Minimal infrastructure setup allows focus on distributed systems concepts |

---

## 3. High-Level System Architecture

### 3.1 System Context Diagram

```mermaid
flowchart LR
    subgraph External
        REQ[Task Requesters]
        WRK[Workers]
    end

    subgraph SyncCrowd Platform
        GW[API Gateway]
        TS[Task Service]
        WS[Worker Service]
        NS[Notification Service]
        DB[(PostgreSQL)]
        RQ[Redis Streams]
    end

    REQ -->|Submit Tasks| GW
    REQ -->|Review Results| GW
    WRK -->|Claim Tasks| GW
    WRK -->|Submit Results| GW
    GW --> TS
    GW --> WS
    TS --> DB
    WS --> DB
    TS <--> RQ
    WS <--> RQ
    TS --> NS
    WS --> NS
```

### 3.2 Component Architecture

```mermaid
flowchart TB
    subgraph Trust Boundary - External
        EXT[External Clients]
    end

    subgraph Trust Boundary - DMZ
        GW[API Gateway<br/>Authentication<br/>Rate Limiting<br/>Request Routing]
    end

    subgraph Trust Boundary - Internal Services
        TS[Task Service<br/>Task CRUD<br/>Claim Coordination<br/>Reward Processing]
        WS[Worker Service<br/>Worker Registry<br/>Skill Matching<br/>Reputation]
        NS[Notification Service<br/>Event Processing<br/>Notifications]
    end

    subgraph Trust Boundary - Data Layer
        DB[(PostgreSQL<br/>Task/Worker State)]
        MQ[Redis Streams<br/>Event Queue]
        CACHE[Redis Cache<br/>Session/Rate Limit]
    end

    EXT -->|HTTPS/REST| GW
    GW -->|gRPC/mTLS| TS
    GW -->|gRPC/mTLS| WS
    TS -->|SQL/TLS| DB
    WS -->|SQL/TLS| DB
    TS <-->|Streams| MQ
    WS <-->|Streams| MQ
    GW --> CACHE
    TS -->|gRPC| NS
    WS -->|gRPC| NS
```

### 3.3 Service Responsibilities

| Service | Responsibilities | Exposed APIs |
|---------|-----------------|--------------|
| **API Gateway** | Authentication, rate limiting, request routing, response aggregation | REST (external) |
| **Task Service** | Task lifecycle management, claim coordination, reward distribution | gRPC (internal) |
| **Worker Service** | Worker registration, skill tracking, reputation management | gRPC (internal) |
| **Notification Service** | Event-driven notifications, task status updates | gRPC (internal) |

### 3.4 Communication Patterns

```mermaid
sequenceDiagram
    participant R as Requester
    participant GW as API Gateway
    participant TS as Task Service
    participant WS as Worker Service
    participant MQ as Redis Streams
    participant W as Worker

    Note over R,W: Task Submission Flow
    R->>GW: POST /tasks - Create Task
    GW->>TS: CreateTask RPC
    TS->>MQ: Publish TaskCreated Event
    TS-->>GW: Task ID
    GW-->>R: Task Created

    Note over R,W: Task Claim Flow
    W->>GW: POST /tasks/id/claim
    GW->>TS: ClaimTask RPC
    TS->>TS: Check Availability
    TS->>TS: Atomic Claim Lock
    TS->>MQ: Publish TaskClaimed Event
    TS-->>GW: Claim Confirmed
    GW-->>W: Task Claimed

    Note over R,W: Result Submission Flow
    W->>GW: POST /tasks/id/submit
    GW->>TS: SubmitResult RPC
    TS->>MQ: Publish ResultSubmitted Event
    TS->>WS: Update Worker Reputation
    TS-->>GW: Result Recorded
    GW-->>W: Submission Received
```

---

## 4. Document Structure and Course Pillars Mapping

### 4.1 TDD Document Overview

| TDD Document | Title | Course Pillars Covered |
|--------------|-------|------------------------|
| **TDD-0** | Master Document | Overview, Architecture Summary |
| **TDD-1** | Core Logic | Architecture, Communication Patterns, Concurrency |
| **TDD-2** | Robustness | Failure & Resilience, Security & Trust, Observability, Evaluation |

### 4.2 Course Pillars to TDD Mapping

| Course Pillar | Document | Section | Key Topics |
|---------------|----------|---------|------------|
| **1. Architecture & Communication** | TDD-1-Core-Logic.md | Section 1 | Service decomposition, API design, gRPC contracts, trust boundaries |
| **2. Concurrency** | TDD-1-Core-Logic.md | Section 2 | Goroutine patterns, worker pools, Redis Streams consumers, mutex/channels |
| **3. Failure & Resilience** | TDD-2-Robustness.md | Section 1 | Service crash recovery, timeout handling, task reassignment, partial failures |
| **4. Security & Trust** | TDD-2-Robustness.md | Section 2 | JWT authentication, role-based access, input validation, rate limiting |
| **5. Observability** | TDD-2-Robustness.md | Section 3 | Structured logging, Prometheus metrics, health endpoints, distributed tracing |
| **6. Evaluation** | TDD-2-Robustness.md | Section 4 | Load testing, throughput benchmarks, failure injection, latency percentiles |

### 4.3 Document Dependencies

```mermaid
flowchart LR
    TDD0[TDD-0 Master]

    TDD0 --> TDD1[TDD-1 Core Logic]
    TDD0 --> TDD2[TDD-2 Robustness]
```

---

## 5. Key Design Decisions

### 5.1 Architectural Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| **Service Granularity** | 3 core services + gateway | Balances complexity with distributed systems demonstration |
| **Data Storage** | Shared PostgreSQL | Simpler than distributed DB; ACID guarantees for task claims |
| **Message Broker** | Redis Streams | Lightweight, consumer groups support, simpler than Kafka |
| **API Style** | REST external, gRPC internal | REST for client simplicity, gRPC for service efficiency |

### 5.2 Concurrency Strategy

| Component | Concurrency Mechanism |
|-----------|----------------------|
| Task Claiming | Database-level optimistic locking with version field |
| Event Processing | Worker pools consuming from Redis Streams |
| Request Handling | Goroutine per request with context cancellation |
| Rate Limiting | Redis-based sliding window counters |

### 5.3 Failure Scenarios Planned

| Scenario | Detection | Recovery |
|----------|-----------|----------|
| **Worker Disconnection Mid-Task** | Heartbeat timeout | Task reassignment to available worker |
| **Service Crash** | Health check failure | Container restart, state recovery from DB |
| **Message Broker Unavailable** | Connection error | Circuit breaker, retry with backoff |
| **Database Connection Failure** | Connection pool exhaustion | Retry, fail-fast with error response |

---

## 6. Quality Attributes

### 6.1 Quality Requirements

| Attribute | Requirement | Measurement |
|-----------|-------------|-------------|
| **Availability** | 99% uptime during demo | Health check monitoring |
| **Scalability** | Support 100 concurrent workers | Load testing |
| **Latency** | Task claim < 100ms p99 | Prometheus metrics |
| **Consistency** | No double-claiming of tasks | Integration tests |
| **Recovery Time** | Task reassignment < 30s | Failure injection tests |

### 6.2 Constraints

| Constraint | Impact |
|------------|--------|
| Single-machine deployment | Limits horizontal scaling demonstration |
| 3-person team | Scope limited to essential features |
| Course timeline | Prioritize distributed concepts over UI polish |
| Local development | No cloud-specific services used |

---

## 7. Glossary

| Term | Definition |
|------|------------|
| **Task** | A unit of work submitted by a requester to be completed by a worker |
| **Claim** | A worker taking ownership of a task for completion |
| **Reward** | Payment or points awarded to a worker upon task approval |
| **Requester** | A user who creates and pays for tasks |
| **Worker** | A user who claims and completes tasks for rewards |
| **Trust Boundary** | A security perimeter across which data must be validated |

---

## 8. References

1. ENGR6710G Course Project Guidelines
2. Redis Streams Documentation - https://redis.io/docs/data-types/streams/
3. gRPC Performance Best Practices - https://grpc.io/docs/guides/performance/
4. Go Concurrency Patterns - https://go.dev/blog/pipelines

---

## 9. Document History

| Version | Date | Author | Changes |
|---------|------|--------|---------|
| 1.0 | March 2026 | Team | Initial master document |
