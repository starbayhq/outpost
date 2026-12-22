# Security policy

## Supported versions

Starbay Outpost is pre-release. There are no supported versions yet.

## Reporting a vulnerability

A private reporting channel will be published before the first release. Until then, keep exploit details out of public issues.

## Trust model

Outpost assumes a single trusted operator. Outpost administers the host. Daily development and agents run under the developer account, which Outpost never grants sudo. `apply` trusts only an executable and configuration that unprivileged users cannot change. Inspection stays read-only, and optional services are private by default.

See the [security and trust model](docs/security.md) for the project rules.
