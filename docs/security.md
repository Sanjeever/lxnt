# Security boundaries

[简体中文](security.zh-CN.md) · [Home](../README.md)

**Phase 0 is for trusted, locally built fixtures.** Assume a program can affect the user's files and processes if the runtime fails. Keep secrets and sensitive data out of the test environment. LXNT currently provides no sandbox.

## First prototype

- Bound input size, guest memory and execution time. Validate segment ranges and arithmetic before mapping. The [Go ELF package](https://pkg.go.dev/debug/elf) documents limits on handling adversarial input.
- Expose explicit output streams. Keep host paths, inherited handles, credentials and network access outside the initial guest interface.
- Require the backend to mediate syscall events. Abort on unhandled execution faults and report them separately from ordinary guest exits.

## Before accepting untrusted input

Review the parser, image extraction, path resolution, guest code execution and every host operation as separate attack surfaces. Test that malformed inputs fail safely and that a guest cannot access unauthorized host resources. Include cleanup and resource exhaustion in the review.

Evaluate [AppContainer](https://learn.microsoft.com/en-us/windows/security/book/application-security-application-isolation) for access restrictions and [Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) for process accounting, limits and cleanup. Verify the actual policy with negative tests and an independent review before making isolation claims.
