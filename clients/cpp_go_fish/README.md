# Go Fish C++ client — CLI

Persistent TCP client with a line-based interactive menu for lobby/session management and complete server-driven gameplay. The background Boost.Asio I/O thread receives messages and echoes server heartbeats independently of keyboard input. The protocol/client layer is separate from the menu so a later FTXUI or graphical interface can reuse it.

## Build and run (MSYS2 CLANG64)

The Phase 1 dependencies are unchanged. If starting with a fresh environment, update MSYS2 with `pacman -Syu` (reopen and repeat if requested), then install:

```bash
pacman -S --needed mingw-w64-clang-x86_64-{clang,cmake,ninja,boost,protobuf}
```

From the client repository root:

```bash
cmake -S clients/cpp_go_fish -B build -G Ninja
cmake --build build
ctest --test-dir build --output-on-failure
./build/gofish.exe 127.0.0.1 8080 "Player 1"
```

Keep the Go Fish server branch running in another worktree, using `go run ./cmd/ramserver` from its `server` directory with `PORT` unset (TCP mode). Start additional clients in separate terminals using different names. On Linux/macOS, use a C++20 compiler, CMake, Boost, Protobuf and Ninja from your package manager, and run `./build/gofish`.

CMake retrieves the authoritative protocol schema from [RAMServer-Core on GitHub](https://github.com/stevenlagoy/RAMServer-Core) and generates C++ messages with the installed `protoc`. Git and access to the upstream repository are required on the first configure (or when selecting a new commit). No Buf invocation or committed client-side schema is required. `RAMSERVER_MAX_FRAME_BYTES` defaults to 65536; match the server if customized.

### Protocol source and updates

The default revision is the Go Fish server commit `37d8bb633d1598274fc8c04bbc503cb5a758368f` (protocol 1.4). `cmake/RamServerProtocol.cmake` contains the default repository and pinned revision. CMake fetches that commit using Git into `build/_ramserver_protocol/repository.git`, extracts the schema into the build directory, and generates the C++ classes in `build/generated/`. The cached commit allows subsequent configurations without contacting GitHub; the source tree and Git worktrees are not changed. The schema is self-contained at this revision. If upstream adds imports, extend schema retrieval and generation to include them.

To intentionally test a newer server commit, obtain its full commit SHA and configure with it:

```bash
cmake -S clients/cpp_go_fish -B build -G Ninja -DRAMSERVER_PROTOCOL_REVISION=FULL_SERVER_COMMIT_SHA
cmake --build build && ctest --test-dir build --output-on-failure
```

After verifying compatibility (including the full-match regression test), update the default revision in `cmake/RamServerProtocol.cmake` and commit that change. The client handshake version in `src/client.cpp` may also need updating if the server protocol version changes. `RAMSERVER_PROTOCOL_REPOSITORY` can override the Git remote for forks or mirrors. Git uses your normal GitHub authentication if the repository is private.

For offline development or testing uncommitted server changes, point CMake at the server worktree's `proto` directory instead:

```bash
cmake -S clients/cpp_go_fish -B build -G Ninja -DRAMSERVER_PROTOCOL_ROOT="$(cd ../RAMServer-GoFish-Server/proto && pwd -W)"
cmake --build build && ctest --test-dir build --output-on-failure
```

Use an absolute path if the working directory differs. Clear the override with `-DRAMSERVER_PROTOCOL_ROOT=` to return to the GitHub source. `cmake --fresh` also resets cached settings (but leaves the fetched Git objects in the build directory). Do not commit fetched schemas or generated files. The root `buf.gen.yaml` is not used by this CMake build.

## Commands

Outside a session: `b` browse public sessions; enter a listed number to join, `j ID_OR_TOKEN` join directly (or `j` and then enter the ID/token), `m` quick match (server selects or creates a public session), `c` create public, `p` create private, `q` quit.

Inside a session: `r` ready, `u` unready, `s` or Enter refresh the local snapshot, `l` leave, `q` quit. The snapshot shows participant names, roles, owner, readiness, connection status, session ID, join token (if supplied) and state version. Changes are received immediately in the background and a fresh snapshot and action menu are printed automatically at the normal command prompt. No manual refresh is needed. The event loop checks input at intervals of at most 50 ms while waiting for a server update, without issuing periodic network requests. Use `w` / `wait` to wait up to 30 seconds for a session update, or `t` / `turn` to wait up to 30 seconds for your next action (or match end). Both return to the prompt on timeout; they are blocking commands, not continuous automatic redraw. `s` / Enter still refreshes immediately. Leave/quit during a match asks for confirmation. EOF attempts to leave then exits.

Full command names work alongside existing shortcuts: `browse`, `join ID_OR_TOKEN`, `match`, `create`, `private`, `ready`, `unready`, `refresh`, `wait`, `turn`, `info`, `leave`, `quit`, and `help` (or `?`). During a game, enter `action N` or just `N`; Action numbers are unique for each newly displayed state, and are not reused within the process. Old action numbers are rejected instead of executing a new move. The unnumbered `a`/`act` shortcut is disabled to prevent ambiguity after automatic redraw. Filter long action lists with `f TEXT` (case-insensitive substring, e.g. `f queens` or `f Player 2`); `f` clears the filter. Original action numbers are preserved and only visible actions can be selected. Filters reset when state changes. Accepted actions print a confirmation. Card suits are ASCII (`S`, `H`, `D`, `C`); hands are grouped by rank and books are sorted. `info` displays the full session identifier and join token. `gofish --help` shows invocation syntax without connecting.

## Manual acceptance test

1. Launch Player 1 and Player 2 against the same server.
2. Player 1 enters `c`. Player 2 enters `b` then the listed number. Player 1 sees both players without entering a command.
3. Player 2 enters `r`. Player 1 sees Player 2 ready automatically. Player 2 enters `u` and Player 1 sees the change automatically.
4. Leave both clients idle for at least 90 seconds (default server heartbeat/read timeout should be covered), then refresh or leave. Both should remain connected. The server may be configured with different timeouts.
5. Player 2 enters `l`; Player 1 automatically sees only themselves. Player 1 enters `l`; browse should no longer show the empty session.
6. Player 1 enters `p`. Player 2 browses and should not see the private session. Join via the ID or token displayed by Player 1 (`j ...`), then leave.
7. Optionally launch a third client, have all three join and ready up, verify the match status becomes IN_PROGRESS. Follow the gameplay instructions below.
8. Quit both clients. Stop the server while another client is connected and verify that the idle prompt reports the connection loss without further input.

## Automated tests

- `cli_input_test`: nonblocking pipe input, partial lines, CRLF, queued lines and EOF.
- `cli_action_numbers_test`: stable action numbers across redisplay, expired numbers rejected after new states and sessions.
- `cli_format_test`: ASCII suit conversion, rank sorting, empty/missing hand handling.
- `transport_test`: original synchronous framing checks.
- `async_transport_test`: actual background transport; idle heartbeat, ordered outgoing frames, fragmented binary input, oversized frame rejection, closing idle sockets.
- `client_test`: mock TCP/Protobuf server; handshake/auth, private creation, background roster updates, heartbeat, interleaved pushes/replies, stale snapshots, correlated errors, leave/rejoin, connection loss during a request.

Build transport tests alone with `-DBUILD_CLIENT=OFF` in a separate build directory if Protobuf is unavailable. The two transport tests passed in Linux; the full Protobuf client and mock-server test require verification on a system with matching Protobuf development files.

## Limitations

TCP only. Single foreground request at a time; request timeout is 10 seconds and closes the connection because the request may have been applied. Initial DNS/TCP connect uses OS timeouts. No reconnect/token storage (the supplied server does not implement reconnect authentication), WebSocket, or FTXUI. Live CLI updates append to scrollback rather than replacing the screen. Native Windows console input supports printable ASCII, Backspace and Enter; advanced line editing is not implemented. In canonical terminal/pipe mode a partially typed line may be visually interrupted by a new snapshot but is not discarded. Explicit wait commands and confirmation/token prompts do not redraw the game until they return. The supplied server assigns roles and decides when a match starts. The client doesn't implement these rules independently.


## Gameplay

Create or join a session with three to six playing participants, including the dealer. Each playing participant enters `r`; the server starts automatically. Each terminal automatically shows the new game state. The dealer selects the numbered **Deal cards** action. The active player selects a numbered action; the menu displays the server's exact descriptions and sends the matching opaque binary payload, with the state version for protection against stale input. Every other participant can stay at the normal command prompt; the action menu appears automatically when they become active. Continue through requests, responses, drawing, placing books, and ending turns. Player numbers in action descriptions match the numbered board (ordinary players first, dealer last; spectators excluded). The active player is the next actor, including a respondent, not necessarily the owner of the ongoing turn. When the server ends a match, it returns the session to the lobby; the winners and final snapshot appear automatically, then ready up for another match. The old result is cleared when the new match begins.

The extended `client_test` checks binary action transmission, expected state version, stale menu rejection, server error handling, match result retention, final snapshot retention and rematch reset.

## Opt-in live match test

With the supplied server running locally, run:

```bash
./build/gofish_match_test.exe 127.0.0.1 8080
```

On Linux use `./build/gofish_match_test`. By default the test completes one private match for each supported player count (3, 4, 5, 6), using the same C++ backend as the CLI. It checks the initial deal, all clients' public state and individual hands after every accepted action, unique cards/books, conservation of all 52 cards, final 13 books, correct winners (including ties), consistent match results, and reset to an unready lobby. It leaves the session on success and attempts cleanup on failure. No hidden server state is read; the test compares the legitimate views of the clients it controls.

Arguments: `[host] [port] [players: 0 for all or 3-6] [rounds per player count] [action seed] [--verbose]`.

```bash
# Five rematches per player count (20 matches total)
./build/gofish_match_test.exe 127.0.0.1 8080 0 5 42
# One verbose three-player game
./build/gofish_match_test.exe 127.0.0.1 8080 3 1 42 --verbose
```

Each game has a 120-second progression deadline and 2000-action cap, plus bounded individual protocol requests. The action RNG seed controls choices, not the independently randomized server deal. The server seed is printed on completion. This is a backend integration test, not a test of interactive terminal rendering. Use a local test server, not production. A failure may be in the client or server ruleset; inspect the reported state version, last action and server logs.

To opt into CTest registration (server must be running):

```bash
cmake -S clients/cpp_go_fish -B build -G Ninja -DENABLE_LIVE_MATCH_TEST=ON
cmake --build build && ctest --test-dir build --output-on-failure -L integration
```

Set `-DENABLE_LIVE_MATCH_TEST=OFF` to remove the live test from CTest. By default the ordinary unit tests do not require a server.

Phase 3 was verified against the live server. Five standalone tests pass on Linux. The Windows console path, full Protobuf build and live auto-refresh behavior require a local check. No extra dependencies are needed.

## WebSocket connections

The same CLI and live match test support TCP, `ws://` and `wss://`. A URL without a path defaults to `/connect`. Install OpenSSL in CLANG64 with `pacman -S --needed mingw-w64-clang-x86_64-openssl`, then rebuild. The secure transport checks the certificate chain and hostname, uses TLS 1.2 or newer, and sends SNI for DNS hosts. Windows uses OpenSSL's default trust paths plus the Windows ROOT certificate store. Set `SSL_CERT_FILE` to a PEM CA bundle to explicitly override these defaults; never use the test certificate for production.

```bash
./build/gofish.exe wss://ramserver-gofish-80752473398.europe-west1.run.app/connect "Player 1"
./build/gofish_match_test.exe wss://ramserver-gofish-80752473398.europe-west1.run.app/connect 3 1 42
```

The TCP command syntax is unchanged. For WebSockets, omit the separate port argument; an explicit port belongs inside the URL. `ws://` is unencrypted and intended for local development only. Use `wss://` for hosted servers. WebSocket connection setup has a 20-second deadline. RAMServer framing is preserved across binary WebSocket messages. The test-only localhost certificate and private key in `tests/fixtures` are for loopback testing only, not deployment. The live regression test is opt-in and creates private sessions; run it on the hosted service only with permission. Cloud Run can terminate WebSocket connections at its configured request timeout; automatic reconnect is not implemented.
