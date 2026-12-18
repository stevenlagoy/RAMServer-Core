# Contributing a Game Ruleset

This document defines how to propose a game ruleset for inclusion in the official RAMServer-Core repository and how maintainers evaluate that contribution.

Developers may implement and maintain rulesets in their own forks without upstream approval. Contributions to the official repository are subject to the review and scope requirements below.

For the ruleset's technical requirements—including the `game.Game` interface, optional interfaces, implementation guidance, testing, and game-specific documentation—see [Game Development](GAME-DEVELOPMENT.md). This document covers the contribution process, not the implementation contract.

## Contribution scope

A new ruleset should be a self-contained package in its own directory:

```text
server/rulesets/<game-name>/
```

A ruleset contribution should be limited to the new game and the changes strictly necessary to make it available through the existing registration mechanism.

A ruleset-only pull request must not modify:

- `server/internal/` implementation code;
- Transport, wire framing, or protocol definitions;
- Session or match orchestration;
- Persistence implementation or schema;
- Unrelated existing rulesets.

A ruleset must use the public `game.Game` interface and the supported registration mechanism. It must not introduce game-specific dependencies into the server core.

If a game genuinely requires a change to the public game API, protocol, or core server behavior, propose that change separately. Open an issue describing the requirement and its broader implications before submitting a core change. Do not bundle a core redesign into a ruleset contribution.

## Before submitting

Open or identify an issue describing the proposed game and its intended scope. Check existing rulesets and open proposals to avoid duplicating work.

Before opening a pull request, consult [Game Development](GAME-DEVELOPMENT.md) and ensure the ruleset satisfies its implementation, testing, and documentation requirements.

The pull request should:

- Identify the game and its intended `game_id`.
- Explain the scope of the contribution.
- Link the relevant issue or proposal.
- Summarize the implementation and registration changes.
- Describe the tests performed and their results.
- Identify any required changes outside the new ruleset directory and explain why they are necessary.

Keep the pull request focused. Unrelated cleanup, refactoring, and core changes should be submitted separately.

## Maintainer review

Maintainers evaluate ruleset contributions for:

1. **Scope:** The contribution is isolated to the new game and necessary registration or listing changes.
2. **Architecture:** The ruleset uses the public game API without depending on internal server packages.
3. **Correctness:** The implementation follows the contract in [Game Development](GAME-DEVELOPMENT.md).
4. **Security and authority:** The server remains authoritative over member identity, action validation, and state distribution. Participant-specific views do not disclose hidden information.
5. **Quality:** The implementation is maintainable, deterministic where required, and adequately tested.
6. **Documentation:** Client developers can understand and implement the game using its README and the shared protocol documentation.
7. **Compatibility and suitability:** The contribution fits the project's current architecture, release, and operational constraints.

Maintainers may request revisions, require a separate core feature proposal, defer the contribution, or decline it. Opening a pull request does not imply approval.

## Repository acceptance and hosted-server inclusion

Acceptance into the source repository and availability on a project-hosted server are separate decisions.

A merged ruleset becomes part of the repository, but it is not automatically enabled in every deployment. Maintainers decide whether and when to register and deploy it to the project-hosted server based on release scope, operational considerations, and project priorities.

A merge does not guarantee a deployment date, ongoing hosting, or continuing support for the game.

## Related documentation

- [Game Development](GAME-DEVELOPMENT.md) — ruleset interface, implementation, testing, and documentation requirements.
- [Contributing](https://github.com/stevenlagoy/RAMServer-Core/blob/main/CONTRIBUTING.md) — general repository contribution workflow.
- [Protocol](PROTOCOL.md) — shared client-server protocol.
