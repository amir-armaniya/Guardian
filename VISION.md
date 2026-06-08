# Guardian: Vision and Philosophy

## The Problem

As AI systems evolve from language models to autonomous agents, they increasingly need deep access to our operating systems — installing packages, managing files, modifying configurations, and running arbitrary code. The conventional security approach is sandboxing: Docker containers, VMs, and capability restrictions. But sandboxes fundamentally limit what an AI can do for the user.

If we want an AI agent to genuinely manage a host system — fix bugs, install dependencies, deploy services — it needs root-level access. But uncontrolled root access means a single hallucinated `rm -rf /` or misconfigured command can destroy the system.

## The Paradigm Shift

Guardian proposes a different approach: **Automated Reversibility**.

Instead of asking *"What should we prevent?"*, Guardian asks *"What can we undo?"*

When an AI agent is about to perform a risky operation — modifying system files, creating new services, installing packages — Guardian transparently snapshots the entire filesystem. The AI proceeds with full agency. If something goes wrong, the human operator (or a secondary supervisor AI) restores the snapshot in seconds.

This shifts the security model from:
- **Preventive restriction** → **Automated reversibility**
- **Predicting failures** → **Recovering from failures**
- **Limiting capability** → **Enabling safe capability**

## Core Principles

### 1. Maximum AI Agency
Guardian does not restrict what the AI can do. It monitors intent, not capability. The AI operates with full root access and system visibility.

### 2. Zero Human Anxiety
Every risky operation is preceded by a sub-second filesystem snapshot. The operator never worries about irrecoverable damage.

### 3. Transparency
Guardian is visible to the AI. It says: *"Go ahead, but I am snapshotting the filesystem first."* This is not a hidden restriction — it is a transparent safety mechanism.

### 4. Instant Recovery
When something breaks, `guardian restore` reverts the entire filesystem to the last known-good state. No manual debugging, no reinstallation, no lost work.

## Architecture Summary

```
AI Agent HTTP Request
        |
  +-----v-----+
  |   Proxy    |  Risk evaluation + request forwarding
  +-----+-----+
        |
  +-----v-----+
  | Risk Engine|  Rule-based decision: allow, block, or snapshot
  +-----+-----+
        |
  +-----v-----+
  |  Snapshot  |  Btrfs read-only snapshot creation
  +-----+-----+
        |
  +-----v-----+
  |  Target    |  Original destination (API, service, etc.)
  +-----------+
```

## Current Status

Guardian is an experimental proof of concept implementing this architecture for Btrfs-based Linux systems. It demonstrates that automated reversibility is technically feasible and practically useful.

## Future Directions

### Near-term
- Configurable risk rules via YAML configuration
- Snapshot retention and automatic cleanup
- Structured logging and observability

### Medium-term
- Integration with external AI risk evaluators (specialized LLMs judging command risk)
- Cross-filesystem support (ZFS, LVM, dm-snap)
- Plugin system for custom risk rules

### Long-term
- Kernel-level snapshot triggers (eBPF-based)
- Multi-agent coordination with shared snapshots
- Cross-machine snapshot federation
- GUI dashboard for snapshot management and risk visualization
