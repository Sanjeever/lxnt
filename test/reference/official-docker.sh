#!/usr/bin/env bash
set -euo pipefail
config=$(mktemp -d .tmp/docker-config-XXXXXX)
export DOCKER_CONFIG="$(cygpath -w "$config")"
unset DOCKER_CONTEXT DOCKER_API_VERSION
docker=.tmp/docker-client/docker/docker.exe
"$docker" --version
refs=()
for name in alpine redis nginx; do
  digest=$(sed -n 's/^digest=//p' "test/reference/official-$name.sh")
  [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
  refs+=("docker.io/library/$name@$digest")
done
mkdir .tmp/volumes
page=$(cygpath -aw .tmp/official-nginx/mounted/index.html)
test -f .tmp/official-nginx/mounted/index.html
options=(--instructions 100000000 --volume-root .tmp/volumes --allow-bind "$page" /usr/share/nginx/html/index.html)
MSYS_NO_PATHCONV=1 "$LXNT_CLI" api --pipe "${options[@]}" --allow-pull "${refs[@]}" > .tmp/endpoint &
pid=$!
trap 'kill "$pid"' EXIT
for i in {1..100}; do
  if grep -q '^npipe:////./pipe/lxnt-' .tmp/endpoint; then break; fi
  sleep 0.1
done
export DOCKER_HOST
DOCKER_HOST=$(cat .tmp/endpoint)
[[ $DOCKER_HOST == npipe:////./pipe/lxnt-* ]]
ids=$("$docker" image ls -q)
test -z "$ids"
for ref in "${refs[@]}"; do
  echo "docker pull $ref"
  status=0
  "$docker" pull "$ref" || status=$?
  echo "pull exit $status"
  test "$status" = 0
done
ids=$("$docker" image ls -q --no-trunc)
test "$(sort -u <<< "$ids" | wc -l)" = 3
for ref in "${refs[@]}"; do
  "$docker" image inspect "$ref" | jq -e --arg ref "$ref" '
    .[0] | select(.Os == "linux" and .Architecture == "amd64" and
      (.RepoDigests | index($ref)) != null and .Size > 0) |
    {Id, RepoDigests, Size, Entrypoint: .Config.Entrypoint, Cmd: .Config.Cmd}'
done
failed=0
for name in shell fresh; do
  status=0
  "$docker" run --rm -i "${refs[0]}" < ".tmp/linux/$name.stdin" \
    > ".tmp/$name.stdout" 2> ".tmp/$name.stderr" || status=$?
  echo "$status" > ".tmp/$name.status"
  echo "$name exit $status"
  cat ".tmp/$name.stdout"
  cat ".tmp/$name.stderr" >&2
  for field in status stdout stderr; do
    diff -u ".tmp/linux/$name.$field" ".tmp/$name.$field" || failed=1
  done
done
remaining=$("$docker" ps -aq)
test -z "$remaining"
test "$failed" = 0
PATH="$PWD/.tmp/docker-client/docker:$PATH" bash test/reference/official-redis.sh docker
volumes=$(ls -A .tmp/volumes)
test -z "$volumes"
PATH="$PWD/.tmp/docker-client/docker:$PATH" bash test/reference/official-nginx.sh docker full
jq -n --arg dir "$(cygpath -aw .tmp/docker-client/compose-2.40.1)" '{cliPluginsExtraDirs:[$dir]}' > "$config/config.json"
PATH="$PWD/.tmp/docker-client/docker:$PATH" bash test/reference/official-compose.sh docker
