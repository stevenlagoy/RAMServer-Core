# Operating a RAMServer Instance

This guide is for developers and operators who deploy, configure, and maintain a RAMServer-Core instance using infrastructure they control. It covers local operation, hosted deployment, configuration, security, persistence, and operator responsibilities.

## Deployment responsibility

An independently operated RAMServer instance is managed by its operator. The operator is responsible for its code, configuration, infrastructure, access controls, costs, monitoring, backups, updates, and conduct.

A deployment based on RAMServer-Core is not operated by the upstream maintainers unless they explicitly state otherwise. Do not present an independently operated server as an official RAMServer service or imply that the project maintainers endorse or supervise its users.

The official hosted service is available at:

| Service | Address |
|---|---|
| HTTPS service | `https://ramserver-core.cloud.run/` |
| WebSocket endpoint | `wss://ramserver-core.cloud.run/connect` |
| Health endpoint | `GET /` |
| Administration API | `/admin/v1/*` |

The hosted service's configuration and availability are managed separately from independent deployments.

## Recommended deployment workflow

1. Fork the official repository.
2. Clone your fork and establish a deployment branch or release tag for your changes.
3. Review the configuration, network exposure, origin policy, persistence backend, and secrets handling.
4. Build and test the server locally.
5. Deploy the image or executable to infrastructure that you control.
6. Configure monitoring, backups, updates, and incident response.
7. Publish your operator contact information, privacy notice, and service terms to users.

Keep the upstream remote so you can review and selectively incorporate upstream changes. Review release notes, configuration changes, and migration requirements before updating a deployed instance.

## Running the server

### Docker Compose

From the repository root:

```sh
docker compose up --build
```

The development Compose configuration exposes the server on port `8080`. Stop the running service with `Ctrl+C`; remove the containers with:

```sh
docker compose down
```

Persistent data is stored in the configured Docker volume. Avoid removing volumes when stopping or upgrading a deployment unless you intend to delete their contents.

### Native execution

With Go 1.24 or later and generated Protocol Buffer code available:

```sh
buf generate
cd server
go run ./cmd/ramserver
```

The native server reads its runtime settings from environment variables. For local operation, the default listener is `127.0.0.1:8080`.

### Connecting a client

The server's primary client transport is WebSocket.

Local development:

```text
ws://127.0.0.1:8080/connect
```

Hosted deployment:

```text
wss://ramserver-core.cloud.run/connect
```

Browser clients should use secure WebSocket (`wss://`) when connecting to a publicly hosted HTTPS service. Non-browser clients can connect without an `Origin` header.

See [WebSocket Transport](../protocol/websocket.md), [Wire Protocol](../protocol/wire-protocol.md), and [Client Development](../clients/development.md) for connection and protocol details.

## Configuration

Server configuration is centralized in `server/config/`. Environment variables are parsed into typed subsystem settings and validated during startup. Use the configuration inspection option to review effective settings; secret values are redacted from its output.

Important configuration areas include:

| Area | Environment variables |
|---|---|
| Listener | `RAMSERVER_ADDR`, `PORT` |
| Deployment mode | `RAMSERVER_DEPLOYMENT_MODE` |
| Persistence | `RAMSERVER_PERSISTENCE_BACKEND` |
| Firestore project | `FIRESTORE_PROJECT_ID`, `GOOGLE_CLOUD_PROJECT` |
| SQLite storage | `RAMSERVER_DB_PATH`, `RAMSERVER_PENDING_DIR` |
| Optional test ruleset | `RAMSERVER_STUB_GAME` |
| Administration | `RAMSERVER_ADMIN_*` |
| Browser origin policy | `RAMSERVER_ALLOWED_ORIGINS` |

Local operation uses SQLite. Hosted operation uses Firestore. Configure the appropriate backend explicitly for the deployment environment.

For the full variable reference, defaults, validation rules, and examples, see [Configuration](configuration.md).

### WebSocket origin policy

The server applies an origin policy to browser WebSocket connections. This policy helps prevent unauthorized browser contexts from initiating connections using a user's browser environment.

The policy has the following behavior:

- Connections without an `Origin` header are accepted. This supports native applications and other non-browser clients.
- Requests from the same host are accepted.
- `localhost`, `127.0.0.1`, and `[::1]` are accepted across ports for local development.
- Additional browser origins can be configured through `RAMSERVER_ALLOWED_ORIGINS`.
- The allowlist supports explicit origins, wildcard subdomains, and `*`.

The default policy is restrictive. Hosted deployments can configure a broader policy when the service is intentionally available to browser clients from arbitrary origins.

An origin allowlist is not authentication. It does not establish a user's identity or authorize game actions. Continue to enforce protocol authentication and server-side action validation.

If the server's authentication model ever begins relying on ambient browser credentials, cookies, or other automatically attached credentials, reassess the origin policy and its protections against cross-site request attacks.

Clients should manage reconnect tokens in application-controlled storage and send them explicitly in protocol authentication messages. Do not rely on cookies to carry reconnect credentials.

## Persistence and recovery

The server supports two persistence backends:

| Backend | Intended environment | Storage |
|---|---|---|
| SQLite | Local development and self-hosted deployments | Local database file and pending recovery directory |
| Firestore | Hosted deployments | Google Cloud Firestore |

SQLite stores completed match records locally and uses pending recovery files to support recovery after interrupted writes. Firestore stores completed match records remotely and uses transactional writes.

Firestore persistence does not make active sessions shared across server instances. Session and live match coordination remain process-local. Keep a deployment to a single server instance unless its session state is managed through a shared coordination system.

Operators should:

- Ensure database and recovery paths are writable.
- Use durable storage for SQLite files and pending recovery records.
- Back up SQLite data using a consistent backup strategy; prefer SQLite's backup API for online backups.
- Monitor Firestore write failures, quota usage, and service logs.
- Define retention and deletion policies for stored match data.
- Test recovery procedures before relying on them in production.

Pending recovery files are not backups. Do not delete them until their recovery has been confirmed.

See [Persistence](persistence.md) for storage layouts, transactional behavior, recovery details, and backend-specific limitations.

## Production deployment checklist

Before exposing an instance to the public internet, review each of the following areas.

### Network and transport

- Use HTTPS and secure WebSocket connections for public traffic.
- Terminate TLS at a trusted load balancer, reverse proxy, or hosting platform.
- Restrict network ingress to the ports and services the deployment requires.
- Keep administrative endpoints separate from public player access where the deployment supports it.
- Configure browser origins deliberately rather than allowing arbitrary origins by default.

### Authentication and authorization

- Understand the identity and authentication assumptions of the current protocol.
- Keep administrative authentication separate from player authentication.
- Store secrets outside source control and container images.
- Rotate exposed credentials promptly.
- Ensure rulesets validate actions against authoritative server state.

### Availability and resource management

- Configure connection and resource limits appropriate to the expected workload.
- Monitor connection counts, session counts, memory use, CPU use, and request failures.
- Account for the process-local nature of active sessions when choosing instance counts.
- Test shutdown behavior and client reconnection.
- Establish an incident response procedure for abuse, outages, and data loss.

### Data and privacy

- Protect database files, recovery records, and logs.
- Define what player information is collected and how long it is retained.
- Publish an appropriate privacy notice and service terms.
- Restrict access to operational logs and stored match records.
- Test backup restoration and recovery rather than assuming that backups are usable.

### Maintenance

- Keep Go dependencies and container base images updated.
- Review upstream security advisories and release notes.
- Rebuild and redeploy after security updates.
- Monitor deployment health and persistence errors.
- Document the deployment configuration and recovery procedures for other maintainers.

See [Security](../security/implementation.md), [Persistence](persistence.md), and [Administrative Tools](administration.md) for additional operational details.

## Operator responsibility

The independent operator is responsible for:

- The legality and appropriateness of games and content hosted on the instance.
- User accounts, player conduct, moderation, and dispute handling.
- Compliance with applicable laws and regulations.
- Data collection, privacy notices, retention, and deletion.
- Infrastructure security, availability, and operating costs.
- Responding to abuse reports and security incidents.
- Communicating service interruptions, policy changes, and material incidents to users.

The RAMServer maintainers do not control independent deployments and cannot guarantee their availability, security, behavior, or compliance. Users of an independent instance should contact that instance's operator rather than assume the upstream project can intervene.

## Attribution and branding

When publishing or redistributing a fork or derivative work, distinguish the upstream project from your own service and preserve the required notices.

### Must retain

- Existing copyright notices and license notices required by the applicable license.
- Required third-party notices and attributions.
- Attribution identifying RAMServer-Core as the upstream project.
- Applicable notices accompanying redistributed project assets.

### May do

- Use your own product name, domain, visual identity, and deployment branding.
- Modify the software and documentation in accordance with the applicable license.
- Describe your deployment as being built using or based on RAMServer-Core.
- Provide your own support channels, service terms, and operator documentation.

### Must not do

- Claim that an independent deployment is operated, maintained, or officially endorsed by the RAMServer maintainers.
- Present your service as the official hosted RAMServer service.
- Remove required copyright, license, or third-party notices.
- Use project names or logos in a way that misleads users about the operator or origin of a service.
- Imply that upstream maintainers provide support or assume responsibility for an independent deployment.

Suggested attribution:

> Built using RAMServer-Core, an open-source reusable authoritative multiplayer server core: https://github.com/stevenlagoy/ramserver-core

This attribution does not replace license-required notices. Permission to use the source code under its license does not necessarily grant unrestricted rights to use project names, logos, or other branding assets.

See [Branding](../assets/branding/index.md) for asset-specific guidance.

## License and legal notices

RAMServer-Core is distributed under the Apache License 2.0. Redistributors should include the applicable license and notice files with their distributions.

Third-party dependencies and redistributed assets may carry additional attribution or usage requirements. Review [LICENSE](https://github.com/stevenlagoy/RAMServer-Core/blob/main/LICENSE) and [NOTICE](https://github.com/stevenlagoy/RAMServer-Core/blob/main/NOTICE) before publishing a distribution.

This guide describes project operating and attribution expectations; it is not legal advice or a separate license grant.
