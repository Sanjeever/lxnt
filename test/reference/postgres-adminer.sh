#!/usr/bin/env bash
set -euo pipefail

out=.tmp/postgres-adminer
mkdir "$out"
revision=62b61480e2ee79e7e000a41a00a1700ba98f5286
curl -fsSL --max-time 30 "https://raw.githubusercontent.com/docker-library/docs/$revision/postgres/compose.yaml" -o "$out/compose.yaml"
echo "0b67bd935dd8449d3b52bd8ac2f22139b9d1f49896c629af5ff0446d59e3b168  $out/compose.yaml" | sha256sum -c -
postgres=docker.io/library/postgres@sha256:daf0de86e8e4383cbd4ed02785a77d0e86968feb0610c6e928720394a5d1f372
adminer=docker.io/library/adminer@sha256:ef2a70227480e583703dd78f3b2bdc47d2a74053599c3110e36e11c889028248
project=(docker compose -p lxnt-postgres -f "$out/compose.yaml")
unset DOCKER_CONTEXT DOCKER_API_VERSION
mkdir "$out/config"
export DOCKER_CONFIG="$PWD/$out/config"
case "$1" in
  linux)
    test "$DOCKER_HOST" = "unix://$PWD/.tmp/engine.sock"
    ;;
  windows)
    export PATH="$PWD/.tmp/docker-client/docker:$PATH"
    export DOCKER_CONFIG="$(cygpath -aw "$out/config")"
    jq -n --arg dir "$(cygpath -aw .tmp/docker-client/compose-2.40.1)" '{cliPluginsExtraDirs:[$dir]}' > "$out/config/config.json"
    mkdir "$out/volumes"
    "$LXNT_CLI" api --pipe --instructions 2400000000 --forks 48 --dynamic-mib 224 --writable-mib 32 --cpu-vendor intel --large-images --allow-env POSTGRES_PASSWORD \
      --forward "$adminer" 8080:8080 --volume-root "$out/volumes" --volume-entries 1024 \
      --allow-pull "$postgres" "$adminer" > "$out/endpoint" &
    pid=$!
    trap 'kill "$pid"' EXIT
    for i in {1..100}; do
      if grep -q '^npipe:////./pipe/lxnt-' "$out/endpoint"; then break; fi
      sleep 0.1
    done
    export DOCKER_HOST
    DOCKER_HOST=$(cat "$out/endpoint")
    [[ $DOCKER_HOST == npipe:////./pipe/lxnt-* ]]
    ;;
  *) exit 2 ;;
esac
docker --version
docker compose version
ids=$(docker image ls -q)
test -z "$ids"
for ref in "$postgres" "$adminer"; do
  echo "docker pull $ref"
  status=0
  docker pull "$ref" || status=$?
  echo "pull exit $status"
  test "$status" = 0
  name=${ref%@*}
  name=${name##*/}
  docker tag "$ref" "$name"
  id=$(docker image inspect -f '{{.Id}}' "$ref")
  docker image inspect "$name" | jq -e --arg id "$id" --arg digest "${ref#*@}" '
    .[0] | select(.Id == $id and .Os == "linux" and .Architecture == "amd64" and
      any(.RepoDigests[]; endswith("@" + $digest))) |
    {Id,RepoDigests,Size,Config:(.Config|{User,Entrypoint,Cmd,WorkingDir,Volumes,Env})}'
done

diagnose() {
  local ids id
  ids=$(docker ps -aq --no-trunc --filter label=com.docker.compose.project=lxnt-postgres) || return 1
  for id in $ids; do
    docker inspect "$id" | jq -e '.[0] | {Name,Image,State,RestartCount,Mounts,Ports:.NetworkSettings.Ports}' || return 1
    docker logs "$id" || return 1
  done
}

cleanup() {
  if [[ $? != 0 && -n ${pid:-} ]]; then
    diagnose || echo "Could not collect all container diagnostics" >&2
  fi
  "${project[@]}" down -v
  if [[ -n ${pid:-} ]]; then kill "$pid"; fi
}
trap cleanup EXIT
"${project[@]}" up -d --pull never
db=$("${project[@]}" ps -q db)
web=$("${project[@]}" ps -q adminer)
echo "Compose running IDs db=$db adminer=$web"
test -n "$db"
test -n "$web"
if [[ $1 == linux ]]; then
  web_pid=$(docker inspect -f '{{.State.Pid}}' "$web")
  echo "Adminer process credentials on the disposable Linux engine"
  grep -E '^(Uid|Gid|Groups):' "/proc/$web_pid/status"
fi
docker inspect "$db" "$web" | jq -e \
  --arg db "$(docker image inspect -f '{{.Id}}' "$postgres")" \
  --arg web "$(docker image inspect -f '{{.Id}}' "$adminer")" '
  length == 2 and .[0].Image == $db and .[1].Image == $web and
  all(.[]; .HostConfig.RestartPolicy.Name == "always") and
  .[0].HostConfig.ShmSize == 134217728 and
  (.[0].Config.Env | index("POSTGRES_PASSWORD=example") != null) and
  .[1].NetworkSettings.Ports["8080/tcp"] == [{HostIp:"127.0.0.1",HostPort:"8080"}]'
volumes=$(docker inspect "$db" "$web" | jq -er '.[].Mounts[] | select(.Type == "volume") | .Name')
network=$(docker network ls -q --filter label=com.docker.compose.project=lxnt-postgres)
test -n "$network"
expected=1
for phase in commit read; do
  if [[ $phase == read ]]; then
    before=$(docker inspect -f '{{.State.StartedAt}}' "$db")
    "${project[@]}" restart db
    test "$("${project[@]}" ps -q db)" = "$db"
    test "$(docker inspect -f '{{.State.StartedAt}}' "$db")" != "$before"
    expected=2
  fi
  polls=90
  if [[ $1 == windows && $phase == commit ]]; then polls=270; fi
  for ((i=1; i<=polls; i++)); do
    "${project[@]}" logs --no-color db > "$out/db.log"
    # 初始化时的临时数据库只监听 Unix 套接字，不能作为应用就绪信号。
    ready=$(awk '/PostgreSQL init process complete/ {init=1} init && /database system is ready to accept connections/ {n++} END {print n+0}' "$out/db.log")
    if [[ $ready == "$expected" ]]; then break; fi
    if [[ $1 == windows ]] && ((i % 10 == 0)); then
      state=$(docker inspect -f '{{.State.Status}}' "$db")
      if ((i % 90 == 0)); then echo "Database after $i checks: $state, ready count $ready"; fi
      if [[ $state == exited || $state == dead ]]; then break; fi
    fi
    sleep 1
  done
  if [[ $ready != "$expected" ]]; then cat "$out/db.log"; exit 1; fi
  php test/reference/adminer.php "$phase"
done
"${project[@]}" logs --no-color > "$out/services.log"
cat "$out/services.log"
grep -q 'database system is ready to accept connections' "$out/services.log"
grep -E 'adminer.*POST /' "$out/services.log"
"${project[@]}" down -v
trap - EXIT
containers=$(docker ps -aq --filter label=com.docker.compose.project=lxnt-postgres)
networks=$(docker network ls -q --filter label=com.docker.compose.project=lxnt-postgres)
remaining=$(docker volume ls -q)
test -z "$containers"
test -z "$networks"
for volume in $volumes; do
  if grep -Fxq "$volume" <<< "$remaining"; then exit 1; fi
done
php -r '$socket = stream_socket_server("tcp://127.0.0.1:8080") or exit(1); fclose($socket);'
echo "Removed containers, network $network and volumes $volumes. Rebound 127.0.0.1:8080."
if [[ -n ${pid:-} ]]; then kill "$pid"; fi
