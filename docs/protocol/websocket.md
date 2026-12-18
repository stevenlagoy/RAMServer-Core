# WebSocket Transport

RAMServer-Core uses WebSocket as its primary client transport. Clients connect over a standard WebSocket connection and exchange the same Protocol Buffer messages and framed payloads defined by the RAMServer wire protocol.

WebSocket provides the network transport; it does not change the application protocol, message ordering, authentication flow, or game semantics.

## Endpoints

| Environment | WebSocket address |
|---|---|
| Official hosted service | `wss://ramserver-core.cloud.run/connect` |
| Local development | `ws://127.0.0.1:8080/connect` |

The server exposes these HTTP endpoints:

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/` | Health check |
| WebSocket upgrade | `/connect` | Client connections |
| Various | `/admin/v1/*` | Administrative API |

`GET /` returns HTTP 200 with the text `RAMServer-Core is running`.

`/connect` is the WebSocket endpoint. Other paths are not WebSocket endpoints.

Use `wss://` for public deployments. It provides WebSocket over TLS and normally uses port 443. Use `ws://` for local loopback development.

## Establishing a connection

Clients establish a connection using the standard WebSocket opening handshake (RFC 6455). The client sends an HTTP/1.1 request to `/connect` with the WebSocket upgrade headers, including:

- `Upgrade: websocket`
- `Connection: Upgrade`
- `Sec-WebSocket-Key`
- `Sec-WebSocket-Version: 13`

No WebSocket subprotocol is required. Do not depend on `Sec-WebSocket-Protocol` for application-level protocol negotiation.

A successful handshake returns HTTP 101 Switching Protocols. The client can then begin the RAMServer protocol.

### Origin validation

The server validates browser origins during the WebSocket handshake. A request with a disallowed `Origin` is rejected with HTTP 403 before the WebSocket connection is established.

The origin policy behaves as follows:

- Requests without an `Origin` header are accepted. This supports native clients and other non-browser applications.
- Requests whose origin matches the server host are accepted.
- `localhost`, `127.0.0.1`, and `[::1]` are accepted across ports for local development.
- Additional origins can be configured through `RAMSERVER_ALLOWED_ORIGINS`.
- The allowlist supports explicit origins, wildcard subdomains, and `*` for unrestricted browser origins.

The default policy is restrictive. Operators should configure only the browser origins that need access. A wildcard policy allows browser applications from any origin to attempt a connection and should be chosen deliberately.

An accepted origin does not authenticate a player or grant access to a session. Clients must still complete the protocol's authentication flow, and the server validates every action against authoritative session and game state.

Origin validation is not a substitute for authentication. Likewise, CORS response headers do not replace the server's WebSocket origin checks.

### Native clients

Native clients generally do not send an `Origin` header. They can connect directly to the WebSocket endpoint and begin the protocol handshake.

If a client library automatically supplies an `Origin` header, ensure it is either omitted or set to an origin permitted by the server's policy.

### Authentication credentials

Do not place reconnect tokens in the WebSocket URL or rely on browser cookies to carry them.

RAMServer authenticates clients through protocol messages after the WebSocket connection is established. A client sends its `AuthRequest` with the appropriate identity and reconnect credentials. Store reconnect tokens in application-controlled storage and send them explicitly when authenticating.

See [Wire Protocol](wire-protocol.md) for the authentication message fields and reconnect behavior.

## Starting the application protocol

After the WebSocket handshake succeeds, the client begins the RAMServer protocol by sending a `ConnectRequest` as its first application message.

The connection lifecycle is:

1. Establish the WebSocket connection to `/connect`.
2. Send `ConnectRequest` with the client's protocol version and client name.
3. Receive `ConnectResponse` if the protocol version is accepted.
4. Send `AuthRequest`.
5. Receive `AuthResponse` and retain the issued identity and reconnect token.
6. Join or resume a session and exchange game messages.

A successful WebSocket handshake does not mean that the client is authenticated or has joined a session. Those are separate protocol stages.

Every application message follows the envelope and request-response rules in the [protocol specification](wire-protocol.md).

## Carrying frames in WebSocket messages

RAMServer uses the same four-byte, big-endian length-prefixed frame format over WebSocket as it uses for its message framing contract.

WebSocket messages carry complete framed payloads. Use binary WebSocket messages only.

- **Binary messages:** Send application frames using WebSocket binary messages (opcode `0x2`).
- **Text messages:** Do not send text messages. They are not valid RAMServer application data.
- **Frame format:** Each frame contains a four-byte unsigned big-endian payload length followed by the serialized Protocol Buffer envelope.
- **Message boundaries:** Send one complete frame per binary WebSocket message. The server sends one complete frame per binary message as well.
- **Maximum size:** A frame payload is limited to 65,536 bytes (64 KiB). Including the four-byte prefix, the complete frame is at most 65,540 bytes.
- **Heartbeats:** A zero-length frame is a heartbeat, represented by four zero bytes (`00 00 00 00`).

Do not confuse a WebSocket message boundary with a Protocol Buffer message type. The frame payload contains a serialized `ClientMessage` or `ServerMessage` envelope, not an unwrapped individual message.

See [Message Framing](framing.md) for the complete byte-level specification, including length validation and heartbeat behavior.

## Heartbeats

RAMServer uses zero-length frames as transport heartbeats.

A heartbeat is a binary WebSocket message containing exactly four zero bytes:

```text
00 00 00 00
```

When a client receives a server heartbeat, it should reply with a zero-length frame. The server treats inbound client heartbeats as liveness traffic and sends its own heartbeats on its configured schedule; it does not immediately echo every received heartbeat.

WebSocket ping and pong control frames are separate from RAMServer heartbeats. WebSocket libraries may handle ping/pong automatically, but those control frames do not replace the application-level heartbeat behavior.

Clients should process heartbeats independently of application messages and must not pass zero-length frame payloads to the Protocol Buffer parser.

## Connection errors and disconnects

A WebSocket connection can fail during the HTTP handshake or after the application protocol has started.

Common handshake outcomes include:

| Result | Meaning |
|---|---|
| `101 Switching Protocols` | WebSocket connection established |
| `403 Forbidden` | Origin rejected by the server |
| `404 Not Found` | Requested path is not a WebSocket endpoint |
| Other HTTP error | Handshake failed before the application protocol began |

After a successful handshake, clients should handle:

- WebSocket close frames.
- Network errors and unexpected connection termination.
- Protocol errors returned by the server.
- Heartbeat failures and unresponsive connections.
- Reconnection and reauthentication.

A dropped connection does not necessarily mean that the player's identity or session membership has been discarded. The server supports reconnecting with the previously issued `player_id` and `reconnect_token`, subject to the session's reconnect grace period and current lifecycle state.

When reconnecting, establish a new WebSocket connection and perform the protocol handshake and authentication again. Do not assume that a previous connection's authentication state carries over to the new connection.

If the player resumes while still belonging to a session, the server sends the current session state after authentication.

See [Client Development](../clients/development.md) for client-side connection and reconnection responsibilities.

## Closing a connection

When leaving a session intentionally:

1. Send `LeaveSessionRequest` if the client is currently a session member.
2. Wait for the corresponding response.
3. Close the WebSocket connection using a WebSocket close frame.
4. Release local connection resources.

When the server closes the connection, the client should treat the close as a transport disconnect and apply its normal reconnect or shutdown policy.

A hosting platform may also terminate long-lived connections due to platform limits or infrastructure events. Clients must be prepared to reconnect rather than assuming a WebSocket connection will remain open indefinitely.

## Client implementation checklist

A conforming WebSocket client should:

- Connect to the `/connect` endpoint.
- Use `wss://` for public deployments and `ws://` for local loopback development.
- Handle the HTTP upgrade response and report handshake failures clearly.
- Omit `Origin` for native clients or use an allowed origin.
- Send and receive binary WebSocket messages.
- Encode and decode the four-byte big-endian frame prefix.
- Enforce the maximum payload size.
- Send one complete frame per binary WebSocket message.
- Handle zero-length heartbeat frames separately from application messages.
- Serialize outgoing writes so frames cannot interleave.
- Begin the protocol with `ConnectRequest`.
- Authenticate through `AuthRequest` and securely retain reconnect credentials.
- Handle server errors, close frames, and unexpected disconnects.
- Reconnect and authenticate again when appropriate.

## Related documentation

| Document | Description |
|---|---|
| [Wire Protocol](wire-protocol.md) | Protocol messages, authentication, and session lifecycle |
| [Message Framing](framing.md) | Frame format, size limits, and heartbeat encoding |
| [Client Development](../clients/development.md) | Client architecture, implementation, and conformance |
| [Configuration](../server/configuration.md) | Listener and allowed-origin configuration |
| [Security](../security/implementation.md) | Authentication and deployment security boundaries |
| [Persistence](../server/persistence.md) | Match storage and recovery behavior |
