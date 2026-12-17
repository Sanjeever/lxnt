# Changelog

[简体中文](CHANGELOG.zh-CN.md)

## [Unreleased]

### Added

- Run trusted static Linux x86-64 ELF fixtures with `lxnt exec <elf> [args...]`. The Go interpreter supports a limited instruction set, stdout and stderr writes, heap resizing, private anonymous mappings, empty root directory metadata, signal masks, unprivileged guest user and group IDs, `getpid`, `gettid`, `set_tid_address`, `exit`, `exit_group` and guest FS base access via `arch_prctl`.

[Unreleased]: https://github.com/Sanjeever/lxnt/commits/main/
