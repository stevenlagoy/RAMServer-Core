# Security

## Security model

RAMServer-Core is designed around server-authoritative game state. The server binds actions to the identity associated with a connection and validates actions against the current match state. Clients must not be trusted to supply authoritative identity, turn state, or game state.

This architecture reduces certain forms of client-side cheating, but it does not make every deployment or game implementation secure by default. Rulesets, client authentication, transport configuration, and operational controls all affect the security of a deployment.

## Transport and browser Origin policy

The primary player transport is WebSocket over HTTP(S). Public deployments should use HTTPS/WSS so transport traffic is encrypted in transit. Raw TCP deployments require a separately secured network path; plain TCP does not provide encryption.

The WebSocket server applies an Origin policy to browser connections:

- Requests without an `Origin` header are accepted. This supports non-browser clients, which do not normally send the header.
- Requests whose origin matches the request host are accepted.
- Localhost and loopback origins are accepted for development, including different ports.
- Additional origins can be configured through `RAMSERVER_ALLOWED_ORIGINS`.
- The allowlist supports explicit origins, wildcard subdomains, and `*` for unrestricted origin matching.

Use the narrowest allowlist appropriate for the deployment. A wildcard policy allows browser pages from any origin to initiate a WebSocket connection to the service. Restrict production deployments to the intended browser origins whenever possible.

Origin checking is a browser security control, not authentication. Non-browser clients can omit or forge the header, so the server must continue to authenticate clients and authorize every operation independently.

### No ambient browser credentials

The Origin policy assumes that player authentication does not rely on ambient browser credentials. Do not add cookie-based authentication, automatically attached session credentials, or another browser credential that is sent with cross-origin WebSocket requests without revisiting the Origin policy and the associated cross-site request risks.

Reconnect credentials are supplied explicitly in the protocol's authentication request. Clients should protect those credentials in their own storage and must not put them in URLs, logs, or cookies.

See [WebSocket Transport](../protocol/websocket.md) for the connection flow and [Configuration](../server/configuration.md) for the Origin allowlist setting.

## Authentication and authorization

The server associates actions with the authenticated connection identity and validates membership, role, turn ownership, and game-specific legality before applying them.

The administration API is separate from the player protocol and requires a bearer token on every request. Administrator tokens are stored as hashes by the server. Keep personal tokens and the maintained token-hash file outside the repository, and rotate exposed credentials.

Do not treat a valid connection or an allowed Origin as proof that a client is authorized to perform an operation. Authorization must be enforced by the server for each request.

See [Administration Tools](../server/administration.md) for administrator token management and API usage.

## Configuration and deployment

Security depends on the exact release, configuration, network path, and enabled rulesets. Operators should:

- Use HTTPS/WSS for public WebSocket access.
- Restrict `RAMSERVER_ALLOWED_ORIGINS` to trusted browser origins when possible.
- Keep administrator endpoints private or protected by bearer authentication and network controls.
- Store secrets outside source control and use the deployment platform's secret manager.
- Keep persistence locations durable and appropriately permissioned.
- Review logs to ensure credentials and sensitive user data are not exposed.
- Keep dependencies and deployed releases up to date.
- Avoid exposing optional administrative listeners to public network interfaces.

See [Configuration](../server/configuration.md), [Server Operators](../server/operations.md), [Persistence](../server/persistence.md), and [Administration Tools](../server/administration.md) for operational details.

## Reporting a vulnerability

Do not publish exploit details in a public issue before maintainers have had a reasonable opportunity to investigate.

Until a private security contact is published, use the repository's current GitHub security advisory reporting feature if enabled. If it is unavailable, contact a repository maintainer through a verified project-controlled channel. Do not include credentials or personal data in a report.

A useful report includes:

- Affected release, commit, and deployment configuration.
- Impact and realistic attack prerequisites.
- Reproduction steps or a minimal proof of concept.
- Relevant logs with secrets and personal data removed.
- Suggested mitigation, if known.

## Independent deployments

Operators of forks and independent instances are responsible for their own security response, updates, user communications, and infrastructure. Reporting a vulnerability to the upstream project does not automatically notify or remediate every fork or deployment.
