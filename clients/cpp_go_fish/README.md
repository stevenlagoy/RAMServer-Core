# Go Fish C++ Client

A C++20 client for RAMServer with a command-line interface (CLI) and an optional Raylib GUI. Supports public and private sessions, matchmaking, and server-driven Go Fish gameplay over TCP or WebSockets.

## Requirements

- C++20 compiler (MSVC, GCC, or Clang)
- CMake 3.20 or newer, Git, and Ninja (for the commands below)
- Boost (Asio and Beast), Protobuf (including `protoc`), and OpenSSL
- Raylib (only required for the GUI)

Install development libraries compatible with your compiler using your preferred package manager. GitHub access is required for the initial protocol fetch unless a local schema is supplied.

## Build

From the RAMServer-Core repository root, with the dependencies installed:

```sh
cmake -S clients/cpp_go_fish -B build -G Ninja -DBUILD_GUI=ON
cmake --build build
ctest --test-dir build --output-on-failure
```

Use `-DBUILD_GUI=OFF` to build only the CLI without Raylib.

### Windows

One option is Visual Studio's C++ build tools and [vcpkg](https://learn.microsoft.com/en-us/vcpkg/consume/classic-mode). With vcpkg installed, open an x64 Visual Studio developer terminal and run:

```powershell
vcpkg install boost-config boost-headers boost-asio boost-beast protobuf openssl raylib --triplet x64-windows
cmake -S clients/cpp_go_fish -B build-msvc -G Ninja -DBUILD_GUI=ON -DCMAKE_TOOLCHAIN_FILE=C:/vcpkg/scripts/buildsystems/vcpkg.cmake -DVCPKG_TARGET_TRIPLET=x64-windows
cmake --build build-msvc
ctest --test-dir build-msvc --output-on-failure
```

Adjust the vcpkg path to match your installation. For CLI-only builds, omit `raylib` and use `-DBUILD_GUI=OFF`.

## Run

The build produces `gofish` (CLI) and, if enabled, `gofish_gui` (GUI). On Windows, append `.exe` to executable names. Use your chosen build directory in the following examples.

```sh
# GUI (enter the server address and player name)
./build/gofish_gui

# CLI: local TCP server
./build/gofish 127.0.0.1 8080 "Player 1"

# CLI: staging server
./build/gofish wss://ramserver-core-staging-80752473398.us-east5.run.app/connect "Player 1"
```

For local development, run `go run ./cmd/ramserver` from the compatible server's `server/` directory with `PORT` unset. The GUI includes local and staging server presets. Use `gofish --help` for CLI invocation syntax or `help` within the CLI for available commands.

Create or join a session with 3–6 players and ready up. The server starts the match; the dealer deals the cards. The client displays the legal actions and updates automatically.

## Protocol

CMake fetches the schema from the [RAMServer repository](https://github.com/stevenlagoy/RAMServer-Core) at a pinned commit and generates C++ bindings using `protoc`. No manual schema copy or Buf invocation is required.

The default revision (protocol 1.4) is set in `cmake/RamServerProtocol.cmake`. To test a different server commit, add `-DRAMSERVER_PROTOCOL_REVISION=FULL_COMMIT_SHA` to the CMake configuration command. To use a local server schema, add `-DRAMSERVER_PROTOCOL_ROOT=/absolute/path/to/server-repo/proto` instead. Clear the local override with `-DRAMSERVER_PROTOCOL_ROOT=` to return to GitHub sourcing. Rebuild and test after changing the protocol.

## Testing

The ordinary CTest suite requires no running RAMServer. To run a complete three-player match against a local test server:

```sh
./build/gofish_match_test 127.0.0.1 8080 3 1 42
```

The final arguments specify player count, rounds, and action seed. Use `0` as the player count to test all supported counts (3–6); the server must allow enough connections. For WebSockets, replace the host and port with a single `ws://` or `wss://` URL. Run live tests only against an authorized test server.
