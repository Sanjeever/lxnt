# Security boundaries

[简体中文](security.zh-CN.md) · [Home](../README.md)

**Phase 0 is for trusted, locally built fixtures.** Assume a program can affect the user's files and processes if the runtime fails. Keep secrets and sensitive data out of the test environment. LXNT currently provides no sandbox.

## First prototype

- Bound input size, guest memory and execution time. Validate segment ranges and arithmetic before mapping. The [Go ELF package](https://pkg.go.dev/debug/elf) documents limits on handling adversarial input.
- Expose explicit output streams. Keep host paths, inherited handles, credentials and network access outside the initial guest interface.
- Require the backend to mediate syscall events. Abort on unhandled execution faults and report them separately from ordinary guest exits.

## Loopback connection

`exec --listen <port>` opts into one IPv4 connection on `127.0.0.1`. Port 0 lets the host select a free port. The CLI prints the address on stdout, waits up to 30 seconds, closes the listener after accept and gives the connection a 30-second I/O deadline. Only guest stdin and stdout use that stream. The guest cannot open host sockets. Any local client can send the first request, so use trusted clients and public data on a controlled host.

## Published guest sockets

Guest TCP streams live in one invocation by default. `--publish host_port:guest_port` authorizes a single mapping on 127.0.0.1 when the guest listens on the selected port. Host port 0 selects a free port. The guest cannot request an external address or dial out to host services. `--listen` and `--publish` are mutually exclusive. The process closes its listeners and connections on exit or execution failure. Readiness is signaled through bounded queues. Blocking host reads and writes have a 30-second deadline. This prototype does not emulate TCP congestion control or nonblocking host write backpressure.

## Local Docker API

In pull sessions, the pipe owner can set `--threads <count>` after the optional `--forks` and before memory options. The limit is 1–24 live guest threads per process, including the initial thread. The default is 16. Threads share the process's memory budget and use separate interpreter registers, TLS and signal state. The interpreter schedules them serially. Increasing this limit does not raise the process or instruction budgets.

In pull sessions, place `--allow-image-search` after the optional `--large-images` and before environment or mount options to let guest UID 0 list and traverse directories in authorized images. This exposes names and metadata below private directories to guest root. File access, directory writes and host paths retain their existing checks. Dropping UID 0 removes this permission. Docker clients cannot enable it.

With an authorized `--forward`, a guest can bind the IPv6 wildcard `[::]` on the selected TCP port. LXNT presents incoming IPv4 peers as IPv4-mapped IPv6 addresses. The host listener remains on 127.0.0.1. No host IPv6 or UDP socket is opened.

In pull sessions, the pipe owner may specify `--writable-mib <MiB>` before `--cpu-vendor` or `--allow-pull`. Each container has 1–192 MiB for writable files, including restored volume data. The default is 16 MiB. A volume archive may use up to 1 MiB more for metadata. During a save the old and replacement archives can coexist. The private /dev/shm mount has a separate budget.

The pipe owner may specify `--dynamic-mib <MiB>` before `--cpu-vendor` or `--allow-pull` for pulled images. The heap and dynamic mappings share 64 MiB per address space by default. The accepted range is 1–288 MiB. The limit follows fork and exec. Private pages may be copied on fork, so the total cost can grow with the number of live processes. The image, stack and guest files have separate limits.

For pulled images, repeat `--allow-env NAME` before `--forward`, `--volume-root` or `--allow-pull` to authorize individual environment variables. Each container may supply at most one assignment per authorized name. Existing image variables cannot be replaced. LXNT never reads the value from the host environment. Any client on the pipe can inspect the value. Use disposable test data.

In a pull session, containers attached to the same named network can reach each other's wildcard TCP listeners. Use trusted peers. Private addresses resolve inside that network only. A container on this network cannot publish ports or dial host services. The network queues at most 128 pending connections. Name snapshots do not follow later joins or removals.

The pipe owner can configure a host-side forward before startup with `--forward name@sha256:<digest> host_port:guest_port` before `--volume-root` or `--allow-pull`. The manifest must also be on the pull list. For a matching container request on a named network, LXNT opens the fixed port on 127.0.0.1 before guest execution and closes it when execution ends. Only the selected private wildcard listener can accept these connections. A client may omit the host IP or specify 127.0.0.1. Other IPs, including 0.0.0.0, are rejected. Any local process can reach the forwarded service. Use public test data.

For a pull session, the API owner can set `--instructions <count>` before `--volume-root` or `--allow-pull`. Each container defaults to 20 million instructions and the maximum is 3.2 billion. Restarts share the remaining budget. Add `--allow-bind <absolute-file> <guest-path>` immediately before `--allow-pull` to let clients mount that file read-only over an existing non-executable image file. The requested source and target must match exactly. Keep the source and its parent directory under your control throughout the session. Any client of that pipe can request the authorized file.

With `--allow-pull`, a client may request a fixed host port on 127.0.0.1. Add `--volume-root <private-directory>` before `--allow-pull` to authorize one private volume at a time. Add `--volume-count 2` immediately after the directory to allow two volumes with independent storage budgets. The server generates a private host directory for each volume. Client-supplied names exist only in the session. A container can mount one volume at its declared image directory. Each volume is exclusive to one container until removal.

When the image declares a volume and no existing volume is supplied, the server allocates an anonymous volume under that directory. This requires manual container removal and no bind mounts. Use `docker rm -v` or `docker compose down -v` to remove it with the container. A volume explicitly supplied by name survives container removal. Remove the container before reusing the volume or running `docker volume rm`. A later session cannot manage leftover directories.

For `docker run --rm -i`, the pipe accepts one non-TTY stream connection before startup. It has a 30-second deadline. The default network keeps guest sockets private. Auto-removal discards the container and logs after exit. Attached clients and registered waiters can finish reading the result.

To authorize downloads, start `lxnt api --pipe --allow-pull docker.io/library/<name>@sha256:<digest> ...` with trusted linux/amd64 manifests. Any client of that pipe can request those images. LXNT requests anonymous pull tokens, ignores client registry credentials and removes authorization on HTTPS redirects. Each download has a two-minute deadline. One pull runs at a time. Image limits apply per authorized reference.

`api --pipe` creates a fresh Windows named pipe with a [protected access list](https://learn.microsoft.com/en-us/windows/win32/ipc/named-pipe-security-and-access-rights) granting access to the process user SID. [go-winio](https://github.com/microsoft/go-winio/blob/v0.6.2/pipe.go) rejects remote clients. Any process running as that user can connect. The [Windows test](../cmd/lxnt/pipe_windows_test.go) reads the actual pipe ACL. Cross-account access has not been tested with a second login.

With `--pipe --image`, clients can run the selected trusted image twice concurrently with its original command. Each container has 20 million instructions and a shared 16 MiB limit for stdout and stderr. Memory holds state and logs until removal or API exit. Stop cancels the interpreter without delivering a guest signal. Recreate stopped containers to run again. Command overrides, host mounts and privileged execution are rejected.

`api --listen` serves unauthenticated HTTP on IPv4 loopback. Adding `--state` allows any local client to read that service's metadata, errors and both output streams. Use disposable public data in a private state directory. Request names are matched against the selected service and never resolved as host paths. Stop the API process when finished.

## Before accepting untrusted input

Review the parser, image extraction, path resolution, guest code execution and every host operation as separate attack surfaces. Test that malformed inputs fail safely and that a guest cannot access unauthorized host resources. Include cleanup and resource exhaustion in the review.

Evaluate [AppContainer](https://learn.microsoft.com/en-us/windows/security/book/application-security-application-isolation) for access restrictions and [Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) for process accounting, limits and cleanup. Verify the actual policy with negative tests and an independent review before making isolation claims.
