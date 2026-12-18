# leanclient

`leanclient` is a small interactive client for manually testing RAMServer. It connects to a running server, performs the protocol handshake, sends typed commands, and prints decoded server messages.

It supports:

- TCP connections using `host:port`.
- WebSocket connections using `ws://` or `wss://` URLs.
- Protocol version **1.4** by default.
- Session creation, joining, listing, and leaving.
- Match actions, readiness, legal-action requests, and match history.
- Session join-token generation.
- Manual handshake and malformed-message testing.

The client uses the protobuf protocol defined in [`docs/PROTOCOL.md`](../../../docs/PROTOCOL.md) and the framing described in [`docs/FRAMING.md`](../../../docs/FRAMING.md).

## Running locally

Run these commands from the `server/` directory.

Start the server:

```bash
go run ./cmd/ramserver
```

Connect with the default address:

```bash
go run ./cmd/leanclient -name Alice
```

The default address is `127.0.0.1:8080`. You can also specify it explicitly:

```bash
go run ./cmd/leanclient -addr 127.0.0.1:8080 -name Alice
```

The client automatically performs the `ConnectRequest` / `AuthRequest` handshake using protocol version 1.4.

### Using the stub game

The stub ruleset is registered only when `RAMSERVER_STUB_GAME` is enabled.

Start the server with:

```bash
RAMSERVER_STUB_GAME=1 go run ./cmd/ramserver
```

Or, from the repository root:

```bash
RAMSERVER_STUB_GAME=1 docker compose up --build
```

Then connect and create a session:

```text
create stub
```

## Connecting over WebSocket

The client accepts WebSocket URLs as well as raw TCP addresses. Use `ws://` for an unencrypted connection and `wss://` for a TLS-protected connection.

Local WebSocket example:

```bash
go run ./cmd/leanclient -addr ws://127.0.0.1:8080/connect -name Alice
```

Hosted WebSocket example:

```bash
go run ./cmd/leanclient -addr wss://ramserver-core.cloud.run/connect -name Alice
```

The `/connect` path is required for the server's WebSocket endpoint. Do not use the HTTP health-check URL as the WebSocket address.

## Interactive commands

After connecting, the client reads one command per line. Messages sent to the server are marked `->`; messages received from the server are marked `<-`.

Type `help` in the interactive prompt to display the command list.

| Command | Protocol message | Description |
|---|---|---|
| `connect [protocol_version]` | `ConnectRequest` | Sends a connection handshake. Normally automatic. |
| `auth <display_name> [player_id token]` | `AuthRequest` | Authenticates a player. Normally automatic. |
| `play <game_id>` | `JoinSessionRequest` | Joins an open session for the game, or creates one if none is available. |
| `create <game_id> [private]` | `JoinSessionRequest` | Creates a new session. Add `private` to make it unlisted. |
| `join <game_id> <session_id>` | `JoinSessionRequest` | Joins an existing session by ID. |
| `leave [session_id]` | `LeaveSessionRequest` | Leaves the specified session or the current session. |
| `list [game_id]` | `ListSessionsRequest` | Lists public sessions, optionally filtered by game. |
| `history [session_id]` | `MatchHistoryRequest` | Retrieves completed match history for a session. |
| `action <payload>` | `ActionRequest` | Sends the remaining text as the action payload. |
| `ready [true\|false]` | `SetReadyRequest` | Marks the current player ready or not ready. Defaults to `true`. |
| `legal` | `LegalActionsRequest` | Requests the actions currently available to the player. |
| `generate_token` | `GenerateJoinTokenRequest` | Generates or replaces the current session's join token. |
| `raw <text>` | Raw frame | Sends arbitrary bytes instead of a protobuf message. |
| `help` | — | Displays the command list. |
| `quit` / `exit` | — | Disconnects and exits. |

The client assigns sequence numbers automatically. It tracks the current session from received `StateUpdate` messages and clears it after the corresponding `LeaveSessionResponse`.

A match starts when the ruleset's readiness requirements are satisfied. For example, a two-player game may require both players to send `ready`.

### Creating and joining sessions

Create a session:

```text
create tictactoe
```

Create a private session:

```text
create tictactoe private
```

Join an available session, or create one if none is available:

```text
play tictactoe
```

Join an existing session:

```text
join tictactoe <session_id>
```

Private sessions do not appear in `list` results and cannot be joined through `play`. Share the session ID or join token with the other participants.

### Generating a join token

While in a session, enter:

```text
generate_token
```

The client sends `GenerateJoinTokenRequest` for the current session. The server returns the generated token in a subsequent `StateUpdate` as `session_join_token`.

The session owner is authorized to generate or replace the token. A newly generated token replaces the previous one.

A **session join token** is different from a **reconnect token**:

- A join token allows another player to join a session using the session's join-token mechanism.
- A reconnect token identifies an existing player when authenticating after a dropped connection.

The reconnect token is issued in `AuthResponse`. It is not generated by `generate_token`.

## Example: hosted server

The following example connects two clients to the hosted service and creates a game session.

Start the first client:

```bash
go run ./cmd/leanclient -addr wss://ramserver-core.cloud.run/connect -name Alice
```

Create a session:

```text
create tictactoe
```

The server responds with a `StateUpdate` containing the session ID. If the game supports join tokens, generate one:

```text
generate_token
```

The second client connects separately:

```bash
go run ./cmd/leanclient -addr wss://ramserver-core.cloud.run/connect -name Bob
```

Bob can join using the session ID:

```text
join tictactoe <session_id>
```

Once both players are in the session, mark them ready:

```text
ready
```

After the ruleset's start conditions are satisfied, the server sends the initial in-progress state. Use `legal` to request available actions and `action <payload>` to submit an encoded action.

The hosted endpoint is:

```text
wss://ramserver-core.cloud.run/connect
```

The corresponding HTTP health-check endpoint is:

```text
https://ramserver-core.cloud.run/
```

## Run one command

Use `-send` to execute a single command after the automatic handshake, print the next server message, and exit:

```bash
go run ./cmd/leanclient -send "create tictactoe"
```

The same option works with a WebSocket URL:

```bash
go run ./cmd/leanclient -addr wss://ramserver-core.cloud.run/connect -send "list tictactoe"
```

## Testing the handshake

Use `-handshake=false` to skip the automatic handshake and send `connect` and `auth` manually. This is useful for testing server behavior before authentication.

For example:

```bash
go run ./cmd/leanclient -handshake=false
```

Then enter:

```text
connect 1.4
auth Alice
```

You can also specify a protocol version with `-version`:

```bash
go run ./cmd/leanclient -version 2.0
```

The server rejects incompatible major protocol versions and closes the connection.

## Options

```text
-addr string
      Server address or WebSocket URL.
      Default: RAMSERVER_ADDR, otherwise 127.0.0.1:8080.

-handshake
      Send ConnectRequest and AuthRequest automatically.
      Default: true.

-name string
      Display name sent in AuthRequest.
      Default: "leanclient".

-send string
      Run one command after the handshake, print one response, then exit.

-version string
      Protocol version sent in ConnectRequest.
      Default: "1.4".
```

Examples:

```bash
# Local TCP
go run ./cmd/leanclient -addr 127.0.0.1:8080

# Local WebSocket
go run ./cmd/leanclient -addr ws://127.0.0.1:8080/connect

# Hosted WebSocket
go run ./cmd/leanclient -addr wss://ramserver-core.cloud.run/connect

# Override the default protocol version
go run ./cmd/leanclient -version 1.4
```

Go's standard `-h` / `--help` output is also available:

```bash
go run ./cmd/leanclient -h
```

## Notes and limitations

- `leanclient` is a manual-testing utility, not a complete game-specific client.
- The client does not interpret game-specific `encoded_view` or `encoded_action` payloads. Supply the encoding expected by the selected ruleset.
- The `raw` command is intended for protocol testing. It sends arbitrary payload bytes, not a valid protobuf message.
- Zero-length frames are reserved for transport heartbeats and cannot be sent with `raw`.
- The client automatically responds to server heartbeat frames.
- The client tracks the current session, but it does not automatically persist reconnect credentials across separate executions.

For transport and protocol details, see [WebSocket Transport](../../../docs/WEBSOCKET.md), [Protocol](../../../docs/PROTOCOL.md), and [Message Framing](../../../docs/FRAMING.md).