#!/usr/bin/env bash
set -euo pipefail

pin() {
  local digest
  digest=$(sed -n 's/^digest=//p' "test/reference/official-$1.sh")
  [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]] || return 1
  echo "docker.io/library/$1@$digest"
}

case "$1" in
  linux) test "$(uname -sm)" = "Linux x86_64" ;;
  docker) [[ $DOCKER_HOST == npipe:////./pipe/lxnt-* ]] ;;
  *) exit 2 ;;
esac
out=$(mktemp -d .tmp/compose-XXXXXX)
alpine=$(pin alpine)
REDIS_IMAGE=$(pin redis)
NGINX_IMAGE=$(pin nginx)
export REDIS_IMAGE NGINX_IMAGE
docker compose version
project=(docker compose -f test/official-compose.yaml)
trap '"${project[@]}" down -v' EXIT
"${project[@]}" up --detach --no-build --pull never
for ((i=0; i<60; i++)); do
  "${project[@]}" logs --no-color > "$out/logs"
  if grep -q 'Ready to accept connections' "$out/logs" && grep -Eq 'start worker process [0-9]' "$out/logs"; then break; fi
  sleep 0.5
done
cat "$out/logs"
grep -q 'Ready to accept connections' "$out/logs"
grep -Eq 'start worker process [0-9]' "$out/logs"
containers=$(docker ps -aq --filter label=com.docker.compose.project=lxnt-official)
networks=$(docker network ls -q --filter label=com.docker.compose.project=lxnt-official)
test "$(sort -u <<< "$containers" | grep -c .)" = 2
test "$(grep -c . <<< "$networks")" = 1
docker run --rm -i --network lxnt-official_default "$alpine" > "$out/redis" <<'EOF'
set -e
printf 'PING\r\nQUIT\r\n' | nc redis 6379
EOF
cat "$out/redis"
printf '+PONG\r\n+OK\r\n' | cmp - "$out/redis"
docker run --rm -i --network lxnt-official_default "$alpine" > "$out/page" <<'EOF'
set -e
wget -q -O - http://nginx/
EOF
cmp .tmp/official-nginx/page1 "$out/page"
"${project[@]}" logs --no-color > "$out/logs"
cat "$out/logs"
grep -q 'Ready to accept connections' "$out/logs"
grep -Fq '"GET / HTTP/1.1" 200 ' "$out/logs"
"${project[@]}" down -v
trap - EXIT
containers=$(docker ps -aq --filter label=com.docker.compose.project=lxnt-official)
networks=$(docker network ls -q --filter label=com.docker.compose.project=lxnt-official)
test -z "$containers"
test -z "$networks"
echo 'Compose cleanup verified: no project containers or networks remain'
