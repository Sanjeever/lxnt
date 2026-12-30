# 执行后端

[English](execution-backends.md) · [首页](../README.zh-CN.md)

核心实验是验证 Windows 用户态进程能否以可接受的开销可靠接管 Linux x86-64 系统调用。Linux 的 `syscall` 指令必须先交给 Linux ABI 层处理，避免 Windows 将其解释为 NT 请求。设计不能假设 Windows 会抛出可捕获的异常。

| 路线 | 当前选择 | 需要的证据 |
| --- | --- | --- |
| CPU 模拟 | Phase 0 使用 [Go 解释器](../internal/cpu)。 | 在 Windows x64 验证系统调用暂停、内存权限和故障报告。 |
| 同架构动态二进制翻译（DBT） | 优先研究的性能路线。 | 测量翻译执行开销，在声明范围内验证直接和间接跳转、故障和代码变化时的控制流。 |
| 静态重写 | 未来可用于受限工作负载优化。 | 界定可提前识别的代码范围和拒绝不支持代码的方式。 |
| 内核辅助 | 未来可选研究。 | 引入驱动前先确认受支持的接口、签名要求和实测收益。 |

## 后端决策

两种 CPU 配置均未设置 CPUID 扩展叶 0x80000001 的 LZCNT 位，解释器因此按 BSR 执行 `F3 0F BD`。[标量探针](../test/reference/probes/v2-scalar.s)根据各 CPU 报告的特性检查结果。

[MySQL 与 WordPress 对照](../test/reference/wordpress-mysql.sh)用到较新的指令集。解释器支持 [CMPXCHG16B、POPCNT、CRC32、STC、LAHF 和 SAHF](../test/reference/probes/v2-scalar.s)。[XMM 探针](../test/reference/probes/packed-lanes.s)覆盖 PCMPGTW、LDDQU、PALIGNR、PSHUFB、PMINUD、PMAXUD、PMINSD、PMAXSD、PMOVSXDQ、PMOVZXDQ、PBLENDVB、PBLENDW（全部 256 种掩码）、BLENDVPS、BLENDVPD、PTEST、PINSRD、PINSRQ、PEXTRD、PEXTRQ、MOVDDUP 和 MAXSS。[PCMPISTRI 探针](../test/reference/probes/pcmpistri.s)对照 128 种控制设置下的字符串索引和标志位。这些探针验证具体指令，虚拟 CPU 默认仍报告基线特性。

拉取会话可在可选的 `--cpu-vendor intel` 之后、`--large-images` 或 `--allow-pull` 之前指定 `--cpu-level x86-64-v2`。此选项增加 [glibc 检查的 v2 特性位](https://github.com/bminor/glibc/blob/glibc-2.34/sysdeps/x86/get-isa-level.h)，包括 SSE3、SSSE3、CMPXCHG16B、SSE4.1、SSE4.2、POPCNT 和长模式下的 LAHF/SAHF。会话内所有进程在 fork 和 exec 后沿用该设置。库可能选择新的执行路径。解释器支持其中部分指令，遇到未实现的形式仍会停机。

同次运行的来宾进程共享 65,536 项解码缓存，第 65,536 次取满指令窗口时分配。在 amd64 上每项 184 字节，整张表占 11.5 MiB。来宾地址用于选择缓存位置。每次取指都检查执行权限，15 字节全部相同时才复用。取指不足 15 字节时始终重新解码，包括下一页失去执行权限的情况。解码器检查前缀后再缓存指令。解释器根据当前寄存器计算地址和位偏移，保持已解码的操作数不变。每个 CPU 复用 8 字节缓冲区进行标量和栈访存，XMM 运算另用 16 字节缓冲区，每次使用前清零。

首次命中缓存时，解释器可以合并连续 2 至 5 条 MOV、ADD 和 ADC 指令，目标须为 64 位通用寄存器，源须为寄存器或立即数。解释器在同一段 15 字节的可执行窗口内逐条核对指令，将操作数另存为 88 字节的指令块。每个缓存项最多保留一个块。每条指令仍消耗一步。剩余预算或线程时间片不足以执行整个块时，解释器按单条指令执行。

解释器使用 [x86asm v0.20.0](https://pkg.go.dev/golang.org/x/arch@v0.20.0/x86/x86asm) 解码。使用 Go 1.23.12 和 `CGO_ENABLED=0` 可构建 Windows amd64 版本。分发二进制文件时须附带 [BSD 版权声明、许可条件及免责声明](https://github.com/golang/arch/blob/v0.20.0/LICENSE)。首版构建无需原生库。工作负载需要更多指令时，再评估 Unicorn 等覆盖范围更广的模拟器。

当前支持 8 位、16 位、32 位和 64 位 MOV、XCHG、CMP、XOR、AND、OR、ADD、SUB、ADC、SBB、TEST（支持寄存器与内存操作数）、寄存器 BT、BSF、INC、DEC、NEG、NOT、SHL、SHR 和 SAR、CBW、CWDE、CDQ、CDQE、32 位 IDIV、64 位 MUL、32 位和 64 位 DIV、双操作数和三操作数 IMUL、MOVSX 和 MOVSXD 符号扩展、MOVZX 零扩展、NOP、64 位寻址的 LEA、条件跳转、条件传送和按条件写入字节（条件同 JE、JNE、JA、JBE、JB、JAE、JS、JNS、JG、JGE、JL、JLE，跳转还支持 JO、JNO）、直接和间接 JMP 与 CALL、无立即数的近返回 RET、立即数 PUSH、64 位内存 PUSH、64 位寄存器 PUSH 和 POP 及 SYSCALL。XMM 寄存器支持 MOVUPS、MOVAPS、MOVD、MOVQ、MOVDQA、MOVDQU、PSHUFD、PUNPCKLDQ、PUNPCKLQDQ、PXOR 和 XORPS。单任务独占地址空间时，内存 OR、XOR、XCHG 以及 8 位、32 位和 64 位内存 CMPXCHG 支持 LOCK 前缀。遇到不支持的形式，解释器停止并报告来宾指令地址。取指检查执行权限，系统调用暂停后沿用剩余指令预算。正向 MOVSB、MOVSQ、STOSB、STOSD 和 STOSQ 逐次检查权限。REP 每次迭代消耗一步，总计至少一步。宿主阻塞 I/O 需另设时间限制。

候选后端使用相同的 ELF 测试程序和 ABI 测试。比较冷启动耗时、重复系统调用延迟、计算吞吐和峰值内存，明确记录未支持的情况。模拟器测试为 ABI 提供基准。原生执行与隔离能力分别验收。

BusyBox HTTP 路径还用到寄存器 BSWAP（32 位和 64 位）、CQO 和 64 位 IDIV。解释器将 RDX:RAX 作为有符号被除数，除数为零或商溢出时保留两个寄存器的原值。

解释器支持 64 位 LEAVE 和[以内存为目标的 POP](../test/reference/probes/pop-memory.s)。POP 读取原栈顶的值，用递增后的 RSP 计算目标地址。读栈或写入目标失败时保留寄存器原值。

传统编码的 MOVHLPS 将源寄存器高 64 位复制到目标寄存器低半部，允许源和目标使用同一寄存器。未启用间接分支跟踪时，近间接 JMP 和 CALL 支持 NOTRACK 前缀。

未启用 Intel MPX 时，近 CALL、JMP、RET 和短、近条件跳转带有 [BND 前缀](../test/reference/probes/bnd-branch.s) 时沿用原有分支语义。计算 RIP 相对地址和 CALL 压栈的返回地址时计入前缀长度。

FXSAVE 和 FXRSTOR 支持长模式下对齐的状态区，可保存和恢复解释器的连续 x87 栈及 16 个 XMM 寄存器，包含使用 64 位指针的形式。恢复要求使用默认 MXCSR、受支持的 x87 控制字且无待处理的浮点状态标志。STMXCSR 保存默认值 0x1f80。LDMXCSR 接受该值，拒绝其他控制模式。支持的控制字屏蔽所有 x87 异常，因此 FWAIT 保留当前状态。解释器尚未实现其他 SSE 舍入模式和粘滞异常标志。[状态探针](../test/reference/probes/fxstate.s)还检查保存区中留给软件的字节保持原值。

解释器支持带地址长度前缀的直接 CALL、REP RET，以及未启用间接分支跟踪时的 ENDBR64。PAUSE 消耗一条指令预算，保留标志和寄存器，沿用当前线程的时间片。CMPXCHG8B 比较失败时仍检查写权限。整数条件传送的全部 16 种条件均支持 16、32 和 64 位目标。

未启用 CET 影子栈时，[RDSSPD 和 RDSSPQ](../test/reference/probes/rdssp.s) 各消耗一条指令预算，保留标志和整个目标寄存器，包括 RDSSPD 的目标寄存器高 32 位。

CPUID 默认报告虚拟厂商 `LXNTEmulator`，基本叶为 0 至 1，扩展叶至 0x80000001。拉取会话可在 `--large-images` 或 `--allow-pull` 前添加 `--cpu-vendor intel`，为所有来宾进程选择 `GenuineIntel`。[glibc 2.41](https://github.com/bminor/glibc/blob/glibc-2.41/sysdeps/x86/cpu-features.c) 遇到未知厂商时会跳过叶 1。两种虚拟厂商均报告长模式和相同的[基线特性位](https://github.com/bminor/glibc/blob/glibc-2.41/sysdeps/x86/get-isa-level.h)，涵盖 FPU、CX8、CMOV、MMX、FXSR、SSE 和 SSE2。[探针](../test/reference/probes/baseline.s)在 Linux 和 Windows 分别执行每类指令。解释器实现了这些指令族的子集，遇到未支持的指令或控制模式仍会停机。宿主特性不会透传。

MMX 复用 x87 物理寄存器。EMMS 将栈标记为空。[MMX 探针](../test/reference/probes/mmx.s)将打包算术、饱和、比较、乘法、交错、打包、逻辑和移位结果与原生 Linux 逐字节比较。

打包整数运算支持 PAND、PANDN、POR、PADDB、PADDD、PSUBD、PSUBQ、PSLLW、PSRLW、PSLLD、PSRLD、PSLLQ、PSRLQ、PSRLDQ、PSLLDQ、PMINUB、PMAXUB、PCMPGTB、PACKUSWB，以及按字节、字、双字和四字交错解包高位或低位的 PUNPCK。

解释器支持被 REX.W 覆盖的操作数长度前缀，包括 64 位算术、MOV、LEA 和直接 CALL。计算 RIP 相对地址和返回地址时均计入前缀字节。

LEA 也支持地址长度前缀。基址、变址乘以比例因子和位移相加后按 32 位回绕，写入 64 位目标时零扩展。MUL、SHR 和 MOVDQA 等寄存器运算即使带有多个地址长度前缀，操作数宽度也保持不变。

PostgreSQL 镜像中的动态加载器使用 [MOVLPD](https://www.felixcloutier.com/x86/movlpd) 和 [MOVHPD](https://www.felixcloutier.com/x86/movhpd)。解释器在内存与 XMM 寄存器指定的半部之间传送 8 字节，加载时保留另一半。PSUBB 逐字节独立相减，结果按 8 位回绕。

Redis 启动路径用到 ROL、ROR、BSR、单操作数 64 位 IMUL、XADD、带 LOCK 的内存算术、STD、CLD 和 REP MOVSD。串操作遵循方向标志。PREFETCHT0 和 PREFETCHNTA 作为预取提示处理。XMM 支持 MOVHPS、MOVAPD、MOVSD、SHUFPD、XORPD、PADDQ、PCMPEQD、PCMPGTD、CVTSI2SD 和 DIVSD。标量双精度运算使用默认舍入方式，尚不支持 MXCSR 控制和异常报告。

Redis 镜像中 `gosu` 的 Go 运行时使用 MOVSS、UCOMISS 和内存 LOCK AND。传统编码的 MOVSS 在寄存器之间传送时保留目标高 96 位，从内存加载时将其清零。UCOMISS 与 UCOMISD 使用相同的比较结果标志。

同一启动路径还使用 PCMPEQB 和 PMOVMSKB 查找字节，用 16 位无符号 DIV 对 DX:AX 做除法。解释器按顺序完成 LFENCE 前后的读取。RDTSC 读取频率为 1 GHz 的虚拟计数器，数值来自来宾进程树启动后经过的单调时间。fork 和 exec 保留计时起点。在 Windows 上，LXNT 将 [QueryPerformanceCounter](https://learn.microsoft.com/en-us/windows/win32/sysinfo/acquiring-high-resolution-time-stamps) 的计数换算为纳秒。[线程时钟测试](../internal/runner/cputime_test.go)验证两次紧邻的线程 CPU 时间查询期间计数器会前进。

运行时调度使用 32 位无符号 MUL 将乘积写入 EDX:EAX，并使用 RCR 将进位标志纳入循环右移。字节 MUL 将 AL 与寄存器或内存中的一个字节相乘，结果写入 AX。AH 非零时置位进位和溢出标志。

x87 栈支持 FLD 从 32、64、80 位内存或栈寄存器加载，FSTP 写回 64、80 位内存或栈寄存器，以及 FXCH 交换。部分有限数加减乘、比较和整数转换使用 64 位有效数。支持的控制字为 0x037f 和 0x0f7f。遇到未支持的运算、无效栈深度或结果越界时停止执行并报告诊断。[Linux 用例](../test/fixtures/float.s)验证超出 binary64 精度范围的整数和两种舍入方式。

[x87 余数探针](../test/reference/probes/remainder.s)在 Linux 对照 FPREM 和 FNSTSW。有限数直接使用扩展精度有效数计算，商的低位写入状态字。指数差达到 64 时设置 C2，来宾须继续执行下一步。除数为零或数值不受支持时停止执行。

标量 XMM 运算还包括 ADDSD、SUBSD、MULSD、CVTSD2SS、CVTTSS2SI、CVTTSD2SI、COMISS、COMISD 和 UCOMISD。JP 和 JNP 检查奇偶标志，覆盖浮点比较无序的情况。CMPSS 向低 32 位写入掩码。打包单精度运算支持 ANDPS、ANDNPS、ORPS 和 SHUFPS。UNPCKLPS 和 UNPCKLPD 分别按 32 位和 64 位交错排列两个操作数的低半部。UNPCKHPD 交错排列两个操作数的高 64 位。

MINSS 和 MAXSS 比较低 32 位的单精度数，保留目标寄存器的高 96 位。MINSD 和 MAXSD 比较低 64 位的双精度数。四条指令在相等或无序时均选择第二个操作数，保留其零值符号或 NaN 载荷。SQRTSD 保留负零，对负数返回 x86 规定的不定值静默 NaN。上述双精度指令均保留目标寄存器的高 64 位。

[ROUNDSD](../test/reference/probes/roundsd.s) 按立即数指定的模式或 MXCSR 默认模式（就近取偶）将低位双精度数舍入为整数值。它保留目标寄存器的高 64 位，并将信号 NaN 转为静默 NaN，保留符号和载荷。解释器不记录精度异常或无效操作异常。

CVTTPS2DQ 将四个单精度数分别向零截断为 32 位有符号整数。CVTTSS2SI 和 CVTTSD2SI 也向零截断。[CVTSD2SI](../test/reference/probes/roundsd.s) 使用 MXCSR 默认的就近取偶模式将双精度数转为 32 位或 64 位有符号整数。无效转换返回目标宽度的最小有符号整数。

PINSRW 用内存中的一个字或通用寄存器的低 16 位替换 XMM 寄存器中的一个 16 位字。PEXTRW 从 XMM 提取一个字，写入内存或零扩展后写入通用寄存器。两条指令均用立即数的低三位选择字的位置。MOVUPD 在 XMM 寄存器之间或寄存器与内存之间传送全部 16 字节，无需内存对齐。

BT、BTR、BTS 和 BTC 将选定位复制到 CF。访问内存时，有符号寄存器索引可定位到前后相邻或更远的字。立即数索引在当前操作数内选位。BT 读取后无需写回。BTR 将该位清零，BTS 将该位置一，BTC 将该位取反。BTR 和 BTS 的内存目标支持 LOCK 前缀。写回内存失败时保留原标志。

解释器串行运行来宾线程，每次访存都在下一条指令前完成，满足 MFENCE、LFENCE 和 SFENCE 的顺序要求。[MOVNTDQ](../test/reference/probes/baseline.s) 向对齐的来宾内存写入 16 字节，解释器忽略缓存提示。使用写缓冲或并行执行线程的后端须单独保证屏障语义。

Redis 请求路径支持 32 位和 64 位 SHLD、SHRD，打包双精度位掩码 ANDPD、ANDNPD、ORPD，以及标量 CMPSD 的八种传统比较条件。从 RDB 启动时用到 CVTSI2SS、DIVSS 和 CVTSS2SD。解释器将除法结果按单精度舍入后再转为双精度，保留 XMM 中未写入的高位。

## 参考项目

- [Foreign Linux](https://github.com/wishstudio/flinux) 探索在 Windows 用户态翻译执行 Linux 程序。
- [gVisor 执行平台](https://gvisor.dev/docs/architecture_guide/platforms/)将执行与内存操作从应用内核中分离。其 systrap 机制依赖 Linux seccomp。
- [WSL 架构](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/cmdline/wsl-architectural-overview)介绍 WSL 1 使用的内核支持。微软将相关驱动列在[闭源组件](https://learn.microsoft.com/en-us/windows/wsl/opensource)中。

这些项目可供设计参考。复用代码或随 LXNT 分发依赖前，需分别核对许可证。
