#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
export LC_ALL=C CGO_ENABLED=0
unset GOOS GOARCH LXNT_APPS LXNT_GUESTS LXNT_DOCKER LXNT_COMPOSE LXNT_BUILDKIT LXNT_DIAGNOSTICS

mkdir -p .tmp
work=$(mktemp -d "$PWD/.tmp/verify-XXXXXX")
trap 'rm -rf "$work"' EXIT
export LXNT_REFERENCE="$work/elf" LXNT_CLI="$work/lxnt"
unzip -q test/reference/elf.zip -d "$LXNT_REFERENCE"
shasum -a 256 test/reference/elf.sh test/fixtures/*.s > "$work/inputs.sha256"
diff -u "$LXNT_REFERENCE/inputs.sha256" "$work/inputs.sha256"

go build -o "$LXNT_CLI" ./cmd/lxnt
go test -json -count=1 -skip='^TestApplications$' ./... |
    tee "$work/tests.json" |
    jq -jr 'select(.Action == "output" and (.Output | test("^(===|--- PASS|    --- PASS)") | not)) | .Output'

required=(TestLinuxReference TestReferenceStops TestLinuxFixtures TestCLI
          TestCLI/state TestCLI/bind TestCLI/log-limit TestCLI/port-limit)
for file in test/fixtures/*.s; do
    name=${file##*/}
    name=${name%.s}
    if [[ $name != interpreter ]]; then
        required+=("TestLinuxFixtures/$name" "TestCLI/$name")
    fi
done
jq -sr -e --args '
    [.[] | select(.Test and .Action == "skip") | .Test] as $skips |
    [.[] | select(.Test and .Action == "pass") | .Test] as $passed |
    ($ARGS.positional - $passed) as $missing |
    if ($skips + $missing | length) > 0 then
        error("Skipped \($skips), missing \($missing)")
    else "PASS  \([$passed[] | select(startswith("TestLinuxFixtures/"))] | length) Linux fixtures and native CLI" end
' "${required[@]}" < "$work/tests.json"

export GOOS=windows GOARCH=amd64
go build -o "$work/lxnt.exe" ./cmd/lxnt
mkdir "$work/windows"
go test -c -o "$work/windows/" ./...
echo 'PASS  Windows amd64 CLI and test binaries compiled'
