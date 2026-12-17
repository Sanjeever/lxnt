package cpu

import (
	"fmt"

	"golang.org/x/arch/x86/x86asm"
)

func (c *CPU) vector(inst x86asm.Inst, next uint64) error {
	var value [16]byte
	switch src := inst.Args[1].(type) {
	case x86asm.Reg:
		if src < x86asm.X0 || src > x86asm.X15 {
			return unsupported(c.IP, inst)
		}
		value = c.xmm[src-x86asm.X0]
	case x86asm.Mem:
		addr := c.linear(src, next)
		if inst.Op != x86asm.MOVUPS && addr%16 != 0 {
			return fmt.Errorf("unaligned %s read at %#x, IP %#x", inst.Op, addr, c.IP)
		}
		if err := c.mem.Read(addr, value[:]); err != nil {
			return fmt.Errorf("vector read at IP %#x: %w", c.IP, err)
		}
	default:
		return unsupported(c.IP, inst)
	}
	switch dst := inst.Args[0].(type) {
	case x86asm.Reg:
		if dst < x86asm.X0 || dst > x86asm.X15 {
			return unsupported(c.IP, inst)
		}
		reg := &c.xmm[dst-x86asm.X0]
		if inst.Op == x86asm.XORPS {
			for i, b := range value {
				reg[i] ^= b
			}
		} else {
			*reg = value
		}
	case x86asm.Mem:
		addr := c.linear(dst, next)
		if inst.Op != x86asm.MOVUPS && addr%16 != 0 {
			return fmt.Errorf("unaligned %s write at %#x, IP %#x", inst.Op, addr, c.IP)
		}
		if err := c.mem.Write(addr, value[:]); err != nil {
			return fmt.Errorf("vector write at IP %#x: %w", c.IP, err)
		}
	default:
		return unsupported(c.IP, inst)
	}
	return nil
}
