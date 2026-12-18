
# Security

RAMServer-Core uses an authoritative server model in which clients submit requests and the server validates actions before modifying match state.

Security is therefore a core responsibility of the server rather than something delegated to individual game clients.

This section describes the security considerations, protections, and operational practices relevant to server deployments and client integrations.

## Security Areas

- **Authentication:** Establishing client identity and controlling access to server functionality.
- **Authorization:** Ensuring clients can only perform actions permitted by their session and match state.
- **Action Validation:** Rejecting invalid or unauthorized game actions.
- **Transport Security:** Protecting communication between clients and deployed server instances.
- **Administrative Access:** Restricting administrative endpoints and protecting administrative credentials.
- **Connection Policies:** Managing connection origins and other restrictions on incoming client connections.

## Security Documentation

- [Security](implementation.md) — Security architecture, policies, and implementation details.
- [Configuration](../server/configuration.md) — Security-relevant server configuration.
- [Server Operators](../server/operations.md) — Operational responsibilities and deployment considerations.
- [Protocol](../protocol/wire-protocol.md) — Client-server message definitions and communication behavior.

## Security Responsibilities

Security depends on both the server implementation and its deployment environment. Developers integrating games should enforce game-specific validation through the server-side game implementation. Operators should protect credentials, configure transport security, and restrict administrative access appropriately.
