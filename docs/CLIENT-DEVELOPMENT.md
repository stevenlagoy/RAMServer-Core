# Client Development

RAMServer-Core clients are independent applications that communicate with the server through its language-neutral Protocol Buffers wire protocol. A client may be written in any language with a compatible Protocol Buffers implementation and networking support.

The server is authoritative: it validates actions, manages session membership, and distributes each participant's permitted view of the game. A client handles transport, user input, presentation, and local interpretation of server messages.

## Start from `clients/client-base`

The maintained client branch pattern is based on the `clients/client-base` branch. Before starting a client, inspect that branch and at least one maintained client example. Treat them as the structural reference for project layout, build conventions, and documentation.

Each client should be a relatively self-contained repository or branch for one client implementation and one supported game. It should include:

- Client source code and its own build configuration.
- Dependency declarations and installation instructions.
- Build and run instructions.
- Tests appropriate to its language and implementation.
- A README identifying the supported game and client capabilities.
- A license and third-party notices appropriate to that repository.

Do not copy the server source tree into a client project. Keep reusable protocol and transport code separate from game-specific presentation and input handling where practical.

## Client responsibilities

A conforming client is responsible for:

- Establishing a connection to the server.
- Implementing the protocol handshake and version negotiation.
- Encoding and decoding Protocol Buffers messages.
- Implementing the documented frame format.
- Responding to transport heartbeats.
- Handling asynchronous server messages, errors, and disconnects.
- Presenting the participant's permitted game view.
- Collecting player input and sending action requests.
- Respecting server updates, turn state, and readiness state.
- Persisting reconnect credentials when reconnect support is desired.

A client is not authoritative. It must not assume that a locally calculated move is legal or that its local state is canonical. The server decides whether an action is accepted and sends the resulting state to clients.

## Protocol source of truth

The authoritative schema is:

`proto/ramserver/v1/ramserver.proto`

The protocol specification is Protocol. It documents protocol version **1.4**, message fields, session lifecycle, request/reply pairing, errors, and match results.

A client must not infer protocol behavior from another client's implementation. When the protocol changes, update the client to the supported version and test compatibility against the corresponding server build. Do not silently reinterpret fields or omit required handshake behavior.

Generate language-specific Protocol Buffers code from the schema using the repository's Buf configuration. Do not hand-edit generated message classes.

Relevant references:

- Protocol
- Message Framing
- WebSocket Transport
- Game Development

## Transport and message processing

### Supported transports

The protocol is transport-independent. Clients can communicate using TCP or WebSocket:

- **WebSocket:** Use `wss://` for the hosted service and `ws://` for local development.
- **TCP:** Available when connecting to a server configured to expose the native TCP transport.

The hosted endpoint is:

`wss://ramserver-core.cloud.run/connect`

A typical local WebSocket endpoint is:

`ws://127.0.0.1:8080/connect`

See WebSocket Transport for connection details and Message Framing for the byte-level format.

Hide transport-specific operations behind a common send-frame/receive-frame interface. The rest of the client should work with complete protocol messages rather than depend on whether the underlying connection is TCP or WebSocket.

### Framing

Each frame consists of:

1. A four-byte unsigned big-endian length prefix.
2. Exactly that many payload bytes.

The maximum payload is 65,536 bytes (64 KiB), excluding the prefix. A zero-length frame is reserved for a transport heartbeat and must not be passed to the Protocol Buffers decoder.

For TCP, reads do not correspond to message boundaries. A read may contain part of a frame, one complete frame, or multiple frames. Buffer incoming bytes and extract complete frames before decoding them.

For WebSocket, each binary message carries one complete framed payload. Do not treat WebSocket message boundaries as a replacement for the RAMServer frame format.

Validate lengths before allocating buffers, handle partial reads and writes, and serialize writes so concurrent messages cannot interleave.

### Event loop and asynchronous messages

The server can send messages at any time, not only in response to a client's latest request. Examples include:

- Another player's action.
- A player joining or leaving.
- A player's connection status changing.
- A match result.
- A new session state.

Keep reading the connection while the player is interacting with the application. Do not block the network reader while waiting for keyboard input, a UI event, or another local operation.

Use an event loop, background reader, or equivalent concurrency model to process incoming messages independently of user input. Protect shared client state from concurrent access.

### Connection timing and heartbeats

The server's default connection timing is:

| Rule                                                        | Default    |
| ----------------------------------------------------------- | ---------- |
| Time allowed for the first `ConnectRequest`                 | 5 seconds  |
| Maximum interval without receiving client traffic           | 30 seconds |
| Server heartbeat interval                                   | 10 seconds |
| Queued messages before a non-reading client is disconnected | 32         |

A zero-length frame is a heartbeat:

- Reply to a server heartbeat with a zero-length frame.
- Do not pass heartbeat frames to the Protocol Buffers decoder.
- Continue reading application messages while waiting for user input.
- Do not create heartbeat echo loops; the server treats inbound client heartbeats as liveness traffic and sends its own heartbeats on its configured schedule.

A client that stops reading can be disconnected when its outgoing message queue fills. Keep the receive path active even when the player is idle.

## Connection and authentication

### 1. Connect

Immediately after establishing the transport connection, send a `ClientMessage` containing `ConnectRequest`.

Set:

- `protocol_version` to `"1.4"`.
- `client_name` to a descriptive identifier for the client.

The server replies with `ConnectResponse`, which includes the server's `connection_id` and `server_protocol_version`.

The server requires the client's protocol major version to match its own. A major-version mismatch produces `ERROR_CODE_INVALID_PROTOCOL_VERSION` and closes the connection.

`ConnectRequest` must be the first protocol message on a connection.

### 2. Authenticate a new player

After receiving `ConnectResponse`, send `AuthRequest` with a non-empty `display_name`. Leave `player_id` and `reconnect_token` empty when registering a new player.

The server replies with `AuthResponse`, containing:

- `player_id`: the server-issued player identity.
- `reconnect_token`: the secret credential used to resume that identity.
- `session_id`: the session the player remains in, if any; empty for a new player who is not in a session.

Store the returned identity and token if the client supports reconnecting. The display name is cosmetic and is not an authentication credential.

Until authentication succeeds, other requests are rejected with `ERROR_CODE_INVALID_STATE`.

### 3. Resume an existing player

A client can resume a previous identity after a dropped connection by authenticating with the saved credentials.

Persist both the `player_id` and `reconnect_token` returned by the original `AuthResponse`. On a new transport connection:

1. Send `ConnectRequest` and wait for `ConnectResponse`.
2. Send `AuthRequest` with the saved `player_id`, matching `reconnect_token`, and the desired `display_name`.
3. Wait for `AuthResponse`.
4. If the identity still belongs to a session, use the returned `session_id` and process the following `StateUpdate` as the current session snapshot.
5. Resume normal session processing using the latest state and `state_version`.

The server validates the token against the player identity. A display name or player ID alone cannot resume an identity.

When a player resumes successfully:

- The server associates the identity with the new connection.
- Any older connection associated with that identity is closed.
- The player remains in their existing session if they were still a member.
- The server sends the current session state to the resumed connection.
- Other session members receive an update reflecting the player's restored connection status.

If the player is no longer a session member, `AuthResponse.session_id` is empty and the client can join another session.

If authentication fails, the server returns `ERROR_CODE_AUTH_FAILED`. Do not assume that a failed resume created a new identity; handle the error explicitly and let the player decide whether to sign in as a new player.

**Credential storage:** Treat `reconnect_token` as a secret. Store it in application-managed secure storage where available. Do not place it in URLs, logs, shared preferences that are exposed to other users, or cookies. Send it explicitly in `AuthRequest`.

**Reconnect grace period:** A disconnected player's session membership is retained for a default grace period of 15 seconds. If the player does not reconnect before the period expires, the server removes them from the session. If that removal ends an active match, the result uses `MATCH_END_REASON_DISCONNECT`.

Reconnect tokens are held in memory and do not survive a server restart. A client should handle an authentication failure after a restart rather than assume its saved credentials remain valid indefinitely.

## Sequence numbers and replies

Every client message has a `sequence` number. Start at `1` and increment it for each outgoing request.

Every direct reply has an `in_reply_to` value matching the request's sequence number. A response with `in_reply_to = 0` is unsolicited from the client's perspective, such as a broadcast caused by another player's action.

Do not assume the next incoming message answers the last request. Match replies by `in_reply_to` and process unsolicited updates independently.

Each valid request receives one direct reply. A failed request receives an `ErrorResponse`; a successful request receives the response type defined by the protocol.

A request can also cause a session broadcast. The requesting client's copy carries its sequence number in `in_reply_to`; other recipients receive the same update with `in_reply_to = 0`.

Maintain a mapping of outstanding sequence numbers to pending operations if the client supports multiple concurrent requests.

## Joining and managing sessions

### Join a session

Send `JoinSessionRequest` with the desired `game_id`. The currently registered game IDs include:

- `chess`
- `tictactoe`
- `gofish`
- `ultimate_tictactoe`

There are three common ways to join:

| Request fields                           | Behavior                                                                             |
| ---------------------------------------- | ------------------------------------------------------------------------------------ |
| Empty `session_id`, `create_new = false` | Quick match: join an available session or create one according to the game's policy. |
| `create_new = true`                      | Create a new session.                                                                |
| `session_id` set                         | Join the specified session.                                                          |

To create a private session, set both `create_new` and `private_session` to `true`. Private sessions do not appear in public session listings or quick-match selection.

The following combinations are invalid:

- Setting `create_new` while also supplying a `session_id`.
- Setting `private_session` without `create_new`.

These produce `ERROR_CODE_INVALID_ARGUMENT`.

A successful join produces a `StateUpdate`. Store the returned `session_id`; subsequent session requests must identify that session. A player can belong to only one session at a time and must leave before joining another.

### Join tokens

Join tokens provide a shareable way to invite someone into a session.

The current token is exposed through:

- `SessionInfo.join_token` in session listings.
- `StateUpdate.session_join_token` in session updates.

To join using a token, place the token in the `session_id` field of `JoinSessionRequest`. The server resolves it to the corresponding session.

The session owner can request a replacement token with `GenerateJoinTokenRequest`, supplying the target `session_id`. Only the owner can generate a token; other members receive `ERROR_CODE_ILLEGAL_ACTION`, and non-members receive `ERROR_CODE_NOT_IN_SESSION`.

Generating a new token invalidates the previous token. The server increments the session's `state_version` and broadcasts a `StateUpdate` containing the new token. Clients should display and share the latest token rather than cache an old one indefinitely.

Treat join tokens as invitation credentials. Avoid writing them to logs or exposing them in public session listings beyond the fields intentionally provided by the server.

### Browse sessions

`ListSessionsRequest` returns public sessions with at least one member. Set `game_id` to filter by game, or leave it empty to list sessions across games.

Each `SessionInfo` includes the session ID, game ID, status, player roster, owner ID, joinability, and join token.

Private sessions are not included in listings. A client that supports a lobby browser should use the server's listing rather than attempt to reconstruct available sessions from local observations.

### Readiness

The server tracks readiness for each member. Send `SetReadyRequest` with the session ID and `ready = true` when the player is ready to begin.

`StateUpdate.players` contains each member's `ready` and `connected` status. The game determines when the current roster and readiness flags satisfy its match-start condition.

When a match starts, the session state changes to `SESSION_STATUS_IN_PROGRESS`. When a match ends, the session returns to `SESSION_STATUS_WAITING` and the ready flags are cleared. Players must mark themselves ready again for a rematch.

## Playing a game

### Read state updates

Treat `StateUpdate` as the source of truth. Update the client UI from server-provided state rather than assuming an action succeeded.

Important fields include:

| Field                | Purpose                                                   |
| -------------------- | --------------------------------------------------------- |
| `session_id`         | Session represented by the update.                        |
| `game_id`            | Game ruleset used by the session.                         |
| `status`             | Current session lifecycle state.                          |
| `players`            | Current members, roles, connection status, and readiness. |
| `state_version`      | Monotonically increasing version of session state.        |
| `encoded_view`       | Game-specific view for the receiving player.              |
| `active_player_id`   | Identity of the current active player, if applicable.     |
| `player_order`       | Game-defined player order.                                |
| `owner_player_id`    | Current session owner.                                    |
| `annotations`        | Optional game-defined key/value information.              |
| `session_join_token` | Current session invitation token.                         |

`encoded_view` is opaque to the core and is defined by the game's ruleset. It may differ by recipient when the game has hidden information. Decode it using the format documented by that game's README.

`annotations` can expose additional facts without requiring the client to interpret the full game state. Annotation names and values are game-specific; ignore unknown annotations.

Track the latest `state_version`. Do not replace newer state with an older update.

### Submit actions

Send `ActionRequest` with:

- `session_id`: the current session.
- `encoded_action`: the game-specific action payload.
- `expected_state_version`: the version of the state the player was viewing.

Use the latest `state_version` observed by the client. A value of `0` skips the stale-state check, but clients should normally send the version they acted on.

If the version no longer matches, the server rejects the request with `ERROR_CODE_STALE_STATE`. Wait for the newest update and let the player try again.

The server attributes the action to the authenticated connection. Do not include or trust a client-supplied player identity as proof of who is acting.

On success, the server broadcasts a new `StateUpdate` to session members. On failure, it sends an `ErrorResponse` and leaves the session state unchanged.

Common action errors include:

| Error                          | Meaning                                              |
| ------------------------------ | ---------------------------------------------------- |
| `ERROR_CODE_OUT_OF_TURN`       | The player is not currently permitted to act.        |
| `ERROR_CODE_ILLEGAL_ACTION`    | The game rejected the action in the current state.   |
| `ERROR_CODE_MALFORMED_MESSAGE` | The game could not decode the action payload.        |
| `ERROR_CODE_STALE_STATE`       | The submitted expected version is outdated.          |
| `ERROR_CODE_NOT_IN_SESSION`    | The sender is not a member of the specified session. |

Always handle errors without crashing or leaving the client in a state that assumes the action succeeded.

### Request legal actions

`LegalActionsRequest` asks the server for the actions the requesting player can currently take.

The response, `LegalActionsResponse`, contains `LegalActionSpec` entries. Each entry includes:

- `payload`: the exact game-defined bytes to submit as `ActionRequest.encoded_action`.
- `description`: an optional human-readable description.

The list is empty when the player has no legal actions, such as when it is not their turn or the match has not started.

A client can use these values to guide UI controls, but the server remains authoritative and may reject a later action if the state has changed.

### Match completion and history

When a match ends, session members receive a `MatchResult`. It includes winner IDs, draw status, per-player action summaries, the generic end reason, optional game-specific termination reason, turn count, and random seed.

The result is followed by a `StateUpdate` showing the session waiting again when the session remains open for another match. Clear local match-specific UI state and use the new state update as the current lobby state.

`MatchHistoryRequest` retrieves completed matches for the current session. The response contains the session ID and its finished `MatchResult` entries in chronological order.

## Leaving and disconnecting

To leave a session, send `LeaveSessionRequest` with its `session_id`. The direct reply is `LeaveSessionResponse`.

After leaving:

- The client remains authenticated.
- The player is removed from the session roster.
- The player no longer receives that session's broadcasts.
- The client can join another session.

Leaving during an active match is treated as a forfeit. The game's leave handling determines whether the match can continue or ends.

To quit cleanly, leave the session first and then close the transport connection. If the connection drops unexpectedly, the server retains the player's seat during the reconnect grace period.

A client should distinguish an intentional leave from a transport failure. Do not send a leave request automatically just because a socket closed unexpectedly; doing so would defeat the resume flow.

## Robustness and compatibility

- Treat the server as the source of truth.
- Handle every `ErrorResponse` using its machine-readable error code. Use `message` for diagnostics or user-facing detail, not as a value to parse.
- Ignore unknown fields and unrecognized optional information where Protocol Buffers compatibility permits.
- Handle unknown enum values defensively; do not assume every future server value is known to the client.
- Validate frame lengths before allocating buffers.
- Treat truncated frames, malformed messages, and closed connections as connection failures.
- Do not assume every incoming message is a reply to the last outgoing request.
- Keep the receive path active while the player is idle.
- Do not expose reconnect tokens or other credentials in logs, URLs, or public UI.
- Do not locally assume an action succeeded before receiving the corresponding server update.

## Testing and conformance

Test protocol and client behavior independently of the network wherever possible.

### Unit tests

At minimum, test:

- Protocol message serialization and deserialization.
- Frame encoding and decoding.
- Partial reads and writes.
- Multiple frames received in one read.
- Maximum frame size and oversized-frame rejection.
- Heartbeat handling.
- Sequence-number assignment and reply correlation.
- State update ordering and stale-version handling.
- Game-specific view decoding.
- Action construction and error handling.
- Reconnect credential persistence and resume handling.
- Join-token display, replacement, and joining.
- Lobby readiness and match completion.

Feed recorded or hand-built `ServerMessage` sequences through the client's state-management code to test session behavior without a live server.

### Integration tests

Test against a real server build, both locally and against the hosted service where appropriate.

A useful end-to-end test should:

1. Connect and authenticate two clients.
2. Join them to the same session.
3. Mark both players ready.
4. Play a complete match using valid actions.
5. Verify that both clients receive consistent session updates and the match result.
6. Verify that the session returns to its waiting state.
7. Disconnect one client unexpectedly and test resuming with its saved credentials during the grace period.
8. Generate a new join token as the session owner and verify that the replacement token works.

Also test rejected actions, invalid session requests, protocol-version mismatches, and reconnect attempts with invalid credentials.

### Client independence

The project values independently implemented clients because they demonstrate that the protocol is sufficiently documented and language-neutral. A client should be tested against the protocol specification and server behavior, not merely against another client's assumptions.

## Client repository checklist

Before publishing or proposing a client, verify that its repository includes:

- A clear project name and supported game.
- A README with prerequisites, installation, build, and run instructions.
- Supported operating systems and runtime versions.
- Dependency and build configuration.
- Source organized according to the language's conventions.
- Protocol and transport implementation.
- Tests for encoding, decoding, and client behavior.
- Reconnect and error-handling behavior documented.
- Known limitations documented.
- An appropriate license and third-party notices.

A client can be maintained independently without being featured by the official project. To propose it as an official featured client, follow Featured Clients.

Clarify the hosted endpoint's stabilityAdd concrete client implementation examples