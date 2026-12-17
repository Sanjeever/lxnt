package cpu

import (
	"encoding/binary"
	"fmt"

	"golang.org/x/arch/x86/x86asm"
)

func (c *CPU) vector(inst x86asm.Inst, next uint64) error {
	var value [16]byte
	width := 16
	if inst.Op == x86asm.MOVQ {
		width = 8
	}
	aligned := width == 16 && inst.Op != x86asm.MOVUPS && inst.Op != x86asm.MOVDQU
	switch src := inst.Args[1].(type) {
	case x86asm.Reg:
		if src >= x86asm.X0 && src <= x86asm.X15 {
			copy(value[:width], c.xmm[src-x86asm.X0][:width])
		} else if width == 8 && src >= x86asm.RAX && src <= x86asm.R15 {
			binary.LittleEndian.PutUint64(value[:], c.Regs[src-x86asm.RAX])
		} else {
			return unsupported(c.IP, inst)
		}
	case x86asm.Mem:
		addr := c.linear(src, next)
		if aligned && addr%16 != 0 {
			return fmt.Errorf("unaligned %s read at %#x, IP %#x", inst.Op, addr, c.IP)
		}
		if err := c.mem.Read(addr, value[:width]); err != nil {
			return fmt.Errorf("vector read at IP %#x: %w", c.IP, err)
		}
	default:
		return unsupported(c.IP, inst)
	}
	switch dst := inst.Args[0].(type) {
	case x86asm.Reg:
		if width == 8 && dst >= x86asm.RAX && dst <= x86asm.R15 {
			c.Regs[dst-x86asm.RAX] = binary.LittleEndian.Uint64(value[:])
			return nil
		}
		if dst < x86asm.X0 || dst > x86asm.X15 {
			return unsupported(c.IP, inst)
		}
		reg := &c.xmm[dst-x86asm.X0]
		switch inst.Op {
		case x86asm.PUNPCKLQDQ:
			copy(reg[8:], value[:8])
		case x86asm.XORPS, x86asm.PXOR:
			for i, b := range value {
				reg[i] ^= b
			}
		default:
			*reg = value
		}
	case x86asm.Mem:
		addr := c.linear(dst, next)
		if aligned && addr%16 != 0 {
			return fmt.Errorf("unaligned %s write at %#x, IP %#x", inst.Op, addr, c.IP)
		}
		if err := c.mem.Write(addr, value[:width]); err != nil {
			return fmt.Errorf("vector write at IP %#x: %w", c.IP, err)
		}
	default:
		return unsupported(c.IP, inst)
	}
	return nil
}
