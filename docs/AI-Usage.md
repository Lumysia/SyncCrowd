# AI Usage

## Technical Document Design

> Model: GLM-5

```txt
Role: Technical Architect
Mission: Design a Distributed Crowdsourcing Task Platform for the ENGR6710G course. Create a modular Technical Design Document (TDD) that is simple, clean, and directly addresses all course grading criteria.

STRICT RULES:
1. NO implementation code, no classes/functions.
2. Use Tables for data/logic and Mermaid for diagrams.
3. KEEP IT SIMPLE: Avoid over-complex architectures. Focus on a design that a 3-person team can implement in a few weeks.
4. Output must be split into files in a docs/ directory to manage context.

I. TDD MODULES & SCOPE

- docs/TDD-0-Master.md: Project overview, chosen technology stack, and the high-level system diagram.
- docs/TDD-1-Core-Logic.md: Distributed communication patterns and concurrency strategy.
- docs/TDD-2-Robustness.md: Failure handling, Security, and Observability.

II. MANDATORY COURSE REQUIREMENTS TO INCLUDE:

The design MUST explicitly demonstrate these 6 pillars:
1. ARCHITECTURE & COMMUNICATION: How multiple independent components talk to each other.
2. CONCURRENCY: How the system handles multiple workers or requests simultaneously.
3. FAILURE & RESILIENCE: Define exactly how the system handles 3 failure scenarios.
4. SECURITY & TRUST: Basic auth, input validation, and trust boundaries.
5. OBSERVABILITY: What will be logged, monitored, or health-checked.
6. EVALUATION PLAN: How you will measure performance.

III. DOCUMENT STRUCTURE REQUIREMENTS

For each module, use the following format where appropriate:
- Component Layout: Mermaid diagrams showing boundaries and communication protocols.
- Logic Flow: Mermaid sequence diagrams for key actions.
- Specifications: Tables for API schemas, data structures, and constants.
- Failure Matrix: A table mapping [Failure Scenario] -> [Detection] -> [Recovery Action].

IV. STYLE GUIDELINES
- Technical English only.
- Focus on practical, buildable logic.
```

## Code Design

### Development Environment Design

```txt
Role: DevOps Engineer & Infrastructure Architect
Mission: Update the devcontainer configuration files to support the SyncCrowd distributed task platform as defined in TDD-0-Master.md.

STRICT RULES:
1. Read docs\TDD-0-Master.md first to understand the required infrastructure.
2. Keep configurations minimal and focused on development needs (no production-hardening required).
3. Ensure all services can run on a single machine local development.
4. Use standard ports and sensible defaults.

I. FILES TO UPDATE

1. Dockerfile - Add development tools:
   - Go tools: gRPC protoc plugins, wire (dependency injection), air (hot reload)
   - Keep it lightweight, use the existing base image

2. docker-compose.yml - Add infrastructure services:
   - Redis for Redis Streams message broker
   - Prometheus for metrics collection
   - Grafana for metrics visualization
   - Keep the existing app and db services

3. devcontainer.json:
   - Add postCreateCommand to install Go dependencies

4. .env - Add environment variables:
   - Redis connection settings
   - Database URL format for Go apps
   - Service discovery URLs localhost references

II. ARCHITECTURE CONTEXT from TDD-0

The system needs:
- PostgreSQL: Task/Worker state persistence
- Redis Streams: Event queue for task distribution
- Prometheus: Metrics collection github.com/prometheus/client_golang
- Grafana: Dashboards for observability demo

Begin by reading the TDD document, then update each file accordingly.
```