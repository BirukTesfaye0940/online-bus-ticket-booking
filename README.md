# 🚌 Online Bus Ticket Booking System

A **microservices-based** backend for an online bus ticket booking platform designed for the Ethiopian market. It enables passengers to search routes, select seats, and pay digitally — while giving operators and staff tools to manage fleets, verify passengers, and track revenue.

---

## 🗂️ Project Structure

This is a **Go monorepo** where each service is an independent module communicating via **gRPC** internally, and exposed to clients through a single **REST API Gateway**.

```
bus-ticket/
├── api-gateway/          # Single REST entry point for Flutter/React clients
├── auth-service/         # User registration, login, JWT authentication
├── booking-service/      # Seat selection, locking, ticket management
├── fleet-service/        # Bus fleet, routes, and schedule management
├── payment-service/      # Telebirr, Chapa, and Stripe payment integration
├── notification-service/ # Async Email, SMS, Push & reminder queue (Redis/asynq)
├── common/               # Shared Protobuf definitions and utilities
└── docker-compose.yml    # Local Redis (AOF persistence) & Mailpit SMTP UI
```

Each service internally follows **Clean Architecture**:

```
<service>/
├── cmd/api/main.go       # Entry point
├── internal/
│   ├── domain/           # Entities and repository interfaces
│   ├── service/          # Business logic
│   ├── repository/       # Database (PostgreSQL via sqlc)
│   └── transport/
│       ├── grpc/         # Internal gRPC server
│       └── http/         # External HTTP handlers (gateway)
├── proto/                # Service-specific .proto definitions
├── sql/                  # Raw SQL schema + queries (for sqlc)
└── config/               # Environment config (Viper)
```

---

## ✨ Features

### Passenger

- Smart route search (by date, origin, destination)
- Interactive seat map with real-time seat availability
- Digital QR-code ticket generated on payment confirmation
- Booking history and self-service cancellation
- Payment via  **Stripe**
- Push/Email/SMS notifications for receipts, cancellations, email verification, and configurable departure reminders (`REMINDER_OFFSETS`)

### Staff / Operator

- Real-time passenger manifest per schedule
- QR code ticket scanner for boarding verification
- Proxy booking for offline (cash-paying) passengers
- Fleet and route management
- Revenue and booking metrics dashboard

---

## 🛠️ Tech Stack

| Layer | Technology |
| --- | --- |
| Language | Go (standard `net/http`, Go 1.22+ routing) |
| Internal Comms | gRPC + Protocol Buffers |
| Database | PostgreSQL (via `pgx`) |
| Query Generation | `sqlc` — type-safe SQL → Go |
| DB Migrations | `golang-migrate` |
| Seat Locking | Redis (10-minute distributed locks) |
| Auth | JWT (`golang-jwt/jwt`) |
| Config | Viper (`.env` / YAML) |
| Containerization | Docker / Docker Compose |

---

## 🚀 Getting Started

### Prerequisites

- [Go 1.22+](https://go.dev/dl/)
- [PostgreSQL](https://www.postgresql.org/)
- [Docker](https://www.docker.com/) (for Redis)
- `sqlc` — `brew install sqlc`
- `golang-migrate` — `brew install golang-migrate`
- `protoc` + Go plugins (for gRPC code generation)

### 1. Start Infrastructure

```bash
docker-compose up -d   # Starts Redis (AOF + volume) on 6379 and Mailpit (SMTP 1025 / UI 8025)
```

### 2. Configure Each Service

Copy and edit the `.env` file in each service directory:

```bash
cp auth-service/.env.example auth-service/.env
# Fill in DB_URL, JWT_SECRET, GRPC_PORT, etc.
```

### 3. Run Database Migrations

```bash
# Example for auth-service
migrate -path auth-service/sql/schema \
        -database "postgres://user:pass@localhost:5432/bus_auth_db?sslmode=disable" up
```

> **Seeded Super Admin (Local Dev):**
> - **Email:** `admin@bus.com`
> - **Password:** `admin`
> - **Role:** `ROLE_SUPER_ADMIN` (change this in production)

### 4. Start a Service

```bash
cd auth-service
go run cmd/api/main.go
```

Repeat for each service (`booking-service`, `fleet-service`, `api-gateway`, etc.).

---

## 🔌 API Reference

All client-facing endpoints are exposed through the **API Gateway**. See [`FRONTEND_API_REFERENCE.md`](./FRONTEND_API_REFERENCE.md) for the full REST API documentation, including request/response shapes for:

- **Auth** — register, login, get current user profile
- **Fleet** — buses, routes, schedules, metrics
- **Bookings** — initiate booking, view manifest, board passenger
- **Metrics** — admin-only revenue and booking stats
- **Webhooks** — Stripe and Chapa payment callbacks

---

## 🏗️ Architecture Overview

```
Web App (Flutter App) / React Admin Portal
            │
            ▼  REST (JSON)
       [ API Gateway ]
            │
            ▼  gRPC
┌───────────────────────────────────────┐
│  auth-service    │  fleet-service     │
│  booking-service │  payment-service   │
│  notification-service (asynq worker)  │
└───────────────────────────────────────┘
            │
      PostgreSQL + Redis (AOF) + Mailpit
```

- **API Gateway** translates all incoming REST calls and routes them to the appropriate gRPC microservice.
- **Redis** powers both distributed seat locking (10-minute holds) and `notification-service`'s `asynq` task queue (persisted via AOF + named Docker volume).
- **Notification Service** owns `asynq` behind a single gRPC interface (`:50055`). Upstream services enqueue notifications with a short `2s` timeout so auth/booking/payment calls never fail on notification latency. Verification codes are passed only in-flight and never stored in notification history.
- **Booking Expiry** is owned by `booking-service` via a 1-minute ticker that expires stale `PENDING` bookings (after 10 minutes) and cancels their Stripe PaymentIntent. Late payment webhooks for already-`EXPIRED`/`CANCELLED` bookings trigger a refund (or flag `NEEDS_REFUND`) and still return HTTP 200.

## Known Limitations (Deferred)

- **Refunds for user-cancelled paid bookings:** Automatic Stripe refunds when a passenger cancels an already-`CONFIRMED` booking are planned for a later phase.
- **Push device tokens:** `PushSender` is currently an interface + mock logger; device-token storage and FCM integration are deferred.
- **Transactional outbox:** Best-effort gRPC enqueue with short timeout can drop a notification during an outage; an outbox table is deferred.

---

## 📐 Key Design Decisions

- **No framework (pure `net/http`)** — uses Go 1.22+ built-in routing for performance and idiomatic, framework-free Go.
- **`sqlc` over GORM** — raw SQL with generated type-safe Go code; faster, safer, and more transparent.
- **gRPC for internal comms** — strong typing between services via Protobuf contracts.
- **Microservice-per-database** — each service owns its own PostgreSQL schema to ensure fault isolation.

---
