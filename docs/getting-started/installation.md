
# Installation

This guide describes how to obtain RAMServer-Core and run a local server instance.

RAMServer-Core can be run directly from source or deployed using Docker Compose.

## Prerequisites

### Running from Source

- Go version specified by the project's `go.mod`.
- Git.
- Protocol Buffers tooling and Buf if you need to regenerate protocol code.

### Running with Docker

- Docker Engine.
- Docker Compose.

Docker is the simpler option when you want to run the server without configuring the local Go development environment.

## Obtain the Source

Clone the repository:

```bash
git clone https://github.com/stevenlagoy/RAMServer-Core.git
cd RAMServer-Core
```

## Run with Docker Compose

Build and start the server:

```bash
docker compose up --build
```

The default server configuration exposes the HTTP and WebSocket service on port `8080`.

To stop the server:

```bash
docker compose down
```

Persistent data is stored in the configured Docker volume. Removing containers does not necessarily remove this volume.

## Run from Source

From the repository root, start the server:

```bash
go run ./server
```

Use the repository's documented configuration and environment variables when changing the listening address, persistence backend, or administrative settings.

If the project requires generated Protocol Buffers code to be refreshed, follow the repository's Buf configuration and generation instructions.

## Verify the Installation

Once the server is running, verify that its HTTP service responds at the configured address.

The default local address is:

```text
http://localhost:8080
```

WebSocket clients connect using:

```text
ws://localhost:8080/connect
```

For deployments using TLS, clients should use `wss://`.

## Configuration

RAMServer-Core supports environment-based configuration for deployment-specific settings.

See the [Configuration Reference](../server/configuration.md) for available settings, defaults, and persistence requirements.

## Hosted Deployment

You can also use the project's hosted deployment without running your own server:

- Website and service: https://ramserver-core.cloud.run/
- WebSocket endpoint: `wss://ramserver-core.cloud.run/connect`

The hosted deployment is useful for testing compatible clients without maintaining a local server instance.

## Next Steps

- [Client Development](../clients/development.md)
- [Game Development](../games/development.md)
- [Protocol Reference](../protocol/wire-protocol.md)
- [Server Operators](../server/operations.md)
