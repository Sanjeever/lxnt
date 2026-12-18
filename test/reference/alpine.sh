#!/usr/bin/env bash
set -euo pipefail

ALPINE_URL=$(jq -er .alpine.url test/reference/guests.json)
ALPINE_SHA256=$(jq -er .alpine.sha256 test/reference/guests.json)
REDIS_URL=$(jq -er .redis.url test/reference/guests.json)
REDIS_SHA256=$(jq -er .redis.sha256 test/reference/guests.json)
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
ln lib/ld-musl-x86_64.so.1 ld-musl-x86_64.so.1
ln bin/busybox busybox
observe pipeline 37 sh -c 'printf "LXNT\n" | ./ld-musl-x86_64.so.1 ./busybox cat >result.bin && exit 37'
test ! -s ../results/pipeline.out
printf 'LXNT\n' | cmp - result.bin
cp result.bin ../results/

as --64 -o library.o <<'ASM'
.text
.global add_seven
add_seven:
    lea 7(%rdi), %eax
    ret
.section .note.GNU-stack,"",@progbits
ASM
as --64 -o caller.o <<'ASM'
.text
.global _start
_start:
    mov $20, %edi
    call add_seven@PLT
    mov %eax, %edi
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
ASM
ld -shared -soname ./libadd.so -o libadd.so library.o
ld -pie --dynamic-linker ./ld-musl-x86_64.so.1 -o caller caller.o ./libadd.so
readelf -dW caller
status=0
timeout 5s env -i "$tracer" -o shared.trace ./caller >../results/shared.out 2>../results/shared.err || status=$?
cat shared.trace
printf '%s\n' "$status" >../results/shared.status
test "$status" -eq 27
test ! -s ../results/shared.out
test ! -s ../results/shared.err
cp caller libadd.so ../results/

curl -fsSL --proto '=https' --max-time 60 "$REDIS_URL" -o redis.apk
echo "$REDIS_SHA256  redis.apk" | sha256sum --check
tar --ignore-zeros -xzf redis.apk usr/bin/redis-server usr/bin/redis-cli
tar -xzf root.tar.gz ./usr/lib/libcrypto.so.3 ./usr/lib/libssl.so.3
sha256sum usr/bin/redis-server usr/lib/libcrypto.so.3 usr/lib/libssl.so.3 | tee ../results/redis.sha256
readelf -dW usr/bin/redis-server
ln usr/bin/redis-server redis-server
ln usr/lib/libcrypto.so.3 libcrypto.so.3
ln usr/lib/libssl.so.3 libssl.so.3
status=0
timeout 5s env -i "$tracer" -o redis.trace ./ld-musl-x86_64.so.1 --library-path . ./redis-server --version \
  >../results/redis.out 2>../results/redis.err || status=$?
cat redis.trace
printf '%s\n' "$status" >../results/redis.status
cat ../results/redis.out
test "$status" -eq 0
grep -F 'Redis server v=7.2.11 ' ../results/redis.out
test ! -s ../results/redis.err

# Linux service baseline. Keep the server log and syscall trace out of the portable snapshots.
port=16379
start_server() {
  local name=$1
  timeout -k 2s 15s env -i "$tracer" -f -o "$name.trace" ./ld-musl-x86_64.so.1 --library-path . ./redis-server \
    --bind 127.0.0.1 --port "$port" --save '' --appendonly no >"$name.log" 2>&1 &
  server=$!
  for attempt in {1..100}; do
    if grep -q 'Ready to accept connections' "$name.log"; then break; fi
    if ! kill -0 "$server" 2>/dev/null; then break; fi
    sleep 0.05
  done
  cat "$name.log"
  grep -q 'Ready to accept connections' "$name.log"
}
client() {
  timeout 3s env -i ./ld-musl-x86_64.so.1 --library-path . ./usr/bin/redis-cli --raw -h 127.0.0.1 -p "$port" "$@"
}
test ! -e dump.rdb
start_server server
client SET lxnt-key LXNT | grep -Fx OK
client GET lxnt-key | grep -Fx LXNT
client SAVE | grep -Fx OK
test -s dump.rdb
client SET lxnt-key saved | grep -Fx OK
client SAVE | grep -Fx OK
client SET lxnt-key unsaved | grep -Fx OK
client SHUTDOWN NOSAVE
wait "$server"
grep -m 60 -E 'epoll_create|epoll_ctl|epoll_wait|epoll_pwait|socket\(|bind\(|listen\(|accept\(|clone\(' server.trace
grep -E 'dump\.rdb|temp-.*\.rdb|fsync\(|fdatasync\(|rename\(|open\("\."' server.trace
start_server restart
client GET lxnt-key | grep -Fx saved
client SHUTDOWN NOSAVE
wait "$server"
grep -E 'dump\.rdb' restart.trace
listeners=$(ss -H -ltn "sport = :$port")
test -z "$listeners"
echo "Redis exited and released loopback port $port"
