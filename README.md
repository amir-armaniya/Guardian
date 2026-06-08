# Guardian

> Automated filesystem snapshots as a safety net for AI agents operating on your system.

Guardian is a risk-aware reverse proxy that intercepts HTTP traffic from AI agents, evaluates risk levels, and automatically creates Btrfs filesystem snapshots before risky operations. If the AI breaks something, roll back instantly with `guardian restore`.

## How It Works

1. An AI agent sends an HTTP request through the Guardian proxy.
2. The risk engine evaluates the request against a set of rules (URL scheme, destination, HTTP method).
3. If the request matches a **deny** rule, Guardian blocks it and returns a 403 Forbidden.
4. If the request matches a **snapshot** rule (e.g., any non-GET/HEAD method), Guardian creates a read-only Btrfs snapshot of the root subvolume before forwarding.
5. The request is forwarded to its original target.
6. All snapshot metadata (ID, path, reason, timestamp) is persisted to a local JSON store.

## Architecture

```
AI Agent
  |
  v
[Proxy] --> [Risk Evaluator] --block--> 403 Forbidden
  |                |
  |         [Snapshot Engine]
  |                |
  |         [Store (JSON)]
  |
  v
Target Server
```

### Package Structure

```
guardian/
  cmd/guardian/
    main.go              CLI entry point with subcommands
  internal/
    config/config.go     Configuration with defaults
    proxy/proxy.go       Reverse proxy with risk evaluation hook
    risk/
      risk.go            Evaluator interface
      rules.go           Built-in risk rules and evaluation logic
    snapshot/
      snapshot.go        Engine interface and Snapshot struct
      btrfs.go           Btrfs snapshot implementation
    store/store.go       JSON file-based snapshot metadata store
    ui/ui.go             Terminal output helpers
    logging/logging.go   Structured logging setup
```

## Installation

### Prerequisites

- Linux with Btrfs root filesystem
- Root access (for proxy, restore, and cleanup operations)
- Go 1.22+

### Build from Source

```bash
git clone https://github.com/your-org/guardian.git
cd guardian
go build -o guardian ./cmd/guardian
sudo cp guardian /usr/local/bin/
```

### Quick Start

```bash
# Verify Btrfs root
sudo btrfs subvolume show /

# Create a manual snapshot
sudo guardian snapshot "before testing"

# Check status
guardian status

# Start the proxy
sudo guardian proxy
```

## Usage

### Commands

| Command | Description | Requires Root |
|---------|-------------|---------------|
| `guardian status` | Show the latest snapshot | No |
| `guardian timeline` | List all snapshots chronologically | No |
| `guardian snapshot [reason]` | Create a manual snapshot | No |
| `guardian restore <snapshot-id>` | Restore system to a snapshot (reboot required) | Yes |
| `guardian cleanup` | Delete snapshots older than retention period | Yes |
| `guardian proxy` | Start the risk-aware reverse proxy | Yes |

### Proxy Options

```
guardian proxy [flags]
  -listen    Listen address (default: 127.0.0.1:8080)
  -timeout   Request timeout (default: 30s)
```

### Health Check

The proxy exposes a `/healthz` endpoint that returns `ok` when the service is running.

## Risk Rules

Guardian ships with four built-in rules evaluated in order (first match wins):

| Rule | Action | Description |
|------|--------|-------------|
| `deny-file-unix-schemes` | Block | Blocks `file://` and `unix://` URL schemes |
| `deny-localhost` | Block | Blocks access to localhost, 127.0.0.1, ::1 |
| `deny-private-networks` | Block | Blocks RFC 1918 private IPs (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, fc00::/7) |
| `snapshot-on-write-methods` | Snapshot | Creates snapshot for any method other than GET or HEAD |

### Default Policy

If no rule matches, the request is **allowed** without a snapshot.

## Configuration

Guardian uses sensible defaults defined in `internal/config/config.go`:

| Field | Default | Description |
|-------|---------|-------------|
| `DBPath` | `/var/lib/guardian/guardian.db` | Path to the JSON metadata store |
| `SnapshotsDir` | `/.guardian/snapshots` | Directory where Btrfs snapshots are stored |
| `LogDir` | `/var/log/guardian` | Log directory |
| `LogPath` | `/var/log/guardian/guardian.log` | Log file path |
| `RetentionHours` | `72` | Snapshot age before cleanup |
| `ProxyListenAddr` | `127.0.0.1:8080` | Proxy listen address |
| `LogLevel` | `info` | Log level (debug, info, warn, error) |

All required directories are created automatically on startup.

## Project Structure

```
guardian/
  cmd/guardian/
    main.go                     CLI entry point, subcommand dispatch
  internal/
    config/config.go            Config struct, defaults, path creation
    proxy/proxy.go              HTTP reverse proxy with risk hook
    risk/
      risk.go                   Evaluator interface
      rules.go                  Built-in rules, rule evaluation logic
    snapshot/
      snapshot.go               Engine interface, Snapshot type
      btrfs.go                  Btrfs subvolume snapshot implementation
    store/store.go              JSON file-based snapshot record persistence
    ui/ui.go                    Terminal formatting helpers
    logging/logging.go          Structured JSON logger setup
  scripts/install.sh            Installation helper
  go.mod                        Go module (go 1.22)
  LICENSE                       Apache 2.0
```

## Security Considerations

- Proxy binds to `127.0.0.1:8080` by default (not exposed to network).
- Snapshot paths are validated to prevent path traversal outside the snapshots directory.
- Store files use restrictive permissions (0600) and are written atomically via temp file rename.
- Temp files use unique names to prevent symlink attacks.

## Status

This is an experimental proof of concept. It is not hardened for production use.

## License

Apache 2.0
