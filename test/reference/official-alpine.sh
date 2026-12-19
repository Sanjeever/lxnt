#!/usr/bin/env bash
set -euo pipefail

# Alpine 3.22.8, docker.io/library/alpine:3.22, linux/amd64
digest=sha256:9db2934886712d877c932e07249c75a59e6ca27adfbccc05261987a17bef2d63
image=docker.io/library/alpine@$digest
ref=.tmp/official-alpine
echo "$image"

case "${1:-}" in
  linux)
    test "$(uname -sm)" = "Linux x86_64"
    mkdir -p .tmp
    mkdir "$ref"
    skopeo copy --preserve-digests "docker://$image" "oci:$ref/image"
    jq -e --arg pin "$digest" '.manifests | length == 1 and .[0].digest == $pin' "$ref/image/index.json"
    echo "${digest#sha256:}  $ref/image/blobs/sha256/${digest#sha256:}" | sha256sum -c -
    docker pull "$image"
    docker image inspect "$image" | jq -e '.[0].Config | select(.User == "") | {User,Entrypoint,Cmd,WorkingDir,Env,Volumes}'
    cat > "$ref/shell.stdin" <<'EOF'
set -e
cat /etc/os-release
ls /
printf 'LXNT\n' | cat > /tmp/lxnt-check
cat /tmp/lxnt-check
exit 37
EOF
    echo 'test ! -e /tmp/lxnt-check' > "$ref/fresh.stdin"
    for name in shell fresh; do
      status=0
      docker run --rm -i "$image" < "$ref/$name.stdin" > "$ref/$name.stdout" 2> "$ref/$name.stderr" || status=$?
      echo "$status" > "$ref/$name.status"
      echo "$name exit $status"
      cat "$ref/$name.stdout"
      cat "$ref/$name.stderr" >&2
    done
    test "$(cat "$ref/shell.status")" = 37
    test "$(cat "$ref/fresh.status")" = 0
    ;;
  lxnt)
    if [[ $# == 1 ]]; then
      bash "$0" lxnt default
      exec bash "$0" lxnt --image-user
    fi
    options=(run)
    if [[ $2 == --image-user ]]; then options+=(--image-user); else test "$2" = default; fi
    mkdir -p .tmp/lxnt-alpine
    actual=$(mktemp -d .tmp/lxnt-alpine/run-XXXXXX)
    echo "$actual $2"
    cli=${LXNT_CLI:-$actual/lxnt.exe}
    if [[ -z ${LXNT_CLI:-} ]]; then
      trap 'rm -f "$cli"' EXIT
      CGO_ENABLED=0 go build -o "$cli" ./cmd/lxnt
    fi
    failed=0
    for name in shell fresh; do
      status=0
      LXNT_DIAGNOSTICS="$actual/$name.diag" "$cli" "${options[@]}" --digest "$digest" "$ref/image" \
        < "$ref/$name.stdin" > "$actual/$name.stdout" 2> "$actual/$name.stderr" || status=$?
      echo "$status" > "$actual/$name.status"
      echo "$name exit $status"
      if [[ ! -f "$actual/$name.diag" ]]; then
        cat "$actual/$name.stderr" >&2
        exit 1
      fi
      cat "$actual/$name.diag" >&2
      if [[ -s "$actual/$name.diag" ]]; then failed=1; fi
      for field in status stdout stderr; do
        diff -u "$ref/$name.$field" "$actual/$name.$field" || failed=1
      done
    done
    exit "$failed"
    ;;
  *) echo "Usage: $0 linux|lxnt" >&2; exit 2 ;;
esac
