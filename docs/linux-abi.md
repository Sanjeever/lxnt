# Linux ABI

[简体中文](linux-abi.zh-CN.md) · [Home](../README.md)

The first target is the Linux x86-64 LP64 syscall ABI. Keep this contract separate from both the Windows calling convention and the System V function calling convention.

| Value | Register |
| --- | --- |
| Syscall number | `rax` |
| Arguments 1–6 | `rdi`, `rsi`, `rdx`, `r10`, `r8`, `r9` |
| Result or negative Linux errno | `rax` |

## Initial stack

The 16-byte-aligned stack contains argc, argv, envp and an auxiliary vector with AT_PHDR, AT_PHENT, AT_PHNUM, AT_PAGESZ, AT_BASE, AT_ENTRY, AT_RANDOM and AT_NULL. The CLI starts with an empty guest environment. The program header table must fit in the file-backed portion of a readable PT_LOAD segment. AT_PHDR points to its mapped guest address. AT_RANDOM points to 16 fresh random bytes per execution.

The loader maps writable PT_LOAD segments through the last 4 KiB page. With BSS it zeroes the tail after the segment's file data. Without BSS it preserves file bytes up to the page boundary or EOF, following [Linux elf_load](https://codebrowser.dev/linux/linux/fs/binfmt_elf.c.html#414). The padding counts toward the 64 MiB image budget. Overlapping mappings are rejected.

## Interpreter entry

Experimental ET_DYN loading uses fixed biases of `0x555500000000` for the program and `0x400000000000` for the interpreter. The initial `exec` command requires an explicit `--interpreter` for a dynamically linked PIE. OCI startup and guest `execve` resolve PT_INTERP within the guest tree. PT_INTERP never triggers a host path lookup. Execution starts in the interpreter. AT_BASE identifies its load bias, while AT_ENTRY and AT_PHDR describe the main program. The guest interpreter owns relocation.

A standalone ET_DYN without PT_INTERP starts at the interpreter bias with AT_BASE zero. It must handle its own relocation.

## First behaviors

For OCI runs, an existing `/dev` directory gets a guest [null device](https://man7.org/linux/man-pages/man4/null.4.html) at `/dev/null` if that name is free. This character device (1, 3) consumes one file slot, returns EOF on read and discards writes without opening a host device.

In that directory, `open` can reopen the current guest output streams for writing through `/dev/stdout` and `/dev/stderr`. Existing image entries take precedence. Closed descriptors return ENOENT. Streams redirected to other descriptor types and general `/proc/self/fd` lookup remain unsupported.

When `/dev/fd` is absent in an image with `/dev`, an extra guest directory permits read-only opens of `/dev/fd/N` for a pipe read end held by the calling process. The caller's guest UID must match the pipe creator. Reopening uses independent status flags and the same pipe buffer. Host descriptors are never consulted.

| Syscall | Number | Prototype scope |
| --- | --- | --- |
| `read` | 0 | Read regular files or up to 32 KiB from the stdin stream. Check writable memory before consuming input. |
| `write` | 1 | Write raw bytes to guest stdout, stderr, pipes or writable guest files. Return the actual count, including short writes. |
| `open`, `close` | 2, 3 | Open guest directories and regular files. Create, truncate and append to in-memory files with umask 0022. The tree holds 4096 entries by default or 12,288 for larger imported trees, with 16 MiB for created data. Each task has up to 1024 descriptors and reuses the lowest free number. |
| `stat`, `fstat`, `lstat` | 4, 5, 6 | The guest owns the mode 0755 root. OCI entries retain mode and ownership. `lstat` reports the final link itself. `fstat` reports standard streams and [anonymous pipes](../test/reference/probes/pipe-read.s) as FIFOs. Both ends of a pipe share a guest inode. Guest lookup never resolves host paths. |
| `poll` | 7 | Report file, pipe and stream readiness, hangup and invalid descriptors. With a network notification source, indefinite waits and timeouts up to 30 seconds yield to the scheduler. |
| [`lseek`](../test/reference/probes/seek.s) | 8 | Seek on regular files using SET, CUR or END. Duplicates share a 64-bit offset. Negative results fail without changing it. |
| [`mmap`](https://man7.org/linux/man-pages/man2/mmap.2.html), `munmap` | 9, 11 | Private and shared anonymous pages and immutable file snapshots. Private file mappings ignore MAP_DENYWRITE. Private zero pages and full snapshot pages are copied on first write. Shared anonymous pages are allocated at map time and shared across fork with independent protections. File mappings require an executable import for PROT_EXEC. Private anonymous pages without MAP_STACK can also request PROT_EXEC. The interpreter reads guest instructions from these pages without granting host execute permission. Whole pages past EOF fault on access. Fixed mappings can replace dynamic pages. Mappings share a [dynamic page budget](security.md#local-docker-api) with the heap. A non-fixed private anonymous PROT_NONE request reserves up to 1 GiB of address space at a cost of one page per disjoint range. Accessible pages always count individually. |
| `mprotect` | 10 | Set read, write or no access on guest pages, including musl RELRO. Stop at a hole with ENOMEM. Requests for execute permission return ENOSYS. |
| `brk` | 12 | Start at the page boundary after the ELF. Grow and shrink by page, returning the old break on failure. The default dynamic page budget is 64 MiB per address space. |
| `rt_sigaction` | 13 | Query and register per-process actions. Fork copies them. Exec resets caught signals and preserves ignored signals. Delivery uses a guest restorer and honors SA_ONSTACK. |
| `rt_sigprocmask` | 14 | Read or update the task’s 64-bit signal mask. SIGKILL and SIGSTOP remain unblocked. |
| [`rt_sigreturn`](../test/reference/probes/signal-redirect.s) | 15 | Restore the saved CPU state and mask, including guest edits to RSP and RIP. Other context edits and nested delivery remain unsupported. |
| `ioctl` | 16 | FIONBIO toggles the shared nonblocking flag on pipes and sockets. Standard streams and directories return ENOTTY for terminal queries. |
| [`pread64`](https://man7.org/linux/man-pages/man2/pread.2.html) | 17 | Read a regular file at a nonnegative 64-bit offset without moving the shared cursor. Streams return ESPIPE. |
| [`pwrite64`](https://man7.org/linux/man-pages/man2/pwrite.2.html) | 18 | Write to a writable guest file at a nonnegative offset without moving the shared cursor. O_APPEND forces a write at EOF. |
| [`pwritev`](../test/reference/probes/fallocate.s) | 296 | Apply the same positioning rules to up to 1024 ordered buffers. Return the bytes already written if a later buffer faults or the file reaches its quota. |
| [`readv`](https://man7.org/linux/man-pages/man2/readv.2.html) | 19 | Read regular files and stream sockets into up to 1024 ordered buffers. Stop at EOF, a short read or an inaccessible destination. Preserve the shared offset and bytes already read. |
| `writev` | 20 | Write up to 1024 ordered vectors in 32 KiB batches. Return the actual byte count on a short write. |
| `access` | 21 | Check existence and permissions using the guest identity. Guest UID 0 may also list and search guest-created and restored directories. Directory writes and ordinary files still use the applicable permission bits. |
| [`select`](https://man7.org/linux/man-pages/man2/select.2.html) | 23 | Check read and write readiness for files, pipes, signal descriptors and stream sockets. Up to 1024 descriptors, with a null timeout or up to 30 seconds. No out-of-band data. |
| [`pipe`, `pipe2`](../test/reference/probes/pipe-read.s) | 22, 293 | Allocate a 64 KiB guest FIFO. Support O_CLOEXEC and O_NONBLOCK. Nonblocking writes up to 4096 bytes complete atomically or return EAGAIN. In a multiprocess guest, a single-threaded process can wait for data or EOF on read. A signal interrupts the wait with EINTR unless the handler requests [SA_RESTART](../test/reference/probes/pipe-restart.s), in which case the guest reexecutes read on return. After the last reader closes, nonempty write and writev calls return EPIPE when the guest [ignores SIGPIPE](../test/reference/probes/pipe-ignored.s). Writes that would block or require SIGPIPE delivery stop execution with a diagnostic. |
| [`shmget`, `shmat`, `shmctl`, `shmdt`](../test/reference/probes/shared-segment.s) | 29, 30, 31, 67 | Each invocation supports up to 16 System V segments of 1–4096 bytes with mode 0600. Attach read/write at a guest-selected free address with a null address argument. IPC_RMID releases the key while existing mappings survive until detached. Other control commands return ENOSYS. No host IPC objects are opened. |
| `dup`, `dup2` | 32, 33 | Share the open file offset and status flags. Replacing a different descriptor clears its FD_CLOEXEC bit. |
| `getpid` | 39 | Each invocation starts a fresh guest process space with PID 1. |
| `sendfile` | 40 | Copy a regular file to an output stream or published connection. Advance the supplied 64-bit offset or, with a null pointer, the shared cursor by the number of bytes sent. Stdin returns EINVAL. |
| `socket` | 41 | Create an IPv4 TCP or [Unix domain](https://man7.org/linux/man-pages/man7/unix.7.html) stream with optional SOCK_NONBLOCK and SOCK_CLOEXEC. With an authorized private network forward, an AF_INET6 stream can listen on `[::]` at the forwarded port and accept IPv4-mapped peers. Unbound IPv6 datagram sockets support address and type queries. IPv6 dialing and UDP transfers are unsupported. Without the forward AF_INET6 returns EAFNOSUPPORT. |
| `connect`, `accept`, `accept4`, `listen` | 42, 43, 288, 50 | Connect to a local listener or a wildcard listener on the same private network. Each direction buffers 64 KiB. Private connections can complete immediately. Nonblocking loopback connect and blocking accept are unsupported. |
| `sendto` | 44 | Send over a connected stream without a destination address and with flags 0. Unix and private network streams also accept MSG_NOSIGNAL to return EPIPE without a signal on peer closure. |
| `recvfrom` | 45 | Receive stream data with flags 0 and no source address. Use the same readiness and memory checks as read. |
| `shutdown` | 48 | SHUT_WR delivers EOF to the peer after queued bytes drain. |
| `bind` | 49 | Reserve a guest-local port on 127.0.0.1. Port 0 selects a free port from 32768–60999. The explicitly published guest port also accepts 0.0.0.0. Host publication stays on loopback. Fork and dup share the binding until the last close. [Unix streams](../test/reference/probes/unix-stream.s) use temporary guest paths shared by the process tree. The path remains until unlink. Abstract addresses and persistent volume paths are unsupported. |
| `getsockname`, `getpeername` | 51, 52 | Return the bound address. Unbound IPv4 streams report 0.0.0.0:0 and unnamed Unix streams return the address family alone. Unconnected streams have no peer (ENOTCONN). |
| [`socketpair`](https://man7.org/linux/man-pages/man2/socketpair.2.html) | 53 | Create two connected AF_UNIX stream endpoints using bounded guest queues. Support SOCK_NONBLOCK and SOCK_CLOEXEC. |
| [`setsockopt`, `getsockopt`](../test/reference/probes/tcp-options.s) | 54, 55 | Read and write SO_REUSEADDR, TCP_NODELAY and SO_KEEPALIVE on TCP streams, including before connect. In-memory streams deliver writes and peer closure directly. Forwarded connections apply TCP options to the accepted host socket. Query SO_TYPE, SO_DOMAIN, SO_PROTOCOL and SO_ACCEPTCONN. On Unix and private network streams SO_ERROR reads and clears a pending connection reset. |
| [`clone`](https://man7.org/linux/man-pages/man2/clone.2.html) | 56 | [Process creation](../test/reference/probes/clone-process.s) accepts SIGCHLD and a null stack with optional CHILD_SETTID and CHILD_CLEARTID. The child gets a private address space, subject to the fork limit. Thread creation supports up to 16 threads per process with shared VM, FS, files, signal handlers and SysV semaphore state and SETTLS. PARENT_SETTID and CHILD_CLEARTID are optional. Accept the obsolete DETACHED flag. Fork with multiple threads returns ENOSYS. |
| `fork` | 57 | All processes share a default limit of 16 forks per execution, including nested forks. A pull session may set `--forks` up to 80, with at most 16 live descendants. The parent can resume when a child blocks in epoll or wait4. Private memory is copied. Open files and the instruction budget are shared. Each parent waits for its direct children. |
| [`vfork`](https://man7.org/linux/man-pages/man2/vfork.2.html) | 58 | A single-threaded parent stays suspended until child exit or successful exec. The child borrows the parent's address space and gets a separate descriptor table. The same rule applies to [clone with CLONE_VM, CLONE_VFORK and SIGCHLD](../test/reference/probes/clone-vfork.s), which can select a child stack. MAP_STACK on anonymous memory leaves the mapping size and protections unchanged. Both calls share the fork limit. [Linux probe](../test/reference/probes/vfork.s) |
| [`execve`](https://man7.org/linux/man-pages/man2/execve.2.html) | 59 | The thread group leader can replace its image with a guest executable or a script with one #! interpreter. Copy argv and envp within a combined 128 KiB limit. Preserve PID, signal mask and instruction budget. Close FD_CLOEXEC entries and discard sibling threads on success. |
| `exit` | 60 | End the calling task. Expose the low eight bits of the exit status to the parent. |
| `wait4` | 61 | Reap one exited child by PID or -1, with optional WNOHANG and no resource usage buffer. |
| `kill` | 62 | Signal a live guest PID within one invocation. Support signal 0, caught and ignored standard signals. A registered SIGCHLD handler receives the child PID and exit status. |
| [`uname`](https://man7.org/linux/man-pages/man2/uname.2.html) | 63 | Report the Linux x86_64 guest ABI, node `lxnt`, release and version `LXNT`, and domain `(none)`. No host identity or Linux kernel version is exposed. |
| `fcntl` | 72 | F_GETFD and F_SETFD access the per-descriptor FD_CLOEXEC bit. F_GETFL returns the access mode and status flags. F_SETFL changes O_NONBLOCK on shared pipe and socket descriptions. F_DUPFD and F_DUPFD_CLOEXEC duplicate at or above a requested minimum. [Record locks](../test/reference/probes/lockfile.s) on guest-created files accept nonnegative SEEK_SET ranges and at most 1024 records per invocation. A conflict returns EAGAIN for F_SETLK and ENOSYS for F_SETLKW because blocking is unsupported. |
| [`fsync`, `fdatasync`](https://man7.org/linux/man-pages/man2/fsync.2.html) | 74, 75 | Synchronize the [whole volume](architecture.md#local-oci-images) through its directory or a guest-created file inside it. Storage failures return EIO and leave edits pending. Guest files in private /dev/shm and named temporary files outside a mounted image volume are already in memory. Syncing them leaves the archive untouched. Imported files, directories outside the volume and ordinary files without a volume return ENOSYS. |
| [`ftruncate`](../test/reference/probes/truncate.s) | 77 | Resize a writable guest-created regular file without moving open file offsets. Growth zeroes the new range and must fit the file's mount quota. Resizing a shared memory file while mapped returns ENOSYS. |
| `getcwd` | 79 | Return the resolved guest working directory and its terminating NUL. A short buffer returns ERANGE. |
| `chdir`, [`fchdir`](https://man7.org/linux/man-pages/man2/chdir.2.html) | 80, 81 | Enter a searchable guest directory by path or by open directory descriptor. Children inherit the directory on fork and keep it across exec. |
| [`rename`](https://man7.org/linux/man-pages/man2/rename.2.html) | 82 | Rename or replace guest-created regular files with write permission on both parent directories. Open descriptors retain the replaced file until their last close. Imported files and bind mounts are protected. |
| [`mkdir`](https://man7.org/linux/man-pages/man2/mkdir.2.html) | 83 | Create a guest directory with umask 0022. Inherit a setgid parent's group and setgid bit. Image volumes persist nested directories. A guest-root volume supports direct files only. |
| [`unlink`](../test/reference/probes/lockfile.s) | 87 | Remove guest-created regular files. O_CREAT with O_EXCL can immediately reuse the name. Open descriptors retain the previous file and its storage charge until the last close. |
| `readlink` | 89 | Return the stored guest symlink target, truncated to the supplied byte count without a terminator. Non-links return EINVAL. |
| [`chmod`](../test/reference/probes/directory-mode.s) | 90 | Guest root or the owner can change permissions on guest-created directories and regular files. Regular files accept subsets of 0755 and remain ineligible for execution. |
| [`chown`](https://man7.org/linux/man-pages/man2/chown.2.html) | 92 | Change ownership of guest-created directories. Guest UID 0 can assign a new owner. An ID of -1 preserves that field. Image and mount metadata stay read-only. |
| [`getrlimit`, `setrlimit`, `prlimit64`](https://man7.org/linux/man-pages/man2/getrlimit.2.html) | 97, 160, 302 | Query or change RLIMIT_NOFILE for the current process. Both limits start at 1024. Raising the hard limit returns EPERM. Fork inherits a private copy. |
| `getuid`, `getgid`, `geteuid`, `getegid` | 102, 104, 107, 108 | Guest UID and GID default to 1000. With `run --image-user` an empty user, `0` or `0:0` selects 0:0. Real, effective and saved IDs match. |
| `setuid`, `setgid` | 105, 106 | A guest thread with UID 0 can change its own IDs. Dropping UID 0 is irreversible. Other users may retain their current IDs. Invalid IDs return EINVAL. |
| `getppid` | 110 | Return the guest parent PID, or 0 for PID 1. |
| [`setsid`](../test/reference/probes/setsid.s) | 112 | PID 1 leads the initial guest session. A child inherits the session and can create a new one with its own PID. Each session has a single process group and no controlling terminal. Group leaders receive EPERM. |
| [`getgroups`, `setgroups`](https://man7.org/linux/man-pages/man2/getgroups.2.html) | 115, 116 | Threads inherit supplementary groups for permission checks. Guest UID 0 may replace the calling thread's list of up to 65,536 group IDs. |
| `rt_sigpending` | 127 | Report blocked pending signals. FIOASYNC and F_SETOWN enable SIGIO input and peer-close notifications on AF_UNIX stream pairs. F_GETOWN reads the guest owner. |
| `rt_sigsuspend` | 130 | Wait under a temporary signal mask. A caught signal resumes the interrupted call with EINTR after the handler returns. |
| [`setitimer`](../test/reference/probes/real-timer.s) | 38 | Arm a one-shot ITIMER_REAL up to 30 seconds (60 with a host cancellation channel), disarm it or report its previous remaining time. The scheduler queues guest SIGALRM on expiration. Exec preserves the timer and fork starts with it disarmed. Periodic and CPU timers return ENOSYS. |
| `sigaltstack` | 131 | Query, register or disable a thread's alternate signal stack. Fork copies it. New threads and exec start with it disabled. SS_AUTODISARM and nested signal frames are unsupported. |
| [`prctl`](https://man7.org/linux/man-pages/man2/PR_SET_PDEATHSIG.2const.html) | 157 | Set or query the [parent-death signal](../test/reference/probes/parent-signal.s) with PR_SET_PDEATHSIG and PR_GET_PDEATHSIG. Standard signals are queued with the exiting parent's guest PID. Zero clears the setting. Fork and credential changes clear it, ordinary exec preserves it. PID 1 exit ends the invocation. |
| `arch_prctl` | 158 | Support ARCH_SET_FS and ARCH_GET_FS. The base lives in the guest register file. FS-relative accesses use the same checked guest mappings. |
| `gettid` | 186 | Return the current guest thread ID. The leader's TID equals its PID. |
| `futex` | 202 | Untimed WAIT and WAKE within a process, including the private flag. A value mismatch returns EAGAIN. If no thread can run, report a diagnostic. |
| [`epoll_create`, `epoll_create1`, `epoll_ctl`, `epoll_wait`, `epoll_pwait`](https://man7.org/linux/man-pages/man7/epoll.7.html) | 213, 291, 233, 232, 281 | Level-triggered pipe and stream events and edge-triggered connected streams with 12-byte records and up to 1024 registrations per set. Indefinite and timed waits yield to runnable threads and processes. Timeouts over 30 seconds require a host cancellation channel. Non-null signal masks and edge triggering on pipes or listeners return ENOSYS. |
| `getdents64` | 217 | Each open directory enumerates `.`, `..` and its direct children with an independent cursor. |
| `set_tid_address` | 218 | Record clear_child_tid and return the TID. On thread exit with surviving siblings, clear the word and wake one shared waiter. |
| [`gettimeofday`, `time`](../test/reference/probes/wall-time.s) | 96, 201 | Read wall time in seconds and microseconds or return whole seconds. Both accept a null result pointer. The timezone pointer must be null. |
| [`timer_create`, `timer_settime`, `timer_delete`](../test/reference/probes/real-timer.s) | 222, 223, 226 | One relative CLOCK_BOOTTIME timer per process with SIGEV_THREAD_ID. Expiration queues SI_TIMER and the guest sigval on the selected thread. The maximum delay is 30 seconds or 600 with host cancellation. Fork starts without a timer and exec discards it. Periodic timers and absolute deadlines return ENOSYS. |
| `clock_gettime` | 228 | CLOCK_REALTIME and CLOCK_MONOTONIC write a Linux x86-64 timespec. The monotonic origin is shared across one guest invocation. |
| [`clock_nanosleep`](https://man7.org/linux/man-pages/man2/clock_nanosleep.2.html) | 230 | Relative sleeps up to 30 seconds on CLOCK_REALTIME and CLOCK_MONOTONIC yield to runnable guest tasks. A caught signal interrupts sleep with EINTR and optionally reports the remaining time. Absolute sleeps return ENOSYS. |
| `exit_group` | 231 | End the thread group. The first fixture has one thread. |
| `tgkill` | 234 | Signal a thread in the same guest process. A second pending real-time signal of the same number returns EAGAIN. A caught signal can interrupt a futex wait with EINTR. |
| [`mmap` on /dev/shm](../test/reference/probes/shared-file.s) | 9 | Non-fixed MAP_SHARED on O_RDWR files shares the requested range across fork and descriptor I/O. Allocate the range before mapping. Execution, growth and truncation while mapped are unsupported. |
| [`fallocate`](../test/reference/probes/fallocate.s) | 285 | Mode 0 reserves space in writable guest-created files. Extending a file zeroes the new range and preserves the offset. The separate /dev/shm quota charges whole pages. Other modes return EOPNOTSUPP. |
| [`signalfd4`](../test/reference/probes/signalfd.s) | 289 | Create a nonblocking descriptor or replace its signal mask. Poll and level-triggered epoll report matching pending guest signals. Reads consume 128-byte records from the caller's queues. SIGKILL and SIGSTOP cannot be selected. |
| `openat`, `newfstatat` | 257, 262 | Resolve relative names from a [guest directory descriptor](../test/reference/probes/directory-fd.s) or the current directory with AT_FDCWD. Absolute paths ignore the descriptor. Directory opens support O_NOFOLLOW and O_NOCTTY. O_NOFOLLOW rejects a final symlink. The stat flags allow AT_SYMLINK_NOFOLLOW and AT_NO_AUTOMOUNT. After a guest execve, stat on `/proc/self/exe` reports the current guest executable's metadata, including setuid and setgid bits. |
| [`fchownat`, `fchmodat`](../test/reference/probes/directory-mode.s) | 260, 268 | Through AT_FDCWD, change directory ownership with zero flags or apply chmod to files and directories. Directory modes can include sticky and setgid bits. Imported metadata remains read-only. |
| [`getrandom`](https://man7.org/linux/man-pages/man2/getrandom.2.html) | 318 | Fill up to 32 KiB of writable guest memory from Go's `crypto/rand` per call. Accept flags 0 or GRND_NONBLOCK. GRND_RANDOM and GRND_INSECURE remain unsupported. |

Check invalid descriptors and inaccessible buffers separately. An invalid descriptor should produce `-EBADF`. A nonempty write from a wholly unmapped range to a valid stream should produce `-EFAULT`. For an unknown syscall, return `-ENOSYS`. Keep a backend fault distinguishable from a guest error.

Next, drive file operations and mappings from actual fixture traces. Define structure layouts, ownership, partial results and observable side effects for each added syscall. Never pass a guest pointer directly to a host API.

## References

[x86-64 psABI](https://gitlab.com/x86-psABIs/x86-64-ABI) · [Linux syscall table](https://github.com/torvalds/linux/blob/master/arch/x86/entry/syscalls/syscall_64.tbl) · [syscall(2)](https://man7.org/linux/man-pages/man2/syscall.2.html) · [write(2)](https://man7.org/linux/man-pages/man2/write.2.html) · [_exit(2)](https://man7.org/linux/man-pages/man2/_exit.2.html)
