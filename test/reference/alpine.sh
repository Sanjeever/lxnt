#!/usr/bin/env bash
set -euo pipefail

ALPINE_URL=$(jq -er .alpine.url test/reference/guests.json)
ALPINE_SHA256=$(jq -er .alpine.sha256 test/reference/guests.json)
mkdir -p .tmp/alpine .tmp/results
cd .tmp/alpine
curl -fsSL --proto '=https' --max-time 60 "$ALPINE_URL" -o root.tar.gz
echo "$ALPINE_SHA256  root.tar.gz" | sha256sum --check
tar -xzf root.tar.gz ./bin/busybox ./lib/ld-musl-x86_64.so.1 ./etc/alpine-release
uname -srmo
cat etc/alpine-release
sha256sum bin/busybox lib/ld-musl-x86_64.so.1 | tee ../results/guests.sha256
readelf -hW -lW -dW bin/busybox lib/ld-musl-x86_64.so.1

tracer=$(command -v strace)
observe() {
  local name=$1 expected=$2 status=0
  shift 2
  timeout 5s env -i "$tracer" -f -o "$name.trace" ./lib/ld-musl-x86_64.so.1 ./bin/busybox "$@" \
    >"../results/$name.out" 2>"../results/$name.err" || status=$?
  cat "$name.trace"
  printf '%s\n' "$status" >"../results/$name.status"
  echo "$name exited with $status"
  test "$status" -eq "$expected"
  if [[ "$name" == builtins ]]; then
    printf 'LXNT\n' | cmp - "../results/$name.err"
  else
    test ! -s "../results/$name.err"
  fi
}
observe echo 0 echo LXNT
printf 'LXNT\n' | cmp - ../results/echo.out
observe empty 0 echo
printf '\n' | cmp - ../results/empty.out
observe utf8 0 echo -n 'Hello, LXNT' '你好'
printf 'Hello, LXNT 你好' | cmp - ../results/utf8.out
observe shell 37 sh -c 'printf "LXNT\n" && exit 37'
printf 'LXNT\n' | cmp - ../results/shell.out
observe builtins 37 sh -c 'printf "LXNT\n" | { read line && echo "$line" >&2 && echo done && exit 37; }'
printf 'done\n' | cmp - ../results/builtins.out
observe redirect 37 sh -c 'echo OLD-DATA >output.bin && printf "LXNT\n" | { read line && printf "%s" "$line" >output.bin; } && echo "!" >>output.bin && read value <output.bin && echo "$value" && exit 37'
printf 'LXNT!\n' | cmp - output.bin
cmp output.bin ../results/redirect.out
observe pipeline 37 sh -c 'printf "LXNT\n" | ./lib/ld-musl-x86_64.so.1 ./bin/busybox cat >result.bin && exit 37'
test ! -s ../results/pipeline.out
printf 'LXNT\n' | cmp - result.bin
