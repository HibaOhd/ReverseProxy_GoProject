# Concurrent Load-Balancing Reverse Proxy

A  reverse proxy server with automatic health monitoring and dynamic backend management, implemented in Go.

## Overview

This project implements a reverse proxy that distributes incoming HTTP traffic across multiple backend servers. The proxy continuously monitors backend health and automatically routes traffic away from failed servers. It provides a REST API for runtime configuration and supports multiple load balancing strategies.

## Features

### Core Functionality

**Load Balancing**: Two strategies available
- Round-Robin: Distributes requests evenly across all backends
- Least-Connections: Routes to the backend with fewest active connections

**Health Monitoring**: Periodic health checks verify backend availability
- Configurable check interval
- Automatic failover to healthy backends
- HTTP and TCP-based verification

**Dynamic Configuration**: REST API for runtime management
- Add backends without restart
- Remove backends dynamically
- Query system status and backend health

**Reliability**
- Thread-safe operations using RWMutex and atomic operations
- Automatic retry on backend failure
- Graceful shutdown handling
- Context-aware request cancellation

## Architecture

### Components

**LoadBalancer Interface**: Abstracts load balancing strategy selection

**Backend**: Represents a single backend server with health status and connection tracking

**ServerPool**: Manages the collection of backends and implements both load balancing strategies

**ProxyHandler**: Handles incoming requests and forwards them to selected backends

**HealthCheck**: Background service that monitors backend availability

**Admin API**: HTTP endpoints for system management and monitoring

### Project Structure

```
reverse-proxy/
├── main.go              # Application entry point and Admin API
├── loadbalancer.go      # LoadBalancer interface definition
├── backend.go           # Backend server model
├── serverpool.go        # Server pool management
├── proxy.go             # HTTP request forwarding logic
├── healthcheck.go       # Health monitoring service
├── config.json          # Configuration file
└── test-backend/        # Test backend server
    └── test_backend.go
```

## Getting Started

### Prerequisites

- Go 1.16 or later
- Available ports: 8180 (proxy), 8081 (admin), 8082-8084 (test backends)


### Configuration

Edit `config.json` to customize behavior:

```json
{
  "port": 8180,
  "admin_port": 8081,
  "strategy": "round-robin",
  "health_check_interval": 30,
  "backends": [
    "http://localhost:8082",
    "http://localhost:8083",
    "http://localhost:8084"
  ]
}
```

**Configuration Options:**
- `port`: Port for the main proxy server
- `admin_port`: Port for the administrative API
- `strategy`: Load balancing strategy ("round-robin" or "least-conn")
- `health_check_interval`: Seconds between health checks
- `backends`: Initial list of backend server URLs

### Running the Proxy

#### Start Backend Servers

Open three terminal windows and start test backends:

```bash
# Terminal 1
cd test-backend
go run test_backend.go -port 8082

# Terminal 2
cd test-backend
go run test_backend.go -port 8083

# Terminal 3
cd test-backend
go run test_backend.go -port 8084
```

#### Start the Proxy

In a fourth terminal:

```bash
# From the main project directory
go run main.go backend.go serverpool.go loadbalancer.go proxy.go healthcheck.go --config=config.json
```

Expected output:
```
Added backend: http://localhost:8082
Added backend: http://localhost:8083
Added backend: http://localhost:8084
Health checker started (interval: 30s)
Admin API starting on port 8081
Proxy server starting on port 8180 (strategy: round-robin)
```

## Usage Examples

### Basic Request Forwarding

```bash
# Make requests - observe round-robin distribution
curl http://localhost:8180/
curl http://localhost:8180/
curl http://localhost:8180/
```

Each request will be forwarded to a different backend server.

### Check System Status

```bash
curl http://localhost:8081/status
```

Returns JSON with backend health and connection information:

```json
{
  "total_backends": 3,
  "active_backends": 3,
  "backends": [
    {
      "url": "http://localhost:8082",
      "alive": true,
      "current_connections": 0
    }
  ]
}
```

### Add Backend

```bash
curl -X POST http://localhost:8081/backends \
  -H "Content-Type: application/json" \
  -d '{"url": "http://localhost:8085"}'
```

### Remove Backend

```bash
curl -X DELETE http://localhost:8081/backends \
  -H "Content-Type: application/json" \
  -d '{"url": "http://localhost:8085"}'
```

## Testing Failover

1. Stop one backend server (Ctrl+C in its terminal)
2. Make requests to the proxy
3. Observe that requests are routed only to healthy backends
4. Check status endpoint to verify failed backend is marked as dead
5. Restart the backend
6. After the next health check cycle (30 seconds), backend will be marked alive again

## Load Testing

### Testing Concurrent Connections

Send multiple slow requests simultaneously:

```bash
# Using PowerShell
1..10 | ForEach-Object -Parallel {
    Invoke-WebRequest -Uri "http://localhost:8180/slow"
}

# Using CMD (Windows)
start cmd /k curl http://localhost:8180/slow
start cmd /k curl http://localhost:8180/slow
start cmd /k curl http://localhost:8180/slow
```

Check status while requests are processing to see active connection counts.

### Using Apache Bench

```bash
# 1000 requests with 10 concurrent connections
ab -n 1000 -c 10 http://localhost:8180/
```

## Implementation Details

### Thread Safety

The implementation uses several concurrency patterns:

**RWMutex**: Protects shared data structures (backend list, alive status)
- Allows multiple concurrent readers
- Exclusive access for writers
- Used in Backend and ServerPool structs

**Atomic Operations**: Used for frequently updated counters
- Connection count tracking
- Round-robin counter
- No lock contention for simple increments/decrements

**Context**: Manages goroutine lifecycle
- Graceful shutdown coordination
- Request cancellation propagation
- Timeout handling

### Load Balancing Algorithms

**Round-Robin**
```
counter = 0, 1, 2, 3, 4, ...
index = counter % backend_count
Result: 0, 1, 2, 0, 1, 2, ...
```

Each backend receives equal traffic regardless of current load.

**Least-Connections**
```
for each backend:
    if connections < minimum:
        selected = backend
```

Requests are routed to the backend with fewest active connections, providing better load distribution for variable-length requests.

### Health Checking

The health checker runs as a background goroutine:

1. HTTP GET request to backend URL
2. Status codes < 400 considered healthy
3. On HTTP failure, attempts TCP connection
4. Updates backend status only on state change
5. Logs all status transitions

### Error Handling

**No Healthy Backends**: Returns 503 Service Unavailable

**Backend Connection Failure**: 
- Marks backend as dead immediately
- Attempts retry with another backend
- Returns 502 Bad Gateway if retry also fails

**Request Timeout**: 10-second timeout for backend responses

## Troubleshooting

### "No healthy backends available"

**Causes**: All backends are down or unreachable

**Solutions**:
- Verify backend processes are running
- Check backend URLs in configuration
- Test backends directly: `curl http://localhost:8082/`
- Review health checker logs

### Port Already in Use

**Cause**: Another process is using the configured port

**Solutions**:
- Find process: `lsof -i :8180` (Unix) or `netstat -ano | findstr :8180` (Windows)
- Stop the process or change port in config.json

### Backend Incorrectly Marked as Dead

**Causes**: Backend slow to respond or network issues

**Solutions**:
- Increase health check interval
- Verify backend response time
- Check network connectivity
- Review backend logs for errors

## Testing for Race Conditions

```bash
go run -race main.go backend.go serverpool.go loadbalancer.go proxy.go healthcheck.go --config=config.json
```

The `-race` flag enables Go's race detector. No warnings should appear during normal operation.

## Performance Considerations

The proxy is designed for high throughput:

- Atomic operations avoid lock contention on hot paths
- RWMutex allows concurrent reads during request routing
- Connection pooling in HTTP transport



