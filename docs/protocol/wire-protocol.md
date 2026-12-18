# RAMServer Wire Protocol

**Protocol version:** `1.4`

The RAMServer wire protocol defines the messages exchanged between game clients and the server. It supports clients written in any language with a compatible Protocol Buffers implementation.

The protocol covers connection, authentication, session membership, readiness, game actions, state updates, and match results. Game-specific actions and views are opaque byte fields: the core handles networking and session management, while each registered game defines its own action and state formats.

Messages use the same protocol over either TCP or WebSocket:

- [Message framing](framing.md) describes the byte-level frame format.
- [WebSocket transport](websocket.md) describes connecting over WebSocket.
- [Client development](../clients/development.md) describes implementing a client.

The authoritative schema is `proto/ramserver/v1/ramserver.proto`.

## Schema overview

| Area | Messages and enums |
|---|---|
| Envelopes | `ClientMessage`, `ServerMessage` |
| Connection and authentication | `ConnectRequest`, `ConnectResponse`, `AuthRequest`, `AuthResponse` |
| Session membership | `JoinSessionRequest`, `LeaveSessionRequest`, `LeaveSessionResponse` |
| Session discovery | `ListSessionsRequest`, `ListSessionsResponse`, `SessionInfo` |
| Session readiness | `SetReadyRequest` |
| Actions and state | `ActionRequest`, `LegalActionsRequest`, `LegalActionsResponse`, `LegalActionSpec`, `StateUpdate`, `SessionPlayer`, `SessionStatus` |
| Join tokens | `GenerateJoinTokenRequest` |
| Match history | `MatchHistoryRequest`, `MatchHistoryResponse` |
| Errors | `ErrorResponse`, `ErrorCode` |
| Match completion | `MatchResult`, `MatchEndReason`, `PlayerActionSummary` |

### Registered game IDs

The server currently registers these game IDs:

- `chess`
- `tictactoe`
- `gofish`
- `ultimate_tictactoe`

The `game_id` field is a string rather than an enum. A client should use the exact ID registered by the server.

## Generated code

Generated Protocol Buffers code is not committed. Run `buf generate` after changing files under `proto/`.

The schema defines these language options:

| Language | Package or module |
|---|---|
| Go | `github.com/stevenlagoy/ramserver-core/server/gen/ramserver/v1`, package `ramserver` |
| Java | `org.ramserver.proto.v1`, with one generated file per message and outer class `RamServerProto` |
| Python | `ramserver.v1.ramserver_pb2` |

The generated output locations are controlled by the repository's Buf and Protocol Buffers configuration.

### Proto3 defaults

An unset proto3 scalar field has its default value: `""`, `0`, `false`, or empty bytes. An unset repeated field or map is empty.

Each enum's `*_UNSPECIFIED = 0` value is its default. The server does not intentionally send unspecified enum values. Clients should treat them as missing or invalid where a meaningful value is required.

## Envelopes and framing

Every non-empty frame contains one serialized envelope:

- `ClientMessage` travels from client to server.
- `ServerMessage` travels from server to client.

The envelope contains a `payload` oneof. Exactly one payload field is set per message. Individual request and response messages are not sent directly.

A zero-length frame is reserved for a transport heartbeat. It is not a Protocol Buffers envelope.

### `ClientMessage`

| Field number | Field | Type |
|---:|---|---|
| 1 | `sequence` | `uint64` |
| 2 | `connect_request` | `ConnectRequest` |
| 3 | `auth_request` | `AuthRequest` |
| 4 | `join_session_request` | `JoinSessionRequest` |
| 5 | `leave_session_request` | `LeaveSessionRequest` |
| 6 | `action_request` | `ActionRequest` |
| 7 | `set_ready_request` | `SetReadyRequest` |
| 8 | `legal_actions_request` | `LegalActionsRequest` |
| 9 | `list_sessions_request` | `ListSessionsRequest` |
| 10 | `match_history_request` | `MatchHistoryRequest` |
| 11 | `generate_join_token_request` | `GenerateJoinTokenRequest` |

`sequence` is a client-assigned monotonically increasing counter used to correlate a response with the request that caused it. Clients should start at `1`.

### `ServerMessage`

| Field number | Field | Type |
|---:|---|---|
| 1 | `in_reply_to` | `uint64` |
| 2 | `connect_response` | `ConnectResponse` |
| 3 | `auth_response` | `AuthResponse` |
| 4 | `state_update` | `StateUpdate` |
| 5 | `error_response` | `ErrorResponse` |
| 6 | `match_result` | `MatchResult` |
| 7 | `leave_session_response` | `LeaveSessionResponse` |
| 8 | `legal_actions_response` | `LegalActionsResponse` |
| 9 | `list_sessions_response` | `ListSessionsResponse` |
| 10 | `match_history_response` | `MatchHistoryResponse` |

`in_reply_to` echoes the `sequence` of the client message being answered. Unsolicited server messages, including broadcasts to other session members, use `0`.

### Request and reply pairing

Every valid client request receives one direct reply. On success, the reply type depends on the request:

| Request | Successful reply |
|---|---|
| `ConnectRequest` | `ConnectResponse` |
| `AuthRequest` | `AuthResponse` |
| `JoinSessionRequest` | The requester's copy of the resulting `StateUpdate` |
| `LeaveSessionRequest` | `LeaveSessionResponse` |
| `ActionRequest` | The requester's copy of the resulting `StateUpdate` |
| `SetReadyRequest` | The requester's copy of the resulting `StateUpdate` |
| `LegalActionsRequest` | `LegalActionsResponse` |
| `ListSessionsRequest` | `ListSessionsResponse` |
| `MatchHistoryRequest` | `MatchHistoryResponse` |
| `GenerateJoinTokenRequest` | The requester's copy of the resulting `StateUpdate` |

On failure, the direct reply is an `ErrorResponse`.

When a request causes a session broadcast, the requesting client's copy carries the request's sequence in `in_reply_to`. Other recipients receive the same update with `in_reply_to = 0`.

If a frame's payload cannot be parsed as a `ClientMessage`, the server cannot determine its sequence. It responds with `ERROR_CODE_MALFORMED_MESSAGE` and `in_reply_to = 0`.

**Wire compatibility:** Field numbers are part of the protocol. Never renumber or reuse a field number. When removing a field, mark its number as `reserved` in the schema.

## Message lifecycle

A client progresses through three phases:

1. **Connect** — establish the protocol connection.
2. **Authenticate** — obtain or resume a player identity.
3. **Session** — join a game session and exchange game messages.

Messages sent before their required phase, or repeated connection and authentication requests, are rejected with `ERROR_CODE_INVALID_STATE`.

A session represents one instance of a game. It includes the waiting room and every match played in that session. The `session_id` remains the same across matches and rematches.

### 1. Connect

The client must send `ConnectRequest` immediately after establishing the transport connection. It must be the first protocol message.

**`ConnectRequest`**

| Field | Description |
|---|---|
| `protocol_version` | Protocol version used by the client, formatted as `"<major>.<minor>"`, such as `"1.4"`. |
| `client_name` | Free-text client identifier for logging and debugging. |

The server accepts a client when its protocol major version matches the server's major version. Minor versions may add fields or enum values while preserving compatibility. A breaking change requires a major version change.

**`ConnectResponse`**

Sent when the connection succeeds.

| Field | Description |
|---|---|
| `connection_id` | Server-assigned identifier for this transport connection. |
| `server_protocol_version` | Protocol version supported by the server. |

A major-version mismatch produces `ERROR_CODE_INVALID_PROTOCOL_VERSION` and the server closes the connection.

### 2. Authenticate

After receiving `ConnectResponse`, the client sends `AuthRequest`.

**Identity and display names**

A player's `display_name` is a cosmetic label. It is shown to other players, may be shared by multiple players, and does not establish identity.

The server issues a unique `player_id` and a secret `reconnect_token`. The token proves ownership of that identity when reconnecting. A client cannot assume another player's identity merely by knowing their `player_id`.

**`AuthRequest`**

| Field | Description |
|---|---|
| `display_name` | Cosmetic player label. Must be non-empty and within the server's length limit. |
| `player_id` | Previously issued identity to resume. Empty when registering a new player. |
| `reconnect_token` | Secret proving ownership of the supplied `player_id`. Empty when registering a new player. |

For a new player, send only `display_name`. The server creates the identity and returns its credentials.

For a returning player, send both the previously issued `player_id` and its matching `reconnect_token`.

**`AuthResponse`**

Sent when authentication succeeds.

| Field | Description |
|---|---|
| `player_id` | The newly issued or resumed identity. |
| `reconnect_token` | Secret associated with the identity. |
| `session_id` | Session the player remains a member of after resuming, or empty if the player is not in a session. |

The reconnect token is returned directly to its owner. It is not included in session broadcasts or match results. Clients should store it securely if they intend to support reconnecting.

An unsuccessful authentication produces `ERROR_CODE_AUTH_FAILED`.

**Resuming a session**

When a player resumes an identity that is still a member of a session, the server sends the player the current `StateUpdate` after `AuthResponse`. It also broadcasts the player's updated connection status to the other members.

If the identity is still associated with an older connection, the server closes that connection. The newest authenticated connection takes precedence.

### 3. Session membership

After authentication, a client can join a session, leave a session, discover public sessions, and request match history.

The core owns session membership. It associates authenticated connections with sessions, maintains the roster, and attributes actions to the player associated with each connection.

A player can belong to only one session at a time.

#### `JoinSessionRequest`

| Field | Description |
|---|---|
| `game_id` | Registered game to join, such as `"chess"` or `"ultimate_tictactoe"`. |
| `session_id` | Specific session to join. Empty to let the server select or create a session according to the game's policy. |
| `create_new` | When `true`, always creates a new session rather than joining an existing one. |
| `private_session` | When `true`, creates a private session. Requires `create_new`. |

Join behavior depends on the supplied fields:

- **Quick match:** Leave `session_id` empty and `create_new` false. The server selects or creates a session according to the game's policy.
- **New session:** Set `create_new` to `true`. The server creates a new session for the specified game.
- **Private session:** Set both `create_new` and `private_session` to `true`. Private sessions are excluded from session listings and quick-match selection.
- **Specific session:** Supply its `session_id`. This can be used to join a private session if the player has its identifier or a valid join token.

A join request must not combine `create_new` with a non-empty `session_id`. `private_session` requires `create_new`. Invalid combinations produce `ERROR_CODE_INVALID_ARGUMENT`.

A successful join broadcasts a `StateUpdate` to the session. The requester's copy is the direct reply and includes the assigned `session_id`.

A player already in a session must leave before joining another. A session that has started, closed, or reached its admission limit may reject the join with `ERROR_CODE_SESSION_NOT_JOINABLE`.

#### Join tokens

A join token provides a shareable way to invite someone into a session without requiring them to know its session ID.

`SessionInfo` includes a `join_token` for a listed session. `StateUpdate` includes `session_join_token`, allowing the session's current token to be distributed with session updates.

A client can supply a join token in the `session_id` field of `JoinSessionRequest` to request entry into the corresponding session.

Tokens can be regenerated by the session owner.

#### `GenerateJoinTokenRequest`

| Field | Description |
|---|---|
| `session_id` | Session whose join token should be replaced. |

Only a member of the session can request token generation, and only the session owner is permitted to generate a new token. A non-member receives `ERROR_CODE_NOT_IN_SESSION`; a non-owner receives `ERROR_CODE_ILLEGAL_ACTION`.

On success, the server replaces the current join token, increments the session's state version, and broadcasts a `StateUpdate` containing the updated session information. The requester's copy is the direct reply.

Regenerating a token replaces the previous token. Clients should use the latest token supplied by the server.

#### `LeaveSessionRequest`

| Field | Description |
|---|---|
| `session_id` | Session the player wants to leave. |

Leaving is permitted during both the waiting phase and an in-progress match. Leaving an in-progress match is treated as a forfeit; the game determines whether play can continue or the match ends with `MATCH_END_REASON_FORFEIT`.

On success:

- The leaver receives `LeaveSessionResponse`.
- The leaver receives no further broadcasts from that session.
- Remaining members receive a `StateUpdate` without the departing player.

#### `LeaveSessionResponse`

| Field | Description |
|---|---|
| `session_id` | Session the player left. |

#### Disconnects and reconnecting

A connection dropping without a `LeaveSessionRequest` does not immediately remove the player from the session.

The server broadcasts a `StateUpdate` with that player's `connected` field set to `false`. The player's seat remains occupied during the reconnect grace period, so matchmaking does not treat it as an available seat.

The default grace period is 15 seconds. If the player does not resume in time, the server removes them as if they had left. If this ends an in-progress match, the result uses `MATCH_END_REASON_DISCONNECT` and the termination reason `DISCONNECT`.

The game determines whether play pauses or continues while a member is disconnected. Reconnect tokens are kept only while the server is running, so they do not survive a server restart.

### 4. Session discovery

#### `ListSessionsRequest`

| Field | Description |
|---|---|
| `game_id` | Optional game filter. Empty lists sessions for all games. |

This request is valid at any point after authentication, including when the requester already belongs to a session.

#### `ListSessionsResponse`

| Field | Description |
|---|---|
| `sessions` | List of public sessions with at least one member, represented by `SessionInfo`. |

#### `SessionInfo`

| Field | Description |
|---|---|
| `session_id` | Session identifier. |
| `game_id` | Registered game ID. |
| `status` | Current `SessionStatus`. |
| `players` | Current roster, represented by `SessionPlayer`. |
| `owner_player_id` | Identity of the session owner. |
| `joinable` | Whether a join request would currently be accepted. |
| `join_token` | Current shareable join token. |

A session is joinable when it has not started and the game has a role with room for another member. Private sessions are not returned by `ListSessionsRequest`.

### 5. Readiness and match startup

The core owns readiness tracking. Each player marks themselves ready with `SetReadyRequest`. The registered game determines whether the current roster and readiness state satisfy its match-start condition.

No player has to manually start the match, and joining first does not grant a player special authority over match startup.

#### `SetReadyRequest`

| Field | Description |
|---|---|
| `session_id` | Session in which the player is changing readiness. |
| `ready` | `true` to mark the player ready; `false` to withdraw readiness. |

This request is valid only while the session is waiting. Sending it after the match starts produces `ERROR_CODE_INVALID_STATE`.

On success, the server broadcasts a `StateUpdate`. If the game's start condition is satisfied, the update reflects the transition into `SESSION_STATUS_IN_PROGRESS`.

When a match ends, readiness is cleared for all remaining members. The session returns to `SESSION_STATUS_WAITING`, allowing the members to prepare for another match.

### 6. Game actions and legal actions

The game implementation owns match rules, action validation, and turn order. The core forwards game actions to the registered implementation and broadcasts the resulting state.

#### `ActionRequest`

| Field | Description |
|---|---|
| `session_id` | Session in which the player is acting. |
| `encoded_action` | Opaque game-defined action bytes. |
| `expected_state_version` | Optional version of the state on which the action was based. |

The core does not interpret `encoded_action`. Each game's ruleset defines how clients encode actions and decode the resulting views.

`expected_state_version` provides optimistic concurrency control. When non-zero, it must match the session's current `state_version`. Otherwise, the server rejects the action with `ERROR_CODE_STALE_STATE`. Clients should send the version from the state the player actually viewed.

`ActionRequest` contains no player identity field. The server attributes the action to the authenticated identity associated with the sending connection.

A rejected action leaves session state unchanged and produces no `StateUpdate`. An accepted action increments `state_version` and broadcasts a new `StateUpdate`, even when the visible change is small. The requester's copy is the direct reply.

If an accepted action ends the match, the state update is followed by a `MatchResult`.

Common action errors include:

| Error code | Meaning |
|---|---|
| `ERROR_CODE_NOT_IN_SESSION` | The sender is not a member of the specified session. |
| `ERROR_CODE_STALE_STATE` | `expected_state_version` does not match the current state. |
| `ERROR_CODE_MALFORMED_MESSAGE` | The game could not decode the action payload. |
| `ERROR_CODE_OUT_OF_TURN` | The sender is not the active player and the game does not permit the action out of turn. |
| `ERROR_CODE_ILLEGAL_ACTION` | The game refused the action for another reason, such as an illegal move or an action not permitted in the current phase. |

#### `LegalActionsRequest`

| Field | Description |
|---|---|
| `session_id` | Session for which the client is requesting legal actions. |

The sender must be a member of the session.

#### `LegalActionsResponse`

| Field | Description |
|---|---|
| `player_id` | Identity of the requesting player. |
| `legal_actions` | Actions the player may currently take, represented by `LegalActionSpec`. |

The list is empty before the match starts and when it is not the requesting player's turn.

#### `LegalActionSpec`

| Field | Description |
|---|---|
| `payload` | Game-defined action bytes in the same format used by `ActionRequest.encoded_action`. |
| `description` | Optional human-readable action description. |

A client can submit a returned `payload` unchanged as its `encoded_action`.

### 7. State updates

#### `StateUpdate`

A `StateUpdate` is a session snapshot broadcast when membership, connection status, session status, or game state changes.

| Field | Description |
|---|---|
| `session_id` | Session represented by the update. |
| `game_id` | Registered game ID. |
| `status` | Current `SessionStatus`. |
| `players` | Current roster as `SessionPlayer` entries. |
| `state_version` | Version number incremented whenever session state changes. |
| `encoded_view` | Opaque, per-recipient game state bytes. |
| `active_player_id` | Identity of the player whose turn it is, or empty when no player has the turn. |
| `player_order` | Game-defined turn order. |
| `owner_player_id` | Identity of the first member who joined and is still present. |
| `annotations` | Optional game-defined key/value facts about the current state. |
| `session_join_token` | Current shareable token used to join the session. |

`state_version` allows clients to identify stale or duplicate updates. Clients should retain the newest version and use it as `ActionRequest.expected_state_version`.

`encoded_view` is game-defined and may differ for each recipient. A game with hidden information, such as Go Fish, can provide each player only the information they are allowed to see. Game-specific roles and other presentation details belong in the view rather than in the core protocol.

`annotations` provides optional game-defined information that clients can read without decoding `encoded_view`. Each game documents its own annotation keys. Clients should ignore keys they do not recognize.

#### `SessionPlayer`

| Field | Description |
|---|---|
| `player_id` | Server-issued player identity. |
| `display_name` | Cosmetic label supplied during authentication. |
| `connected` | Whether the player's connection is currently active. |
| `ready` | Whether the player has marked themselves ready. |
| `role` | Game-defined role assigned when the player joins, such as `"player"` or `"spectator"`. |

Roles are assigned according to the game's declared roles and join order. For example, a game with two player seats assigns the first two members the player role.

#### `SessionStatus`

| Value | Number | Meaning |
|---|---:|---|
| `SESSION_STATUS_UNSPECIFIED` | 0 | Default value; not intentionally sent by the server. |
| `SESSION_STATUS_WAITING` | 1 | Players are gathering or preparing for a match. |
| `SESSION_STATUS_READY` | 2 | The game reports that its readiness condition is met. Informational; it does not independently authorize a player to start. |
| `SESSION_STATUS_STARTING` | 3 | The game has initiated match startup and is preparing the initial state. |
| `SESSION_STATUS_IN_PROGRESS` | 4 | A match is being played. |
| `SESSION_STATUS_CLOSED` | 5 | The session has ended or been abandoned and accepts no further joins or actions. |

The normal lifecycle for a session that supports rematches is `WAITING` → `IN_PROGRESS` → `WAITING`. The session retains its identity across matches. `CLOSED` represents a session that has ended rather than returned to its waiting phase.

### 8. Match history

#### `MatchHistoryRequest`

| Field | Description |
|---|---|
| `session_id` | Session whose match history is requested. |

The requester must be a member of the session. Otherwise, the server returns `ERROR_CODE_NOT_IN_SESSION`.

#### `MatchHistoryResponse`

| Field | Description |
|---|---|
| `session_id` | Session described by the response. |
| `matches` | Finished matches represented by `MatchResult`, oldest first. |

The history is retained only while the server is running.

### 9. Errors

#### `ErrorResponse`

An `ErrorResponse` can be sent during any protocol phase. When it answers a specific request, `in_reply_to` identifies that request.

| Field | Description |
|---|---|
| `code` | Machine-readable `ErrorCode`. |
| `message` | Human-readable detail intended for logging or display. |
| `session_id` | Session associated with the error, if applicable. |

Clients should branch on `code`, not on the text in `message`.

#### `ErrorCode`

| Code | Number | Meaning |
|---|---:|---|
| `ERROR_CODE_UNSPECIFIED` | 0 | Default value; not intentionally sent by the server. |
| `ERROR_CODE_INVALID_PROTOCOL_VERSION` | 1 | Client and server protocol major versions differ. |
| `ERROR_CODE_AUTH_FAILED` | 2 | Unknown player identity or invalid reconnect token. |
| `ERROR_CODE_UNKNOWN_GAME` | 3 | No game is registered with the requested `game_id`. |
| `ERROR_CODE_SESSION_NOT_FOUND` | 4 | The specified session does not exist. |
| `ERROR_CODE_SESSION_NOT_JOINABLE` | 5 | The session cannot accept the requested join. |
| `ERROR_CODE_OUT_OF_TURN` | 6 | The action is not permitted because it is not the sender's turn. |
| `ERROR_CODE_ILLEGAL_ACTION` | 7 | The game refused the action in the current phase. |
| `ERROR_CODE_MALFORMED_MESSAGE` | 8 | An envelope or opaque action payload could not be parsed. |
| `ERROR_CODE_INVALID_STATE` | 9 | The request is invalid in the connection or session's current phase. |
| `ERROR_CODE_NOT_IN_SESSION` | 10 | The session exists, but the sender is not a member. |
| `ERROR_CODE_ALREADY_IN_SESSION` | 11 | The sender is already a member of a session. |
| `ERROR_CODE_INVALID_ARGUMENT` | 12 | A field failed validation. |
| `ERROR_CODE_STALE_STATE` | 13 | The expected state version does not match the current version. |
| `ERROR_CODE_INTERNAL` | 14 | The server encountered an internal error while handling the request. |

### 10. Match completion

#### `MatchResult`

A `MatchResult` is broadcast to session members when a match ends.

| Field | Description |
|---|---|
| `session_id` | Session whose match ended. |
| `winner_player_ids` | Player identities of the winner or winners. Empty for a draw. |
| `draw` | Whether the match ended without a winner. |
| `summaries` | Per-player action statistics represented by `PlayerActionSummary`. |
| `reason` | Generic match-ending category represented by `MatchEndReason`. |
| `termination_reason` | Optional game-defined reason, such as `CHECKMATE` or `RESIGNATION`. |
| `turns` | Number of actions applied during the match. |
| `random_seed` | Server-generated random seed used for the completed match. |

`reason` describes the generic category of the ending. `termination_reason` provides the game's more specific explanation when one is available.

The server includes `random_seed` in completed match results and match history so a match can be replayed using the recorded action log and the same seed.

#### `MatchEndReason`

| Value | Number | Meaning |
|---|---:|---|
| `MATCH_END_REASON_UNSPECIFIED` | 0 | Default value; not intentionally sent by the server. |
| `MATCH_END_REASON_COMPLETED` | 1 | The game reached a win, loss, or draw condition. |
| `MATCH_END_REASON_FORFEIT` | 2 | A player left an in-progress match and the game ended it. |
| `MATCH_END_REASON_DISCONNECT` | 3 | A player did not reconnect before the grace period expired. |
| `MATCH_END_REASON_ABORTED` | 4 | The server ended the match, such as during shutdown or an internal error. |

#### `PlayerActionSummary`

| Field | Description |
|---|---|
| `player_id` | Player represented by the summary. |
| `actions_accepted` | Number of actions applied by the game for that player. |
| `actions_rejected` | Number of actions rejected for that player. |

## Session flow

The following diagram illustrates a two-player match, including connection, authentication, joining, readiness, and game actions.

```mermaid
sequenceDiagram
    participant A as Client A
    participant B as Client B
    participant S as Server

    A->>S: ConnectRequest
    S-->>A: ConnectResponse
    A->>S: AuthRequest
    S-->>A: AuthResponse

    B->>S: ConnectRequest
    S-->>B: ConnectResponse
    B->>S: AuthRequest
    S-->>B: AuthResponse

    A->>S: JoinSessionRequest
    S-->>A: StateUpdate (WAITING)

    B->>S: JoinSessionRequest
    S-->>A: StateUpdate (updated roster)
    S-->>B: StateUpdate (updated roster)

    A->>S: SetReadyRequest
    S-->>A: StateUpdate
    S-->>B: StateUpdate

    B->>S: SetReadyRequest
    Note over S: Game start condition is met
    S-->>A: StateUpdate (IN_PROGRESS)
    S-->>B: StateUpdate (IN_PROGRESS)

    loop Until the match ends
        A->>S: ActionRequest
        alt Accepted action
            S-->>A: StateUpdate
            S-->>B: StateUpdate
        else Rejected action
            S-->>A: ErrorResponse
        end
    end

    S-->>A: MatchResult
    S-->>B: MatchResult
    S-->>A: StateUpdate (WAITING)
    S-->>B: StateUpdate (WAITING)
```

A session broadcast is delivered to every current member, not only the player whose request caused it. The requesting player's copy carries the matching `in_reply_to`; other recipients receive the update with `in_reply_to = 0`.

## Protocol design principles

- **One session, one ID.** The lobby and match are phases of the same session. A session can host successive matches without changing its `session_id`.
- **Readiness is shared protocol behavior.** Every game uses `SetReadyRequest`, while each game defines its own start condition.
- **Game actions and views remain opaque.** The core does not interpret `encoded_action` or `encoded_view`. Each ruleset defines their formats.
- **Membership belongs to the core.** The core maintains session rosters, connection associations, and player attribution.
- **Identity is never self-asserted.** The server issues player identities and requires the corresponding reconnect token to resume them. Actions are attributed to the identity associated with the sending connection.
- **Game IDs are strings.** Adding a registered game does not require adding a new protocol enum value.
- **State versions protect against stale actions.** Clients can submit the version they acted on so the server can reject requests based on outdated state.

## Related documentation

- [Message Framing](framing.md)
- [WebSocket Transport](websocket.md)
- [Client Development](../clients/development.md)
- [Game Development](../games/development.md)
- [Protocol schema](https://github.com/stevenlagoy/RAMServer-Core/tree/main/proto/ramserver/v1/ramserver.proto)
