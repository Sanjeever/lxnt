#!/usr/bin/env bash
set -euo pipefail

mkdir -p .tmp/reference
{
  git rev-parse HEAD
  uname -srmo
  as --version
  ld --version
  for name in hello bad-fd bad-address unknown exit-group binary argv auxv fs tid credentials sigmask stat heap mapping input directory file process exec oci limits epoll extended float stream connect thread readv; do
    echo "$name"
    as --64 "test/fixtures/$name.s" -o ".tmp/$name.o"
    ld -m elf_x86_64 -static -no-pie -e _start ".tmp/$name.o" -o ".tmp/reference/$name"
    readelf -hW -lW ".tmp/reference/$name"
  done
  as --64 test/fixtures/interpreter.s -o .tmp/interpreter.o
  ld -m elf_x86_64 -shared -e _start .tmp/interpreter.o -o .tmp/reference/interpreter
  as --64 test/fixtures/pie.s -o .tmp/pie.o
  ld -m elf_x86_64 -pie --dynamic-linker ./interpreter -e _start .tmp/pie.o -o .tmp/reference/pie
  readelf -hW -lW .tmp/reference/interpreter .tmp/reference/pie
} | tee .tmp/reference/build.txt

cd .tmp/reference
status=0
timeout 5s ./hello >stdout.bin 2>stderr.bin || status=$?
printf '%s\n' "$status" | tee exit.txt
test "$status" -eq 42
printf 'LXNT\n' | cmp - stdout.bin
printf 'ok\n' | cmp - stderr.bin
status=0
timeout 5s ./argv 'LX NT' '' '客' >argv.stdout.bin 2>argv.stderr.bin || status=$?
printf '%s\n' "$status" >argv.exit.txt
test "$status" -eq 0
printf 'LX NT\x00\x00客\x00' | cmp - argv.stdout.bin
test ! -s argv.stderr.bin
status=0
printf 'LXNT\x00\xff\r\n' | timeout 5s ./input >input.stdout.bin 2>input.stderr.bin || status=$?
printf '%s\n' "$status" >input.exit.txt
test "$status" -eq 0
printf 'LXNT\x00\xff\r\n' | cmp - input.stdout.bin
test ! -s input.stderr.bin
printf 'LXNT\x00\xff\r\n' >sample.bin
chmod 444 sample.bin
status=0
timeout 5s ./file >file.stdout.bin 2>file.stderr.bin || status=$?
printf '%s\n' "$status" >file.exit.txt
test "$status" -eq 0
cmp sample.bin file.stdout.bin
test ! -s file.stderr.bin

mkdir -p image/blobs/sha256 ../lower ../upper
cp oci ../lower/
chmod 555 ../lower/oci
printf old >../lower/state
chmod 444 ../lower/state
touch ../upper/.wh.state
chmod 444 ../upper/.wh.state
tar_flags=(--format=ustar --mtime=@0 --owner=1000 --group=1000 --numeric-owner)
tar "${tar_flags[@]}" -cf ../lower.tar -C ../lower oci state
tar "${tar_flags[@]}" -cf ../upper.tar -C ../upper .wh.state
gzip -n -c ../lower.tar >../lower.tar.gz
descriptor() {
  local hash
  hash=$(sha256sum "$1" | cut -d' ' -f1)
  cp "$1" "image/blobs/sha256/$hash"
  jq -cn --arg type "application/vnd.oci.image.$2" --arg hash "sha256:$hash" --argjson size "$(stat -c %s "$1")" \
    '{mediaType:$type,digest:$hash,size:$size}'
}
lower=$(descriptor ../lower.tar.gz layer.v1.tar+gzip)
upper=$(descriptor ../upper.tar layer.v1.tar)
jq -cn --arg base "sha256:$(sha256sum ../lower.tar | cut -d' ' -f1)" --argjson upper "$upper" \
  '{architecture:"amd64",os:"linux",config:{User:"1000:1000",Entrypoint:["./oci"],Cmd:["state"],Env:["X=OK"],WorkingDir:"/"},rootfs:{type:"layers",diff_ids:[$base,$upper.digest]}}' >../config.json
config=$(descriptor ../config.json config.v1+json)
jq -cn --argjson config "$config" --argjson lower "$lower" --argjson upper "$upper" \
  '{schemaVersion:2,config:$config,layers:[$lower,$upper]}' >../manifest.json
manifest=$(descriptor ../manifest.json manifest.v1+json)
jq -cn --argjson manifest "$manifest" '{schemaVersion:2,manifests:[$manifest]}' >image/index.json
printf '{"imageLayoutVersion":"1.0.0"}\n' >image/oci-layout
echo "$manifest"
status=0
timeout 5s env -i X=OK ./oci state >oci.stdout.bin 2>oci.stderr.bin || status=$?
printf '%s\n' "$status" >oci.exit.txt
test "$status" -eq 28
printf OK | cmp - oci.stdout.bin
cmp state oci.stdout.bin
test ! -s oci.stderr.bin
rm state

mkdir ../empty
status=0
(cd ../empty && timeout 5s ../reference/directory) >directory.stdout.bin 2>directory.stderr.bin || status=$?
printf '%s\n' "$status" >directory.exit.txt
test "$status" -eq 23
test ! -s directory.stdout.bin
test ! -s directory.stderr.bin
test "$(id -u)" -ne 0
status=0
timeout 5s prlimit --nofile=1024:1024 -- ./limits >limits.stdout.bin 2>limits.stderr.bin || status=$?
printf '%s\n' "$status" >limits.exit.txt
echo "limits exited with $status"
test "$status" -eq 29
test ! -s limits.stdout.bin
test ! -s limits.stderr.bin
status=0
timeout 5s ./extended >extended.stdout.bin 2>extended.stderr.bin || status=$?
printf '%s\n' "$status" >extended.exit.txt
test "$status" -eq 31
test ! -s extended.stderr.bin
test "$(stat -c %s extended.stdout.bin)" -eq 90
printf '\x00\x00\x00\x00\x00\x00\x00\x80\xff\x3f' | cmp -n 10 - extended.stdout.bin
cmp -n 10 -i 0:80 extended.stdout.bin extended.stdout.bin
od -An -tx1 -w10 extended.stdout.bin
for spec in bad-fd=11 bad-address=12 unknown=13 exit-group=14 binary=97 auxv=15 fs=16 tid=17 credentials=18 sigmask=19 stat=20 heap=21 mapping=22 pie=24 process=25 exec=26 epoll=30 float=32 stream=33 connect=34 thread=35 readv=36; do
  name=${spec%=*}
  status=0
  timeout 5s "./$name" >"$name.stdout.bin" 2>"$name.stderr.bin" || status=$?
  echo "$name exited with $status"
  printf '%s\n' "$status" >"$name.exit.txt"
  test "$status" -eq "${spec#*=}"
  test ! -s "$name.stderr.bin"
  if [[ "$name" == binary ]]; then
    printf '\x00\xff\r\n' | cmp - "$name.stdout.bin"
  else
    test ! -s "$name.stdout.bin"
  fi
done
