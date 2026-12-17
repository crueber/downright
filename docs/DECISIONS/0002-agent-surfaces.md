# ADR 0002: Agent & Automation Surfaces (CLI Over `internal/ops`; OIDC & MCP N/A)

- **Status:** Accepted
- **Date:** 2026-12-16
- **Deciders:** Christopher Rueber (`crueber`)

## Context

The repository baseline expects projects with remote users, multi-tenant data, or accounts to provide OIDC authentication, an HTTP API, an MCP server, and a CLI over a single operation layer. Downright is a strictly offline, single-user local desktop Markdown viewer and editor.

## Decision

1. **CLI (`downright`) Over `internal/ops`:**
   - Downright exposes a local CLI (`downright <file.md>`, `downright render`, `downright check`, `downright export`, `downright version`) wired directly to `internal/ops`.
   - Supports `--json` structured output, `stderr` diagnostics, and standard exit codes (`0` success, `1` failure, `2` usage).
   - `make cli` builds and verifies the CLI surface.
2. **OIDC & Accounts — Intentionally N/A:**
   - Downright has no user accounts, login flow, remote sync, or credential storage. Adding OIDC or local accounts would contradict the offline, single-user product boundary (outbound egress is limited to the default-on, user-disableable signed GitHub update check and opt-in remote images, with no inbound network surface).
3. **HTTP API & MCP Server — Intentionally N/A:**
   - Downright operates directly on plain `.md` files on the user's local filesystem (`os.Open` / atomic save) rather than a proprietary database or hosted service. Local AI agents already read and edit `.md` files directly via standard filesystem tools and can invoke `downright check` / `downright render --json` via the CLI without running a resident daemon or MCP server.
   - Consequently, `make api` and `make mcp` are omitted and recorded here per baseline §6 and §15.

## Consequences

- **Positive:** Zero listening network ports, zero background daemon attack surface, zero authentication complexity, and complete parity between desktop UI operations and CLI commands via `internal/ops`.
- **Reversibility:** If a future phase introduces an opt-in workspace/library service, a dedicated ADR will revisit HTTP API and MCP exposure over `internal/ops`.
