package cpu

import (
	"encoding/binary"
	"fmt"

	"golang.org/x/arch/x86/x86asm"
)

// 解码器在 64 位寻址模式下给出通用寄存器或 RIP。段和地址宽度前缀在取指时拒绝。
func (c *CPU) address(m x86asm.Mem, next uint64) uint64 {
	addr := uint64(m.Disp)
	switch m.Base {
	case 0:
	case x86asm.RIP:
		addr += next
	default:
		addr += c.Regs[m.Base-x86asm.RAX]
	}
	if m.Index != 0 {
		addr += c.Regs[m.Index-x86asm.RAX] * uint64(m.Scale)
	}
	return addr
}

func (c *CPU) source(inst x86asm.Inst, next uint64) (uint64, error) {
	switch src := inst.Args[1].(type) {
	case x86asm.Imm:
		return uint64(src), nil
	case x86asm.Reg:
		if src >= x86asm.EAX && src <= x86asm.R15 {
			return c.Regs[(src-x86asm.EAX)%16], nil
		}
	case x86asm.Mem:
		if inst.MemBytes != 4 && inst.MemBytes != 8 {
			break
		}
		var data [8]byte
		if err := c.mem.Read(c.address(src, next), data[:inst.MemBytes]); err != nil {
			return 0, fmt.Errorf("read at IP %#x: %w", c.IP, err)
		}
		return binary.LittleEndian.Uint64(data[:]), nil
	}
	return 0, unsupported(c.IP, inst)
}

func (c *CPU) store(inst x86asm.Inst, dst x86asm.Mem, next uint64) error {
	if inst.MemBytes != 4 && inst.MemBytes != 8 {
		return unsupported(c.IP, inst)
	}
	value, err := c.source(inst, next)
	if err != nil {
		return err
	}
	var data [8]byte
	binary.LittleEndian.PutUint64(data[:], value)
	if err := c.mem.Write(c.address(dst, next), data[:inst.MemBytes]); err != nil {
		return fmt.Errorf("write at IP %#x: %w", c.IP, err)
	}
	return nil
}
