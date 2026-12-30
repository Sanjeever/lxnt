# Proposed architecture

[简体中文](architecture.zh-CN.md) · [Home](../README.md)

Local ELF programs and OCI images share a runner. The OCI frontend resolves an image, assembles the guest filesystem and passes the executable, argument vector and environment to the runner.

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

Guest threads share one interpreter execution loop. The runner switches runnable contexts at syscall boundaries or after a 4096-instruction slice. A repeated string instruction finishes before switching. Each context retains its own stack pointer, registers, TLS base and signal mask. The Linux layer tracks TIDs, shared memory, file descriptors and futex queues. No host thread runs guest instructions in parallel.

The runner executes one guest task at a time. On fork it copies the CPU state and private memory and shares anonymous MAP_SHARED pages. It prioritizes the youngest runnable process. A child waiting in epoll or wait4 can yield to its parent before exiting. When all processes block, the runner waits for an ingress notification, the nearest deadline or cancellation. The Linux layer retains each exit status until wait4. All tasks in one invocation draw from the same instruction budget. A child fault stops the run with a diagnostic.

Parent and child have separate descriptor tables. Entries refer to shared open files, including their offsets and pipe endpoints. Each invocation has its own in-memory root. Children can create files that the parent reads, while imported snapshots stay read-only. The [ABI reference](linux-abi.md) lists limits on forks, pipe capacity and file storage.

Before accepting third-party workloads, evaluate a restricted worker process with a separate supervisor. Measure any cross-process cost on the syscall path. See [security](security.md) and [execution backends](execution-backends.md).

## Local OCI images

The loader reads an immutable guest ELF directly from its existing snapshot, up to 56 MiB for the main program at startup or exec. The MySQL 8.0.46 server is 56,730,048 bytes and declares 61,525,349 bytes of loadable segments before page rounding. The combined mapped segment limit remains 64 MiB including the interpreter. Direct host ELF inputs and interpreters remain capped at 16 MiB each.

`lxnt run --digest sha256:<hash> <layout>` selects a direct manifest descriptor in a trusted [OCI layout](https://github.com/opencontainers/image-spec/blob/v1.1.1/image-layout.md). It verifies SHA-256 and size before using each blob, then checks each uncompressed layer against the config DiffID. Each JSON file is limited to 1 MiB. Up to 32 tar or gzip layers may total 32 MiB stored and 48 MiB expanded.

The frontend applies [whiteouts](https://github.com/opencontainers/image-spec/blob/v1.1.1/layer.md#whiteouts) before adding the current layer. Each run gets a private tree of up to 4096 entries and 48 MiB of read-only image data. Parent directories must exist in the merged tree. Hard links to earlier regular files in the same layer share data and a guest inode. Guest lookup follows up to 40 symbolic links and checks permissions using the guest UID and GID. Setgid directories pass their group to new files.

The Linux amd64 profile combines Entrypoint and Cmd and passes Env. Bare commands use the image's PATH. Relative paths start in WorkingDir, an existing searchable absolute guest directory that defaults to `/`. For an initial script with a short `#!` line, the guest interpreter receives its optional argument, script path and remaining command arguments. Static and self-relocating executables run directly. For dynamically linked PIEs and fixed-address executables the runner resolves PT_INTERP in the guest tree at startup and on `execve`. Nested indexes are unsupported.

`run --volume <dir>` persists up to 256 files and directories under one directory declared by the image. A new volume inherits any subdirectories there, including their ownership and modes. Images with files or links under the mount point are rejected. An existing archive hides the initial subdirectories. The runner resolves the working directory again after mounting. Without a declared volume it persists direct files in the guest root.

By default the declared mount point belongs to the starting guest user with mode 0700. With `--image-user` or in pull sessions, a new volume inherits the image directory's UID, GID and mode. The guest can update the volume root's ownership, mode and timestamps. Other directories stay temporary. An exclusive file handle protects each volume on Windows. Guest paths stay inside a ZIP archive and never become host paths. The runner restores owners, modes, explicit timestamps and bytes, charges them against the writable quota and rejects missing parent directories and name collisions.

The first root metadata update switches the archive comment from `lxnt-volume-v1` to `lxnt-volume-v2` followed by a newline and JSON metadata. The root uses its original mount point slot and consumes no child entry. The default private mount hides these settings and preserves them when saving children. LXNT reads both formats. Older builds cannot open v2 archives.

With a writable budget above 16 MiB, LXNT uses fast ZIP Deflate for files of at least 8 KiB to reduce repeated writes of table definitions and preallocated pages. Smaller files use Store. Both methods count the expanded file size against the budget. Each mounted volume allocates a compressor on first use and reuses its workspace across saves. Older builds that require Store cannot restore compressed entries.

During a Docker API run, each mounted volume can retain up to 8 MiB of compressed data from its last successful save. LXNT reuses whole entries when content, name, size and metadata match. An in-place write invalidates the affected 64 KiB blocks. The writer combines unchanged and freshly compressed blocks into one Deflate stream and recomputes the file checksum. Resizing or reloading invalidates all blocks of that file. Direct saves from external file slices always re-encode. The previous and next sets of compressed entries can coexist during a save. Each sync still flushes a complete replacement archive.

In a pull session, the pipe owner can place `--volume-entries <count>` after `--volume-root <dir>` and the optional volume count to set a limit of 1–5120 entries. Directory creation, file creation and archive save and restore use the same limit. The default archive limit is 17 MiB. In a pull session it follows the [writable file budget](security.md#local-docker-api) plus 1 MiB.

Guest exit or explicit [file or directory synchronization](linux-abi.md) commits pending changes across the volume. LXNT writes a new archive, flushes it with `File.Sync`, closes it and replaces the previous archive. If Windows denies access during replacement, LXNT holds the volume lock and retries the same rename after delays of 1, 2, 4, 8, 16, 32 and 64 ms. A persistent failure leaves the previous archive and its cache intact and returns EIO to a guest sync. Cancellation and runtime faults discard edits since the last commit. Power-loss recovery and concurrent sharing remain unverified.

## From runner to engine

For Docker API volumes, guest root can create entries at the mount root after handing ownership to a service account. Dropping guest UID 0 restores ordinary permission checks there.

For pulled images, an explicit `ShmSize` in 4096-byte multiples up to 128 MiB mounts a private, initially empty `/dev/shm` with mode 01777. It requires a guest `/dev` directory. Each file consumes its length rounded up to whole pages, including holes. The quota is independent of the ordinary writable file budget. Guest processes share the files until restart or removal. A shared mapping uses the file's pages directly. After unlink and close, the last mapped page keeps the file and its quota alive. The next allocation checks the guest page tables before reusing the node or space.

The local CLI calls the runner directly. The on-demand Docker API adapter translates API 1.47 requests into service operations. A Windows pipe session owns its verified images and one network. A preloaded image supports two independent runs with host-side discovery of loopback ports.

In pull sessions, a named network can connect three containers without host port publication. At startup each gets an `/etc/hosts` snapshot of container names and aliases. A network-local table matches guest IPv4 addresses and ports to listeners. Each stream direction buffers up to 64 KiB. A notification wakes the receiving interpreter for poll or epoll. No DNS server or host network adapter is involved.

`api --pipe --allow-pull` starts empty. It uses the [Docker Hub Registry API](https://docs.docker.com/reference/api/registry/latest/) for approved direct manifests and shares the local layout's config, layer and DiffID checks. Each image uses the configured guest identity and becomes visible in memory after verification and process preparation. The session releases all images at exit.

After a pull, `docker tag <name>@sha256:<digest> <name>` assigns the local `latest` tag in the same official repository. A destination such as `mysql:8.0` sets a numeric version tag independently of `latest`. Numeric tags contain one or more dot-separated decimal numbers and are limited to 128 characters. The pipe accepts up to twice as many distinct tags as authorized manifests. Name lookup resolves to the tagged image for inspection and creation. Retagging changes future lookups. Existing containers keep their original image. The mapping lasts for the pipe session.

In a pull session, `restart: always` restarts a guest after any guest exit code. It requires closed stdin and manual removal. Each restart creates a new process tree and address space while retaining the container's files, mounts, logs and remaining instruction and log budgets. The [Docker backoff](https://github.com/moby/moby/blob/v28.0.4/restartmanager/restartmanager.go) starts at 100 ms, doubles up to one minute and resets after ten seconds of running. An explicit stop cancels the delay. Runtime faults and exhausted budgets terminate execution. A client waiting for the next exit receives that exit's status even if another process starts before it reads the response.

For a running container with this policy and image stop signal SIGINT, `POST /containers/{id}/restart` sends SIGINT to guest PID 1 and waits up to ten seconds for the next process to start. This path skips automatic backoff and retains the automatic restart count. Startup is acknowledged after preparing the image, mounts and network. The client must still check application readiness. A timeout ends the wait without retracting the signal. Custom timeout and signal options are unsupported.

Hub pulls retain setuid and setgid regular files as read-only data. LXNT preserves their mode and ownership but excludes them and their hard links from executable lookup, including interpreters, `execve` and executable file mappings. Mounts cannot replace them. Local OCI layouts still reject these files at import.

For a verified Hub shared object without execute bits, LXNT can import the code pages separately for read-only executable mappings. The object must be a little-endian x86-64 ET_DYN with a dynamic segment and a single readable executable load segment. An object with PT_INTERP must also declare a SONAME and have no DF_1_PIE flag. Writable segments cannot overlap those pages. This permission does not extend to set-ID files, bind mounts, guest-created files or direct execution.

The puller verifies each stored blob, then streams decompression into a private tree while hashing the full layer, including tar padding. On Hub pulls, character devices and FIFOs directly under `/dev` mask lower entries. They cannot be hard link targets and are absent from the runtime tree. The runner supplies guest [`/dev/null` and `/dev/urandom`](linux-abi.md). No host device is opened.

The [WordPress and MySQL comparison](../test/reference/wordpress-mysql.sh) needs 282,223,457 stored bytes and 830,813,696 expanded bytes for WordPress. MySQL uses 233,581,538 stored bytes, 817,846,272 expanded bytes and 25,660 tar entries. The pipe owner can pass `--large-images` before `--volume-root` or `--allow-pull` to allow 288 MiB stored, 832 MiB expanded and 28,672 entries per authorized image. The defaults remain 32 MiB, 48 MiB and 4096 entries. Only trees imported with more than 4096 entries retain the larger limit for mounts and guest creation. Each process tree shares a 56 KiB array of file reference counts.

The engine will resolve registry references, check image layers, prepare private writable storage and manage ports, mounts and task lifetimes. The runtime receives a process configuration and explicit resources. Keep image formats and HTTP details out of syscall handlers.

## Desktop and IDE integration

An on-demand LXNT Desktop client could launch the portable CLI, read its pipe address and use the same version, container list, inspect and log endpoints as the [tested clients](testing.md#python-client). A desktop process that owns the API must keep it alive while services run. Closing the window needs an explicit choice about stopping services. A persistent tray process and a separate state store add idle cost and introduce a second owner. Defer both until a workflow requires services to outlive the API process.

For IDE experiments, use a disposable [Docker context](https://code.visualstudio.com/remote/advancedcontainers/develop-remote-host#_connect-using-docker-contexts) for the pipe. A new API process gets a different address. File transfer and exec are missing, so attaching an IDE to a running guest remains out of scope for this test.

## External image builds

The [build test](testing.md#buildkit) uses Docker Buildx with the [docker-container driver](https://docs.docker.com/build/builders/drivers/docker-container/) on a separate Linux worker. It starts [BuildKit v0.35.2](https://github.com/moby/buildkit/blob/v0.35.2/LICENSE) (Apache-2.0) by image digest and removes the builder after both exports. The worker needs Docker Engine and registry access. LXNT distributes no builder binaries and starts no idle build service on Windows.

The [OCI exporter](https://docs.docker.com/build/exporters/oci-docker/) provides a direct Linux amd64 manifest with provenance and SBOM attestations disabled. The existing loader verifies its config and gzip layer. This experiment covers an external build from scratch. A local Windows builder, Docker API builds, RUN steps, nested indexes and general base images remain open.
