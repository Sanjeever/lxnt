# 0001 · Separate Linux semantics from execution

[简体中文](0001-execution-backend.zh-CN.md) · [Architecture](../architecture.md)

**Accepted for Phase 0.** Keep ELF loading, syscall semantics and guest resources independent of the mechanism that executes instructions. Evaluate CPU emulation first and measure same-architecture translation separately.

WSL 1 relies on kernel cooperation. The [prior work](../execution-backends.md) also shows a user-space route. We need Linux behavior tests before we can compare backends on Windows. A shared contract for registers, checked memory and stop reasons lets the same fixtures exercise each candidate.

This adds a boundary on a potentially hot path. Revisit it if a benchmark isolates meaningful cost or a second backend needs different semantics. The choice of emulator, redistribution model and production backend remains open.
