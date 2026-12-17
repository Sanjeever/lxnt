package cpu

import (
	"errors"
	"fmt"
	"math/bits"

	"golang.org/x/arch/x86/x86asm"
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
)

type Registers [16]uint64

type Code interface {
	Fetch(addr uint64, dst []byte) (int, error)
}

type CPU struct {
	Regs  Registers
	IP    uint64
	flags uint64
	left  uint64
	code  Code
}

var ErrLimit = errors.New("instruction limit reached")

func New(code Code, entry, stack, limit uint64) *CPU {
	return &CPU{code: code, IP: entry, Regs: Registers{RSP: stack}, flags: 0x202, left: limit}
}

// Run 在 syscall 后暂停。调用方写入结果后再次调用，沿用剩余指令预算。
func (c *CPU) Run() error {
	var buf [15]byte
	for c.left > 0 {
		c.left--
		n, fault := c.code.Fetch(c.IP, buf[:])
		inst, err := x86asm.Decode(buf[:n], 64)
		if err != nil || inst.Op == 0 {
			if fault != nil && (err == nil || errors.Is(err, x86asm.ErrTruncated)) {
				return fmt.Errorf("fetch at %#x: %w", c.IP, fault)
			}
			if err == nil {
				err = x86asm.ErrUnrecognized
			}
			return fmt.Errorf("decode at %#x: %w", c.IP, err)
		}
		next := c.IP + uint64(inst.Len)
		if inst.Prefix[0] != 0 && (!inst.Prefix[0].IsREX() || inst.Prefix[1] != 0) {
			return fmt.Errorf("unsupported prefix at %#x: %s", c.IP, inst)
		}
		switch inst.Op {
		case x86asm.SYSCALL:
			c.Regs[RCX], c.Regs[R11] = next, c.flags
			c.IP = next
			return nil
		case x86asm.JMP, x86asm.JE, x86asm.JNE:
			rel, ok := inst.Args[0].(x86asm.Rel)
			if !ok {
				return unsupported(c.IP, inst)
			}
			if inst.Op == x86asm.JMP || (inst.Op == x86asm.JE) == (c.flags&zeroFlag != 0) {
				next += uint64(rel)
			}
		case x86asm.MOV, x86asm.LEA, x86asm.CMP, x86asm.XOR, x86asm.AND:
			dst, ok := inst.Args[0].(x86asm.Reg)
			if !ok || dst < x86asm.EAX || dst > x86asm.R15 {
				return unsupported(c.IP, inst)
			}
			reg := &c.Regs[(dst-x86asm.EAX)%16]
			mask := ^uint64(0)
			if dst <= x86asm.R15L {
				mask = 0xffffffff
			}
			if inst.Op == x86asm.LEA {
				mem, ok := inst.Args[1].(x86asm.Mem)
				if !ok || mem.Base != x86asm.RIP || mem.Index != 0 {
					return unsupported(c.IP, inst)
				}
				*reg = (next + uint64(mem.Disp)) & mask
			} else {
				var value uint64
				switch src := inst.Args[1].(type) {
				case x86asm.Imm:
					value = uint64(src) & mask
				case x86asm.Reg:
					if src < x86asm.EAX || src > x86asm.R15 {
						return unsupported(c.IP, inst)
					}
					value = c.Regs[(src-x86asm.EAX)%16] & mask
				default:
					return unsupported(c.IP, inst)
				}
				switch inst.Op {
				case x86asm.MOV:
					*reg = value
				case x86asm.CMP:
					c.flags = compare(*reg&mask, value, mask)
				case x86asm.XOR:
					*reg = (*reg ^ value) & mask
					c.flags = resultFlags(*reg, mask)
				case x86asm.AND:
					*reg &= value
					c.flags = resultFlags(*reg, mask)
				}
			}
		default:
			return unsupported(c.IP, inst)
		}
		c.IP = next
	}
	return fmt.Errorf("%w at %#x", ErrLimit, c.IP)
}

func unsupported(ip uint64, inst x86asm.Inst) error {
	return fmt.Errorf("unsupported instruction at %#x: %s", ip, inst)
}

const zeroFlag = 1 << 6

func compare(a, b, mask uint64) uint64 {
	d := (a - b) & mask
	sign := mask ^ (mask >> 1)
	flags := resultFlags(d, mask)
	if a < b {
		flags |= 1
	}
	if (a^b^d)&16 != 0 {
		flags |= 1 << 4
	}
	if (a^b)&(a^d)&sign != 0 {
		flags |= 1 << 11
	}
	return flags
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
		flags |= 1 << 7
	}
	return flags
}
