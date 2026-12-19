#!/usr/bin/env bash
set -euo pipefail

# docker.io/library/redis:7.2.11-alpine, linux/amd64
digest=sha256:1cd18c9774579b583415e2a1ce464f183e5ed15203c5d8195dcfc6b9dc710cd1
image=docker.io/library/redis@$digest
ref=.tmp/official-redis
echo "$image"
mkdir -p .tmp
client_command=(go run test/reference/redis-client.go)
if [[ -n ${LXNT_REDIS_CLIENT:-} ]]; then client_command=("$LXNT_REDIS_CLIENT"); fi
case "${1:-}" in
  linux|docker)
    if [[ $1 == linux ]]; then
      test "$(uname -sm)" = "Linux x86_64"
      mkdir "$ref"
      out=$ref
      skopeo copy --preserve-digests "docker://$image" "oci:$ref/image"
      jq -e --arg pin "$digest" '.manifests | length == 1 and .[0].digest == $pin' "$ref/image/index.json"
      echo "${digest#sha256:}  $ref/image/blobs/sha256/${digest#sha256:}" | sha256sum -c -
      docker pull "$image"
    else
      [[ $DOCKER_HOST == npipe:////./pipe/lxnt-* ]]
      out=$(mktemp -d .tmp/docker-redis-XXXXXX)
      export MSYS_NO_PATHCONV=1
    fi
    docker image inspect "$image" | jq -e '.[0].Config | {Entrypoint,Cmd,WorkingDir,Volumes,User,Env}'
    volume=$(docker volume create)
    state=lxnt-redis-$volume
    cli=docker
    trap 'docker rm -f "$state" 2>/dev/null || true; docker volume rm "$volume"' EXIT
    run=(docker run --name "$state" -p 127.0.0.1:16379:6379 -v "$volume:/data" "$image")
    ;;
  lxnt)
    if [[ $# == 1 ]]; then
      bash "$0" lxnt default
      exec bash "$0" lxnt --image-user
    fi
    mkdir -p .tmp/lxnt-redis
    out=$(mktemp -d .tmp/lxnt-redis/run-XXXXXX)
    state=$out/state
    cli=${LXNT_CLI:-$out/lxnt.exe}
    trap 'if [[ -n ${pid:-} ]]; then kill "$pid" || true; fi; rm -f "$out/lxnt.exe"' EXIT
    if [[ -z ${LXNT_CLI:-} ]]; then CGO_ENABLED=0 go build -o "$cli" ./cmd/lxnt; fi
    echo "Guest identity: $2"
    run=("$cli" run)
    if [[ $2 == --image-user ]]; then run+=(--image-user); else test "$2" = default; fi
    run+=(--state "$state" --volume "$out/volume" --publish 16379:6379
         --instructions 100000000 --digest "$digest" "$ref/image")
    ;;
  *) echo "Usage: $0 linux|lxnt|docker" >&2; exit 2 ;;
esac

echo "$out"
for phase in save recover; do
  base=$out/$phase
  LXNT_DIAGNOSTICS="$base.diag" "${run[@]}" >"$base.stdout" 2>"$base.stderr" &
  pid=$!
  ready=0
  for ((i=0; i<300; i++)); do
    if ! kill -0 "$pid" 2>/dev/null; then break; fi
    if grep -q 'Ready to accept connections' "$base.stdout"; then
      ready=1
      break
    fi
    sleep 0.1
  done
  client=1
  if [[ $ready == 1 ]]; then
    client=0
    "${client_command[@]}" "$phase" | tee "$base.replies" || client=$?
  fi
  if [[ $client != 0 ]] && kill -0 "$pid" 2>/dev/null; then
    echo "Redis readiness or client failure" >&2
    kill "$pid"
  fi
  status=0
  wait "$pid" || status=$?
  unset pid
  echo "$status" > "$base.status"
  echo "$phase exit $status"
  cat "$base.stdout"
  cat "$base.stderr" >&2
  if [[ $1 == lxnt ]]; then cat "$base.diag" >&2; fi
  if [[ $1 == docker && $status != 0 ]]; then
    docker container inspect "$state" | jq '.[0].State' >&2
  fi
  test "$status" = 0
  test "$client" = 0
  "$cli" logs "$state" >"$base.logs" 2>"$base.errors"
  cmp "$base.stdout" "$base.logs"
  cmp "$base.stderr" "$base.errors"
  grep -q 'User requested shutdown' "$base.logs"
  if [[ $phase == save ]]; then
    grep -q 'DB saved on disk' "$base.logs"
  else
    grep -q 'Done loading RDB, keys loaded: 1, keys expired: 0' "$base.logs"
  fi
  "$cli" rm "$state"
  if [[ $1 == lxnt ]]; then
    test ! -e "$state"
    echo '127.0.0.1:16379' | diff -u - "$base.diag"
  elif [[ $1 == docker ]]; then
    remaining=$(docker ps -aq)
    test -z "$remaining"
  fi
  if [[ $1 != linux ]]; then
    diff -u "$ref/$phase.replies" "$base.replies"
  fi
done
