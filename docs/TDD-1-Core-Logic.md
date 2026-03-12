# TDD-1: SyncCrowd Technical Design Document - Core Logic

**Project:** SyncCrowd - Distributed Crowdsourcing Task Platform  
**Course:** ENGR6710G - Distributed Systems  
**Version:** 1.0  
**Last Updated:** March 2026  
**Parent Document:** [TDD-0-Master](TDD-0-Master.md)

---

## 1. Distributed Communication Patterns

This section documents how independent services communicate within the SyncCrowd platform, addressing the **Architecture & Communication** course pillar.

### 1.1 Service Communication Table

| Source Service | Target Service | Protocol | Purpose | Message Format |
|----------------|----------------|----------|---------|----------------|
| API Gateway | Task Service | gRPC | Task CRUD operations | Protobuf - TaskRequest/TaskResponse |
| API Gateway | Worker Service | gRPC | Worker registration and status | Protobuf - WorkerRequest/WorkerResponse |
| Task Service | Worker Service | gRPC | Worker availability queries | Protobuf - WorkerQueryRequest |
| Task Service | PostgreSQL | SQL/TCP | Task persistence | SQL queries over TCP |
| Worker Service | PostgreSQL | SQL/TCP | Worker state persistence | SQL queries over TCP |
| Task Service | Redis Streams | Redis Protocol | Event publishing | XADD command with JSON payload |
| Worker Service | Redis Streams | Redis Protocol | Event consumption | XREADGROUP command |
| Task Service | Notification Service | gRPC | Status change notifications | Protobuf - NotificationRequest |
| Worker Service | Notification Service | gRPC | Worker event notifications | Protobuf - NotificationRequest |

### 1.2 API Specifications

#### 1.2.1 REST API Endpoints (External Facing)

| Endpoint | Method | Request Body | Response | Description |
|----------|--------|--------------|----------|-------------|
| `/api/v1/tasks` | POST | CreateTaskRequest | TaskResponse | Create a new task |
| `/api/v1/tasks/{id}` | GET | - | TaskResponse | Get task by ID |
| `/api/v1/tasks` | GET | Query params | TaskListResponse | List tasks with filters |
| `/api/v1/tasks/{id}` | PUT | UpdateTaskRequest | TaskResponse | Update task details |
| `/api/v1/tasks/{id}` | DELETE | - | SuccessResponse | Delete a task |
| `/api/v1/tasks/{id}/claim` | POST | ClaimTaskRequest | ClaimResponse | Claim a task |
| `/api/v1/tasks/{id}/submit` | POST | SubmitResultRequest | ResultResponse | Submit task result |
| `/api/v1/workers` | POST | RegisterWorkerRequest | WorkerResponse | Register new worker |
| `/api/v1/workers/{id}` | GET | - | WorkerResponse | Get worker details |
| `/api/v1/workers/{id}/status` | GET | - | WorkerStatusResponse | Get worker availability |
| `/api/v1/workers/available` | GET | Query params | WorkerListResponse | List available workers |

#### 1.2.2 gRPC Service Definitions (Internal)

**TaskService**

| Method | Request Message | Response Message | Description |
|--------|-----------------|------------------|-------------|
| CreateTask | CreateTaskRequest | TaskResponse | Create a new task |
| GetTask | GetTaskRequest | TaskResponse | Retrieve task by ID |
| ListTasks | ListTasksRequest | ListTasksResponse | List tasks with pagination |
| UpdateTask | UpdateTaskRequest | TaskResponse | Update task fields |
| DeleteTask | DeleteTaskRequest | DeleteTaskResponse | Remove a task |
| ClaimTask | ClaimTaskRequest | ClaimTaskResponse | Worker claims a task |
| SubmitResult | SubmitResultRequest | SubmitResultResponse | Submit completed work |
| GetTaskEvents | TaskEventFilter | stream TaskEvent | Stream task events |

**WorkerService**

| Method | Request Message | Response Message | Description |
|--------|-----------------|------------------|-------------|
| RegisterWorker | RegisterWorkerRequest | WorkerResponse | Register a new worker |
| GetWorker | GetWorkerRequest | WorkerResponse | Get worker by ID |
| GetWorkerStatus | GetWorkerStatusRequest | WorkerStatusResponse | Check worker availability |
| ListAvailableWorkers | ListWorkersRequest | ListWorkersResponse | Find available workers |
| UpdateWorkerStatus | UpdateStatusRequest | WorkerResponse | Update worker state |
| RecordTaskCompletion | TaskCompletionRequest | WorkerResponse | Update worker earnings |

**NotificationService**

| Method | Request Message | Response Message | Description |
|--------|-----------------|------------------|-------------|
| SendNotification | NotificationRequest | NotificationResponse | Send notification to user |
| Subscribe | SubscribeRequest | stream Notification | Stream notifications |

### 1.3 Communication Sequence Diagrams

#### 1.3.1 Task Submission Flow

```mermaid
sequenceDiagram
    participant C as Client
    participant GW as API Gateway
    participant TS as Task Service
    participant DB as PostgreSQL
    participant RS as Redis Streams
    participant NS as Notification Service

    C->>GW: POST /api/v1/tasks
    activate GW
    GW->>GW: Validate JWT token
    GW->>GW: Validate request body
    GW->>TS: CreateTask RPC
    activate TS
    TS->>TS: Generate task ID
    TS->>TS: Set initial status to Created
    TS->>DB: INSERT INTO tasks
    activate DB
    DB-->>TS: Task persisted
    deactivate DB
    TS->>RS: XADD task_created
    activate RS
    RS-->>TS: Event ID
    deactivate RS
    TS->>NS: SendNotification RPC
    activate NS
    NS-->>TS: Notification queued
    deactivate NS
    TS-->>GW: TaskResponse
    deactivate TS
    GW-->>C: 201 Created with Task JSON
    deactivate GW
```

#### 1.3.2 Task Claiming Flow

```mermaid
sequenceDiagram
    participant W as Worker Client
    participant GW as API Gateway
    participant WS as Worker Service
    participant TS as Task Service
    participant DB as PostgreSQL
    participant RS as Redis Streams

    W->>GW: POST /api/v1/tasks/id/claim
    activate GW
    GW->>GW: Validate JWT token
    GW->>GW: Extract worker ID from token
    GW->>WS: GetWorkerStatus RPC
    activate WS
    WS->>DB: SELECT worker status
    activate DB
    DB-->>WS: Worker status
    deactivate DB
    WS-->>GW: WorkerStatusResponse
    deactivate WS
    alt Worker not available
        GW-->>W: 400 Bad Request - Worker busy
    else Worker available
        GW->>TS: ClaimTask RPC
        activate TS
        TS->>DB: BEGIN TRANSACTION
        activate DB
        DB->>DB: SELECT task WHERE status=Available FOR UPDATE
        DB->>DB: UPDATE task SET status=Claimed
        DB->>DB: COMMIT
        DB-->>TS: Claim successful
        deactivate DB
        TS->>RS: XADD task_claimed
        activate RS
        RS-->>TS: Event ID
        deactivate RS
        TS->>WS: UpdateWorkerStatus RPC
        activate WS
        WS->>DB: UPDATE worker SET status=busy
        WS-->>TS: Status updated
        deactivate WS
        TS-->>GW: ClaimTaskResponse
        deactivate TS
        GW-->>W: 200 OK - Task claimed
    end
    deactivate GW
```

#### 1.3.3 Result Submission Flow

```mermaid
sequenceDiagram
    participant W as Worker Client
    participant GW as API Gateway
    participant TS as Task Service
    participant WS as Worker Service
    participant DB as PostgreSQL
    participant RS as Redis Streams
    participant NS as Notification Service

    W->>GW: POST /api/v1/tasks/id/submit
    activate GW
    GW->>GW: Validate JWT token
    GW->>GW: Validate result data
    GW->>TS: SubmitResult RPC
    activate TS
    TS->>DB: SELECT task status
    activate DB
    DB-->>TS: Task status
    deactivate DB
    alt Task not in correct state
        TS-->>GW: InvalidState error
        GW-->>W: 400 Bad Request
    else Task is Claimed or InProgress
        TS->>DB: BEGIN TRANSACTION
        activate DB
        DB->>DB: INSERT INTO task_results
        DB->>DB: UPDATE task SET status=Submitted
        DB->>DB: COMMIT
        DB-->>TS: Result stored
        deactivate DB
        TS->>RS: XADD result_submitted
        activate RS
        RS-->>TS: Event ID
        deactivate RS
        TS->>WS: RecordTaskCompletion RPC
        activate WS
        WS->>DB: UPDATE worker SET status=available
        WS->>DB: UPDATE worker SET total_earnings
        WS-->>TS: Worker updated
        deactivate WS
        TS->>NS: SendNotification RPC
        activate NS
        NS->>NS: Notify requester
        NS-->>TS: Notification sent
        deactivate NS
        TS-->>GW: SubmitResultResponse
        deactivate TS
        GW-->>W: 200 OK - Result submitted
    end
    deactivate GW
```

---

## 2. Concurrency Strategy

This section addresses the **Concurrency** course pillar, documenting how the system handles multiple workers and requests simultaneously.

### 2.1 Concurrency Model Table

| Component | Concurrency Mechanism | Purpose |
|-----------|----------------------|---------|
| API Gateway | Goroutine per HTTP request | Handle multiple concurrent client connections |
| API Gateway | Context with timeout | Request cancellation and deadline propagation |
| Task Service | Worker pool pattern | Process task operations with bounded concurrency |
| Task Service | Database connection pool | Reuse database connections efficiently |
| Worker Service | Goroutine per worker connection | Maintain persistent connections to workers |
| Worker Service | Channel-based messaging | Thread-safe communication between goroutines |
| Redis Streams | Consumer groups | Parallel event processing across service instances |
| PostgreSQL | Row-level locking | Prevent race conditions on task claims |
| PostgreSQL | Optimistic locking with version | Detect concurrent modifications |

### 2.2 Worker Pool Design

The Task Service uses a worker pool pattern to process tasks with bounded concurrency.

#### 2.2.1 Worker Pool Architecture

```mermaid
flowchart TB
    subgraph Task Service
        Q[Task Queue - Buffered Channel]
        WP[Worker Pool]
        
        subgraph Workers
            W1[Worker 1]
            W2[Worker 2]
            W3[Worker N]
        end
        
        Q --> W1
        Q --> W2
        Q --> W3
    end
    
    RS[Redis Streams] -->|Task Events| Q
    W1 -->|Process| DB[(PostgreSQL)]
    W2 -->|Process| DB
    W3 -->|Process| DB
```

#### 2.2.2 Worker Pool Configuration

| Parameter | Default Value | Description |
|-----------|---------------|-------------|
| Pool Size | 10 | Number of worker goroutines |
| Queue Size | 100 | Buffered channel capacity |
| Task Timeout | 30 seconds | Maximum processing time per task |
| Idle Timeout | 60 seconds | Time before worker cleanup |
| Max Retries | 3 | Retry attempts for failed tasks |

#### 2.2.3 Worker Lifecycle States

| State | Description | Transition Trigger |
|-------|-------------|-------------------|
| Idle | Worker waiting for task | Initial state or task completion |
| Busy | Worker processing task | Task received from queue |
| Timeout | Task exceeded deadline | Context deadline exceeded |
| Error | Task processing failed | Unrecoverable error occurred |
| Shutdown | Worker stopping | Service shutdown signal |

```mermaid
stateDiagram-v2
    [*] --> Idle: Worker created
    Idle --> Busy: Task received
    Busy --> Idle: Task completed
    Busy --> Error: Processing failed
    Error --> Idle: Error handled
    Busy --> Timeout: Deadline exceeded
    Timeout --> Idle: Task requeued
    Idle --> Shutdown: Stop signal
    Shutdown --> [*]: Worker stopped
```

### 2.3 Race Condition Prevention

#### 2.3.1 Race Condition Analysis Table

| Shared Resource | Potential Race | Prevention Mechanism |
|-----------------|----------------|---------------------|
| Task status | Two workers claim same task | PostgreSQL row-level lock with FOR UPDATE |
| Task status | Concurrent status updates | Optimistic locking with version column |
| Worker availability | Multiple task assignments | Database transaction with worker status check |
| Task queue | Concurrent enqueue/dequeue | Go channel with single writer pattern |
| Worker earnings | Concurrent reward updates | Database transaction with row lock |
| Event stream offset | Duplicate event processing | Redis consumer group with ACK |
| Rate limit counter | Over-limit requests | Redis atomic INCR with expiration |

#### 2.3.2 Task Claiming Race Prevention

```mermaid
flowchart TD
    A[Worker 1 requests claim] --> B{Task available?}
    A2[Worker 2 requests claim] --> B2{Task available?}
    
    B -->|Yes| C[Acquire row lock]
    B2 -->|Yes| C2[Wait for lock]
    
    C --> D[Update task status]
    D --> E[Release lock]
    E --> F[Claim successful]
    
    C2 --> G[Lock released]
    G --> H{Task still available?}
    H -->|No| I[Claim rejected]
    H -->|Yes| C
    
    style C fill:#90EE90
    style C2 fill:#FFB6C1
```

#### 2.3.3 Optimistic Locking Pattern

| Step | Operation | Condition |
|------|-----------|-----------|
| 1 | Read task with version | SELECT id, status, version FROM tasks WHERE id=? |
| 2 | Modify in memory | Update status to new value |
| 3 | Conditional update | UPDATE tasks SET status=?, version=version+1 WHERE id=? AND version=? |
| 4 | Check affected rows | If rows=1: success, If rows=0: concurrent modification detected |

---

## 3. Data Structures

### 3.1 Core Data Models

#### 3.1.1 Task Entity

| Field | Type | Constraints | Description |
|-------|------|-------------|-------------|
| id | UUID | PRIMARY KEY | Unique task identifier |
| title | VARCHAR(255) | NOT NULL | Task title |
| description | TEXT | NOT NULL | Detailed task description |
| reward | DECIMAL(10,2) | NOT NULL, CHECK > 0 | Payment for completion |
| status | ENUM | NOT NULL, DEFAULT 'created' | Current task state |
| created_at | TIMESTAMP | NOT NULL, DEFAULT NOW() | Creation timestamp |
| created_by | UUID | NOT NULL, FK to users | Requester ID |
| assigned_to | UUID | NULL, FK to workers | Assigned worker ID |
| deadline | TIMESTAMP | NULL | Task completion deadline |
| version | INTEGER | NOT NULL, DEFAULT 1 | Optimistic lock version |

**Task Status Values:** created, available, claimed, in_progress, submitted, verified, completed, cancelled

#### 3.1.2 Worker Entity

| Field | Type | Constraints | Description |
|-------|------|-------------|-------------|
| id | UUID | PRIMARY KEY | Unique worker identifier |
| name | VARCHAR(255) | NOT NULL | Worker display name |
| email | VARCHAR(255) | UNIQUE, NOT NULL | Worker email |
| skills | TEXT[] | DEFAULT '{}' | Array of skill tags |
| status | ENUM | NOT NULL, DEFAULT 'offline' | Current availability |
| current_task_id | UUID | NULL, FK to tasks | Currently assigned task |
| total_earnings | DECIMAL(10,2) | DEFAULT 0.00 | Cumulative earnings |
| reputation_score | DECIMAL(3,2) | DEFAULT 5.00 | Rating from 0-10 |
| registered_at | TIMESTAMP | NOT NULL, DEFAULT NOW() | Registration timestamp |

**Worker Status Values:** offline, registered, available, busy

#### 3.1.3 TaskClaim Entity

| Field | Type | Constraints | Description |
|-------|------|-------------|-------------|
| task_id | UUID | PRIMARY KEY, FK to tasks | Claimed task |
| worker_id | UUID | NOT NULL, FK to workers | Claiming worker |
| claimed_at | TIMESTAMP | NOT NULL, DEFAULT NOW() | Claim timestamp |
| expires_at | TIMESTAMP | NOT NULL | Claim expiration time |
| status | ENUM | NOT NULL, DEFAULT 'active' | Claim state |

**Claim Status Values:** active, completed, expired, cancelled

#### 3.1.4 TaskResult Entity

| Field | Type | Constraints | Description |
|-------|------|-------------|-------------|
| id | UUID | PRIMARY KEY | Result identifier |
| task_id | UUID | NOT NULL, FK to tasks | Associated task |
| worker_id | UUID | NOT NULL, FK to workers | Submitting worker |
| result_data | JSONB | NOT NULL | Submitted result payload |
| submitted_at | TIMESTAMP | NOT NULL, DEFAULT NOW() | Submission timestamp |
| status | ENUM | NOT NULL, DEFAULT 'pending' | Review status |
| reviewer_notes | TEXT | NULL | Feedback from requester |

**Result Status Values:** pending, approved, rejected

### 3.2 Event Schemas

#### 3.2.1 Redis Stream Events

| Event Type | Stream Key | Payload Fields | Consumer |
|------------|------------|----------------|----------|
| TaskCreated | tasks:events | task_id, title, reward, created_by, timestamp | Worker Service, Notification Service |
| TaskClaimed | tasks:events | task_id, worker_id, claimed_at | Notification Service |
| TaskCompleted | tasks:events | task_id, worker_id, result_id, timestamp | Notification Service, Worker Service |
| TaskExpired | tasks:events | task_id, reason, timestamp | Task Service |
| WorkerRegistered | workers:events | worker_id, name, skills, timestamp | Notification Service |
| WorkerAvailable | workers:events | worker_id, timestamp | Task Service |
| WorkerBusy | workers:events | worker_id, task_id, timestamp | Task Service |
| ResultSubmitted | results:events | task_id, worker_id, result_id, timestamp | Notification Service |
| ResultApproved | results:events | task_id, worker_id, reward, timestamp | Worker Service, Notification Service |

#### 3.2.2 Event Payload Structure

| Field | Type | Description |
|-------|------|-------------|
| event_id | STRING | Unique event identifier from Redis |
| event_type | STRING | Event type identifier |
| timestamp | INTEGER | Unix timestamp in milliseconds |
| payload | JSON | Event-specific data |
| source | STRING | Service that published the event |
| correlation_id | STRING | Request correlation ID for tracing |

---

## 4. State Machine Diagrams

### 4.1 Task Lifecycle State Machine

```mermaid
stateDiagram-v2
    [*] --> Created: Task submitted
    
    Created --> Available: Task approved
    Created --> Cancelled: Requester cancels
    
    Available --> Claimed: Worker claims
    Available --> Cancelled: Requester cancels
    Available --> Expired: Deadline passed
    
    Claimed --> InProgress: Worker starts
    Claimed --> Available: Claim expires
    Claimed --> Available: Worker releases
    
    InProgress --> Submitted: Result submitted
    InProgress --> Available: Worker timeout
    InProgress --> Available: Worker disconnects
    
    Submitted --> Verified: Auto-verification
    Submitted --> Verified: Requester approves
    Submitted --> Rejected: Requester rejects
    
    Verified --> Completed: Reward distributed
    
    Rejected --> InProgress: Resubmit allowed
    Rejected --> Available: No resubmit
    
    Completed --> [*]
    Cancelled --> [*]
    Expired --> [*]
```

#### 4.1.1 Task State Transitions Table

| Current State | Event | Next State | Actions |
|---------------|-------|------------|---------|
| Created | approve | Available | Publish TaskCreated event |
| Created | cancel | Cancelled | Notify requester |
| Available | claim | Claimed | Lock task, notify requester |
| Available | cancel | Cancelled | Notify workers |
| Available | expire | Expired | Archive task |
| Claimed | start | InProgress | Update timestamps |
| Claimed | release | Available | Unlock task |
| Claimed | timeout | Available | Reassign task |
| InProgress | submit | Submitted | Store result |
| InProgress | timeout | Available | Notify worker, reassign |
| Submitted | approve | Verified | Calculate reward |
| Submitted | reject | Rejected | Notify worker |
| Verified | complete | Completed | Distribute reward |
| Rejected | resubmit | InProgress | Clear previous result |
| Rejected | abandon | Available | Allow re-claim |

### 4.2 Worker Lifecycle State Machine

```mermaid
stateDiagram-v2
    [*] --> Offline: Worker created
    
    Offline --> Registered: Register request
    Registered --> Available: Set available
    Registered --> Offline: Deregister
    
    Available --> Busy: Task claimed
    Available --> Offline: Disconnect
    Available --> Offline: Deregister
    
    Busy --> Available: Task completed
    Busy --> Available: Task released
    Busy --> Offline: Disconnect
    Busy --> Offline: Timeout
    
    Offline --> [*]: Account deleted
```

#### 4.2.1 Worker State Transitions Table

| Current State | Event | Next State | Actions |
|---------------|-------|------------|---------|
| Offline | register | Registered | Create worker record |
| Registered | set_available | Available | Publish WorkerAvailable event |
| Registered | deregister | Offline | Archive worker data |
| Available | claim_task | Busy | Update current_task_id |
| Available | disconnect | Offline | Clear session |
| Available | deregister | Offline | Archive worker data |
| Busy | complete_task | Available | Update earnings, clear task |
| Busy | release_task | Available | Clear current_task_id |
| Busy | disconnect | Offline | Trigger task reassignment |
| Busy | timeout | Offline | Trigger task reassignment |

---

## 5. Service Interaction Summary

### 5.1 Communication Pattern Matrix

| Pattern | Use Case | Example |
|---------|----------|---------|
| Synchronous Request-Response | Client operations requiring immediate response | Task creation, status queries |
| Asynchronous Event Streaming | Decoupled event propagation | Task status changes, notifications |
| Database Transaction | Operations requiring ACID guarantees | Task claiming, reward distribution |
| Long-polling / Streaming | Real-time updates | Worker availability, task events |

### 5.2 Data Flow Summary

```mermaid
flowchart LR
    subgraph External
        REQ[Requesters]
        WRK[Workers]
    end
    
    subgraph Gateway Layer
        GW[API Gateway]
    end
    
    subgraph Service Layer
        TS[Task Service]
        WS[Worker Service]
        NS[Notification Service]
    end
    
    subgraph Data Layer
        DB[(PostgreSQL)]
        RS[Redis Streams]
    end
    
    REQ -->|REST| GW
    WRK -->|REST| GW
    GW -->|gRPC| TS
    GW -->|gRPC| WS
    TS <-->|SQL| DB
    WS <-->|SQL| DB
    TS <-->|Streams| RS
    WS <-->|Streams| RS
    TS -->|gRPC| NS
    WS -->|gRPC| NS
```

---

## 6. Course Pillars Coverage

### 6.1 Architecture & Communication

| Requirement | Coverage |
|-------------|----------|
| Multiple independent components | 4 services: API Gateway, Task Service, Worker Service, Notification Service |
| Explicit communication | gRPC for sync, Redis Streams for async, documented in Section 1 |
| Trust boundaries | External REST vs internal gRPC, documented in TDD-0 |
| Service contracts | REST API and gRPC definitions in Section 1.2 |

### 6.2 Concurrency

| Requirement | Coverage |
|-------------|----------|
| Threads/goroutines | Goroutine per request, worker pool pattern |
| Async processing | Redis Streams consumer groups |
| Worker pools | Task Service worker pool in Section 2.2 |
| Race prevention | Database locking, optimistic locking in Section 2.3 |

---

## 7. Document History

| Version | Date | Author | Changes |
|---------|------|--------|---------|
| 1.0 | March 2026 | Team | Initial core logic document |
