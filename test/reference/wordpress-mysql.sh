#!/usr/bin/env bash
set -euo pipefail

out=.tmp/wordpress-mysql
mkdir "$out"
revision=d3125a56d463b5274635f4b21f46b008628a0d61
curl -fsSL --max-time 30 "https://raw.githubusercontent.com/docker-library/docs/$revision/wordpress/compose.yaml" -o "$out/compose.yaml"
echo "73c4ac3f0d3b912c30da9a3c65337d6b77262a4a3104f8bd913307fe4e0e1db3  $out/compose.yaml" | sha256sum -c -
# MySQL 8.0.46 和 WordPress 7.2.0 Apache 的 linux/amd64 清单。
mysql=docker.io/library/mysql@sha256:62fb722c78b24245ddff1796a0fcee4a49cc5b87e0aaaf20c92d1da9e0a2497b
wordpress=docker.io/library/wordpress@sha256:71ccb7bfefe5f619dfc6180cb5b4ac4815bc76c039207ae12554ae6e06b94493
project=(docker compose -p lxnt-wp -f "$out/compose.yaml")
filter=(--filter label=com.docker.compose.project=lxnt-wp)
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
    LXNT_CHECK_PROGRESS=1 "$LXNT_CLI" api --pipe --instructions 24000000000 --forks 112 --threads 40 --dynamic-mib 528 --writable-mib 224 --cpu-vendor intel --cpu-level x86-64-v2 \
      --large-images --allow-image-search --allow-env MYSQL_DATABASE --allow-env MYSQL_USER --allow-env MYSQL_PASSWORD --allow-env MYSQL_RANDOM_ROOT_PASSWORD \
      --allow-env WORDPRESS_DB_HOST --allow-env WORDPRESS_DB_USER --allow-env WORDPRESS_DB_PASSWORD --allow-env WORDPRESS_DB_NAME \
      --forward "$wordpress" 8080:80 --volume-root "$out/volumes" --volume-count 2 --volume-entries 5120 \
      --allow-pull "$mysql" "$wordpress" > "$out/endpoint" &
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
pull() {
  echo "docker pull $1"
  docker pull "$1"
  docker tag "$1" "$2"
  docker image inspect "$2" | jq -e --arg id "$3" --arg ref "${1#*@}" '
    .[0] | select(.Id == $id and .Os == "linux" and .Architecture == "amd64" and
      any(.RepoDigests[]; endswith("@" + $ref))) |
    {Id,RepoDigests,Size,Config:(.Config|{User,Entrypoint,Cmd,WorkingDir,Volumes,Env})}'
}
db_image=sha256:6cd09145362dfe6831b14545de3d5fd6cc75c37cfd6ef8561429c1fc73518b39
web_image=sha256:8d51e1d9addece56aa666c4ad329eee1ad8c97c07aa2ad8393f37a5dbfaa09a5
pull "$mysql" mysql:8.0 "$db_image"
pull "$wordpress" wordpress "$web_image"

logs() {
  "${project[@]}" logs --no-color | sed '/GENERATED ROOT PASSWORD/d'
}
volume_progress() {
  # 失败后检查已提交的 ZIP 目录。只输出计数和已知里程碑，保留原来的失败状态。
  local archive summary
  for archive in "$out"/volumes/lxnt-volume-*/data/files.zip; do
    [[ -f $archive ]] || continue
    if summary=$("$(cygpath -u "$WINDIR")/System32/tar.exe" -tf "$archive" | awk '
      { sub(/\r$/, "") }
      $0 == "wp-config.php" { config++ }
      $0 == "ibdata1" { innodb++ }
      $0 == "mysql.ibd" { dictionary++ }
      /^performance_schema\/.*\.sdi$/ { schemas++ }
      $0 == "ca.pem" { ca++ }
      $0 == "server-cert.pem" { cert++ }
      END {
        printf "Volume entries=%d wp-config.php=%d ibdata1=%d mysql.ibd=%d performance_schema_sdi=%d ca.pem=%d server-cert.pem=%d\n",
          NR, config, innodb, dictionary, schemas, ca, cert
      }'); then
      echo "$summary"
    else
      echo "Volume inventory failed" >&2
    fi
  done
}
cleanup() {
  local id
  for id in $(docker ps -aq --no-trunc "${filter[@]}"); do
    docker inspect "$id" | jq '.[0] | {Name,Image,State,RestartCount,Mounts,Ports:.NetworkSettings.Ports}'
  done
  logs
  "${project[@]}" ps -a
  if [[ -n ${pid:-} ]]; then volume_progress; fi
  "${project[@]}" down -v
  if [[ -n ${pid:-} ]]; then kill "$pid"; fi
}
trap cleanup EXIT
for phase in publish read; do
  "${project[@]}" up -d --pull never
  db=$("${project[@]}" ps -q db)
  web=$("${project[@]}" ps -q wordpress)
  network=$(docker network ls -q "${filter[@]}")
  echo "$phase db=$db wordpress=$web network=$network"
  test -n "$db"
  test -n "$web"
  test -n "$network"
  docker inspect "$db" "$web" | jq -e --arg db "$db_image" --arg web "$web_image" '
    length == 2 and .[0].Image == $db and .[1].Image == $web and
    all(.[]; .HostConfig.RestartPolicy.Name == "always") and
    (["MYSQL_DATABASE=exampledb","MYSQL_USER=exampleuser","MYSQL_PASSWORD=examplepass","MYSQL_RANDOM_ROOT_PASSWORD=1"] - .[0].Config.Env == []) and
    (["WORDPRESS_DB_HOST=db","WORDPRESS_DB_USER=exampleuser","WORDPRESS_DB_PASSWORD=examplepass","WORDPRESS_DB_NAME=exampledb"] - .[1].Config.Env == []) and
    any(.[0].Mounts[]; .Type == "volume" and .Name == "lxnt-wp_db" and .Destination == "/var/lib/mysql" and .RW) and
    any(.[1].Mounts[]; .Type == "volume" and .Name == "lxnt-wp_wordpress" and .Destination == "/var/www/html" and .RW) and
    .[1].NetworkSettings.Ports["80/tcp"] == [{HostIp:"127.0.0.1",HostPort:"8080"}]'
  if [[ $phase == read ]]; then
    test "$old_db" != "$db"
    test "$old_web" != "$web"
  fi
  # 初始化期间的临时 MySQL 实例不监听 3306。
  for i in {1..240}; do
    logs > "$out/services.log"
    if grep -Eq 'db-.*ready for connections.*port: 3306([^0-9]|$)' "$out/services.log" &&
        grep -q 'wordpress-.*resuming normal operations' "$out/services.log"; then break; fi
    if (( i % 5 == 0 )); then
      docker inspect "$db" "$web" | jq -e 'all(.[]; .State.Status != "dead" and .State.Status != "exited")' >/dev/null
    fi
    sleep 1
  done
  grep -E 'db-.*ready for connections.*port: 3306([^0-9]|$)' "$out/services.log"
  grep 'wordpress-.*resuming normal operations' "$out/services.log"
  php test/reference/wordpress.php "$phase"
  logs > "$out/$phase.log"
  grep -E 'wordpress-.*GET .*\.txt HTTP/[^ ]+" 200 ' "$out/$phase.log"
  if [[ $phase == publish ]]; then
    old_db=$db
    old_web=$web
    "${project[@]}" down
  else
    "${project[@]}" down -v
  fi
  containers=$(docker ps -aq "${filter[@]}")
  networks=$(docker network ls -q "${filter[@]}")
  volumes=$(docker volume ls -q | sort)
  test -z "$containers"
  test -z "$networks"
  if [[ $phase == publish ]]; then
    test "$volumes" = $'lxnt-wp_db\nlxnt-wp_wordpress'
  else
    test -z "$volumes"
  fi
  php -r '$socket = stream_socket_server("tcp://127.0.0.1:8080") or exit(1); fclose($socket);'
  echo "Removed both containers and network $network. Rebound 127.0.0.1:8080. Remaining volumes: $volumes"
done
trap - EXIT
if [[ -n ${pid:-} ]]; then kill "$pid"; fi
