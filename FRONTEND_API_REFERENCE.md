# Frontend API Reference

This document tracks all REST API endpoints exposed by the API Gateway for frontend consumption. It will be updated as new microservices are integrated.

---

## 1. Auth Service

### **Register Passenger**
Creates a new user passenger account.
* **Method:** `POST`
* **Endpoint:** `/api/v1/auth/register`
* **Headers:** `Content-Type: application/json`

**Request Body:**
```json
{
  "email": "john.doe@example.com",
  "password": "securepassword123",
  "full_name": "John Doe",
  "phone_number": "+251911234567"
}
```

**Response Body (201 Created):**
```json
{
  "user": {
    "id": "uuid-string",
    "email": "john.doe@example.com",
    "full_name": "John Doe",
    "phone_number": "+251911234567",
    "role": "ROLE_PASSENGER",
    "created_at": "2026-04-25T12:00:00Z",
    "updated_at": "2026-04-25T12:00:00Z"
  }
}
```

### **Login**
Authenticates a user and returns an access token.
* **Method:** `POST`
* **Endpoint:** `/api/v1/auth/login`
* **Headers:** `Content-Type: application/json`

**Request Body:**
```json
{
  "email": "john.doe@example.com",
  "password": "securepassword123"
}
```

**Response Body (200 OK):**
```json
{
  "access_token": "jwt.token.string",
  "user": {
    "id": "uuid-string",
    "email": "john.doe@example.com",
    "full_name": "John Doe",
    "phone_number": "+251911234567",
    "role": "ROLE_PASSENGER",
    "created_at": "2026-04-25T12:00:00Z",
    "updated_at": "2026-04-25T12:00:00Z"
  }
}
```

### **Get Current User (Me)**
Fetches the currently authenticated user's profile.
* **Method:** `GET`
* **Endpoint:** `/api/v1/auth/me`
* **Headers:** `Authorization: Bearer <access_token>`

**Response Body (200 OK):**
```json
{
  "user": {
    "id": "uuid-string",
    "email": "john.doe@example.com",
    "full_name": "John Doe",
    "phone_number": "+251911234567",
    "role": "ROLE_PASSENGER",
    "created_at": "2026-04-25T12:00:00Z",
    "updated_at": "2026-04-25T12:00:00Z"
  }
}
```

---

## 2. Fleet Service

### **Add a New Bus**
Registers a new bus entity to the fleet.
* **Method:** `POST`
* **Endpoint:** `/api/v1/fleet/buses`
* **Headers:** `Content-Type: application/json`

**Request Body:**
```json
{
  "plate_number": "AA-1234A",
  "operator_name": "Selam Bus",
  "capacity": 55
}
```
**Response Body (201 Created):**
```json
{
  "id": "uuid-string",
  "plate_number": "AA-1234A",
  "operator_name": "Selam Bus",
  "capacity": 55
}
```

### **List Buses**
* **Method:** `GET`
* **Endpoint:** `/api/v1/fleet/buses?limit=10&offset=0`
**Response Body (200 OK):**
```json
{
  "buses": [
    {
      "id": "uuid-string",
      "plate_number": "AA-1234A",
      "operator_name": "Selam Bus",
      "capacity": 55
    }
  ]
}
```

### **Add a New Route**
* **Method:** `POST`
* **Endpoint:** `/api/v1/fleet/routes`

**Request Body:**
```json
{
  "origin": "Addis Ababa",
  "destination": "Hawassa",
  "distance_km": 275,
  "estimated_duration_mins": 300
}
```

### **List Routes**
* **Method:** `GET`
* **Endpoint:** `/api/v1/fleet/routes`

### **Create a Schedule**
* **Method:** `POST`
* **Endpoint:** `/api/v1/fleet/schedules`

**Request Body:**
```json
{
  "route_id": "uuid-string",
  "bus_id": "uuid-string",
  "departure_time": "2026-04-26T08:00:00Z",
  "arrival_time": "2026-04-26T13:00:00Z",
  "price": 450.00,
  "status": "SCHEDULED"
}
```

### **List Schedules**
* **Method:** `GET`
* **Endpoint:** `/api/v1/fleet/schedules`

### **Fleet Metrics (Admin Only)**
* **Method:** `GET`
* **Endpoint:** `/api/v1/fleet/metrics`
* **Headers:** `Authorization: Bearer <admin_jwt_token>`
**Response Body (200 OK):**
```json
{
  "total_buses": 10,
  "total_routes": 5,
  "active_schedules": 25
}
```

---

## 3. Booking Service

### **Initiate Booking**
* **Method:** `POST`
* **Endpoint:** `/api/v1/bookings`
* **Headers:** `Authorization: Bearer <jwt_token>`, `Content-Type: application/json`

**Request Body:**
```json
{
  "schedule_id": "uuid-string",
  "seat_number": "A1",
  "price": 450.00
}
```

### **List My Bookings**
* **Method:** `GET`
* **Endpoint:** `/api/v1/bookings?limit=10&offset=0`
* **Headers:** `Authorization: Bearer <jwt_token>`

### **Staff: Board Passenger (QR Scan)**
Marks a passenger as boarded.
* **Method:** `POST`
* **Endpoint:** `/api/v1/bookings/board`
* **Headers:** `Authorization: Bearer <staff_jwt_token>`, `Content-Type: application/json`
**Request Body:**
```json
{
  "booking_id": "uuid-string"
}
```

### **Staff: Proxy Booking (Cash)**
Creates a confirmed booking for an offline passenger.
* **Method:** `POST`
* **Endpoint:** `/api/v1/bookings/proxy`
* **Headers:** `Authorization: Bearer <staff_jwt_token>`, `Content-Type: application/json`
**Request Body:**
```json
{
  "schedule_id": "uuid-string",
  "seat_number": "B2",
  "passenger_name": "Jane Doe",
  "passenger_phone": "+251911999999",
  "price": 450.00
}
```

### **Staff: Passenger Manifest**
Retrieves the list of passengers for a specific schedule.
* **Method:** `GET`
* **Endpoint:** `/api/v1/bookings/manifest/{schedule_id}`
* **Headers:** `Authorization: Bearer <staff_jwt_token>`
**Response Body (200 OK):**
```json
{
  "schedule_id": "uuid-string",
  "passengers": [
    {
      "booking_id": "uuid-string",
      "name": "John Doe",
      "seat_number": "A1",
      "status": "BOARDED"
    }
  ]
}
```

### **Booking Metrics (Admin Only)**
* **Method:** `GET`
* **Endpoint:** `/api/v1/bookings/metrics`
* **Headers:** `Authorization: Bearer <admin_jwt_token>`
**Response Body (200 OK):**
```json
{
  "total_revenue": 15000.50,
  "total_bookings": 150,
  "confirmed_bookings": 120,
  "boarded_passengers": 80
}
```

---

## 4. Payment Integrations (Webhooks)

### **Stripe Payment Webhook**
Accepts asynchronous payload triggers confirming standard Intent completions securely stripping local Redis holds organically safely securely expertly gracefully mapping natively seamlessly effectively firmly safely.
* **Method:** `POST`
* **Endpoint:** `/api/v1/webhooks/stripe`
* **Headers:** `Stripe-Signature: <string>`


