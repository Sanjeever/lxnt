# Changelog

[简体中文](CHANGELOG.zh-CN.md)

## [Unreleased]

### Added

- Run trusted static Linux x86-64 ELF fixtures with `lxnt exec <elf> [args...]`. The Go interpreter supports a limited instruction set, stdin reads, stdout and stderr writes, heap resizing, private anonymous mappings, empty root directory metadata, signal masks, unprivileged guest user and group IDs, `getpid`, `gettid`, `set_tid_address`, `exit`, `exit_group` and guest FS base access via `arch_prctl`.
- Run static BusyBox 1.35.0 `echo` on Windows x64, including empty output lines, UTF-8 arguments and `-n`.

[Unreleased]: https://github.com/Sanjeever/lxnt/commits/main/
