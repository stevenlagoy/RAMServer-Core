# Game Development

This guide explains how to implement a game ruleset for RAMServer-Core. A ruleset is a Go package that implements the public `game.Game` interface. It supplies the rules for one game while the server core handles networking, authentication, session membership, and persistence.

The server does not inspect a game's internal state, actions, or views. It calls the ruleset methods described below and distributes the results to clients.

## Package structure and registration

Import the game interface from:

```go
import "github.com/stevenlagoy/ramserver-core/server/game"
```

Place each ruleset in its own package under `server/rulesets/`. For example, a Tic-Tac-Toe ruleset belongs in `server/rulesets/tictactoe` with package name `tictactoe`.

Export a type implementing `game.Game`, conventionally named `Game`, and a `Name` constant containing the game's protocol ID:

```go
const Name = "tictactoe"

type Game struct{}

var _ game.Game = (*Game)(nil)
```

Register the ruleset with the server's game registry:

```go
games.Register(tictactoe.Name, func() game.Game {
    return &tictactoe.Game{}
})
```

The `game_id` clients provide in `JoinSessionRequest` must match the registered name exactly.

The server currently registers:

- `chess`
- `tictactoe`
- `gofish`
- `ultimate_tictactoe`

The `stub` game is registered when `RAMSERVER_STUB_GAME` is set.

## Rules every implementation must follow

### Keep the Game stateless

A `Game` is an immutable rulebook, not a match instance. One registered `Game` value can serve multiple concurrent matches, potentially from different goroutines.

Do not store match-specific information in fields on the `Game` implementation. Store everything needed to represent a match in its `GameState`.

A stateless struct is usually the simplest implementation.

### Treat GameState as immutable

`game.GameState` is defined as `any`, so Go does not enforce immutability. Nevertheless, the ruleset contract requires that methods do not modify states supplied to them.

- Methods that inspect a state must not modify it.
- `Apply` must return a new state rather than modifying the supplied state.
- Copy maps, slices, pointer-backed data, and other mutable structures before changing them.
- The server may retain earlier states, so modifying an old state can corrupt other operations or broadcasts.

### Be deterministic

Given the same state and action, ruleset methods should produce the same result.

Do not read the clock or generate random numbers inside `Validate`, `Apply`, or `Outcome`. If a game needs randomness, use the seed passed to `NewStateWithSeed` and store the resulting randomized setup in the state.

### Handle invalid input without panicking

Malformed or illegal actions should return errors from `Validate`. Do not panic on invalid payloads, unknown members, or unexpected state.

The server recovers from panics, but the request that caused one fails with `ERROR_CODE_INTERNAL`. Returning a meaningful error is preferable.

### Treat member IDs as opaque

Member IDs are server-issued player IDs. Treat them as opaque strings. Do not parse them, generate them, or trust a client-supplied identity as proof of who is acting.

The server sets `Action.ActorID` from the authenticated connection.

## The Game interface, method by method

Every ruleset must implement all nine methods in `game.Game`.

### `Roles() []RoleSpec`

Defines the roles available in the game and the number of session members each role can hold.

```go
func (g *Game) Roles() []game.RoleSpec {
    return []game.RoleSpec{
        {Name: game.RolePlayer, Min: 2, Max: 2},
        {Name: game.RoleSpectator, Min: 0, Max: 0},
    }
}
```

- The server assigns each joining member the first role in the list that still has room. Put player roles before spectator roles.
- `Max == 0` means unlimited capacity.
- If no role has room, the join is refused with `ERROR_CODE_SESSION_NOT_JOINABLE`.
- A member keeps their assigned role while they remain in the session.
- `Min` is not enforced during joining. Enforce minimum participant requirements in `ReadyToStart`.
- `game.RolePlayer` (`"player"`) and `game.RoleSpectator` (`"spectator"`) are predefined. Games may define additional roles.
- Clients receive each member's role in `SessionPlayer.role`.

### `ReadyToStart(roster map[string]Role, ready map[string]bool) bool`

Determines whether the current waiting-room roster and readiness flags satisfy the game's requirements to start a match.

- `roster` maps every member ID to their assigned role.
- `ready` maps every member ID to whether they have marked themselves ready with `SetReadyRequest`.
- The method is called when a member changes their ready flag and when a member leaves a waiting lobby.
- Return `true` only when the game can actually start.
- Enforce minimum role counts here because the server does not enforce `RoleSpec.Min`.
- Decide whether spectators need to be ready; they normally do not.

When this method returns `true`, the server starts the match immediately.

### `NewStateWithSeed(rosterOrder []string, roles map[string]Role, seed int64) GameState`

Creates the initial state for a new match.

- `rosterOrder` contains every session member in join order, including spectators.
- `roles` maps each member ID to their assigned role. Use it to identify the actual players.
- Assign seats and initial turn order here. Store the member IDs and any other information needed for the rest of the match in the returned state.
- This method is called again for each rematch in the same session, using the current roster.
- `seed` is a server-generated random seed. Use it for randomized setup such as shuffling a deck:

```go
rng := rand.New(rand.NewSource(seed))
```

A game without randomness can ignore the seed. A game that uses randomness should produce a reproducible initial state from the same seed and roster.

The seed is included in the completed `MatchResult.random_seed`, allowing a match to be replayed using its seed and action history.

### `ActiveTurn(state GameState) []string`

Returns the member IDs currently permitted to submit actions.

- The server rejects actions from members not in this list with `ERROR_CODE_OUT_OF_TURN`, unless the action is explicitly allowed out of turn through `OutOfTurnActions`.
- Return an empty, non-nil slice when nobody may act.
- When exactly one member is returned, clients see that member as `StateUpdate.active_player_id`.

This method describes who may act, not necessarily every member who can receive information or participate in the session.

### `LegalActions(state GameState, memberID string) []ActionSpec`

Returns the actions a member may currently take. The server uses this method to answer `LegalActionsRequest`.

An `ActionSpec` contains:

- `Payload`: game-defined bytes the client can submit as `ActionRequest.encoded_action`.
- `Description`: an optional human-readable description.

The payload must be exactly the encoding expected by `Validate` and `Apply`.

- Return an empty slice for spectators and members who cannot currently act.
- Every action offered must pass `Validate` for the same state and member.
- Do not offer actions to members who are not permitted to take them, except for actions intentionally supported through `OutOfTurnActions`.

### `Validate(state GameState, action Action) error`

Determines whether a submitted action is legal in the current state. It must not modify the state.

A `game.Action` contains:

| Field | Meaning |
|---|---|
| `ID` | Client-assigned sequence number from the request. |
| `ActorID` | Authenticated member ID assigned by the server. |
| `Payload` | Game-defined bytes supplied as `encoded_action`. |

The ruleset defines the payload format. The server does not interpret it.

Return `nil` to accept an action. Return an error to reject it.

Use the game package's sentinel errors to distinguish malformed payloads from otherwise illegal actions:

- An error wrapping `game.ErrMalformedAction` becomes `ERROR_CODE_MALFORMED_MESSAGE`.
- Other validation errors, typically wrapping `game.ErrIllegalAction`, become `ERROR_CODE_ILLEGAL_ACTION`.

Wrap errors with useful context:

```go
return fmt.Errorf("%w: square 4 is occupied", game.ErrIllegalAction)
```

The resulting error text is included in `ErrorResponse.message`. Make it useful for diagnosing the rejected action.

A rejected action must not change the state and does not produce a state broadcast.

### `Apply(state GameState, action Action) GameState`

Returns the state resulting from a validated action.

- The server calls `Apply` only after `Validate` has accepted the same state and action.
- Do not perform validation again.
- Do not modify the supplied state. Return a new state.
- The server broadcasts the resulting state and then checks `Outcome`.

The server relies on the immutability contract to retain and distribute earlier state safely.

### `Outcome(state GameState) (MatchResult, bool)`

Determines whether the match has ended.

- Return `(nil, false)` while play continues.
- When the match ends, return a result and `true`.

The standard `game.Result` implementation supports winner IDs, scores, and a termination reason:

```go
return game.Result{
    WinnerIDs: []string{winner},
    Reason:    "THREE_IN_A_ROW",
}, true
```

For a draw, return no winners:

```go
return game.Result{
    WinnerIDs: nil,
    Reason:    "DRAW",
}, true
```

A game may implement the `game.MatchResult` interface itself when it needs a more specialized result.

The server sends the result to clients as `MatchResult`, including winner IDs, draw status, and `termination_reason`. `Result.Scores` is not currently sent to clients.

After a match ends, the session returns to `SESSION_STATUS_WAITING` and every remaining member's ready flag is cleared. A rematch begins only after `ReadyToStart` reports that the roster is ready again.

For a series such as best-of-three, keep the series state inside one match and report an outcome only when the series is decided.

### `ViewFor(state GameState, memberID string) []byte`

Encodes the portion of the game state visible to a particular member. The bytes become `StateUpdate.encoded_view`.

- The server calls this for each member when broadcasting an in-progress match update.
- While the session is waiting, `encoded_view` is empty.
- Games without hidden information can return the same bytes to every member.
- Games with hidden information must return only the information that the recipient is permitted to see.

The encoding is entirely game-defined. Choose a format clients can decode easily, document it precisely in the game's README, and keep it stable.

Never expose private information in a shared view merely because the client is expected to hide it.

## Optional interfaces

A ruleset can implement additional interfaces to support behavior beyond the required `Game` methods. The server detects these interfaces automatically.

### `OutOfTurnActions`

```go
type OutOfTurnActions interface {
    AllowsOutOfTurn(state GameState, action Action) bool
}
```

Use this interface when certain actions may be submitted by members who are not currently in `ActiveTurn`.

For example, resignation may be available to either player at any time.

When `AllowsOutOfTurn` returns `true`, the server skips its turn check for that action. It still calls `Validate`, so the ruleset remains responsible for deciding whether the action is legal and who may perform it.

### `Annotator`

```go
type Annotator interface {
    Annotations(state GameState, memberID string) map[string]string
}
```

Use this interface to expose small facts about a state through `StateUpdate.annotations`, without requiring clients to decode the entire game view.

Examples include:

```text
moves = "5"
winning_line = "0,4,8"
```

Annotations must depend only on the supplied state and member ID. Document every key and its possible values in the game's README. Clients should ignore keys they do not recognize.

### `OwnerRoleAssigner`

```go
type OwnerRoleAssigner interface {
    OwnerRole() Role
}
```

Use this interface when the session owner must receive a particular role, such as the dealer in Go Fish.

- The first member to join receives the designated owner role.
- The role must be included in `Roles()`.
- If the owner leaves, the new owner receives the role when it becomes available.
- If the owner leaves during a match, the role moves when the match ends.

Without this interface, roles are assigned according to the order in `Roles()`.

### `LeaveHandler`

```go
type LeaveHandler interface {
    OnMemberLeave(state GameState, memberID string) GameState
}
```

Use this interface when the game needs to decide what happens when a member leaves during a match or fails to reconnect before the grace period expires.

Return the new state with that member removed. For example, a card game might return the departing player's cards to the deck.

The server checks `Outcome` after the leave handler returns:

- If the new state is terminal, the match ends.
- Otherwise, play continues without the departing member.

The resulting match uses `MATCH_END_REASON_FORFEIT` for an intentional leave or `MATCH_END_REASON_DISCONNECT` when the reconnect grace period expires.

Without `LeaveHandler`, a spectator leaving does not affect the match. Any other member leaving ends it, with every remaining non-spectator declared a winner.

## Match lifecycle

The server invokes ruleset methods as part of this general lifecycle:

1. Members join the session and receive roles from `Roles()`.
2. Members mark themselves ready with `SetReadyRequest`.
3. `ReadyToStart` evaluates the roster and readiness flags.
4. When the game can start, the server calls `NewStateWithSeed` with the current roster, roles, and match seed.
5. The server broadcasts the initial in-progress state using `ViewFor` and, if implemented, `Annotations`.
6. A member submits an `ActionRequest`.
7. The server checks membership and turn eligibility, including `AllowsOutOfTurn` where applicable.
8. The server calls `Validate`. If validation succeeds, it calls `Apply`.
9. The server broadcasts the updated state and checks `Outcome`.
10. When the match ends, members receive `MatchResult`; the session returns to waiting and readiness is cleared.

### Membership during a match

- Members cannot join a session after its match has started.
- A disconnected member retains their seat during the reconnect grace period, which defaults to 15 seconds.
- The game is not notified immediately when a member disconnects.
- If the member leaves or fails to reconnect in time, `LeaveHandler` determines the resulting game state when implemented.
- Without `LeaveHandler`, a spectator leaving is ignored and another member leaving ends the match.

## Implementation guidance

A typical ruleset development process is:

1. Read `server/game/game.go` and the related types in `server/game/`.
2. Study an existing ruleset, such as Chess or Tic-Tac-Toe.
3. Create a package under `server/rulesets/<game-name>/`.
4. Define the game's state and action types.
5. Implement all nine required `game.Game` methods.
6. Add optional interfaces only where the game needs them.
7. Ensure actions are validated and applied without mutating prior states.
8. Ensure `ViewFor` respects hidden-information rules.
9. Add tests for rules, edge cases, and complete match outcomes.
10. Register the ruleset with the server's game registry.

Keep game-specific behavior in the ruleset package. Avoid importing or depending on `server/internal/` packages. Registration should be the only server executable change needed to make a new ruleset available.

## Testing checklist

Run the server's Go tests from the `server/` directory:

```bash
go test ./...
```

For race detection:

```bash
go test -race ./...
```

At minimum, write ruleset tests covering the following areas.

### Initial state and roles

- [ ] `Roles()` defines sensible role limits and ordering.
- [ ] Members receive the expected roles in join order.
- [ ] `NewStateWithSeed` assigns seats and turn order correctly.
- [ ] Spectators are handled correctly.
- [ ] Minimum participant requirements are enforced by `ReadyToStart`.
- [ ] Randomized setup is reproducible for a given seed.

### Actions and validation

- [ ] Every action offered by `LegalActions` passes `Validate`.
- [ ] Members who cannot act receive no inappropriate legal actions.
- [ ] Valid actions produce the expected state transitions.
- [ ] Illegal actions are rejected.
- [ ] Malformed payloads are rejected with the appropriate error.
- [ ] Out-of-turn actions are rejected unless explicitly supported.
- [ ] Invalid actors and unknown member IDs are handled safely.
- [ ] Rejected actions leave the state unchanged.

### State correctness

- [ ] `Validate` does not modify its input.
- [ ] `Apply` does not modify its input, including through pointers, slices, or maps.
- [ ] `Apply` is deterministic for the same state and action.
- [ ] State invariants hold after every accepted action.
- [ ] `ActiveTurn` returns a non-nil slice.
- [ ] `ActiveTurn` is empty when the match has ended.

### Match completion

- [ ] Every possible win condition is tested.
- [ ] Draw conditions are tested.
- [ ] Forfeit and disconnect behavior is tested where applicable.
- [ ] `Outcome` reports the correct winners and termination reason.
- [ ] A completed match cannot continue accepting ordinary actions.
- [ ] Readiness is cleared before a rematch.
- [ ] A rematch initializes a fresh state correctly.

### Views and optional interfaces

- [ ] `ViewFor` returns the correct view for each member.
- [ ] Hidden information is never disclosed to unauthorized members.
- [ ] `Annotations` returns the documented keys and values.
- [ ] `AllowsOutOfTurn` permits only the intended actions.
- [ ] `OwnerRole` assigns the correct role to the session owner.
- [ ] `OnMemberLeave` removes the departing member and preserves valid state.

### Integration testing

Where feasible, add an integration test that exercises a complete match through the server protocol.

Also test with real clients. Once the ruleset is registered, run the server and connect multiple clients—for example, two instances of `leanclient` from `server/cmd/leanclient`—and play a complete match.

Verify that clients receive consistent session updates, the match result, and the return to the waiting state.

## Document your game

The ruleset README is the primary reference for client developers implementing support for your game. It should describe the externally observable behavior, not just the internal Go implementation.

Include:

- [ ] **Game ID:** The exact `game_id` clients must provide in `JoinSessionRequest`.
- [ ] **Rules and setup:** How the game is played, how a match begins, and how it ends.
- [ ] **Roles and player counts:** Every role, its capacity, the minimum required participants, and the start condition.
- [ ] **Action encoding:** The exact `encoded_action` format, including field meanings, valid values, and examples.
- [ ] **View encoding:** The exact `encoded_view` format, including examples and any recipient-specific differences.
- [ ] **Annotations:** Every annotation key, its meaning, and its possible values.
- [ ] **Legal actions:** How clients should interpret the actions returned by `LegalActionsRequest`.
- [ ] **Turn behavior:** How turn order works and whether any actions are permitted out of turn.
- [ ] **Termination reasons:** Every `termination_reason` the game can produce and the condition for each.
- [ ] **Errors:** The malformed and illegal actions a player can trigger and the corresponding error behavior.
- [ ] **Special behavior:** Any owner role, leave handling, hidden information, or other game-specific rules.
- [ ] **Examples:** Representative requests, action payloads, state views, and match results.

A client developer should be able to implement the game from its README and the shared protocol documentation without needing to inspect the ruleset's internal source code.

## Related documentation

- [Protocol](../protocol/wire-protocol.md)
- [Client Development](../clients/development.md)
- [Message Framing](../protocol/framing.md)
- [WebSocket Transport](../protocol/websocket.md)
- [Server Operators](../server/operations.md)
