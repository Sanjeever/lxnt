# Changelog

[简体中文](CHANGELOG.zh-CN.md)

## [Unreleased]

### Added

- Store an XMM register to aligned guest memory with MOVNTDQ and support SFENCE.

- Let single-threaded clients wait in `read` or `recvfrom` for a Unix stream peer in the same guest process tree.

- Use MSG_DONTWAIT for a single Unix stream `sendto` or `recvfrom` call.

- Read virtual thread CPU time with `clock_gettime` and process and reaped child CPU times with `times`. Each charged interpreter step counts as one nanosecond of guest user time.

- Wait for a signal with `rt_sigtimedwait` using a null timeout, including signals directed at a specific guest thread.

- Wait for descriptors or a timeout with `pselect6` or `ppoll` using the current signal mask. Idle Apache processes can sleep between worker checks.

- Accept the PREFETCHNTA hint, support locked XOR and byte CMPXCHG on memory, set the carry flag with STC and execute the SSE4.2 CRC32 instruction for CRC-32C checksums over byte, word, doubleword and quadword inputs.

- Pipe owners can grant guest root permission to list and traverse pulled image directories with `--allow-image-search`.

- Single-threaded guest processes can block in `accept` and `accept4` on shared listeners until a client connects or a signal interrupts the wait.

- Duplicate a guest file descriptor with `dup3`, including the close-on-exec option.

- Remove guest-created files relative to directory descriptors with `unlinkat`.

- Read random bytes from a guest-only `/dev/urandom` in OCI images with a `/dev` directory and no existing node at that path.

- Restore file and directory metadata through `fchownat` and `fchmodat2` without following the final symlink.

- Execute FWAIT and load the default MXCSR with LDMXCSR. Run RDSSPD and RDSSPQ with CET shadow stacks disabled and handle BND-prefixed branches with MPX disabled.

- Pull sessions can opt into x86-64-v2 CPU feature detection with `--cpu-level x86-64-v2`. Instruction coverage remains partial.

- Create directories relative to an open directory and restore guest file modes, owners and timestamps through descriptors. Pull sessions can opt into 224 MiB of writable storage per container and 5120 entries per volume.

- Execute signed packed word comparisons, PMINSD, PMAXSD, PSLLQ, PINSRD, PINSRQ, PEXTRD, PEXTRQ, ROUNDSD, CVTSD2SI, MOVDDUP, PMOVSXDQ, PMOVZXDQ, PBLENDVB, PBLENDW, MAXSS, additional XMM shuffle, blend and comparison instructions, PCMPISTRI, CMPXCHG16B, POPCNT and LAHF/SAHF.

- Let single-threaded guest processes resume blocking pipe writes as another process drains the pipe. Large transfers can cross the 64 KiB capacity in either direction.

- Follow nested script interpreters at image startup and during `execve`, including interpreters implemented as shell utility wrappers.

- Create, inspect and reuse named Docker volumes. A pipe owner can authorize two independent volumes with `--volume-count 2` and repeat `--allow-env` for distinct container variables.

- Initialize new volumes from image subdirectories and preserve their ownership and permissions across container replacement.

- Assign local numeric version tags such as `mysql:8.0` to pulled manifests and use them with Docker clients.

- Pull Hub images containing character devices and FIFOs directly under `/dev`. These entries stay hidden from the guest. With `--large-images`, each image can now use 288 MiB stored, 832 MiB expanded and 28,672 entries.

- Wake guest processes waiting on the same shared futex word, including untimed WAIT_BITSET requests.

- Deliver nested signals on the guest stack, including SIGCHLD while PostgreSQL handles SIGINT.

- Restart a running container through the Docker API when its policy is `always` and its image requests SIGINT for shutdown.

- Set TCP_NODELAY and SO_KEEPALIVE before connecting. Private network streams also support SO_ERROR and MSG_NOSIGNAL.

- Execute MINSS on scalar single-precision values and POP into 64-bit memory operands.

- Let guest root list and search restored volume directories. Resolve paths relative to an open directory in `openat` and `newfstatat`. Renaming a guest file requires write access to both parent directories.

- Resize writable guest files with `ftruncate` so PHP can save file-backed sessions.

- Let the interpreter run guest code generated in private anonymous mappings, including PCRE JIT code. Host pages remain non-executable.

- Support the thread-directed one-shot timers PHP uses to limit request execution time.

- Execute memory bit operations with signed register indices, including BTS when setting descriptor bits for `select`.

- Send replies through connected TCP streams with `sendto`, including connections accepted on a forwarded port.

- Wait for readable and writable guest descriptors with `select`, including incoming connections on a forwarded listener.

- Accept IPv4 connections on a guest `[::]` listener at a privately forwarded port. The host endpoint stays on IPv4 loopback.

- Report guest pipe and standard stream metadata through `fstat`, allowing GNU cat to copy a shell here-document to the container log.

- Let guest processes sleep with `clock_nanosleep` while other processes run. PostgreSQL can process a shutdown request while `pg_ctl` waits.

- Allow epoll timeouts above 30 seconds in services that the host can cancel. PostgreSQL workers can now wait for five minutes or wake earlier on an event.

- Let guest processes request a signal when their parent exits with `prctl(PR_SET_PDEATHSIG)`.

- Let guest processes listen and exchange data over Unix domain stream sockets at temporary guest paths. Clients can query `SO_ERROR` and use `sendto` with `MSG_NOSIGNAL`.

- Support `fsync` and `fdatasync` on in-memory files in private /dev/shm and temporary files outside a mounted image volume, including PostgreSQL socket lock files.

- Restart a waiting pipe read after a guest signal handler registered with `SA_RESTART` returns.

- Allow a forked guest process to start a new session with `setsid`, as required by PostgreSQL's `pg_ctl`.

- Let guest signal handlers redirect execution by editing the saved stack and instruction pointers.

- Return EPIPE to guests that ignore SIGPIPE when writing to a pipe with no readers.

- Execute unsigned byte multiplication with MUL during PostgreSQL initialization.

- Support the scalar double operations MINSD, MAXSD and SQRTSD during PostgreSQL post-bootstrap initialization.

- Execute CVTTPS2DQ, UNPCKLPS, UNPCKLPD, UNPCKHPD, unaligned MOVUPD transfers and the XMM forms of PINSRW and PEXTRW during PostgreSQL post-bootstrap initialization.

- Deliver guest SIGALRM for one-shot real-time timers up to 30 seconds, or 60 seconds in cancellable services such as PostgreSQL.

- Set the volume entry limit with `--volume-entries` in pull sessions. Files and directories share the default 256 entries or up to 1024 with explicit authorization.

- Execute CBW, CWDE and locked BTS with an immediate bit index during PostgreSQL bootstrap.

- Let a single-threaded guest process wait for another process to write to a pipe or close the last writer.

- Set a per-container writable file budget with `--writable-mib` in pull sessions. The default is 16 MiB and the maximum is 48 MiB.

- Write multiple guest buffers at a file offset with pwritev, as used for PostgreSQL write-ahead logs.

- Reserve space with fallocate in guest-created files and share /dev/shm file mappings across processes.

- Use process-owned byte-range locks on guest-created files, including the unlinked OPcache lock file.

- Share small System V memory segments between processes in the same guest invocation, including the control segment used by PostgreSQL.

- Set the per-address-space heap and mapping budget in pull sessions with `--dynamic-mib`. It defaults to 64 MiB and now allows up to 528 MiB, up from 224 MiB.

- Create guest files exclusively and unlink them while open, including temporary lock files for PostgreSQL and PHP OPcache.

- Execute LEA with a 32-bit address size and packed 32-bit and 64-bit subtraction (PSUBD and PSUBQ) during PostgreSQL initialization.

- Receive pending guest signals through nonblocking signalfd descriptors with poll and level-triggered epoll.

- Execute packed 64-bit logical right shifts and the padded LEA and CALL sequences used during PHP startup.

- Let image entrypoints inspect and read guest pipes through `/dev/fd/N` and let initializers set permissions on guest-created files and directories with `chmod`.

- Support the MAP_STACK and shared-address-space clone sequence used by glibc to launch a subprocess on its own stack.

- Support guest path checks with `access`, `readlink` and `newfstatat` with AT_NO_AUTOMOUNT.

- Set a cumulative process creation budget with `api --pipe --forks <count> --allow-pull ...`. The default is 16 and the maximum is 112. Up to 16 descendants can run at once.

- Support PSHUFLW in guest startup code and let musl read the interpreter's default rounding mode through STMXCSR.

- Allow guest tools to inspect a final symlink and change ownership and permissions on directories created inside the container.

- Load dynamically linked fixed-address guest executables. The guest ELF snapshot limit rises from 32 to 56 MiB. Direct host ELF inputs remain limited to 16 MiB.

- Support 64-bit seeks on regular guest files, including rewinding the image's account database.

- Let guest programs read wall time through `time` and `gettimeofday`.

- Support single-precision comparison, conversion, selection and shuffle instructions used by GNU find and the Adminer image's loader.

- Let GNU `mkdir -p` open a directory with O_NOFOLLOW and enter it with `fchdir`.

- Preserve nested files and directories in image-declared volumes, including empty directories, guest ownership and permissions. Files and directories share the 256-entry limit.

- Support finite x87 partial remainders and status reads used by awk in the PostgreSQL entrypoint.

- With `--volume-root`, automatically allocate an image's declared anonymous volume, expose its name in inspect and volume listings, and remove it with `docker compose down -v`.

- Let single-threaded applications use the process form of `clone` used by glibc fork, with a private child TID store.

- Run near indirect jumps and calls with the NOTRACK prefix used by Bash.

- Load read-only executable code pages from verified Docker Hub shared libraries that lack file execute bits, including named libraries with an interpreter such as libcap.

- Save and restore the interpreter's x87 and XMM state with FXSAVE and FXRSTOR when using the default MXCSR.

- Support CMPXCHG8B, conditional moves, MMX and packed floating-point arithmetic. CPUID exposes the x86-64 baseline feature bits. Pull sessions can select an Intel vendor ID with `--cpu-vendor intel` for loaders that skip feature detection on unknown vendors. Instruction coverage remains partial.

- Accept the legacy MAP_DENYWRITE flag on private file mappings used by the glibc dynamic loader.

- Support single-threaded `vfork` so guest shells can launch commands while the parent waits for exec or exit.

- Support additional instructions used by the PostgreSQL image's dynamic loader and libc, including MOVLPD, MOVHPD, LEAVE and XMM byte arithmetic, comparisons and logic.

- Use `--forward image_ref host_port:guest_port` on a pull session to authorize one host loopback forward to a pinned service on a private Compose network.

- Give pulled containers a private `/dev/shm` file budget with a page-aligned Docker `ShmSize` up to 128 MiB. Files on this mount are discarded on restart. Shared file mappings remain unsupported.

- Use `restart: always` for pulled images without stdin or automatic removal. Guest exits trigger a restart with the same writable files, logs and remaining instruction budget. Manual stop, runtime errors and resource limits end the loop.

- Authorize one additional guest environment variable by name with `api --pipe --allow-env NAME --allow-pull ...`. Docker clients supply the value at container creation.

- Resolve named guest users from the image's own account files for Docker Hub pulls and `run --image-user`.

- Use `docker tag <name>@sha256:<digest> <name>` after a pull to select that repository's local `latest` image for inspection and container creation in the same pipe session.

- Pull Docker Hub images containing setuid or setgid regular files. They retain their guest metadata and remain unavailable for execution, executable mappings and mount replacement.

- Accept OCI layers that declare the guest root as `.` or `./` with mode 0755 and the starting guest's UID and GID.

- Stream Docker Hub layers into the guest tree. Pipe owners can enable larger per-image byte and entry budgets with `api --pipe --large-images --allow-pull ...` for trusted manifests.

- Connect up to three containers on one private network in a pull session. Guests can use service names from a startup snapshot of network aliases without opening host ports.

- In a pipe session for pulled images, set a per-container budget of up to 24 billion instructions and authorize one read-only bind mount with `--allow-bind`.

- Send HUP or QUIT to guest PID 1 through a pipe session with `docker kill --signal HUP <container>` or `docker kill --signal QUIT <container>`.

- Persist each volume file's guest UID and GID across container replacement. Older archives without owner metadata retain their previous behavior.

- Use `api --pipe --volume-root <dir> --allow-pull ...` to create an anonymous disk volume with Docker CLI and reuse it across containers in the session. Pulled images can publish a fixed IPv4 loopback port.

- Run a verified image's original command with `docker run --rm -i` through a Windows pipe. LXNT forwards stdin, separates stdout and stderr and removes the container after exit.

- Authorize Docker CLI pulls of pinned Docker Hub official images with `lxnt api --pipe --allow-pull name@sha256:<digest> ...`. Images live in the pipe session.

- Use `--bind-target` with `run --bind` to mount a read-only file over an existing image file, including a web server's index page.

- Queue HUP or QUIT for a running service's guest PID 1 with `lxnt signal`. The existing `stop` command still cancels execution.

- Run official nginx 1.28.0 Alpine with its original master and worker configuration. Serve the welcome page or a read-only mounted page, reload on HUP and shut down gracefully on QUIT.

- Use `run --image-user` to start a trusted image with its numeric guest identity. An unspecified user selects guest 0:0. The default invocation keeps 1000:1000.

- Allow a guest service to bind 0.0.0.0 on the port selected by `--publish`. The host listener stays on 127.0.0.1. IPv6 sockets report EAFNOSUPPORT.

- Look up OCI commands on the image's PATH and start entrypoint scripts with their guest interpreter.

- Persist files in one existing empty directory declared by an OCI image with `run --volume`. The 256-file volume quota now counts volume files separately from image entries.

- Start OCI processes in an existing image working directory. Guest processes can change directories and resolve relative paths there.

- Run dynamically linked PIE commands and their child programs using the ELF interpreter from the guest filesystem.

- Resolve paths in local OCI images with directories, symbolic links and hard links to earlier regular files in the same layer. Each run has a private tree of up to 4096 entries and 48 MiB of image data.

- Follow saved and live output with `docker logs --follow` in a Windows pipe image session. Add `--tail 0` to skip saved output. The stream ends when the container exits.

- Wait for container exit or removal in a pipe session. `docker wait` prints each exit code in argument order.

- Stream container and network lifecycle changes with `docker events` or Docker SDK for Python in a Windows pipe session. Filter by event type, action, label and Unix time range.

- Save Redis 7.2.11 snapshots with `SAVE` and reload the latest RDB on the next `lxnt run` with the same volume.

- Read regular files across multiple buffers with Linux `readv`.

- Rename and replace guest-created files while keeping open descriptors to the old contents usable.

- Query the guest platform and visible container and image counts with `docker info`. Container lists and inspection show read-only bind destinations and the writable root volume without disclosing host paths.

- Use Docker SDK for Python 7.1.0 to read log snapshots, filter containers and networks by label and find the pinned image with `dangling=False`.

- Build a portable Windows x64 ZIP with `verify.ps1 -Portable`. Extract it to a user directory and run `lxnt.exe` directly.

- Discover a service's assigned loopback endpoint with `docker compose port`. Each container supports one TCP mapping with an ephemeral host port on 127.0.0.1.

- Create, start, list, inspect, stop and remove up to two containers on one session network with Compose. Each uses the selected image's original command and has separate log snapshots.

- List one verified local OCI image with `docker image ls --digests` and inspect it by pinned reference or config digest with `api --pipe --image <name>@sha256:<hash> <layout>`.

- Use `lxnt api --pipe` for a Windows Docker context restricted to the current account. A session can create, inspect and remove one local network. Selecting a foreground service with `--state <dir>` keeps the endpoint read-only.

- Query the local network list by name or label with Docker CLI. Foreground services have no shared networks.

- Select a local service with `api --listen <port> --state <dir>` to list it, filter by label, inspect it and retrieve saved stdout and stderr from the Docker CLI.

- Start a foreground loopback endpoint with `lxnt api --listen <port>` for Docker CLI context selection and version queries using API 1.47.

- Bound saved service logs to 16 MiB by default. Configure their combined size with `--log-limit <bytes>`.

- Reuse guest-created files across OCI runs with `--volume <dir>`. Guest `fsync` and `fdatasync` save all pending volume changes, which survive later cancellation or execution faults.

- Mount a host file or flat directory read-only in the OCI guest root with `run --bind <path>`. In-place edits are visible during execution.

- Manage a foreground OCI service with `run --state <dir>`, `inspect`, `logs`, `stop` and `rm`. Inspect the published port, instruction budget and outcome after exit.

- Run the pinned Redis OCI example with `lxnt run --instructions 20000000 --publish 0:16379 --digest <digest> <layout>`. Full verification prepares the layout in the local cache.
- Publish one guest listener on host loopback with `--publish host_port:guest_port`. Redis 7.2.11 accepts SET, GET and SHUTDOWN NOSAVE over separate connections.
- Run up to 16 guest threads per process by default. Pull sessions can request up to 40 with `--threads`. Private FUTEX_WAIT_BITSET waits with the full mask can use an absolute monotonic or real-time deadline.
- Bind, listen, connect and exchange data over IPv4 loopback streams within a guest invocation. Host listeners require explicit opt-in.
- Monitor guest pipe readiness and hangup through level-triggered epoll.
- Query a monotonic clock and adjust the current process's file descriptor limits within its initial hard limit of 1024.
- Set the shared guest instruction budget with `exec --instructions <count>`. The default remains one million.
- Serve one local TCP client with `exec --listen <port>` and an inetd-style program such as BusyBox `httpd -i`.
- Run a trusted local Linux amd64 OCI layout with `lxnt run --digest sha256:<hash> <layout>`. Verify layers, apply whiteouts and start the configured command with fresh writable state. See [supported layouts](docs/architecture.md#local-oci-images).
- Import trusted programs with `--executable` for guest `execve`. Image replacement copies arguments and environment and closes descriptors marked close-on-exec.
- Load an explicitly imported shared object through musl and run an Alpine shell pipeline with external BusyBox `cat` and file redirection.
- Run trusted static Linux x86-64 ELF fixtures with `lxnt exec <elf> [args...]`. The Go interpreter supports a limited instruction set, stdin reads, stdout and stderr writes, heap resizing, private anonymous mappings, data page protection with `mprotect`, file metadata, signal masks, unprivileged guest user and group IDs, `getpid`, `gettid`, `set_tid_address`, `exit`, `exit_group` and guest FS base access via `arch_prctl`.
- Run static BusyBox 1.35.0 `echo`, `cat` and `ls -a` on Windows x64, including stdin, missing files and read-only directory listings.
- Pass read-only files to the guest with repeated `--file` options, up to 256 files and 16 MiB per invocation.
- Run Alpine 3.22.8 dynamic BusyBox `echo` and `sh -c 'printf "LXNT\n" && exit 37'` on Windows x64 by passing musl to the experimental `--interpreter` option.
- Run a two-child Alpine shell pipeline with builtins, descriptor redirection and exit status collection. Children run sequentially and share a one-million-instruction budget with the parent.
- Create, truncate and append guest files in memory. Child processes share these files within one run. Imported files remain read-only.

### Changed

- Volumes with more than 16 MiB of writable space now compress files starting at 8 KiB, down from 1 MiB. Docker API sessions reuse up to 8 MiB of unchanged compressed blocks per volume across syncs, including after partial overwrites. **Older builds cannot restore compressed entries.**

- Volumes mounted with image ownership now retain changes to root permissions, ownership and timestamps. **Older builds cannot read the resulting v2 archives.** Existing v1 archives remain readable.

- Guest `uname -r` now reports `3.2.0-lxnt` in place of `LXNT`. Loaders that parse the release as a number previously read zero.

- Reduce repeated decoding and temporary allocations during PHP requests and database initialization. Long-running guest process trees share a 65,536-entry decode cache. Each CPU reuses a 16-byte buffer for vector operands.

- Speed up repeated accesses to the same guest pages by checking the last matching region before searching the entire mapping table.

- Reuse decoded x86 instructions across a guest process tree after checking current execution permissions and instruction bytes.

- Raise the combined expanded OCI layer limit from 32 to 48 MiB. The stored layers remain limited to 32 MiB.

- Raise the default shared instruction budget for `lxnt run` from one million to two million. Use `--instructions 1000000` for the previous limit. The `exec` default remains one million.

- Reduce memory use for idle containers by sharing zero pages and full pages from immutable file snapshots until the first private write. Guest memory limits still apply at mapping time.

### Fixed

- Use a high-resolution clock for RDTSC on Windows. MySQL could read the same timestamp twice during timer calibration and stop with a divide error.

- On Windows, a reader that briefly blocks volume archive replacement can now close its handle before a guest sync fails with EIO.

- Accept repeated address-size prefixes on register operations and honor REX.W when it overrides operand-size padding.

- Ignore unused x86-64 flag bits 2–5 in `open` and `openat` so exclusive file creation with these bits no longer returns EINVAL.

- Execute the LZCNT encoding as BSR when the virtual CPU lacks LZCNT.

- `run --image-user --volume` now preserves the declared mount point's guest owner, group and permissions. Previously it assigned the directory to the startup user with mode 0700, which prevented the official Redis entrypoint from starting.

- Read-only volume runs leave the archive in place, avoiding a Windows sharing error when another reader has it open.

[Unreleased]: https://github.com/Sanjeever/lxnt/commits/main/
