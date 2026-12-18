# Proposed architecture

[简体中文](architecture.zh-CN.md) · [Home](../README.md)

The first program enters through a local ELF runner. Later, an OCI frontend will resolve an image, assemble the guest filesystem and pass the entry point, arguments, environment and working directory to the same runner.

```text
Local ELF or OCI process configuration
                  |
         Loader and initial stack
                  |
      Execution backend <----> Guest memory
                  |                  ^
           Syscall or fault          |
                  v                  |
       Linux ABI and task state -----+
                  |
    Descriptors, VFS, sockets and time
                  |
           Windows host services
```

## Ownership

| Component | Responsibility |
| --- | --- |
| Loader | Validate the ELF layout and build the initial guest address space and stack. |
| Execution backend | Run guest instructions, expose registers and checked memory access, and stop on a syscall, fault or execution limit. |
| Linux ABI | Decode registers, enforce Linux semantics, translate errors and decide whether the task resumes or exits. |
| Guest resources | Own descriptor lifetimes, task identities, mapping permissions and eventually filesystem and network views. |
| Windows adapter | Perform authorized host operations and return their actual results to the ABI layer. |

## A write from end to end

When the backend stops for `write(1, buf, n)`, the ABI layer looks up guest descriptor 1 and obtains readable bytes through the guest memory interface. The Windows adapter writes to the configured output stream. The ABI layer returns the number of bytes written or a Linux error. The backend resumes the guest at the next instruction.

## Guest processes

The runner executes one guest task at a time. On fork it copies the CPU state and mapped bytes, then runs the child until exit. The parent resumes with the child PID. The Linux layer retains the exit status until wait4. All tasks in one invocation draw from the same instruction budget. A child fault stops the run with a diagnostic.

Parent and child have separate descriptor tables. Entries refer to shared open files, including their offsets and pipe endpoints. Each invocation has its own in-memory root. Children can create files that the parent reads, while imported snapshots stay read-only. The [ABI reference](linux-abi.md) lists limits on forks, pipe capacity and file storage.

Before accepting third-party workloads, evaluate a restricted worker process with a separate supervisor. Measure any cross-process cost on the syscall path. See [security](security.md) and [execution backends](execution-backends.md).

## From runner to engine

The local CLI should call engine operations directly. A future Docker Engine API adapter will translate versioned requests into the same operations. The adapter can stay up while clients need it. An optional desktop client should reuse that interface.

The engine will resolve registry references, check image layers, prepare private writable storage and manage ports, mounts and task lifetimes. The runtime receives a process configuration and explicit resources. Keep image formats and HTTP details out of syscall handlers.

Evaluate existing OCI tooling and BuildKit against a reproducible Dockerfile build before committing to an integration. Record host requirements, licensing, output compatibility and idle cost. A build that needs a separate Linux worker must be identified as such.
