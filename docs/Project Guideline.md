The objective of this team project is to design, implement, analyze, and demonstrate a non-trivial distributed system that showcases concepts learned in this course. Your system should demonstrate:

- Architectural reasoning
- Concurrency and distributed communication between components
- Failure handling and resilience
- Security and trust awareness
- Observability and system visibility
- Trade-off analysis

This is not a generic web development project, but a distributed systems engineering project. The system may run:

- Entirely on your local machine(s), or
- Using cloud services, or
- A hybrid setup

However, the system must consist of multiple independent components communicating over a network. You may use any programming language(s) and technology stack.

**Team Structure**

- Teams consist of 3 students
- Teams may remain the same as Assignment #2 or may reorganize


- All members must contribute meaningfully to the design, implementation, analysis, and presentation and demonstration of the project.

**Restrictions**

You may not implement the Assignment #2 Urban Emergency Response design challenge as your project. Your project must explore a different problem space and must not be similar to another course project, or part of an MEng report or MASc thesis.

**What Qualifies as an Acceptable Project?**

Your project must be a non-trivial distributed system that demonstrates meaningful distributed systems concepts beyond a standard web application. At a minimum, your system must:

1. Include multiple independently running components that communicate over a network.
2. Demonstrate explicit distributed communication (e.g., RPC, REST, gRPC, messaging, streaming, peer-to-peer).
3. Include concurrency (e.g. threads, async processing, worker pools, event-driven processing, etc.).
4. Handle realistic failure scenarios (e.g. timeouts, service crashes, malformed input, overload, etc.).
5. Include basic security considerations (e.g. authentication, authorization, validation, trust boundaries).
6. Include logging or observability mechanisms.
7. Include some form of evaluation (e.g. performance, scalability, reliability, latency, or resource usage).

The project must go beyond a monolithic application or simple CRUD application that manages data by performing four fundamental operations: Create, Read, Update, Delete.

**_The following project types are not sufficient for this course_** _:_

- A single monolithic web application
- Simple CRUD database application
- React frontend + single backend + database only
- A thin wrapper around an external AI API
- Chatbot interfaces without distributed complexity
- Purely theoretical architecture with no implementation


- A simple client-server system similar to Assignment #
- Systems without concurrency or failure handling

**Mandatory Technical Requirements**

Your system must demonstrate the following concepts.

1) Architecture
- Clear component boundaries
- Explicit communication patterns (RPC, REST, messaging, streaming, etc.)
- Identification of trust boundaries
2) Concurrency. Use one or more of the following:
- threads
- async processing
- worker pools
- event-driven systems
3) Failure & Resilience. Demonstrate at least three failure scenarios, such as:
- service crash
- timeout handling
- retry logic
- load shedding
- circuit breaking
- partial failure
- resource exhaustion
4) Security. Include basic security considerations such as:
- authentication or authorization
- input validation
- abuse prevention (rate limiting, quotas, etc.)
- explicit trust assumptions
5) Observability. Your system should include at least one of the following:

- logging
- metrics
- health checks
- ability to inspect system state
6) Evaluation. You must evaluate at least one measurable dimension, such as:
- performance
- scalability
- fault tolerance
- latency
- resource usage
- cost

**Use of AI Tools**

AI tools may be used for:
- brainstorming
- code generation
- debugging
- documentation
However:
- You must fully understand and defend all design decisions.
- Include a short AI usage reflection (1–2 pages) in your final report.

**Deliverables**

**A) Presentation & Demo ( 40 %)**

**_Date: April 9 (in-person during regular class time)_**

15 minutes per team including Q&A, and must include:

- Presentation of what your team designed and developed. Make sure you cover the
    following (doesn’t mean one slide per topic):
       o The problem statement


```
o Why a distributed approach
o High-level architecture diagram and major components
o Communication approach
o Concurrency strategy
o Anticipated failure scenarios
o Observability or monitoring features
o Discussion of trade-offs
o Technology stack
o Division of responsibilities among team members
```
- Live demo – your demo must:
    o Show the system running
    o Demonstrate distributed behaviour
    o Demonstrate at least one failure or resilience scenario (e.g. service crash,
       network timeout, worker failure, node restart)
- All team members must participate.

**B) Technical Report ( 40 %)**

Due: 11:59pm on April 9 (you have an 8-hr grace period)

10 – 12 pages single column format (approx.. 4,000 – 5,000 words) and must include:

1. Abstract
2. Problem and Motivation
3. System Requirements
4. Architecture Diagram
5. Component Design
6. Communication Model
7. Concurrency Model
8. Failure and Resilience Analysis
9. Security and Trust Model
10. Observability Strategy
11. Experimental Evaluation (screenshots, metrics, failure demonstrations)
12. Trade-offs and Limitations
13. AI Usage Reflection
14. References


**c) Code and Deployment Instructions (2 0 %)**

Due: 11:59pm on April 9 (you have an 8-hour grace period)

- Source code
- Run instructions
- Dependencies
- Deployment notes

Submit a zip file with the following structure:

Readme.pdf

/report

FinalReport.pdf
/presentation

Slides.pdf (or .pptx)
/code

/serviceA
/serviceB
/client
Your system must be runnable using the provided instructions without guesswork.

**Grading Rubric**

**2) Presentation & Demo ( 40 %)**

Clear, well-structured explanation of the system architecture, core distributed concepts, and
design decisions. The demonstration illustrates meaningful distributed behavior (e.g.,
concurrency, component interaction, failure handling, observability) rather than surface-level
features; ability to explain what is happening internally and why. All team members participate
meaningfully; thoughtful and technically grounded responses during Q&A.

**3) Technical Design Report ( 40 %)**

Clear articulation of the problem and motivation. Accurate and detailed architecture
description including trust and failure boundaries. Explicit explanation of concurrency model,
communication patterns, and state management. Thoughtful discussion of trade-offs involving
performance, scalability, reliability, security, cost. Identification of realistic failure modes and


limitations. Evaluation grounded in evidence rather than claims. Clear organization and
professional technical writing.

**4) Code & Instructions ( 20 %)**

System includes multiple networked components with explicit distributed communication.
Concurrency and distributed communication are correctly implemented and observable during
execution. The system handles malformed input and partial failures without crashing. Basic
security considerations and logging/observability mechanisms are implemented. Code is
structured and readable, and instructions are complete and allow the system to be reproduced
without guesswork.


# Sample Project ideas

The following project ideas are for illustrative purposes only. You may choose one of them or
propose your own project, provided it satisfied the above guidelines. Your project should
prioritize distributed system behavior rather than focusing primarily on user interfaces or
frontend features.

**P#1. Real-Time Collaborative Whiteboard or Document Editor**

In this project, you will build a system where multiple users collaboratively edit a shared
whiteboard or text document in real time. Users may connect to different backend server
instances, and the system must synchronize updates across all instances to maintain a shared
view of the document. The system must handle concurrent edits, conflicting updates, and
temporary disconnections. For example, two users editing the same part of the document
simultaneously should not cause the system to crash or produce inconsistent results. The
system should also demonstrate how collaboration continues if one server instance fails.

_Possible evaluation:_ Measure editing latency between users, consistency behavior during
concurrent edits, and system recovery after a server failure.

_Implementation hint:_ Use WebSockets or real-time messaging for communication between
clients and servers. Backend instances can synchronize through a message broker (e.g., Redis
Pub/Sub, Kafka, or RabbitMQ).

**P#2. Multi-Server Chat System with Cross-Server Synchronization**

This project involves building a distributed chat system where users connect to different server
nodes, but messages must be propagated across all servers so every participant sees the same
conversation. Each server manages a subset of connected clients but must communicate with
other servers to synchronize messages and user presence. The system should demonstrate
behavior when servers crash or when users disconnect and reconnect. Handling message
ordering and avoiding duplicate messages are important aspects of this system.

_Possible evaluation:_ Measure message delivery latency, system throughput with increasing
users, and system behavior during server failures.

_Implementation hint:_ Servers can propagate messages through a shared message queue or
event stream (Kafka, Redis Streams, or RabbitMQ). Use WebSockets for client communication.

**P# 3. Distributed Ride-Request Simulation Platform**

This project simulates a simplified ride-request platform similar to ride-sharing services. Clients
submit ride requests, dispatcher services assign drivers, and driver nodes accept or reject
assignments. Multiple dispatcher instances must coordinate to prevent assigning the same
driver to multiple requests simultaneously. The system should simulate driver disconnections,
delayed responses, and service crashes during dispatch operations.


_Possible evaluation:_ Measure ride request response time, successful assignment rates under
concurrent load, and system behavior during dispatcher failures.

_Implementation hint:_ Use a message queue to handle ride requests and driver responses.
Implement worker services representing dispatcher nodes.

**P# 4. Distributed Appointment Booking System**

In this project, you will build a booking system where many users attempt to reserve limited
time slots concurrently. Multiple backend instances must coordinate to prevent double booking
while maintaining reasonable performance. The system should demonstrate how race
conditions are prevented and how the system behaves when services crash during the booking
process.

_Possible evaluation:_ Measure correctness under high contention (no double bookings), booking
latency, and system behavior during service failures.

_Implementation hint:_ Use distributed locking, optimistic concurrency control, or transactional
database techniques to maintain correctness.

**P# 5. Distributed Online Auction System**

This project involves creating an online auction platform where many bidders submit bids
concurrently to different service instances. The system must ensure correct winner
determination even when bids arrive simultaneously from different nodes. The system should
simulate server crashes during active auctions and demonstrate recovery mechanisms.

_Possible evaluation:_ Measure bid processing latency, correctness of winner determination
under concurrent bids, and recovery time after failures.

_Implementation hint:_ Use event streaming or centralized coordination services to maintain
consistent auction state across servers.

**P# 6. Distributed Crowdsourcing Task Platform**

In this system, tasks are submitted by requesters and distributed to workers connected to
different service instances. Workers claim tasks, complete them, and return results. The system
must prevent tasks from being assigned multiple times and must handle worker disconnections
or failures mid-task. Timeout and task reassignment mechanisms should be implemented.

_Possible evaluation:_ Measure task completion throughput, reassignment efficiency after worker
failure, and system performance under increasing numbers of workers.

_Implementation hint:_ Use a distributed task queue with worker nodes (e.g., RabbitMQ or Redis-
based job queues).


**P# 7. Real-Time Event Monitoring and Alerting System**

This project involves building a distributed monitoring system where agents generate events
that are processed by aggregation services. Alert services notify subscribers when specific
conditions are met. The system must handle high event rates, delayed processing, and service
failures while maintaining responsiveness.

_Possible evaluation:_ Measure event processing latency, system throughput, and reliability
during high event rates.

_Implementation hint:_ Use streaming or event-driven architectures (Kafka, Redis Streams, or
RabbitMQ) to ingest and process events.

**P# 8. Real-Time Sensor Aggregation Platform**

In this project, simulated sensor nodes send telemetry data to distributed processing services.
These services aggregate data and expose visualizations or analytics dashboards. The system
should handle burst traffic, delayed or out-of-order sensor data, and sensor failures.

_Possible evaluation:_ Measure data ingestion rate, aggregation latency, and system performance
during burst traffic.

_Implementation hint:_ Use lightweight sensor simulators that periodically send data via HTTP,
gRPC, or messaging systems.

**P# 9. Distributed API Gateway with Rate Limiting**

This project involves implementing an API gateway that routes incoming client requests to
multiple backend services while enforcing global rate limits and authentication policies. The
gateway should prevent abuse by detecting excessive requests and applying rate limits across
distributed service instances.

_Possible evaluation:_ Measure system throughput under concurrent load, effectiveness of rate
limiting, and latency introduced by gateway processing.

_Implementation hint:_ Implement distributed counters using Redis or similar systems to enforce
global rate limits across gateway nodes.

**P#1 0. Distributed AI Content Classification Pipeline**

This system processes user-submitted content through a distributed pipeline where ingestion
services send tasks to classification workers. Worker nodes process content using lightweight
machine learning models or external APIs to classify text (e.g., sentiment, toxicity, topic). The
system should handle worker failures and queue backpressure.

_Possible evaluation:_ Measure processing throughput, classification latency, and system
reliability under concurrent submissions.


_Implementation hint:_ Use a message queue between ingestion services and classification
workers.

**P#1 1. Distributed AI Inference Service**

This project involves creating a distributed inference service where requests are routed to
multiple model-serving nodes. An API gateway distributes inference requests across worker
nodes using load balancing. The system should demonstrate how requests are rerouted when
worker nodes fail.

_Possible evaluation:_ Measure inference latency, throughput under increasing request rates, and
system behavior during node failures.

_Implementation hint:_ Deploy multiple lightweight model servers or simulated inference services
behind a load balancer.

**P#1 2. AI-Assisted Document Review Platform**

Users upload documents that are processed asynchronously by distributed worker nodes that
generate summaries or highlight key sections. The system must manage task queues, worker
failures, and delayed AI responses while ensuring that results are eventually returned to the
user.

_Possible evaluation:_ Measure document processing latency, system throughput, and scalability
with increasing workloads.

_Implementation hint:_ Use asynchronous processing pipelines with worker pools and message
queues.

**P#1 3. Distributed Service Discovery System**

This project involves building a service registry where services register themselves and discover
other services dynamically. Clients query the registry to locate available service instances. The
system should handle service registration, health checking, and removal of failed services.

_Possible evaluation:_ Measure service discovery latency, system responsiveness to service
failures, and scalability as the number of services grows.

_Implementation hint:_ Implement periodic heartbeat messages and health checks between
services and the registry.

**P#1 4. AI-Powered Meeting Transcription and Summarization Service**

This project involves building a distributed system that processes recorded meeting audio and
generates transcripts and summaries. Users upload audio recordings to an ingestion service,
which distributes transcription tasks to multiple worker nodes. After transcription, another set
of workers generates summaries, highlights action items, or extracts key topics using AI models


or external APIs. The system should support asynchronous processing, handle worker failures,
and allow users to retrieve results when processing is complete.

_Possible evaluation:_ Measure processing time for different audio lengths, system throughput
under concurrent uploads, and system behavior when transcription workers fail.

_Implementation hint:_ Use a task queue between the ingestion service and worker nodes.
Workers can use speech-to-text APIs (e.g., Whisper, Google Speech API) and text
summarization APIs.

**P# 15. AI-Powered Content Moderation System**

This project involves building a distributed moderation pipeline for user-generated content.
Users submit text posts or comments, which are sent to moderation services that classify
content for spam, toxicity, or inappropriate language using AI models or APIs. Moderation
workers run concurrently and send decisions to an aggregation service that determines
whether content should be approved, flagged, or rejected. The system should demonstrate
behavior when moderation workers are delayed or fail.

_Possible evaluation:_ Measure moderation latency, system throughput under high message
volumes, and system behavior when moderation services become unavailable.

_Implementation hint:_ Implement asynchronous moderation using worker nodes connected
through a message queue or event streaming system.

**P#1 6. Distributed Personal File Backup System**

This project involves building a distributed system that automatically backs up files from
multiple client machines to several storage nodes. The system should support incremental
backups, detect file changes, and distribute files across multiple storage nodes for redundancy.
The system should handle node failures and ensure files can still be restored even if some
storage nodes are unavailable.

_Possible evaluation:_ Measure backup throughput, file restore latency, and system resilience
when storage nodes fail.

_Implementation hint:_ Implement chunk-based file uploads and replicate chunks across storage
nodes. Use metadata services to track file locations.

**P# 17. Distributed Notification and Messaging Platform**

In this project, you will build a distributed system that delivers notifications to users across
different channels (e.g., email simulation, push notifications, or in-app messages). Client
applications submit notification requests, which are routed through messaging services and
processed by worker nodes responsible for delivery. The system should prioritize urgent
notifications and handle failures during message delivery.


_Possible evaluation:_ Measure notification delivery latency, system throughput under heavy
load, and success rates when delivery services fail.

_Implementation hint:_ Use a message broker to distribute notifications to delivery worker nodes.
