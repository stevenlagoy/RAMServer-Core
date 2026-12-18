
# Getting Started

RAMServer-Core is a reusable, authoritative multiplayer server for turn-based games. It provides networking, session management, match coordination, game-state validation, and persistence through a language-neutral client-server protocol.

The server is designed to support games written in different programming languages without requiring each game to implement its own multiplayer infrastructure.

## How It Works

RAMServer-Core separates game-specific logic from reusable server functionality.

1. A client connects to the server over WebSocket.
2. The client authenticates and joins a match.
3. The client submits game actions using the shared protocol.
4. The server validates each action through the registered game implementation.
5. The server updates authoritative game state and broadcasts the resulting state to connected clients.

Clients are responsible for presenting the game interface and communicating player intent. The server remains authoritative over match state and action validation.

## Choose Your Starting Point

### Players and Testers

You can experiment with an existing hosted deployment or use one of the available featured clients.

See [Featured Clients](../clients/featured-clients.md) for available implementations.

### Client Developers

If you want to build a client for RAMServer-Core, start with the [Client Development Guide](../clients/development.md).

The protocol is language-neutral, so clients can be implemented independently of the server's Go implementation.

### Game Developers

If you want to integrate a new game, start with the [Game Development Guide](../games/development.md).

Game implementations provide the game-specific rules and state-management behavior through the public game interface.

### Server Operators

If you want to host your own instance, start with [Installation](installation.md), then review the [Server Operator Guide](../server/operations.md).

## Requirements

The requirements depend on how you intend to use the project.

- **Using a hosted server:** A compatible client and network access to the deployment.
- **Running from source:** Go and the project's required development tools.
- **Using Docker:** Docker Engine and Docker Compose.
- **Developing a client:** The appropriate language runtime and Protocol Buffers tooling for your client implementation.
- **Developing a game:** Familiarity with the public game interface and its validation requirements.

## Project Resources

- [GitHub Repository](https://github.com/stevenlagoy/RAMServer-Core)
- [Protocol Reference](../protocol/wire-protocol.md)
- [Architecture](../architecture/index.md)
- [Configuration](../server/configuration.md)
