
# Architecture

RAMServer-Core is an authoritative, game-agnostic multiplayer server for turn-based games. It provides the infrastructure for managing connections, player sessions, matches, game state, and communication between clients and the server.

The server separates reusable multiplayer infrastructure from game-specific logic. Games integrate through the public `game.Game` interface, while clients communicate through a language-neutral Protocol Buffers protocol.

## Architectural Overview

The system is organized around several major responsibilities:

- **Networking:** Accepts client connections and manages WebSocket communication.
- **Protocol:** Defines the messages exchanged between clients and the server.
- **Session Management:** Tracks connected clients, authentication, and participation in matches.
- **Match Management:** Coordinates match creation, player membership, actions, and state updates.
- **Game Integration:** Delegates game-specific validation and state management to registered game implementations.
- **Persistence:** Stores relevant server, client, and match information using the configured persistence backend.

## Design Principles

The architecture emphasizes:

- **Server authority:** The server validates submitted actions and maintains authoritative game state.
- **Game independence:** Multiplayer infrastructure is reusable across different games.
- **Language independence:** Clients can be implemented in different programming languages using the shared protocol.
- **Modularity:** Game implementations and supporting infrastructure have distinct responsibilities.
- **Extensibility:** New games and client implementations can integrate without redesigning the core protocol.

## Further Reading

- [Protocol](../PROTOCOL.md) — Message definitions and communication conventions.
- [WebSocket Communication](../WEBSOCKET.md) — Connection and communication behavior.
- [Frame Format](../FRAMING.md) — Message framing and transport-level details.
- [Persistence](../PERSISTENCE.md) — Data storage and persistence architecture.
- [Game Development](../GAME-DEVELOPMENT.md) — Integrating game implementations.
- [Architecture Diagrams](../diagrams/) — Source files for system architecture and behavior diagrams.
