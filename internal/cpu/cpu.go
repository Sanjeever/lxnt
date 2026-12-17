package cpu

import (
	"encoding/binary"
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

type Memory interface {
	Fetch(addr uint64, dst []byte) (int, error)
	Read(addr uint64, dst []byte) error
	Write(addr uint64, src []byte) error
}

type CPU struct {
	Regs  Registers
	IP    uint64
	flags uint64
	left  uint64
	mem   Memory
}

var ErrLimit = errors.New("instruction limit reached")

func New(mem Memory, entry, stack, limit uint64) *CPU {
	return &CPU{mem: mem, IP: entry, Regs: Registers{RSP: stack}, flags: 0x202, left: limit}
}

// Run 在 syscall 后暂停。调用方写入结果后再次调用，沿用剩余指令预算。
func (c *CPU) Run() error {
	var buf [15]byte
	for c.left > 0 {
		c.left--
		n, fault := c.mem.Fetch(c.IP, buf[:])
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
		if inst.Op == x86asm.STOSD && inst.Prefix[0] == x86asm.PrefixREP && inst.Prefix[1] == 0 {
			if err := c.repeatStore32(); err != nil {
				return err
			}
			c.IP = next
			continue
		}
		if inst.Prefix[0] != 0 && (!inst.Prefix[0].IsREX() || inst.Prefix[1] != 0) {
			return fmt.Errorf("unsupported prefix at %#x: %s", c.IP, inst)
		}
		switch inst.Op {
		case x86asm.SYSCALL:
			c.Regs[RCX], c.Regs[R11] = next, c.flags
			c.IP = next
			return nil
		case x86asm.CALL:
			rel, ok := inst.Args[0].(x86asm.Rel)
			if !ok {
				return unsupported(c.IP, inst)
			}
			if err := c.push(next); err != nil {
				return err
			}
			next += uint64(rel)
		case x86asm.RET:
			if inst.Args[0] != nil {
				return unsupported(c.IP, inst)
			}
			next, err = c.pop()
			if err != nil {
				return err
			}
		case x86asm.PUSH, x86asm.POP:
			reg, ok := inst.Args[0].(x86asm.Reg)
			if !ok || reg < x86asm.RAX || reg > x86asm.R15 {
				return unsupported(c.IP, inst)
			}
			index := reg - x86asm.RAX
			if inst.Op == x86asm.PUSH {
				if err := c.push(c.Regs[index]); err != nil {
					return err
				}
			} else {
				value, err := c.pop()
				if err != nil {
					return err
				}
				c.Regs[index] = value
			}
		case x86asm.JMP, x86asm.JE, x86asm.JNE:
			rel, ok := inst.Args[0].(x86asm.Rel)
			if !ok {
				return unsupported(c.IP, inst)
			}
			if inst.Op == x86asm.JMP || (inst.Op == x86asm.JE) == (c.flags&zeroFlag != 0) {
				next += uint64(rel)
			}
		case x86asm.MOV, x86asm.MOVSXD, x86asm.LEA, x86asm.CMP, x86asm.XOR, x86asm.AND, x86asm.SUB, x86asm.ADD:
			if dest, ok := inst.Args[0].(x86asm.Mem); ok && inst.Op == x86asm.MOV {
				if err := c.store(inst, dest, next); err != nil {
					return err
				}
				break
			}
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
				if !ok {
					return unsupported(c.IP, inst)
				}
				*reg = c.address(mem, next) & mask
			} else {
				value, err := c.source(inst, next)
				if err != nil {
					return err
				}
				value &= mask
				switch inst.Op {
				case x86asm.MOV:
					*reg = value
				case x86asm.MOVSXD:
					*reg = uint64(int64(int32(value))) & mask
				case x86asm.CMP, x86asm.SUB, x86asm.ADD:
					result, flags := arithmetic(*reg&mask, value, mask, inst.Op == x86asm.ADD)
					c.flags = flags
					if inst.Op != x86asm.CMP {
						*reg = result
					}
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

func (c *CPU) repeatStore32() error {
	var data [4]byte
	binary.LittleEndian.PutUint32(data[:], uint32(c.Regs[RAX]))
	// 首次迭代已在取指时计费。当前支持的指令集保持 DF 为零。
	for c.Regs[RCX] != 0 {
		if err := c.mem.Write(c.Regs[RDI], data[:]); err != nil {
			return fmt.Errorf("repeated store at IP %#x: %w", c.IP, err)
		}
		c.Regs[RDI] += 4
		c.Regs[RCX]--
		if c.Regs[RCX] != 0 {
			if c.left == 0 {
				return fmt.Errorf("%w at %#x", ErrLimit, c.IP)
			}
			c.left--
		}
	}
	return nil
}

func (c *CPU) push(value uint64) error {
	var data [8]byte
	binary.LittleEndian.PutUint64(data[:], value)
	sp := c.Regs[RSP] - 8
	if err := c.mem.Write(sp, data[:]); err != nil {
		return fmt.Errorf("stack write at IP %#x: %w", c.IP, err)
	}
	c.Regs[RSP] = sp
	return nil
}

func (c *CPU) pop() (uint64, error) {
	var data [8]byte
	if err := c.mem.Read(c.Regs[RSP], data[:]); err != nil {
		return 0, fmt.Errorf("stack read at IP %#x: %w", c.IP, err)
	}
	c.Regs[RSP] += 8
	return binary.LittleEndian.Uint64(data[:]), nil
}

func unsupported(ip uint64, inst x86asm.Inst) error {
	return fmt.Errorf("unsupported instruction at %#x: %s", ip, inst)
}

const zeroFlag = 1 << 6

func arithmetic(a, b, mask uint64, add bool) (uint64, uint64) {
	d := (a - b) & mask
	sign := mask ^ (mask >> 1)
	carry := a < b
	overflow := (a^b)&(a^d)&sign != 0
	if add {
		d = (a + b) & mask
		carry = d < a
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
		flags |= 1 << 11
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
		flags |= 1 << 7
	}
	return flags
}
