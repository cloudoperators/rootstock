# Redfish client implementation

## Table of contents

- [Overview](#overview)
- [Implementation approach](#implementation-approach)
  - [Decision: raw Redfish implementation](#decision-raw-redfish-implementation)
- [Client structure](#client-structure)
  - [Client constructor](#client-constructor)
- [Authentication flow](#authentication-flow)
  - [Session-based authentication](#session-based-authentication)

---

## Overview

`internal/redfish/client.go` talks to PDUs over the Redfish API to collect
energy and power metrics.

## Implementation approach

Options considered:

1. **gofish library**, plus raw calls for endpoints it lacks
2. **Raw Redfish only**: direct HTTP(S) calls to the Redfish API

### Decision: raw Redfish implementation

- Unclear gofish compatibility with Panduit PDUs (initial target device)
- Full control over API calls and response handling
- Simpler dependency management
- Flexibility for vendor-specific Redfish implementations
- Easier to extend to more PDU vendors

## Client structure

The exported `Client` interface is backed by `ClientImpl`:

| Field        | Purpose                                                  |
| ------------ | -------------------------------------------------------- |
| `baseURL`    | Parsed PDU base URL, e.g. `https://pdu01.example.com`    |
| `httpClient` | HTTP client with timeout and TLS config                  |
| `username`   | Login username                                           |
| `password`   | Login password                                           |
| `authToken`  | Session token (`X-Auth-Token`), set by `Login`           |
| `sessionURL` | Session path from the `Location` header, used by `Close` |
| `logger`     | Structured logger (`log.MinInterface`)                   |
| `timeout`    | HTTP request timeout                                     |

### Client constructor

```go
NewClient(baseURL *url.URL, logger log.MinInterface, username, password string, timeout time.Duration) Client
```

- `nil` logger falls back to `log.Default()`.
- HTTP client uses `timeout` and skips TLS verification
  (`InsecureSkipVerify: true`), since PDUs ship self-signed certificates.
- `authToken` and `sessionURL` stay empty until `Login`.

## Authentication flow

### Session-based authentication

`get` sends `X-Auth-Token` only when a session exists. The `/probe` collector
calls the `Get*` methods directly, without `Login`/`Close`.

```
┌─────────────────────────────────────────────────────────────────┐
│                    Redfish Client Lifecycle                     │
└─────────────────────────────────────────────────────────────────┘

1. NewClient(baseURL, logger, username, password, timeout)
     │
     │  • Initialize HTTP client with timeout and TLS config
     │
     ▼
2. Login()
     │
     ├── POST /redfish/v1/SessionService/Sessions
     │   Body: {"UserName": "...", "Password": "..."}
     │
     ├── Response Headers:
     │   • X-Auth-Token: <session-token>
     │   • Location: /redfish/v1/SessionService/Sessions/{id}
     │
     ├── Store authToken for subsequent requests
     │
     └── Store sessionURL for logout
     │
     ▼
3. get(path)
     │
     ├── GET {baseURL}{path}
     │   Headers:
     │   • X-Auth-Token: <session-token>   (if logged in)
     │
     └── Decode JSON response (non-200 is an error)
     │
     ▼
4. API calls (all via get)
     │
     ├── GetPowerEquipment()          /redfish/v1/PowerEquipment
     ├── GetRackPDUs()                /redfish/v1/PowerEquipment/RackPDUs
     ├── GetPERackPDU(pduID)          /redfish/v1/PowerEquipment/RackPDUs/{id}
     └── GetPERackPDUMetrics(pduID)   /redfish/v1/PowerEquipment/RackPDUs/{id}/Metrics
     │
     ▼
5. Close()
     │
     └── DELETE {sessionURL}
         • Clean up session on PDU
         • Clear token and sessionURL
```
