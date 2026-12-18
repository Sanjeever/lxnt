#!/usr/bin/env bash
set -euo pipefail

BUSYBOX_URL=$(jq -er .busybox.url test/reference/guests.json)
BUSYBOX_SHA256=$(jq -er .busybox.sha256 test/reference/guests.json)
mkdir -p .tmp/results
if [[ ! -f .tmp/busybox ]]; then
  curl -fsSL --proto '=https' --max-time 60 "$BUSYBOX_URL" -o .tmp/busybox.part
  mv .tmp/busybox.part .tmp/busybox
fi
echo "$BUSYBOX_SHA256  .tmp/busybox" | sha256sum --check
chmod u+x .tmp/busybox
uname -srmo
id
readelf -hW -lW .tmp/busybox

test "$(id -u)" -ne 0
test ! -e /etc/busybox.conf
tracer=$(command -v strace)
"$tracer" --version
observe_echo() {
  local name=$1 status=0
  shift
  timeout 5s env -i "$tracer" -o ".tmp/$name.trace" .tmp/busybox echo "$@" \
    >".tmp/results/$name.out" 2>".tmp/results/$name.err" || status=$?
  cat ".tmp/$name.trace"
  printf '%s\n' "$status" >".tmp/results/$name.status"
  test "$status" -eq 0
  test ! -s ".tmp/results/$name.err"
}
observe_echo plain LXNT
observe_echo empty
observe_echo utf8 -n 'Hello, LXNT' '你好'
printf 'LXNT\n' | cmp - .tmp/results/plain.out
printf '\n' | cmp - .tmp/results/empty.out
printf 'Hello, LXNT 你好' | cmp - .tmp/results/utf8.out

observe_cat() {
  local name=$1 expected=$2 status=0
  shift 2
  timeout 5s env -i "$tracer" -o ".tmp/$name.trace" .tmp/busybox cat "$@" \
    >".tmp/results/$name.out" 2>".tmp/results/$name.err" || status=$?
  cat ".tmp/$name.trace"
  printf '%s\n' "$status" >".tmp/results/$name.status"
  test "$status" -eq "$expected"
}
printf 'LXNT\x00\xff\r\n' | observe_cat pipe 0
printf 'LXNT\x00\xff\r\n' | cmp - .tmp/results/pipe.out
test ! -s .tmp/results/pipe.err
printf '' | observe_cat eof 0
test ! -s .tmp/results/eof.out
test ! -s .tmp/results/eof.err
observe_cat missing 1 missing
test ! -s .tmp/results/missing.out
grep -F 'No such file or directory' .tmp/results/missing.err

mkdir .tmp/empty
cd .tmp/empty
status=0
timeout 5s env -i "$tracer" -o ../listing.trace ../busybox ls -a . \
  >../results/listing.out 2>../results/listing.err || status=$?
cat ../listing.trace
printf '%s\n' "$status" >../results/listing.status
test "$status" -eq 0
printf '.\n..\n' | cmp - ../results/listing.out
test ! -s ../results/listing.err
cd ../..

mkdir .tmp/files
cd .tmp/files
printf 'LXNT\x00\xff\r\n' >sample.bin
printf 'second\n' >second.txt
chmod 444 sample.bin second.txt
cp sample.bin second.txt ../results/
observe_files() {
  local name=$1 status=0
  shift
  timeout 5s env -i "$tracer" -o "../$name.trace" ../busybox "$@" \
    >"../results/$name.out" 2>"../results/$name.err" || status=$?
  cat "../$name.trace"
  printf '%s\n' "$status" >"../results/$name.status"
  test "$status" -eq 0
  test ! -s "../results/$name.err"
}
observe_files joined cat sample.bin second.txt
cat sample.bin second.txt | cmp - ../results/joined.out
observe_files nonempty ls -a .
printf '.\n..\nsample.bin\nsecond.txt\n' | cmp - ../results/nonempty.out

printf 'GET /second.txt HTTP/1.0\r\n\r\n' >../results/http.request
before=$(date +%s)
observe_files http httpd -i -h . <../results/http.request
after=$(date +%s)
response=../results/http.out
cat "$response"
grep -Fx $'HTTP/1.1 200 OK\r' "$response"
tail -c 7 "$response" | cmp - second.txt
sent=$(date -u -d "$(sed -n 's/^Date: \(.*\)\r$/\1/p' "$response")" +%s)
test "$sent" -ge "$before" && test "$sent" -le "$after" || exit 1
mtime=$(stat -c %Y second.txt)
grep -Fx "Last-Modified: $(date -u -d "@$mtime" '+%a, %d %b %Y %H:%M:%S GMT')"$'\r' "$response"
grep -Fx "ETag: \"$(printf '%x' "$mtime")-7\""$'\r' "$response"
sed -i '/^Date: /d; /^Last-Modified: /d; /^ETag: /d' "$response"
