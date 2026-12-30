package cpu

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"time"

	"golang.org/x/arch/x86/x86asm"

	"github.com/Sanjeever/lxnt/internal/monotime"
)

const (
	RAX = iota
	RCX
	RDX
	RBX
	RSP
	RBP
	RSI
	RDI
	R8
	R9
	R10
	R11
	R12
	R13
	R14
	R15
	FSBase
)

type Registers [FSBase + 1]uint64

type Memory interface {
	Fetch(addr uint64, dst []byte) (int, error)
	Read(addr uint64, dst []byte) error
	Write(addr uint64, src []byte) error
}

type CPU struct {
	IntelVendor bool   // 通过 CPUID 报告虚拟 Intel 厂商，特性位仍来自解释器
	X86V2       bool   // 通过 CPUID 启用 x86-64-v2 指令族分派
	fpCondition uint16 // x87 状态字的条件位 C0、C1、C2、C3

	Regs     Registers
	xmm      [16][16]byte
	fp       [8][10]byte
	depth    int
	control  uint16
	fpIP     uint64 // 最近一次非控制 x87 指令的来宾地址
	fpData   uint64 // 最近一次 x87 数据访存的来宾地址
	IP       uint64
	flags    uint64
	backward bool
	left     *uint64
	started  time.Duration // 进程树共享的虚拟时间戳计数器起点
	mem      Memory
	scalar   [8]byte  // 标量和栈访存共用，避免每次通过 Memory 接口传递临时数组
	xmmBuf   [16]byte // 向量操作数在每个 CPU 内复用，避免逐条分配
	decoder  *decoder // 同一来宾进程树在调度点交替使用
}

var ErrLimit = errors.New("instruction limit reached")
var ErrYield = errors.New("guest thread quantum expired")
var ErrDivide = errors.New("guest divide error")

func New(mem Memory, entry, stack, limit uint64) *CPU {
	c := &CPU{left: &limit, started: monotime.Now(), decoder: new(decoder)}
	c.Replace(mem, entry, stack)
	return c
}

// Replace 清空旧映像的寄存器和标志，沿用进程树共享的指令预算。
func (c *CPU) Replace(mem Memory, entry, stack uint64) {
	*c = CPU{IntelVendor: c.IntelVendor, X86V2: c.X86V2, mem: mem, IP: entry, Regs: Registers{RSP: stack}, flags: 0x202, control: 0x37f, left: c.left, started: c.started, decoder: c.decoder}
}

// Fork 复制暂停点的寄存器和标志。父子交替执行，共用剩余指令预算。
func (c *CPU) Fork(mem Memory) *CPU {
	child := *c
	child.mem = mem
	return &child
}

// Remaining 返回整个来宾进程树共享的剩余指令数。
func (c *CPU) Remaining() uint64 { return *c.left }

func (c *CPU) Flags() uint64 {
	flags := c.flags
	if c.backward {
		flags |= 1 << 10
	}
	return flags
}

func (c *CPU) ClearDirection() { c.backward = false }

// Run 在 syscall 后暂停。调用方写入结果后再次调用，沿用剩余指令预算。
func (c *CPU) Run() error {
	return c.runUntil(0)
}

// RunSlice 在线程共享预算内设置调度点，不在单条指令中途切换。
func (c *CPU) RunSlice() error {
	const quantum = 4096
	return c.runUntil(*c.left - min(*c.left, quantum))
}

func decodeInstruction(ip uint64, buf []byte, fault error, inst *x86asm.Inst) error {
	var err error
	*inst, err = x86asm.Decode(buf, 64)
	if err != nil || inst.Op == 0 {
		if size := disabledCETLen(buf); size != 0 {
			*inst = x86asm.Inst{Op: x86asm.NOP, Len: int(size)}
			return nil
		}
		if fault != nil && (err == nil || errors.Is(err, x86asm.ErrTruncated)) {
			return fmt.Errorf("fetch at %#x: %w", ip, fault)
		}
		if err == nil {
			err = x86asm.ErrUnrecognized
		}
		return fmt.Errorf("decode at %#x: %w (bytes % x)", ip, err, buf[:min(len(buf), 8)])
	}
	// PAUSE 是自旋提示，消耗一条指令预算，沿用当前线程的时间片。
	if inst.Op == x86asm.PAUSE && inst.Len == 2 && buf[0] == 0xf3 && buf[1] == 0x90 {
		inst.Op = x86asm.NOP
		return nil
	}
	if inst.Op == x86asm.NOP {
		for _, p := range inst.Prefix {
			if p == 0 {
				break
			}
			if p&x86asm.PrefixInvalid != 0 || (p&0xff != x86asm.PrefixDataSize && p&0xff != x86asm.PrefixCS && !p.IsREX()) {
				return fmt.Errorf("unsupported prefix at %#x: %s", ip, *inst)
			}
		}
		return nil
	}
	// 无前缀或只有一个 REX 时，解码结果已包含寄存器编号和操作数宽度。
	if p := inst.Prefix[0]; p != 0 && (!p.IsREX() || inst.Prefix[1] != 0) {
		prefix := 0
		if inst.Prefix[0]&0xff == x86asm.PrefixAddrSize && inst.AddrSize == 32 {
			// 纯寄存器和立即数运算没有地址操作数，67 前缀不改变操作数宽度。
			_, reg := inst.Args[0].(x86asm.Reg)
			if inst.Op == x86asm.LEA || reg && inst.MemBytes == 0 {
				for inst.Prefix[prefix]&0xff == x86asm.PrefixAddrSize {
					prefix++
				}
			}
		}
		// REX.W 优先于填充用的 66 前缀。地址计算仍计入全部前缀字节。
		if inst.DataSize == 64 && inst.Prefix[prefix]&0xff == x86asm.PrefixDataSize {
			i := prefix
			for inst.Prefix[i]&0xff == x86asm.PrefixDataSize && inst.Prefix[i]&x86asm.PrefixIgnored != 0 {
				i++
			}
			if inst.Prefix[i].IsREX() && inst.Prefix[i]&x86asm.PrefixREXW != 0 {
				prefix = i
			}
		}
		// 未启用 CET 间接分支跟踪。NOTRACK 只作用于近间接跳转和调用。
		if inst.Prefix[0]&0xff == x86asm.PrefixDS && (inst.Op == x86asm.JMP || inst.Op == x86asm.CALL) {
			switch inst.Args[0].(type) {
			case x86asm.Reg, x86asm.Mem:
				prefix++
			}
		}
		// 链接器可用 67 E8 rel32 替换六字节的 GOT 间接调用，返回地址仍是 64 位。
		if inst.Op == x86asm.CALL && inst.Prefix[0]&0xff == x86asm.PrefixAddrSize {
			if _, ok := inst.Args[0].(x86asm.Rel); ok {
				prefix++
			}
		}
		stringInstruction := inst.Op == x86asm.MOVSQ || inst.Op == x86asm.MOVSD || inst.Op == x86asm.MOVSB || inst.Op == x86asm.STOSD || inst.Op == x86asm.STOSB || inst.Op == x86asm.STOSQ
		if inst.Prefix[0] == x86asm.PrefixREP && stringInstruction {
			prefix++
		}
		if _, memory := inst.Args[0].(x86asm.Mem); memory && inst.Prefix[0] == x86asm.PrefixLOCK {
			switch inst.Op {
			case x86asm.CMPXCHG, x86asm.CMPXCHG8B, x86asm.CMPXCHG16B, x86asm.XCHG, x86asm.XADD, x86asm.OR, x86asm.AND, x86asm.XOR, x86asm.ADD, x86asm.SUB, x86asm.INC, x86asm.DEC, x86asm.BTR, x86asm.BTS:
				prefix++
			}
		}
		if inst.Prefix[prefix]&0xff == x86asm.PrefixFS && inst.MemBytes > 0 && !stringInstruction {
			prefix++
		}
		// 16 位操作数前缀既可位于 F2/F3 之前，也可位于其后。
		if (inst.Op == x86asm.POPCNT || inst.Op == x86asm.LZCNT || inst.Op == x86asm.CRC32) && inst.Prefix[prefix]&0xff == x86asm.PrefixDataSize && inst.DataSize == 16 {
			prefix++
		}
		if inst.Prefix[prefix]&0xff == x86asm.PrefixDataSize {
			switch inst.Op {
			case x86asm.PCMPISTRI:
				prefix++
			case x86asm.CBW, x86asm.ADDPD, x86asm.SUBPD, x86asm.MULPD, x86asm.DIVPD,
				x86asm.PCMPGTW, x86asm.PALIGNR, x86asm.PSHUFB, x86asm.PMINUD, x86asm.PMAXUD, x86asm.PMINSD, x86asm.PMAXSD, x86asm.PMOVSXDQ, x86asm.PMOVZXDQ, x86asm.PBLENDVB, x86asm.PBLENDW, x86asm.BLENDVPS, x86asm.BLENDVPD, x86asm.PTEST,
				x86asm.MOVD, x86asm.MOVQ, x86asm.MOVDQA, x86asm.MOVNTDQ, x86asm.MOVUPD, x86asm.MOVAPD, x86asm.MOVLPD, x86asm.MOVHPD, x86asm.XORPD, x86asm.ANDPD, x86asm.ANDNPD, x86asm.ORPD,
				x86asm.PINSRW, x86asm.PINSRD, x86asm.PINSRQ, x86asm.PEXTRW, x86asm.PEXTRD, x86asm.PEXTRQ, x86asm.PSHUFD, x86asm.SHUFPD, x86asm.UNPCKLPD, x86asm.UNPCKHPD, x86asm.UCOMISD, x86asm.COMISD, x86asm.ROUNDSD,
				x86asm.PUNPCKHWD, x86asm.PUNPCKLWD, x86asm.PUNPCKHDQ, x86asm.PUNPCKLDQ, x86asm.PUNPCKHQDQ, x86asm.PUNPCKLQDQ,
				x86asm.PXOR, x86asm.PAND, x86asm.PANDN, x86asm.POR, x86asm.PSRLW, x86asm.PSLLW, x86asm.PSRLD, x86asm.PSLLD, x86asm.PSLLQ, x86asm.PSRLQ,
				x86asm.PMULHUW, x86asm.PMULLW, x86asm.PCMPEQB, x86asm.PCMPGTB, x86asm.PMOVMSKB, x86asm.PADDB, x86asm.PSUBB, x86asm.PMINUB, x86asm.PMAXUB,
				x86asm.PACKUSWB, x86asm.PUNPCKHBW, x86asm.PUNPCKLBW, x86asm.PSRLDQ, x86asm.PSLLDQ, x86asm.PADDD, x86asm.PSUBD, x86asm.PADDQ, x86asm.PSUBQ, x86asm.PCMPEQD, x86asm.PCMPGTD:
				prefix++
			}
		} else if inst.Prefix[prefix] == x86asm.PrefixBND {
			// 未启用 MPX，BND 不改变近分支语义。短 JMP (EB) 不属于 BND 编码。
			if inst.Op != x86asm.JMP || inst.PCRel != 1 {
				prefix++
			}
		} else if inst.Prefix[prefix]&0xff == x86asm.PrefixREPN {
			switch inst.Op {
			case x86asm.CRC32, x86asm.MOVDDUP, x86asm.MOVSD_XMM, x86asm.CMPSD_XMM, x86asm.DIVSD, x86asm.ADDSD, x86asm.SUBSD, x86asm.MULSD, x86asm.MINSD, x86asm.MAXSD, x86asm.SQRTSD,
				x86asm.CVTSI2SD, x86asm.CVTTSD2SI, x86asm.CVTSD2SI, x86asm.CVTSD2SS, x86asm.PSHUFLW, x86asm.LDDQU:
				prefix++
			}
		} else if inst.Prefix[prefix]&0xff == x86asm.PrefixREP {
			switch inst.Op {
			case x86asm.TZCNT:
				// 虚拟 CPU 未声明 BMI1，F3 0F BC 按 BSF 执行。
				inst.Op = x86asm.BSF
				prefix++
			case x86asm.LZCNT:
				// CPUID 扩展叶未声明 LZCNT，F3 0F BD 按 BSR 执行。
				inst.Op = x86asm.BSR
				prefix++
			case x86asm.POPCNT, x86asm.MOVQ, x86asm.MOVDQU, x86asm.MOVSS, x86asm.RET, x86asm.CVTSI2SS, x86asm.DIVSS, x86asm.CVTSS2SD,
				x86asm.ADDSS, x86asm.SUBSS, x86asm.MULSS, x86asm.MINSS, x86asm.MAXSS, x86asm.CVTTSS2SI, x86asm.CVTTPS2DQ, x86asm.CMPSS:
				prefix++
			}
		}
		if inst.Prefix[prefix]&0xff == x86asm.PrefixDataSize && inst.DataSize == 16 {
			switch inst.Op {
			case x86asm.MOV, x86asm.MOVZX, x86asm.MOVSX, x86asm.XCHG, x86asm.LEA, x86asm.TEST, x86asm.CMP, x86asm.NOT, x86asm.POPCNT, x86asm.BSR, x86asm.CRC32,
				x86asm.BT, x86asm.BTR, x86asm.BTS, x86asm.BTC,
				x86asm.AND, x86asm.OR, x86asm.XOR, x86asm.ADD, x86asm.SUB, x86asm.ADC, x86asm.SBB,
				x86asm.INC, x86asm.DEC, x86asm.NEG, x86asm.SHL, x86asm.SHR, x86asm.SAR, x86asm.ROL, x86asm.ROR, x86asm.DIV,
				x86asm.CMOVA, x86asm.CMOVAE, x86asm.CMOVB, x86asm.CMOVBE, x86asm.CMOVE, x86asm.CMOVNE, x86asm.CMOVO, x86asm.CMOVNO,
				x86asm.CMOVG, x86asm.CMOVGE, x86asm.CMOVL, x86asm.CMOVLE, x86asm.CMOVS, x86asm.CMOVNS, x86asm.CMOVP, x86asm.CMOVNP:
				prefix++
			}
		}
		if inst.Prefix[prefix] != 0 && (!inst.Prefix[prefix].IsREX() || inst.Prefix[prefix+1] != 0) {
			return fmt.Errorf("unsupported prefix at %#x: %s", ip, *inst)
		}
	}
	return nil
}

func (c *CPU) runUntil(stop uint64) error {
	var buf [15]byte
	var scratch decoded
	for *c.left > stop {
		*c.left--
		n, fault := c.mem.Fetch(c.IP, buf[:])
		entry := c.decoder.lookup(c.IP, buf[:n])
		if entry == nil {
			if err := c.decoder.fill(c.IP, buf[:n], fault, &scratch.inst); err != nil {
				return err
			}
			entry = &scratch
		} else if entry.probe {
			entry.probe = false
			entry.block = c.decoder.registerBlock(c.IP, buf[:])
		}
		// 首条已扣费。剩余预算不足时仍逐条执行，精确停在时间片或预算边界。
		if b := entry.block; b != nil && *c.left-stop >= uint64(b.count-1) {
			*c.left -= uint64(b.count - 1)
			for _, op := range b.ops[:b.count] {
				value := op.imm
				if op.src != 0 {
					value = c.Regs[op.src-x86asm.RAX]
				}
				c.writeRegister(op.op, op.dst, value)
			}
			c.IP += uint64(b.size)
			continue
		}
		inst := &entry.inst
		next := c.IP + uint64(inst.Len)
		if inst.Op == x86asm.NOP {
			c.IP = next
			continue
		}
		if isMMX(inst.Args[0]) || isMMX(inst.Args[1]) {
			if err := c.mmx(*inst, next); err != nil {
				return err
			}
			c.IP = next
			continue
		}
		switch inst.Op {
		case x86asm.EMMS:
			c.depth = 0
		case x86asm.FWAIT:
			// 当前支持的 x87 控制字屏蔽所有异常，FXRSTOR 也拒绝待处理异常。
		case x86asm.FXSAVE, x86asm.FXSAVE64, x86asm.FXRSTOR, x86asm.FXRSTOR64, x86asm.STMXCSR, x86asm.LDMXCSR:
			if err := c.fxState(*inst, next); err != nil {
				return fmt.Errorf("%s at %#x: %w", inst.Op, c.IP, err)
			}
		case x86asm.FLD, x86asm.FSTP, x86asm.FXCH:
			if err := c.floatTransfer(*inst, next); err != nil {
				return err
			}
			c.recordFloat(*inst, next)
		case x86asm.FLDZ, x86asm.FLD1, x86asm.FILD, x86asm.FISTP, x86asm.FNSTCW, x86asm.FLDCW, x86asm.FCHS, x86asm.FPREM, x86asm.FNSTSW,
			x86asm.FCMOVB, x86asm.FCMOVBE, x86asm.FCMOVE, x86asm.FCMOVU, x86asm.FCMOVNB, x86asm.FCMOVNBE, x86asm.FCMOVNE, x86asm.FCMOVNU,
			x86asm.FADD, x86asm.FADDP, x86asm.FMUL, x86asm.FMULP, x86asm.FSUBP, x86asm.FUCOMI, x86asm.FUCOMIP:
			if err := c.floatOp(*inst, next); err != nil {
				return fmt.Errorf("x87 %s at %#x: %w", inst.Op, c.IP, err)
			}
			if inst.Op != x86asm.FNSTCW && inst.Op != x86asm.FLDCW && inst.Op != x86asm.FNSTSW {
				c.recordFloat(*inst, next)
			}
		case x86asm.PREFETCHT0, x86asm.PREFETCHNTA:
			// 缓存预取提示没有架构可见的读操作。
		case x86asm.PCMPISTRI:
			if err := c.pcmpistri(*inst, next); err != nil {
				return err
			}
		case x86asm.MFENCE, x86asm.LFENCE, x86asm.SFENCE:
			// 来宾线程串行执行，每次访存都在下一条指令前完成，已满足屏障顺序。
		case x86asm.RDTSC:
			ticks := uint64(monotime.Now() - c.started)
			c.Regs[RAX], c.Regs[RDX] = uint64(uint32(ticks)), ticks>>32
		case x86asm.CLD, x86asm.STD:
			c.backward = inst.Op == x86asm.STD
		case x86asm.STC:
			c.flags |= 1
		case x86asm.LAHF:
			c.Regs[RAX] = c.Regs[RAX]&^0xff00 | (c.flags&ahFlags|2)<<8
		case x86asm.SAHF:
			c.flags = c.flags&^ahFlags | c.Regs[RAX]>>8&ahFlags
		case x86asm.CPUID:
			c.cpuid()
		case x86asm.BSWAP:
			dst, ok := c.register(inst.Args[0])
			if !ok || dst.mask < 0xffffffff {
				return unsupported(c.IP, *inst)
			}
			if dst.mask == 0xffffffff {
				dst.write(uint64(bits.ReverseBytes32(uint32(dst.read()))))
			} else {
				dst.write(bits.ReverseBytes64(dst.read()))
			}
		case x86asm.XCHG, x86asm.XADD:
			if err := c.exchange(inst, next); err != nil {
				return err
			}
		case x86asm.MOVUPS, x86asm.MOVAPS, x86asm.MOVHPS, x86asm.MOVHLPS, x86asm.MOVUPD, x86asm.MOVAPD, x86asm.MOVLPD, x86asm.MOVHPD, x86asm.MOVDDUP, x86asm.MOVSD_XMM, x86asm.CMPSD_XMM,
			x86asm.MOVSS, x86asm.UCOMISS, x86asm.COMISS, x86asm.CVTSI2SS, x86asm.CVTTSS2SI, x86asm.CVTTPS2DQ, x86asm.DIVSS, x86asm.CVTSS2SD,
			x86asm.ADDSS, x86asm.SUBSS, x86asm.MULSS, x86asm.MINSS, x86asm.MAXSS, x86asm.ADDPS, x86asm.SUBPS, x86asm.MULPS, x86asm.DIVPS,
			x86asm.ADDPD, x86asm.SUBPD, x86asm.MULPD, x86asm.DIVPD,
			x86asm.PCMPGTW, x86asm.LDDQU, x86asm.PALIGNR, x86asm.PSHUFB, x86asm.PMINUD, x86asm.PMAXUD, x86asm.PMINSD, x86asm.PMAXSD, x86asm.PMOVSXDQ, x86asm.PMOVZXDQ, x86asm.PBLENDVB, x86asm.PBLENDW, x86asm.BLENDVPS, x86asm.BLENDVPD, x86asm.PTEST,
			x86asm.DIVSD, x86asm.ADDSD, x86asm.SUBSD, x86asm.MULSD, x86asm.MINSD, x86asm.MAXSD, x86asm.SQRTSD, x86asm.ROUNDSD,
			x86asm.CVTSI2SD, x86asm.CVTTSD2SI, x86asm.CVTSD2SI, x86asm.CVTSD2SS, x86asm.UCOMISD, x86asm.COMISD,
			x86asm.XORPS, x86asm.ANDPS, x86asm.ANDNPS, x86asm.ORPS, x86asm.MOVD, x86asm.MOVQ, x86asm.MOVDQA, x86asm.MOVDQU, x86asm.MOVNTDQ,
			x86asm.PUNPCKHWD, x86asm.PUNPCKLWD, x86asm.PUNPCKHDQ, x86asm.PUNPCKLDQ, x86asm.PUNPCKHQDQ, x86asm.PUNPCKLQDQ,
			x86asm.PINSRW, x86asm.PINSRD, x86asm.PINSRQ, x86asm.PEXTRW, x86asm.PEXTRD, x86asm.PEXTRQ, x86asm.PSHUFD, x86asm.PSHUFLW, x86asm.SHUFPD, x86asm.SHUFPS, x86asm.UNPCKLPD, x86asm.UNPCKHPD, x86asm.UNPCKLPS,
			x86asm.CMPSS, x86asm.XORPD, x86asm.ANDPD, x86asm.ANDNPD, x86asm.ORPD,
			x86asm.PXOR, x86asm.PAND, x86asm.PANDN, x86asm.POR, x86asm.PSRLW, x86asm.PSLLW, x86asm.PSRLD, x86asm.PSLLD, x86asm.PSLLQ, x86asm.PSRLQ,
			x86asm.PMULHUW, x86asm.PMULLW, x86asm.PCMPEQB, x86asm.PCMPGTB, x86asm.PMOVMSKB, x86asm.PADDB, x86asm.PSUBB, x86asm.PMINUB, x86asm.PMAXUB,
			x86asm.PACKUSWB, x86asm.PUNPCKHBW, x86asm.PUNPCKLBW, x86asm.PSRLDQ, x86asm.PSLLDQ, x86asm.PADDD, x86asm.PSUBD, x86asm.PADDQ, x86asm.PSUBQ, x86asm.PCMPEQD, x86asm.PCMPGTD:
			if err := c.vector(*inst, next); err != nil {
				return err
			}
		case x86asm.MOVSQ, x86asm.MOVSD, x86asm.MOVSB, x86asm.STOSD, x86asm.STOSB, x86asm.STOSQ:
			if err := c.stringOp(inst.Op, inst.Prefix[0] == x86asm.PrefixREP); err != nil {
				return err
			}
		case x86asm.IMUL:
			if err := c.multiply(inst, next); err != nil {
				return err
			}
		case x86asm.MUL:
			// F6 的字节操作数宽度由操作码决定，DataSize 仍可能是 32。
			width := inst.MemBytes * 8
			if reg, ok := c.register(inst.Args[0]); ok {
				width = bits.Len64(reg.mask)
			}
			if width != 8 && width != 32 && width != 64 {
				return unsupported(c.IP, *inst)
			}
			value, err := c.readOperand(inst, 0, next)
			if err != nil {
				return err
			}
			var upper uint64
			switch width {
			case 8:
				product := (c.Regs[RAX] & 0xff) * value
				c.Regs[RAX] = c.Regs[RAX]&^0xffff | product
				upper = product >> 8
			case 32:
				hi, lo := bits.Mul32(uint32(c.Regs[RAX]), uint32(value))
				upper, c.Regs[RAX] = uint64(hi), uint64(lo)
				c.Regs[RDX] = upper
			case 64:
				upper, c.Regs[RAX] = bits.Mul64(c.Regs[RAX], value)
				c.Regs[RDX] = upper
			}
			c.flags &^= 1 | overflowFlag
			if upper != 0 {
				c.flags |= 1 | overflowFlag
			}
		case x86asm.CDQ:
			c.Regs[RDX] = uint64(uint32(int32(c.Regs[RAX]) >> 31))
		case x86asm.CQO:
			c.Regs[RDX] = uint64(int64(c.Regs[RAX]) >> 63)
		case x86asm.CBW:
			c.Regs[RAX] = c.Regs[RAX]&^0xffff | uint64(uint16(int16(int8(c.Regs[RAX]))))
		case x86asm.CWDE:
			c.Regs[RAX] = uint64(uint32(int32(int16(c.Regs[RAX]))))
		case x86asm.CDQE:
			c.Regs[RAX] = uint64(int64(int32(c.Regs[RAX])))
		case x86asm.DIV:
			if inst.DataSize != 64 && inst.DataSize != 32 && inst.DataSize != 16 || inst.MemBytes != 0 && inst.MemBytes*8 != inst.DataSize {
				return unsupported(c.IP, *inst)
			}
			if reg, ok := c.register(inst.Args[0]); ok && bits.Len64(reg.mask) != inst.DataSize {
				return unsupported(c.IP, *inst)
			}
			divisor, err := c.readOperand(inst, 0, next)
			if err != nil {
				return err
			}
			if divisor == 0 {
				return fmt.Errorf("%w at %#x: zero divisor", ErrDivide, c.IP)
			}
			hi, lo := c.Regs[RDX], c.Regs[RAX]
			mask := ^uint64(0) >> (64 - inst.DataSize)
			if hi&mask >= divisor {
				return fmt.Errorf("%w at %#x: quotient overflow", ErrDivide, c.IP)
			}
			if inst.DataSize == 16 {
				dividend := (hi&mask)<<16 | lo&mask
				c.Regs[RAX] = lo&^mask | dividend/divisor
				c.Regs[RDX] = hi&^mask | dividend%divisor
			} else if inst.DataSize == 32 {
				q, r := bits.Div32(uint32(hi), uint32(lo), uint32(divisor))
				c.Regs[RAX], c.Regs[RDX] = uint64(q), uint64(r)
			} else {
				c.Regs[RAX], c.Regs[RDX] = bits.Div64(hi, lo, divisor)
			}
		case x86asm.IDIV:
			if inst.DataSize != 32 && inst.DataSize != 64 || inst.MemBytes != 0 && inst.MemBytes*8 != inst.DataSize {
				return unsupported(c.IP, *inst)
			}
			if reg, ok := c.register(inst.Args[0]); ok && bits.Len64(reg.mask) != inst.DataSize {
				return unsupported(c.IP, *inst)
			}
			raw, err := c.readOperand(inst, 0, next)
			if err != nil {
				return err
			}
			if inst.DataSize == 64 {
				err = c.divide64(raw)
			} else {
				err = c.divide32(int64(int32(raw)))
			}
			if err != nil {
				return err
			}
		case x86asm.SYSCALL:
			c.Regs[RCX], c.Regs[R11] = next, c.Flags()
			c.IP = next
			return nil
		case x86asm.CALL, x86asm.JMP:
			// 先读取目标，CALL [rsp] 使用压入返回地址前的栈指针。
			target := next
			if rel, ok := inst.Args[0].(x86asm.Rel); ok {
				target += uint64(rel)
			} else {
				var err error
				target, err = c.readOperand(inst, 0, next)
				if err != nil {
					return err
				}
			}
			if inst.Op == x86asm.CALL {
				if err := c.push(next); err != nil {
					return err
				}
			}
			next = target
		case x86asm.RET:
			if inst.Args[0] != nil {
				return unsupported(c.IP, *inst)
			}
			var err error
			next, err = c.pop(c.Regs[RSP])
			if err != nil {
				return err
			}
		case x86asm.LEAVE:
			frame, err := c.pop(c.Regs[RBP])
			if err != nil {
				return err
			}
			c.Regs[RBP] = frame
		case x86asm.PUSH:
			// 源操作数可能使用压栈前的 RSP。
			value, err := c.readOperand(inst, 0, next)
			if err != nil {
				return err
			}
			if err := c.push(value); err != nil {
				return err
			}
		case x86asm.POP:
			if dst, ok := inst.Args[0].(x86asm.Mem); ok && inst.MemBytes == 8 {
				// 内存目标按弹栈后的 RSP 寻址。写入失败时保留故障指令前的栈顶。
				sp := c.Regs[RSP]
				value, err := c.pop(sp)
				if err != nil {
					return err
				}
				if err := c.writeValue(inst, dst, next, value); err != nil {
					c.Regs[RSP] = sp
					return err
				}
				break
			}
			reg, ok := inst.Args[0].(x86asm.Reg)
			if !ok || reg < x86asm.RAX || reg > x86asm.R15 {
				return unsupported(c.IP, *inst)
			}
			value, err := c.pop(c.Regs[RSP])
			if err != nil {
				return err
			}
			c.Regs[reg-x86asm.RAX] = value
		case x86asm.JE, x86asm.JNE, x86asm.JA, x86asm.JBE, x86asm.JB, x86asm.JAE, x86asm.JS, x86asm.JNS, x86asm.JP, x86asm.JNP,
			x86asm.JG, x86asm.JGE, x86asm.JL, x86asm.JLE, x86asm.JO, x86asm.JNO:
			rel, ok := inst.Args[0].(x86asm.Rel)
			if !ok {
				return unsupported(c.IP, *inst)
			}
			if c.condition(inst.Op) {
				next += uint64(rel)
			}
		case x86asm.CMOVA, x86asm.CMOVAE, x86asm.CMOVB, x86asm.CMOVBE, x86asm.CMOVE, x86asm.CMOVNE,
			x86asm.CMOVO, x86asm.CMOVNO, x86asm.CMOVP, x86asm.CMOVNP,
			x86asm.CMOVG, x86asm.CMOVGE, x86asm.CMOVL, x86asm.CMOVLE, x86asm.CMOVS, x86asm.CMOVNS:
			dst, ok := c.register(inst.Args[0])
			if !ok {
				return unsupported(c.IP, *inst)
			}
			// 条件不成立时也要检查源操作数。
			value, err := c.readOperand(inst, 1, next)
			if err != nil {
				return err
			}
			if !c.condition(inst.Op) {
				value = dst.read()
			}
			dst.write(value)
		case x86asm.SETA, x86asm.SETAE, x86asm.SETB, x86asm.SETBE, x86asm.SETE, x86asm.SETNE,
			x86asm.SETG, x86asm.SETGE, x86asm.SETL, x86asm.SETLE, x86asm.SETS, x86asm.SETNS, x86asm.SETO, x86asm.SETP, x86asm.SETNP:
			var value uint64
			if c.condition(inst.Op) {
				value = 1
			}
			if mem, ok := inst.Args[0].(x86asm.Mem); ok {
				if err := c.writeValue(inst, mem, next, value); err != nil {
					return err
				}
			} else if dst, ok := c.register(inst.Args[0]); ok {
				dst.write(value)
			} else {
				return unsupported(c.IP, *inst)
			}
		case x86asm.MOV, x86asm.MOVSX, x86asm.MOVSXD, x86asm.MOVZX, x86asm.LEA, x86asm.CMP, x86asm.XOR, x86asm.AND, x86asm.OR,
			x86asm.SUB, x86asm.SBB, x86asm.ADD, x86asm.ADC, x86asm.INC, x86asm.DEC, x86asm.NEG, x86asm.NOT,
			x86asm.TEST, x86asm.SAR, x86asm.SHR, x86asm.SHL, x86asm.SHLD, x86asm.SHRD, x86asm.ROL, x86asm.ROR, x86asm.RCR, x86asm.CMPXCHG,
			x86asm.BSF, x86asm.BSR, x86asm.POPCNT, x86asm.CRC32, x86asm.BT, x86asm.BTR, x86asm.BTS, x86asm.BTC, x86asm.CMPXCHG8B, x86asm.CMPXCHG16B:
			if err := c.executeData(inst, next); err != nil {
				return err
			}
		default:
			return unsupported(c.IP, *inst)
		}
		c.IP = next
	}
	if *c.left != 0 {
		return ErrYield
	}
	return fmt.Errorf("%w at %#x", ErrLimit, c.IP)
}

// 只报告解释器的虚拟 CPU，避免来宾按宿主特性分派到未实现的加速指令。
func (c *CPU) cpuid() {
	leaf := uint32(c.Regs[RAX])
	var eax, ebx, ecx, edx uint32
	switch leaf {
	case 0:
		eax = 1
		vendor := "LXNTEmulator"
		if c.IntelVendor {
			vendor = "GenuineIntel"
		}
		ebx = binary.LittleEndian.Uint32([]byte(vendor[:4]))
		edx = binary.LittleEndian.Uint32([]byte(vendor[4:8]))
		ecx = binary.LittleEndian.Uint32([]byte(vendor[8:]))
	case 0x80000000:
		eax = 0x80000001
	case 0x80000001:
		edx = 1 << 29 // Long mode
		if c.X86V2 {
			ecx = 1 // LAHF/SAHF in long mode
		}
	default:
		// 叶 1 和超出范围的查询均返回最高基本叶。
		eax = 6 << 8
		// x86-64 基线指令族。具体操作数和浮点控制模式仍由解释器逐条检查。
		edx = 1<<0 | 1<<8 | 1<<15 | 1<<23 | 1<<24 | 1<<25 | 1<<26 // FPU、CX8、CMOV、MMX、FXSR、SSE、SSE2
		if c.X86V2 {
			ecx = 1<<0 | 1<<9 | 1<<13 | 1<<19 | 1<<20 | 1<<23 // SSE3、SSSE3、CX16、SSE4.1、SSE4.2、POPCNT
		}
	}
	c.Regs[RAX], c.Regs[RBX], c.Regs[RCX], c.Regs[RDX] = uint64(eax), uint64(ebx), uint64(ecx), uint64(edx)
}

func (c *CPU) divide64(divisor uint64) error {
	if divisor == 0 {
		return fmt.Errorf("%w at %#x: zero divisor", ErrDivide, c.IP)
	}
	hi, lo := c.Regs[RDX], c.Regs[RAX]
	negative := int64(hi) < 0
	negQuotient := negative != (int64(divisor) < 0)
	if negative {
		var borrow uint64
		lo, borrow = bits.Sub64(0, lo, 0)
		hi, _ = bits.Sub64(0, hi, borrow)
	}
	if int64(divisor) < 0 {
		divisor = -divisor
	}
	if hi >= divisor {
		return fmt.Errorf("%w at %#x: quotient overflow", ErrDivide, c.IP)
	}
	q, r := bits.Div64(hi, lo, divisor)
	if q > 1<<63 || q == 1<<63 && !negQuotient {
		return fmt.Errorf("%w at %#x: quotient overflow", ErrDivide, c.IP)
	}
	if negQuotient {
		q = -q
	}
	if negative {
		r = -r
	}
	c.Regs[RAX], c.Regs[RDX] = q, r
	return nil
}

func (c *CPU) divide32(divisor int64) error {
	dividend := int64(c.Regs[RDX]<<32 | uint64(uint32(c.Regs[RAX])))
	if divisor == 0 {
		return fmt.Errorf("%w at %#x: zero divisor", ErrDivide, c.IP)
	}
	quotient := dividend / divisor
	if int64(int32(quotient)) != quotient {
		return fmt.Errorf("%w at %#x: quotient overflow", ErrDivide, c.IP)
	}
	c.Regs[RAX] = uint64(uint32(quotient))
	c.Regs[RDX] = uint64(uint32(dividend % divisor))
	return nil
}

func (c *CPU) stringOp(op x86asm.Op, repeat bool) error {
	var data [8]byte
	size := 1
	if op == x86asm.STOSD || op == x86asm.MOVSD {
		size = 4
	} else if op == x86asm.MOVSQ || op == x86asm.STOSQ {
		size = 8
	}
	binary.LittleEndian.PutUint64(data[:], c.Regs[RAX])
	move := op == x86asm.MOVSQ || op == x86asm.MOVSD || op == x86asm.MOVSB
	step := uint64(size)
	if c.backward {
		step = -step
	}
	// 首次迭代已在取指时计费。
	for !repeat || c.Regs[RCX] != 0 {
		if move {
			if err := c.mem.Read(c.Regs[RSI], data[:size]); err != nil {
				return fmt.Errorf("string read at IP %#x: %w", c.IP, err)
			}
		}
		if err := c.mem.Write(c.Regs[RDI], data[:size]); err != nil {
			return fmt.Errorf("string write at IP %#x: %w", c.IP, err)
		}
		if move {
			c.Regs[RSI] += step
		}
		c.Regs[RDI] += step
		if !repeat {
			break
		}
		c.Regs[RCX]--
		if c.Regs[RCX] != 0 {
			if *c.left == 0 {
				return fmt.Errorf("%w at %#x", ErrLimit, c.IP)
			}
			*c.left--
		}
	}
	return nil
}

func (c *CPU) push(value uint64) error {
	binary.LittleEndian.PutUint64(c.scalar[:], value)
	sp := c.Regs[RSP] - 8
	if err := c.mem.Write(sp, c.scalar[:]); err != nil {
		return fmt.Errorf("stack write at IP %#x: %w", c.IP, err)
	}
	c.Regs[RSP] = sp
	return nil
}

func (c *CPU) pop(sp uint64) (uint64, error) {
	if err := c.mem.Read(sp, c.scalar[:]); err != nil {
		return 0, fmt.Errorf("stack read at IP %#x: %w", c.IP, err)
	}
	c.Regs[RSP] = sp + 8
	return binary.LittleEndian.Uint64(c.scalar[:]), nil
}

func unsupported(ip uint64, inst x86asm.Inst) error {
	return fmt.Errorf("unsupported instruction at %#x: %s", ip, inst)
}

const (
	zeroFlag     = 1 << 6
	signFlag     = 1 << 7
	overflowFlag = 1 << 11
	ahFlags      = signFlag | zeroFlag | 1<<4 | 1<<2 | 1 // SF、ZF、AF、PF 和 CF
)

func (c *CPU) condition(op x86asm.Op) bool {
	zero, carry := c.flags&zeroFlag != 0, c.flags&1 != 0
	less := (c.flags&signFlag != 0) != (c.flags&overflowFlag != 0)
	switch op {
	case x86asm.JP, x86asm.SETP, x86asm.CMOVP, x86asm.FCMOVU:
		return c.flags&4 != 0
	case x86asm.JNP, x86asm.SETNP, x86asm.CMOVNP, x86asm.FCMOVNU:
		return c.flags&4 == 0
	case x86asm.JO, x86asm.SETO, x86asm.CMOVO:
		return c.flags&overflowFlag != 0
	case x86asm.JNO, x86asm.CMOVNO:
		return c.flags&overflowFlag == 0
	case x86asm.JE, x86asm.CMOVE, x86asm.SETE, x86asm.FCMOVE:
		return zero
	case x86asm.JNE, x86asm.CMOVNE, x86asm.SETNE, x86asm.FCMOVNE:
		return !zero
	case x86asm.JA, x86asm.CMOVA, x86asm.SETA, x86asm.FCMOVNBE:
		return !carry && !zero
	case x86asm.JBE, x86asm.CMOVBE, x86asm.SETBE, x86asm.FCMOVBE:
		return carry || zero
	case x86asm.JB, x86asm.CMOVB, x86asm.SETB, x86asm.FCMOVB:
		return carry
	case x86asm.JAE, x86asm.CMOVAE, x86asm.SETAE, x86asm.FCMOVNB:
		return !carry
	case x86asm.JS, x86asm.CMOVS, x86asm.SETS:
		return c.flags&signFlag != 0
	case x86asm.JNS, x86asm.CMOVNS, x86asm.SETNS:
		return c.flags&signFlag == 0
	case x86asm.JG, x86asm.CMOVG, x86asm.SETG:
		return !zero && !less
	case x86asm.JGE, x86asm.CMOVGE, x86asm.SETGE:
		return !less
	case x86asm.JL, x86asm.CMOVL, x86asm.SETL:
		return less
	case x86asm.JLE, x86asm.CMOVLE, x86asm.SETLE:
		return zero || less
	}
	panic("unexpected conditional branch")
}

func arithmetic(a, b, mask uint64, add bool) (uint64, uint64) {
	return arithmeticWithCarry(a, b, mask, add, 0)
}

func arithmeticWithCarry(a, b, mask uint64, add bool, input uint64) (uint64, uint64) {
	d := (a - b - input) & mask
	sign := mask ^ (mask >> 1)
	carry := a < b || a == b && input != 0
	overflow := (a^b)&(a^d)&sign != 0
	if add {
		d = (a + b + input) & mask
		carry = d < a || d == a && input != 0
		overflow = ^(a^b)&(a^d)&sign != 0
	}
	flags := resultFlags(d, mask)
	if carry {
		flags |= 1
	}
	if (a^b^d)&16 != 0 {
		flags |= 1 << 4
	}
	if overflow {
		flags |= overflowFlag
	}
	return d, flags
}

func resultFlags(d, mask uint64) uint64 {
	flags := uint64(0x202)
	if bits.OnesCount8(byte(d))%2 == 0 {
		flags |= 1 << 2
	}
	if d == 0 {
		flags |= zeroFlag
	}
	if d&(mask^(mask>>1)) != 0 {
		flags |= signFlag
	}
	return flags
}
