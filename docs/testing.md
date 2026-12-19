# Testing strategy

[简体中文](testing.zh-CN.md) · [Home](../README.md)

## macOS development

Run `./verify.sh` from the repository root with Git, Go 1.23.12 or later, Bash, unzip, shasum and jq. The script checks the complete ELF input list and hashes, runs unit tests and compares the native CLI and runner with the bundled Linux fixtures, including the local OCI image. It rejects skipped tests and missing comparisons, then builds the Windows amd64 CLI and test binaries. Temporary files under `.tmp/` are removed on exit.

The [macOS workflow](../.github/workflows/macos.yml) repeats this check when `verify.sh` or the workflow changes. For a separate host check use `gh workflow run macos.yml --ref main`. The Windows job runs the full application suite, named pipes, Docker clients and BuildKit comparisons. The portable job tests the archive separately. Follow all applicable jobs for the pushed SHA using the [development guide](development.md#push-and-follow-ci).

## Windows development

From a trusted checkout on Windows x64, use PowerShell and Go 1.23.12 or later. Git and Go suffice for routine development. After Go has downloaded dependencies, standard verification works offline. No Linux VM, WSL, SSH or GitHub account is required.

| Command | Coverage |
| --- | --- |
| `.\verify.ps1 -Quick` | Unit tests during iteration. Excludes reference and CLI comparisons. |
| `.\verify.ps1` | Build `.tmp/lxnt.exe`, run unit tests, compare the runner and CLI with 30 Linux fixtures including a two-layer OCI image and check malformed input. |
| `.\verify.ps1 -Full` | Include ten static BusyBox cases, fourteen Alpine cases, Docker CLI and Compose discovery. |
| `.\verify.ps1 -Benchmark` | Add the interpreter and CLI startup benchmark to standard checks. Can combine with `-Full`. |
| `.\verify.ps1 -BuildKitLayouts .tmp/linux/buildkit` | Run both external [BuildKit](#buildkit) exports with the Windows CLI. Can combine with `-Full`. |
| `.\verify.ps1 -Portable` | Build and test the Windows x64 ZIP in `.tmp/lxnt-windows-amd64.zip`. Can combine with `-Full`. |

Use `-Verbose` to see individual tests. The verifier sets `CGO_ENABLED=0`, `LXNT_REFERENCE` and `LXNT_CLI` for the run and restores the previous environment. Plain `go test ./...` can skip comparisons. Standard and full verification fail on stale inputs, skipped tests or missing required results.

[Snapshots](../test/reference) contain project-built ELF files and original observations from [ELF](https://github.com/Sanjeever/lxnt/actions/runs/50196228798), [BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) and [Alpine](https://github.com/Sanjeever/lxnt/actions/runs/50196719926) runs at introduction. Each ZIP includes `inputs.sha256` covering the Linux script and its fixture sources or guest pins with LF line endings. The ELF archive includes the source commit, Linux host and binutils versions in `build.txt`. Reuse a snapshot when changing Go code against unchanged inputs. Obtain native Linux observations for new ABI cases.

## Linux reference on GitHub Actions

The [workflow](../.github/workflows/linux-reference.yml) runs on pushes to `main` and pull requests touching Go sources or module files, tests, the verifier, Git attributes or the workflow itself. Three Ubuntu 24.04 jobs run the [Linux scripts](../test/reference) alongside the BuildKit job. Windows runs full verification with fresh references, BuildKit layouts and portable packaging. It compares bundled files with fresh results, excluding per-run `build.txt`. Manual runs also measure startup.

When changing fixtures, inputs or build commands, run focused tests first. Use a PR or dispatch on an authorized branch in your fork. Review the source, run SHA, Linux job logs and artifact contents before using them. A stale bundle can fail the Windows job after Linux has uploaded valid results. Download the intended run within 14 days using GitHub CLI or extract each artifact into its own named directory in a new folder.

```powershell
gh workflow run linux-reference.yml --ref <branch> -R <owner>/lxnt
gh run list --workflow linux-reference.yml -R <owner>/lxnt
gh run download <run-id> -R <owner>/lxnt -D .tmp/linux-<run-id>
.\verify.ps1 -RefreshReference .tmp/linux-<run-id>
.\verify.ps1 -Full
```

Replace angle-bracket placeholders before running. The refresh directory must contain `elf/` alone or all three directories `elf/`, `busybox/` and `alpine/`. Refresh tests the downloaded data against the checkout before replacing changed ZIPs. Review the changed files and include them with their source changes. Never generate expected bytes from LXNT. Confirm a fresh CI pass on the updated revision.

## Official Alpine on Windows

The [Windows harness](../test/ordinary-user.ps1) creates a temporary local user on a disposable GitHub runner. The `lxntcheck` build checks its own process token before every command. It requires that account's SID, no elevation, enabled Users membership and no enabled Administrators membership. The job prints the results separately from guest streams. Normal builds omit the check.

The Alpine script retains the default guest 1000:1000 run and repeats both inputs with `--image-user` for guest 0:0. Linux checks the pinned image's empty User setting.

The [official Alpine comparison](../.github/workflows/official-alpine.yml) runs on pushes to main and pull requests that change Go code, module files, Git attributes, the comparison script or its workflow. Find the run with `gh run list --workflow official-alpine.yml --commit <sha>`. For a manual run use `gh workflow run official-alpine.yml --ref main`. Inspect both jobs and the first diagnostic. The Linux reference workflow also tests a separate minirootfs.

The [script](../test/reference/official-alpine.sh) copies the pinned linux/amd64 manifest with Skopeo, verifies the digest and runs the original image twice on Linux. Windows consumes the same layout and stdin bytes with the default `run` budget. A diagnostic or any difference in stdout, stderr or exit status fails the comparison. The two artifacts retain the Linux inputs and results and the Windows observations for 14 days.

To reproduce locally with a fresh `.tmp/official-alpine`, run `gh run download <id> -n official-alpine -D .tmp/official-alpine` and `bash test/reference/official-alpine.sh lxnt`. Each attempt writes to a new directory under `.tmp/lxnt-alpine/`. On macOS this is diagnostic evidence.

## Official Redis on Windows

The Windows job runs both containers under the same temporary standard account. The script repeats the default guest check with `--image-user` and a fresh volume. To isolate that pair, use `bash test/reference/official-redis.sh lxnt --image-user`.

The [Redis comparison](../.github/workflows/official-redis.yml) runs on main pushes and pull requests changing Go code, module files, Git attributes, the script or workflow. Dispatch it manually with `gh workflow run official-redis.yml --ref main`.

The [script](../test/reference/official-redis.sh) uses the official Redis 7.2.11 Alpine linux/amd64 manifest, original startup and a private volume. Both hosts need free loopback port 16379. The [host client](../test/reference/redis-client.go) checks SET, GET, SAVE and SHUTDOWN NOSAVE. A replacement on the same port must return the saved value after an unsaved overwrite. Each run checks readiness, exit 0 and removal. Saved logs must match the process streams and include the shutdown and the corresponding save or one-key restore.

Download into a fresh directory with `gh run download <id> -n official-redis -D .tmp/official-redis`. Run `bash test/reference/official-redis.sh lxnt` to retry with 100 million instructions per container. Inspect streams, exit status and separate diagnostics under `.tmp/lxnt-redis/`.

## Official nginx on Windows

The [nginx comparison](../.github/workflows/official-nginx.yml) runs on main pushes and PRs changing Go, module files, Git attributes, the workflow or script. Dispatch it with `gh workflow run official-nginx.yml --ref main`. The [script](../test/reference/official-nginx.sh) uses the official nginx 1.28.0 Alpine linux/amd64 image with its original entrypoint, command and automatic worker configuration. Windows uses `--image-user` to match Docker’s default guest UID 0. Omitting it reproduces the permission denial in the root-owned cache directory.

Both hosts need free loopback port 18080. Each container serves two requests before HUP and one after worker replacement. The check requires HTTP 200, identical pages, matching access log byte counts, graceful QUIT, clean worker and master exits, saved logs matching both streams and removal. The second container reuses the port with a read-only file at `/usr/share/nginx/html/index.html`.

Download into a fresh directory with `gh run download <id> -n official-nginx -D .tmp/official-nginx`. Run `bash test/reference/official-nginx.sh lxnt full` for both containers and `bash test/reference/official-nginx.sh lxnt startup` for separate cancellation coverage (137). Inspect streams, status and diagnostics under `.tmp/lxnt-nginx/`.

## Local OCI image

The [Linux reference](../test/reference/elf.sh) packages [oci.s](../test/fixtures/oci.s) and an old `state` file in a gzip layer. A tar layer removes `state` with a whiteout. Linux runs the ELF directly with the same argument and environment in a clean working directory. Windows checks the embedded ELF against that executable, runs twice with the same loaded image and twice via the CLI. Each invocation must find `state` missing, create it, write the environment value and read back `OK` on stdout with status 28. CI compares all nested layout files, including the pinned manifest.

## Static BusyBox

The Linux job caches the BusyBox executable under a key derived from `guests.json`. It checks the pinned SHA-256 before every execution, including cache hits. A digest mismatch fails the job. The observations and input hashes are regenerated on each run.

Full verification downloads [pinned guests](../test/reference/guests.json) on first use, caches them under `.tmp/guests/` and checks SHA-256 on every run. It uses Windows `tar.exe` for Alpine. Third-party executables stay outside Git. Linux traces BusyBox 1.35.0 under an empty environment as a non-root user without `/etc/busybox.conf`. Comparisons cover plain, empty and UTF-8 echo, binary stdin, EOF, a missing file, an empty directory, concatenation and directory sorting with two files imported in reverse order.

The HTTP case runs BusyBox `httpd -i -h .` against the same request and file. Linux uses standard streams. Windows sends the request over a real loopback connection and rebinds the port after exit. Both hosts check Date, Last-Modified and the time and size in ETag independently. The remaining response bytes, stderr and exit status must match.

## Alpine user space

Linux explicitly invokes musl from Alpine 3.22.8 and records both ELF digests. Windows verifies these digests and compares stdout, stderr, exit status and separate diagnostics for three echo cases and `sh -c 'printf "LXNT\n" && exit 37'`. The runner separately checks both musl RELRO requests, read-only pages and the writable byte after each range. A two-child shell pipeline checks `printf`, `read`, redirection to stderr, restoration of stdout and status 37. The redirection case truncates a file from a child, appends in the parent and reads back `LXNT!\n`.

In the external pipeline, the second child executes musl to load BusyBox `cat`. Linux uses hard links in the working directory so both hosts run the same command against a flat root. The CLI must exit 37 with empty streams and diagnostics. The runner compares `result.bin` byte for byte with Linux. A separate project-built PIE calls `add_seven(20)` via the PLT in `./libadd.so` and exits 27. The [Linux script](../test/reference/alpine.sh) builds both artifacts.

The Redis case uses the pinned Alpine 3.21 Redis 7.2.11 APK with the Alpine 3.22.8 loader and OpenSSL libraries. Both hosts check all four ELF digests. Run the version query after full verification with the following command. It uses a 20-million-instruction budget and a 15-second Windows test timeout. Server operation is a separate check.

```powershell
$root = '.tmp/guests/alpine'
.\.tmp\lxnt.exe exec --instructions 20000000 --executable "$root/usr/lib/libcrypto.so.3" --executable "$root/usr/lib/libssl.so.3" --executable "$root/usr/bin/redis-server" "$root/lib/ld-musl-x86_64.so.1" --library-path . ./redis-server --version
```

The [Alpine job](../test/reference/alpine.sh) starts Redis on loopback, checks SET and GET, saves `LXNT`, replaces it with `saved` and saves again. It writes `unsaved` before SHUTDOWN NOSAVE. A fresh server must return `saved`, shut down and release the port. The trace records both RDB replacements.

The [Windows CLI test](../internal/runner/redis_test.go) runs the same server through musl with `--publish 0:16379`, waits through idle polls and sends SET, GET and SHUTDOWN NOSAVE over three separate host connections. It checks the raw replies, EOF, status 0 and successful rebinding. Persistence is disabled in this case. To reproduce the server after full verification, use the same `$root` as above.

```powershell
.\.tmp\lxnt.exe exec --instructions 20000000 --publish 0:16379 --executable "$root/usr/lib/libcrypto.so.3" --executable "$root/usr/lib/libssl.so.3" --executable "$root/usr/bin/redis-server" "$root/lib/ld-musl-x86_64.so.1" --library-path . ./redis-server --bind 127.0.0.1 --port 16379 --save '' --appendonly no
```

Full verification also [assembles a single-layer Redis OCI layout](../internal/runner/image_test.go) from the verified server, loader and two OpenSSL libraries. The test checks the fixed manifest digest before repeating the three-connection check via `lxnt run`. This purpose-built flat image stays in the local guest cache.

The [persistence case](../internal/runner/redis_test.go) uses the same image and a fresh `--volume`. It repeats both Linux saves, checks for a single nonempty `dump.rdb` in the volume before shutdown and writes the unsaved value. After SHUTDOWN NOSAVE a second CLI process must retrieve `saved` before any new write. Both runs must exit 0 and release their ports. Automatic snapshots, AOF and power-loss recovery remain unverified.

The lifecycle case starts the same Redis image with separate `--state` and `--volume` directories. It checks the digest, address and budget, saves `LXNT` and overwrites the key. On Windows an open reader prevents replacing the volume archive. SAVE must return `-ERR`, GET must still return `unsaved` and no temporary archive may remain.

The test checks live logs, rejects removal while running and requests host cancellation. It checks CLI status 137 and the saved log bytes, removes the state and rebinds the port. A new process using the retained volume must recover `LXNT`. The two-layer example separately checks guest exit 28 and failure after one instruction.

The volume case runs the Alpine pipeline in an OCI image, removes the service state, then overwrites `result.bin` and exhausts the instruction budget. A third run reads the saved bytes with BusyBox `cat` and compares them to the Linux pipeline result.

### Interrupted Redis save

A local Windows runner probe wrapped the real volume save callback and closed the stop channel after the third successful archive replacement. The first SAVE committed a temporary RDB and then its final name. The second SAVE stopped after file sync, before rename. The reopened volume contained a 106-byte `dump.rdb` and a 109-byte `temp-1.rdb`. Redis returned the earlier value `previous` on restart. A subsequent SAVE left one `dump.rdb`. This controlled interruption is outside routine verification. It does not test a power failure.

## Docker CLI

The [Windows script](../test/reference/official-docker.sh) runs the pipe server, Docker CLI, Compose and the Redis client under the same temporary standard account. The server checks its own Windows token at startup.

Run `gh workflow run docker-pull.yml --ref main` for the [official image workflow](../.github/workflows/docker-pull.yml). Windows uses Docker CLI 27.5.1, Compose 2.40.1 and a new LXNT pipe with 100 million instructions per container. It downloads the Linux inputs and results without the OCI layouts. The API owner authorizes the three manifest references, one volume directory and the read-only test page.

1. Check the empty image list. Pull all three images from Docker Hub and inspect each by digest.
2. Run Alpine twice with `docker run --rm -i`. Compare both streams and exit codes with Linux and require an empty container list.
3. [Run Redis](../test/reference/official-redis.sh) twice on 127.0.0.1:16379 with the same volume. Compare the host client's replies with Linux and verify removal and volume cleanup.
4. [Run nginx](../test/reference/official-nginx.sh) twice on 127.0.0.1:18080, including the mounted page. Request HUP and QUIT, compare every HTTP body with Linux, check logs and remove both containers.
5. [Start Redis and nginx with Compose](../test/reference/official-compose.sh) from the pulled images. Run Alpine's shell on the project network, use `nc redis 6379` for PING and QUIT and fetch `http://nginx/` with wget. Check both services' logs and require empty project container and network lists after `compose down -v`.

Full verification downloads the [official Windows archive](https://download.docker.com/win/static/stable/x86_64/docker-27.5.1.zip) into `.tmp/docker-client`. The verifier checks SHA-256 for the archive and the extracted client. It runs Docker CLI 27.5.1 (9f9e405) with a temporary configuration. The [test](../internal/runner/docker_test.go) creates and selects a context, verifies `docker version` against the [API 1.47 schema](https://github.com/moby/moby/blob/v27.5.1/api/swagger.yaml) and rebinds the port after the API process exits. No Docker daemon or system installation is required.

The verifier also checks the SHA-256 of the [Compose 2.40.1 Windows plugin](https://github.com/docker/compose/releases/tag/v2.40.1) on every run. The temporary Docker config points to this plugin. Compose parses [two services](../test/compose.yaml) pinned to the locally assembled Redis manifest. With an unrelated service selected, `ps --all --quiet` must be empty. The read-only endpoint must reject `up --no-build --pull never --detach` at network creation after discovery.

With `api --pipe --image`, Compose creates the default network and two containers. Docker inspects both in the created state and filters networks by project label. After detached startup, the test checks the Redis ready message for each service. It discovers the two endpoints by service name with `compose port` and stores different values under the same key. It rejects removal while running, stops `cache` and verifies exit 137, retained logs and a successful GET from `queue`. After `compose down`, both resource lists must be empty and both ports reusable. This example checks host-side discovery.

`docker ps` must show the running Redis service and its assigned host port, then omit it after stop. The exited `hello` service must appear with `-a` and disappear when a project label does not match. Unsupported filters fail explicitly.

The client inspects the `hello` service by name and full ID. It checks the manifest reference, config digest, exit status 42 and running flag. An unknown name and a new service reusing the same directory must both fail.

`docker logs demo` must return `LXNT\n` on stdout and `ok\n` on stderr. The [multiplexed response](https://github.com/moby/moby/blob/v27.5.1/client/container_logs.go) sends saved stdout first, then stderr. The read-only `--state` endpoint rejects `--follow`. Cross-stream timing, timestamps and positive line counts are unsupported. The client checks rejection of `--tail 1`.

### Following logs

Use `docker logs --tail 0 --follow lxnt-demo-queue-1` for new output. LXNT records both stream positions before sending the response headers. Without `--follow`, or after exit, `--tail 0` returns an empty response.

In the [Compose test](../internal/runner/docker_test.go), `docker logs --follow lxnt-demo-queue-1` reads the saved Redis ready message over the private pipe. The test issues `SAVE` and waits for its error log before sending `SHUTDOWN NOSAVE`. Image sessions have no volume, so file synchronization fails and Redis returns `-ERR`. The client must receive the shutdown message, reach EOF and exit 0 with empty stderr. Its stdout must match a new snapshot byte for byte.

[HTTP tests](../internal/dockerapi/logs_test.go) check binary frames for both streams after an idle period and handler exit on disconnect. [Service tests](../internal/service/execution_test.go) check independent readers, blocked output, cancellation and the final bytes written during exit. Each reader tracks a position in each selected stream within the existing shared 16 MiB log budget.

### Session events

With `api --pipe`, open `docker --context lxnt events --filter type=network` before creating a network. Expect `create` and `destroy` with the same network ID. The [stream tests](../internal/dockerapi/events_test.go) cover live delivery after an idle period, client disconnect, replay and a blocked reader. Queries support `type` and `event` filters and Unix timestamps with up to nine fractional digits. A time bound requests replay from the last 256 events in this session. A reader that falls behind that window loses its connection. The read-only `--state` endpoint has no event stream.

After Compose teardown, the [Docker CLI test](../internal/runner/docker_test.go) replays the session through the private pipe. Each service must retain its ID and Compose labels across `create`, `start`, `die` and `destroy`. Host cancellation of `cache` reports 137. Redis `SHUTDOWN NOSAVE` on `queue` reports 0. The network must have one `create` and one `destroy`. A separate API test checks execution failure (125) and immediate removal.

The `label` filter matches event attributes. [Compose 2.40.1](https://github.com/docker/compose/blob/v2.40.1/pkg/compose/events.go) requests the project label and selects services locally. A bounded `compose events --json` replay for `queue` returns four records for `lxnt-demo` and none for another project. This client propagates the end of the stream as `EOF` on stderr and exits 1 in both cases. The test checks stdout, stderr and status separately. Use `docker events` for bounded replay with a successful exit.

### Waiting for containers

The Docker CLI test starts `docker wait lxnt-demo-cache-1 lxnt-demo-queue-1` before stopping either service. It expects two lines in argument order, 137 and 0, with empty stderr. [API tests](../internal/dockerapi/wait_test.go) cover `not-running`, `next-exit` and `removed`, cancellation, name reuse and execution errors. A created container is already non-running. A wait for its next exit completes on exit or removal. After exit, a new `next-exit` wait can complete only on removal because sessions do not support restart.

## Python client

In a local Redis session, close `queue.logs(stream=True)` after the ready message and verify that Redis still answers PING. Reopen with `stderr=False` and start another stream with `tail=0`. The first replayed startup. Both delivered the same SAVE failure and shutdown bytes. A simultaneous stderr-only stream ended empty. The full stream matched `queue.logs()` byte for byte. With `compose logs --follow --no-color --no-log-prefix queue`, Compose 2.40.1 appended a carriage return, a clear-line escape and `queue-1 exited with code 0` to those bytes and exited 0 with empty stderr.

The local Windows probe used Python 3.12 and Docker SDK for Python 7.1.0 against `api --pipe --state` for an exited two-layer OCI example. With the pipe URL as `base_url` and `version="auto"`, `docker.DockerClient` negotiated API 1.47. Ping, version, container lookup, running and all-container lists, exit 28 and log bytes `OK` passed. [Go regression tests](../internal/dockerapi/api_test.go) cover the SDK's explicit default query options. The Python client is outside routine verification.

With `api --pipe --image`, create the Redis project and call `client.api.wait` for the queue ID. Before startup, `not-running` returned 0. Concurrent `next-exit` and `removed` requests returned 0 after Redis shutdown and Compose teardown respectively. Replaying `client.events` with `since=0`, a finite `until`, `decode=True` and [array filters](https://github.com/docker/docker-py/blob/7.1.0/docker/utils/utils.py) for container type, the four actions and `com.docker.compose.service=queue` returned four events for that ID. Check the HTTP status when diagnosing empty streams. This client returned an empty iterator for a rejected filter.

After Compose create, `client.containers.list(all=True, filters={"label": "com.docker.compose.project=lxnt-demo"})` found both containers. Adding the queue service label selected its ID alone. The same project filter found one network through `client.networks.list`. Another project matched neither list. `client.images.list(filters={"dangling": False})` returned the pinned config ID and `True` returned no images.

## IDE client library

On Windows, [Microsoft's shared container client](https://github.com/microsoft/vscode-containers/tree/72b669ea2ae9e49afaae681098da183dc472dd5a/packages/vscode-container-client) 1.1.0 parsed version, info, the container list and a mount-free inspection. It interpreted the bare manifest digest in the foreground list as an image tag.

In an isolated VS Code 1.151.0 profile, [Container Tools](https://marketplace.visualstudio.com/items?itemName=ms-azuretools.vscode-containers) 2.5.3 used Docker CLI 27.5.1 and a temporary context targeting `api --pipe --state`. Run the two-layer example with `--state`, `--bind` pointing to the reference `sample.bin` and a new `--volume`. Refresh Containers, run Inspect and select the exited service. The read-only JSON matched the container ID, image ID, exit 28, read-only `/sample.bin` and writable volume at `/`. Each bound file has its own destination. Source paths are withheld. Old records without complete mount information omit `Mounts`. Attachment and debugging remain unverified.

With the pinned Redis layout selected by `--pipe --image`, refresh Images and run Inspect on the digest-only entry. The editor opened JSON with the expected config ID and manifest reference. The CLI test checks `dangling=false`, the container count before and after Compose create, and 9,082,880 uncompressed layer bytes. A state-only endpoint lists no images. If the OCI creation time is absent, Docker CLI reports a zero date and leaves the age blank.

To check [automatic refresh](https://github.com/microsoft/vscode-containers/blob/72b669ea2ae9e49afaae681098da183dc472dd5a/extensions/vscode-containers/src/tree/RefreshManager.ts), open Containers with grouping disabled and show the container name, state and status. The extension started `docker events` with a five-minute window. After 14 seconds idle, run Compose create, detached up, stop cache and down in a separate terminal. Without manual refresh, both Redis entries appeared as created, then running. Cache exited with 137 while queue kept running. Both entries disappeared after down. All four changes appeared within six seconds on the local host, before the one-minute poll.

## BuildKit

The [workflow](../.github/workflows/linux-reference.yml) builds the [scratch Dockerfile](../test/buildkit/Dockerfile) twice on a fresh [external Linux worker](architecture.md#external-image-builds). It checks the bundled hello ELF digest, fixes timestamps to epoch zero, checks that the second COPY step is cached and compares manifest digests. Windows verifies the pinned manifest, user, command and ELF bytes in both layouts. Both CLI runs must match the Linux stdout, stderr and exit 42.

Download the `buildkit` artifact from a trusted run to a new directory with `gh run download <run-id> -n buildkit -D .tmp/linux/buildkit`. Pass that directory to `-BuildKitLayouts`. The normal offline checks use the existing reference ZIPs.

## Portable CLI

`-Portable` tests a path-trimmed executable built with CGO disabled, then packages it with the project license and dependency notices. The [portable test](../test/portable.ps1) extracts to a new directory containing spaces and clears PATH for each child process. The two-layer image must print `OK` with empty stderr and exit 28 both directly and with `--state`. Separate invocations inspect the manifest digest, status and exit code, read back the same log bytes and remove the service. The test checks that the state directory is gone, removes the three installed files and requires the installation directory to be empty before removing it.

With `-Full -Portable`, the installed executable also starts `api --pipe --state` before service removal. The [pinned Docker CLI](../test/docker-client.ps1) connects directly to the printed pipe, with an isolated configuration and empty PATH. Its container ID, image ID, exit 28 and log bytes must match the local CLI. The test terminates the API process before removing the service and uninstalling. Docker stays outside the ZIP. Standalone `-Portable` requires no Docker download.

CI repeats the pipe check on a separate Windows Server 2025 hosted runner without checkout or Go setup. That runner downloads and verifies Docker CLI 27.5.1 separately. The test artifact expires after one day. The runner has preinstalled tools. This check does not establish clean consumer Windows installation, signing or upgrade behavior.

### Single executable

On Windows 10.0.26100 x64, a clean `807002e` build with Go 1.27.5 and `-Portable` produced a 6,970,075-byte ZIP containing a 12,235,264-byte executable, `LICENSE` and `THIRD-PARTY.txt`. Keep both notices in the distribution. The Go interpreter runs inside the executable. Supply the trusted OCI layout separately.

For the local check, extract just `lxnt.exe` into an empty directory. Use that directory as the working directory with an empty child PATH. Run the two-layer example with `--state` outside the directory, start `api --pipe --state` for that service and fetch its logs with Docker CLI 27.5.1. Guest output and Docker logs both contained exactly `OK`. The guest exited 28 and `rm` removed the service after the API stopped. The directory still contained one file.

`go version -m` reported `CGO_ENABLED=0` and `-trimpath=true`. LLVM's `llvm-objdump -p` listed `kernel32.dll` as the sole static DLL import. After the log request, the API process had also loaded other DLLs. All 12 DLLs in the process module list were under Windows System32. This observation covers that request on this host.

## Differential tests

1. Build an x86-64 fixture once. Record its source revision, build command, toolchain and Linux host version.
2. Run it on Linux and capture stdout and stderr as separate byte streams, plus the exit status or terminating signal.
3. Transfer the same artifact to Windows. Record the Windows build and selected backend. Reproduce the arguments, environment, input and working directory relevant to the test.
4. Compare the observations. Preserve byte offsets and the first differing syscall result when available. Keep runner diagnostics outside both streams. Treat a timeout as a failure.

Use explicit assertions for nondeterministic values. For example, check that two reads of the same process ID agree within one run. Never normalize an entire output stream to hide a mismatch.

## Test layers

- Unit tests cover register decoding, address bounds, error translation and descriptor ownership.
- Differential fixtures cover real Linux behavior. Include failures and successful calls.
- Application tests pin the image digest and exercise a user-visible operation, such as a Redis write followed by a read.
- Benchmarks record CPU, host build, backend and sample count. Separate cold and warm runs. Report latency distributions, peak memory and throughput with a named baseline.

Use [Linux Test Project](https://github.com/linux-test-project/ltp) and [gVisor syscall tests](https://github.com/google/gvisor/tree/master/test/syscalls/linux) to find relevant cases. Record prerequisites and skipped cases. A test that has never run on Windows remains unverified there.
