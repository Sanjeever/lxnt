#!/usr/bin/env bash
set -euo pipefail

# docker.io/library/nginx:1.28.0-alpine, linux/amd64
digest=sha256:09ab424a8c788f8d0fe3a64429f6d19dfa526885c8609b748d0943a75dcb9f8c
image=docker.io/library/nginx@$digest
ref=.tmp/official-nginx
check=${2:-startup}
case "$check" in
  startup) requests=(1 2) ;;
  lifecycle) requests=(1 2 3) ;;
  *) echo "Unknown check: $check" >&2; exit 2 ;;
esac
echo "$image"
mkdir -p .tmp
case "${1:-}" in
  linux)
    test "$(uname -sm)" = "Linux x86_64"
    mkdir "$ref"
    out=$ref
    skopeo copy --preserve-digests "docker://$image" "oci:$ref/image"
    jq -e --arg pin "$digest" '.manifests | length == 1 and .[0].digest == $pin' "$ref/image/index.json"
    echo "${digest#sha256:}  $ref/image/blobs/sha256/${digest#sha256:}" | sha256sum -c -
    docker pull "$image"
    docker image inspect "$image" | jq '.[0].Config | {Entrypoint,Cmd,WorkingDir,User,Env,StopSignal}'
    state=$(docker create -p 127.0.0.1:18080:80 "$image")
    cli=docker
    trap 'docker rm -f "$state"' EXIT
    run=(docker start -a "$state")
    ;;
  lxnt)
    mkdir -p .tmp/lxnt-nginx
    out=$(mktemp -d .tmp/lxnt-nginx/run-XXXXXX)
    state=$out/state
    cli=$out/lxnt.exe
    trap 'if [[ -n ${pid:-} ]]; then kill "$pid" || true; fi; rm -f "$cli"' EXIT
    CGO_ENABLED=0 go build -o "$cli" ./cmd/lxnt
    run=("$cli" run --image-user --state "$state" --publish 18080:80 --instructions 100000000
         --digest "$digest" "$ref/image")
    ;;
  *) echo "Usage: $0 linux|lxnt [startup|lifecycle]" >&2; exit 2 ;;
esac

send_signal() {
  if [[ $cli == docker ]]; then
    docker kill --signal "$1" "$state"
  else
    "$cli" signal "$1" "$state"
  fi
}

wait_log() {
  for ((i=0; i<300; i++)); do
    if grep -Eq "$1" "$out/stderr"; then return 0; fi
    if ! kill -0 "$pid" 2>/dev/null; then break; fi
    sleep 0.1
  done
  echo "Missing nginx log: $1" >&2
  return 1
}

echo "$out"
LXNT_DIAGNOSTICS="$out/diag" "${run[@]}" >"$out/stdout" 2>"$out/stderr" &
pid=$!
ok=0
if wait_log 'start worker process [0-9]'; then
  for n in "${requests[@]}"; do
    if [[ $n == 3 ]]; then
      send_signal HUP || break
      wait_log 'reconfiguring' || break
      wait_log 'worker process [0-9]+ exited with code 0' || break
    fi
    curl -q --noproxy '*' --silent --show-error --max-time 10 --http1.1 -A LXNT \
      -o "$out/page$n" -w '%{http_code}\n' http://127.0.0.1:18080/ >"$out/http$n" || break
    cat "$out/http$n"
    ok=$n
  done
fi
if kill -0 "$pid" 2>/dev/null; then
  if [[ $1 == linux || $ok == 3 ]]; then
    if send_signal QUIT; then
      for ((i=0; i<300; i++)); do
        if ! kill -0 "$pid" 2>/dev/null; then break; fi
        sleep 0.1
      done
    fi
  fi
  if [[ $1 == lxnt ]] && kill -0 "$pid" 2>/dev/null; then
    # stop 取消解释器，用于清理，不能证明来宾已优雅退出。
    # 客户端断开时进程可能已因来宾故障退出。始终 wait 并打印独立诊断。
    if ! "$cli" stop "$state" && kill -0 "$pid" 2>/dev/null; then
      kill "$pid" || echo "nginx process ended during cleanup" >&2
    fi
  fi
fi
status=0
wait "$pid" || status=$?
unset pid
echo "$status" >"$out/status"
echo "nginx exit $status"
cat "$out/stdout"
# 重复的事件循环错误可达数万行。保留完整产物，控制 CI 日志长度。
if [[ $(wc -l <"$out/stderr") -gt 100 ]]; then
  head -n 80 "$out/stderr" >&2
  echo "Full stderr in artifact ($out/stderr)" >&2
  tail -n 20 "$out/stderr" >&2
else
  cat "$out/stderr" >&2
fi
if [[ $1 == lxnt ]]; then cat "$out/diag" >&2; fi
test "$ok" = "${#requests[@]}"
for n in "${requests[@]}"; do
  grep -Fxq 200 "$out/http$n"
  grep -Fq '<title>Welcome to nginx!</title>' "$out/page$n"
  if [[ $1 == lxnt ]]; then cmp "$ref/page$n" "$out/page$n"; fi
done
cmp "$out/page1" "$out/page2"
test "$(grep -Fc '"GET / HTTP/1.1" 200 ' "$out/stdout")" = "${#requests[@]}"
if [[ $check == lifecycle ]]; then
  cmp "$out/page1" "$out/page3"
  grep -q 'SIGHUP' "$out/stderr"
  grep -q 'SIGQUIT' "$out/stderr"
  grep -q 'gracefully shutting down' "$out/stderr"
  awk '/reconfiguring/ {reload=1} /start worker process [0-9]/ {if (reload && !seen[$NF]) new=1; seen[$NF]=1}
       END {exit !new}' "$out/stderr"
  test "$status" = 0
  "$cli" logs "$state" >"$out/logs" 2>"$out/errors"
  cmp "$out/stdout" "$out/logs"
  cmp "$out/stderr" "$out/errors"
fi
if [[ $1 == linux ]]; then
  test "$status" = 0
  test "$(docker inspect -f '{{.State.ExitCode}}' "$state")" = 0
else
  if [[ $check == startup ]]; then test "$status" = 137; fi
  echo '127.0.0.1:18080' | diff -u - "$out/diag"
  "$cli" rm "$state"
  test ! -e "$state"
fi
