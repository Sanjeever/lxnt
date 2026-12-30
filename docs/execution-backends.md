# Execution backends

[简体中文](execution-backends.zh-CN.md) · [Home](../README.md)

The central experiment is whether a Windows user process can mediate Linux x86-64 syscalls reliably at an acceptable cost. A Linux `syscall` instruction must reach the Linux ABI layer before Windows can interpret it as an NT request. The design cannot assume that Windows raises a catchable exception.

| Approach | Decision | Evidence needed |
| --- | --- | --- |
| CPU emulation | Use the [Go interpreter](../internal/cpu) for Phase 0. | Verify syscall stops, memory permissions and fault reporting on Windows x64. |
| Same-architecture dynamic binary translation (DBT) | Preferred performance experiment. | Measure translated execution and prove correct control flow across direct and indirect branches, faults and code changes within the declared scope. |
| Static rewriting | Possible optimization for a constrained workload. | Define which code can be discovered ahead of time and how unsupported code is rejected. |
| Kernel assistance | Optional future research. | Identify a supported interface, signing requirements and a measurable benefit before adding a driver. |

## Backend decision

Neither CPU profile sets the LZCNT bit in extended CPUID leaf 0x80000001. The interpreter therefore executes `F3 0F BD` as BSR. The [scalar probe](../test/reference/probes/v2-scalar.s) checks the result against each CPU's advertised features.

The [MySQL and WordPress comparison](../test/reference/wordpress-mysql.sh) exercises a newer instruction set. The interpreter supports [CMPXCHG16B, POPCNT, CRC32, STC, LAHF and SAHF](../test/reference/probes/v2-scalar.s). The [XMM probe](../test/reference/probes/packed-lanes.s) covers PCMPGTW, LDDQU, PALIGNR, PSHUFB, PMINUD, PMAXUD, PMINSD, PMAXSD, PMOVSXDQ, PMOVZXDQ, PBLENDVB, PBLENDW (all 256 masks), BLENDVPS, BLENDVPD, PTEST, PINSRD, PINSRQ, PEXTRD, PEXTRQ, MOVDDUP and MAXSS. The [PCMPISTRI probe](../test/reference/probes/pcmpistri.s) compares string indices and flags for 128 control settings. These probes check individual instructions. The default virtual CPU still advertises the baseline feature set.

In a pull session, place `--cpu-level x86-64-v2` after the optional `--cpu-vendor intel` and before `--large-images` or `--allow-pull`. This adds the [glibc v2 feature bits](https://github.com/bminor/glibc/blob/glibc-2.34/sysdeps/x86/get-isa-level.h) for SSE3, SSSE3, CMPXCHG16B, SSE4.1, SSE4.2, POPCNT and LAHF/SAHF in long mode. All processes in the session inherit the setting across fork and exec. Libraries can select additional code paths. Instruction coverage remains partial and unsupported forms still stop the guest.

Processes in one interpreter run share a 65,536-entry decode cache allocated on the 65,536th full instruction fetch. The table takes 11.5 MiB with 184-byte entries on amd64. The guest address selects a slot. Each fetch checks execution permissions. Reuse requires all 15 bytes to match. Short fetches always go through the decoder, including when a second page loses execute permission. The decoder validates prefixes before caching an instruction. The interpreter computes addresses and bit offsets from the current registers without changing the decoded operands. Each CPU reuses eight bytes for scalar and stack transfers and clears a separate 16-byte buffer before each XMM operation.

On the first cache hit, the interpreter can group two to five consecutive MOV, ADD and ADC instructions with 64-bit register destinations and register or immediate sources. It checks each instruction against the same 15 executable bytes and saves the operands in a separate 88-byte block. Each slot holds at most one block. Every instruction still consumes one step. If the block exceeds the remaining budget or thread quantum, execution resumes one instruction at a time.

The interpreter uses [x86asm v0.20.0](https://pkg.go.dev/golang.org/x/arch@v0.20.0/x86/x86asm) for decoding. It builds for Windows amd64 with Go 1.23.12 and `CGO_ENABLED=0`. Binary distributions must include the [BSD notice, conditions and disclaimer](https://github.com/golang/arch/blob/v0.20.0/LICENSE). This keeps the first build free of a native library. Revisit a broader emulator such as Unicorn when workloads require more instructions.

The subset covers 8/16/32/64-bit MOV, XCHG, CMP, XOR, AND, OR, ADD, SUB, ADC, SBB and TEST with register and memory operands, register BT, BSF, INC, DEC, NEG, NOT, SHL, SHR and SAR, CBW, CWDE, CDQ, CDQE, 32-bit IDIV, 64-bit MUL, 32/64-bit DIV, two- and three-operand IMUL, MOVSX and MOVSXD sign extension, MOVZX zero extension, NOP, 64-bit addressing for LEA, conditional jumps, moves and byte sets (conditions from JE/JNE/JA/JBE/JB/JAE/JS/JNS/JG/JGE/JL/JLE, plus JO/JNO for jumps), direct and indirect JMP and CALL, near RET without an immediate, immediate PUSH, 64-bit memory PUSH, 64-bit register PUSH/POP and SYSCALL. XMM registers support MOVUPS, MOVAPS, MOVD, MOVQ, MOVDQA, MOVDQU, PSHUFD, PUNPCKLDQ, PUNPCKLQDQ, PXOR and XORPS. With one task per address space, LOCK is supported for memory OR, XOR, XCHG and 8/32/64-bit memory CMPXCHG. Unsupported forms stop with the guest instruction address. Fetch checks execute permission. The instruction budget spans syscall stops. Forward MOVSB, MOVSQ, STOSB, STOSD and STOSQ check each transfer. REP consumes one step per iteration and at least one step overall. Blocking host I/O needs a separate time limit.

Use the same ELF fixtures and ABI tests across candidates. Compare cold startup, repeated syscall latency, compute throughput and peak memory. Record unsupported cases explicitly. An emulator pass establishes a reference for the ABI. Native execution and isolation each require their own evidence.

The BusyBox HTTP path also uses register BSWAP (32 and 64 bits), CQO and 64-bit IDIV. The interpreter divides the signed RDX:RAX pair and preserves both registers on division by zero or quotient overflow.

The interpreter supports 64-bit LEAVE and [POP to memory](../test/reference/probes/pop-memory.s). POP reads the old stack top and uses the incremented RSP to calculate the destination address. A failed stack read or destination write leaves the registers unchanged.

Legacy MOVHLPS copies the source's high 64 bits into the low half of the destination, including when both operands refer to the same register. With indirect branch tracking disabled, near indirect JMP and CALL accept the NOTRACK prefix.

With Intel MPX disabled, the [BND prefix](../test/reference/probes/bnd-branch.s) preserves normal branch behavior for near CALL, JMP and RET and short or near conditional jumps. Its byte counts toward RIP-relative addresses and the return address pushed by CALL.

FXSAVE and FXRSTOR support aligned long-mode images of the interpreter's contiguous x87 stack and sixteen XMM registers, including the forms with 64-bit pointers. Restore requires the default MXCSR, a supported x87 control word and no pending floating-point status flags. STMXCSR stores the default 0x1f80. LDMXCSR accepts this value and rejects other control modes. FWAIT preserves the current state because the supported control words mask all x87 exceptions. The interpreter has no other SSE rounding mode or sticky exception flags. The [state probe](../test/reference/probes/fxstate.s) also checks that software-owned bytes in the save area survive.

The interpreter accepts address-size-prefixed direct CALL, REP RET and ENDBR64 with indirect branch tracking disabled. PAUSE consumes one instruction without changing flags, registers or the thread quantum. CMPXCHG8B checks write access even on mismatch. All 16 integer move conditions work with 16-, 32- and 64-bit destinations.

With CET shadow stacks disabled, [RDSSPD and RDSSPQ](../test/reference/probes/rdssp.s) each consume one instruction and preserve flags and the entire destination register, including the high 32 bits for RDSSPD.

CPUID reports the virtual vendor `LXNTEmulator`, basic leaves 0–1 and extended leaves through 0x80000001. For pull sessions, place `--cpu-vendor intel` before `--large-images` or `--allow-pull` to select `GenuineIntel` for all guest processes. [glibc 2.41](https://github.com/bminor/glibc/blob/glibc-2.41/sysdeps/x86/cpu-features.c) skips leaf 1 for unknown vendors. Both virtual vendors expose the same long mode and [baseline feature bits](https://github.com/bminor/glibc/blob/glibc-2.41/sysdeps/x86/get-isa-level.h) for FPU, CX8, CMOV, MMX, FXSR, SSE and SSE2. The [probe](../test/reference/probes/baseline.s) exercises each family on Linux and Windows. The interpreter implements a subset of these instruction families. Unsupported instructions and control modes still stop execution. Host features are never passed through.

MMX aliases the physical x87 registers. EMMS marks the stack empty. The [MMX probe](../test/reference/probes/mmx.s) compares packed arithmetic, saturation, comparison, multiplication, interleaving, packing, logic and shifts against native Linux.

Packed integer operations include PAND, PANDN, POR, PADDB, PADDD, PSUBD, PSUBQ, PSLLW, PSRLW, PSLLD, PSRLD, PSLLQ, PSRLQ, PSRLDQ, PSLLDQ, PMINUB, PMAXUB, PCMPGTB, PACKUSWB and high/low PUNPCK for byte, word, doubleword and quadword lanes.

The interpreter accepts operand-size prefixes overridden by REX.W, including those on 64-bit arithmetic, MOV, LEA and direct CALL. Both RIP-relative addressing and the return address include the prefix bytes.

LEA also accepts the address-size override. Base, scaled index and displacement wrap at 32 bits before a 64-bit destination receives the zero-extended result. On register operations such as MUL, SHR and MOVDQA, even repeated address-size prefixes leave the operand width unchanged.

The dynamic loader in the PostgreSQL image uses [MOVLPD](https://www.felixcloutier.com/x86/movlpd) and [MOVHPD](https://www.felixcloutier.com/x86/movhpd). The interpreter transfers eight bytes between memory and the selected half of an XMM register, preserving the other half on loads. PSUBB subtracts each byte independently with wraparound.

Redis startup exercises ROL, ROR, BSR, one-operand 64-bit IMUL, XADD, locked memory arithmetic, STD, CLD and REP MOVSD. String operations honor the direction flag. PREFETCHT0 and PREFETCHNTA are hints. XMM support includes MOVHPS, MOVAPD, MOVSD, SHUFPD, XORPD, PADDQ, PCMPEQD, PCMPGTD, CVTSI2SD and DIVSD. Scalar double operations use default rounding. MXCSR control and exception reporting remain unsupported.

The Go runtime in the Redis image's `gosu` uses MOVSS, UCOMISS and memory LOCK AND. Legacy MOVSS preserves the destination's high 96 bits on register transfers and clears them on memory loads. UCOMISS uses the same flag results as UCOMISD.

The same startup path uses PCMPEQB and PMOVMSKB for byte searches and 16-bit unsigned DIV on DX:AX. The interpreter completes loads in order across LFENCE. RDTSC reads a virtual 1 GHz counter based on monotonic elapsed time since the guest process tree started. Fork and exec preserve the time origin. On Windows, LXNT converts [QueryPerformanceCounter](https://learn.microsoft.com/en-us/windows/win32/sysinfo/acquiring-high-resolution-time-stamps) ticks to nanoseconds. The [thread clock test](../internal/runner/cputime_test.go) checks that the counter advances across two closely spaced thread CPU time queries.

Runtime scheduling uses 32-bit unsigned MUL with the product in EDX:EAX and RCR to rotate through the carry flag. Byte MUL multiplies AL by a register or memory byte and writes AX. A nonzero AH sets both carry and overflow.

The x87 stack supports FLD from 32-, 64- and 80-bit memory or a stack register, FSTP to 64- or 80-bit memory or a register, and FXCH. Selected finite additions, subtractions, multiplications, comparisons and integer conversions use 64-bit significands. The supported control words are 0x037f and 0x0f7f. Unsupported arithmetic, invalid stack depth or an out-of-range result stops execution with a diagnostic. The [Linux fixture](../test/fixtures/float.s) checks integer precision beyond binary64 and two rounding modes.

Scalar XMM operations also include ADDSD, SUBSD, MULSD, CVTSD2SS, CVTTSS2SI, CVTTSD2SI, COMISS, COMISD and UCOMISD. JP and JNP test parity, including the unordered comparison result. CMPSS writes a mask to the low 32 bits. Packed single-precision operations include ANDPS, ANDNPS, ORPS and SHUFPS. UNPCKLPS and UNPCKLPD interleave the low halves of two operands in 32-bit and 64-bit lanes respectively. UNPCKHPD interleaves the high 64-bit lanes.

MINSS and MAXSS compare the low 32-bit floats and preserve the upper 96 bits of the destination. MINSD and MAXSD compare the low doubles. All four select the second operand on equality or an unordered comparison, preserving its zero sign or NaN payload. SQRTSD preserves negative zero and returns the x86 indefinite quiet NaN for negative numbers. The double-precision instructions leave the upper 64 bits of the destination unchanged.

[ROUNDSD](../test/reference/probes/roundsd.s) rounds the low double to an integral value using the immediate rounding mode or the default MXCSR mode (nearest, ties to even). It preserves the high 64 bits of the destination and quiets signaling NaNs while preserving their sign and payload. The interpreter does not record precision or invalid-operation exceptions.

CVTTPS2DQ truncates four single-precision values toward zero to signed 32-bit integers. Each lane converts independently. CVTTSS2SI and CVTTSD2SI also truncate. [CVTSD2SI](../test/reference/probes/roundsd.s) uses the default MXCSR rounding mode, nearest with ties to even, for 32-bit and 64-bit destinations. Invalid conversions produce the minimum signed integer for the destination width.

PINSRW replaces one 16-bit word in an XMM register with a word from memory or the low 16 bits of a general-purpose register. PEXTRW copies a word from XMM to memory or zero-extends it into a general-purpose register. Both use the low three bits of the immediate to select the word. MOVUPD transfers all 16 bytes between XMM registers or between a register and memory without requiring alignment.

The [x87 remainder probe](../test/reference/probes/remainder.s) checks FPREM and FNSTSW against Linux. Finite operands use the extended significands directly, with quotient bits recorded in the status word. An exponent gap of at least 64 sets C2 and requires another step. Zero divisors and unsupported values stop execution.

BT, BTR, BTS and BTC copy the selected bit to CF. For memory operands a signed register index can address preceding or following words. An immediate index selects a bit within the operand. BT reads the operand without writing it back. BTR clears the bit, BTS sets it and BTC toggles it. BTR and BTS accept LOCK on memory destinations. A failed memory write leaves the flags unchanged.

The interpreter runs guest threads serially and completes each load or store before the next instruction. This satisfies MFENCE, LFENCE and SFENCE ordering. [MOVNTDQ](../test/reference/probes/baseline.s) writes 16 bytes to aligned guest memory. The cache hint has no effect in the interpreter. A backend that buffers stores or runs threads in parallel must enforce the barriers separately.

The Redis request path uses 32/64-bit SHLD and SHRD, packed double bit masks (ANDPD, ANDNPD and ORPD) and the eight legacy scalar CMPSD predicates. RDB startup uses CVTSI2SS, DIVSS and CVTSS2SD. The interpreter rounds the division to single precision before widening the result and preserves the untouched XMM bits.

## Prior work

- [Foreign Linux](https://github.com/wishstudio/flinux) explores user-mode translation on Windows.
- [gVisor platforms](https://gvisor.dev/docs/architecture_guide/platforms/) separate execution and memory operations from the application kernel. Its systrap mechanism depends on Linux seccomp.
- [WSL architecture](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/cmdline/wsl-architectural-overview) describes kernel support for WSL 1. Microsoft lists the driver in its [closed components](https://learn.microsoft.com/en-us/windows/wsl/opensource).

These projects provide design references. Check each license before reusing code or distributing a dependency with LXNT.
