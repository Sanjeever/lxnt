package cpu

import (
	"encoding/binary"
	"fmt"
	"math/bits"

	"golang.org/x/arch/x86/x86asm"
)

// 当前 SSE 运算采用默认舍入和异常屏蔽模式，不模拟粘滞异常标志。
const defaultMXCSR = 0x1f80

func (c *CPU) recordFloat(inst x86asm.Inst, next uint64) {
	c.fpIP = c.IP
	if mem, ok := inst.Args[0].(x86asm.Mem); ok {
		c.fpData = c.linear(mem, next)
	}
}

// 长模式的两种布局仅在指令和数据指针宽度上不同。416 字节之后是保留区和软件数据。
func (c *CPU) fxState(inst x86asm.Inst, next uint64) error {
	mem, ok := inst.Args[0].(x86asm.Mem)
	if !ok {
		return unsupported(c.IP, inst)
	}
	addr := c.linear(mem, next)
	if inst.Op == x86asm.LDMXCSR {
		var word [4]byte
		if err := c.mem.Read(addr, word[:]); err != nil {
			return err
		}
		if value := binary.LittleEndian.Uint32(word[:]); value != defaultMXCSR {
			return fmt.Errorf("unsupported MXCSR %#x", value)
		}
		return nil
	}
	if inst.Op == x86asm.STMXCSR {
		var word [4]byte
		binary.LittleEndian.PutUint32(word[:], defaultMXCSR)
		return c.mem.Write(addr, word[:])
	}
	if addr%16 != 0 {
		return fmt.Errorf("unaligned state at %#x", addr)
	}
	var b [416]byte
	le := binary.LittleEndian
	if inst.Op == x86asm.FXSAVE || inst.Op == x86asm.FXSAVE64 {
		le.PutUint16(b[:], c.control)
		le.PutUint16(b[2:], c.floatStatus())
		b[4] = byte(0xff << (8 - c.depth))
		if inst.Op == x86asm.FXSAVE64 {
			le.PutUint64(b[8:], c.fpIP)
			le.PutUint64(b[16:], c.fpData)
		} else {
			le.PutUint32(b[8:], uint32(c.fpIP))
			le.PutUint32(b[16:], uint32(c.fpData))
		}
		le.PutUint32(b[24:], defaultMXCSR)
		le.PutUint32(b[28:], 0xffbf)
		// FTW 使用物理寄存器编号，保存槽从逻辑 ST(0) 开始。
		for i := 0; i < c.depth; i++ {
			copy(b[32+i*16:], c.fp[c.depth-1-i][:])
		}
		for i := range c.xmm {
			copy(b[160+i*16:], c.xmm[i][:])
		}
		return c.mem.Write(addr, b[:])
	}
	if err := c.mem.Read(addr, b[:]); err != nil {
		return err
	}
	// 仅恢复解释器能表示的连续栈和控制模式。所有检查完成后才修改 CPU。
	control, status := le.Uint16(b[:]), le.Uint16(b[2:])
	depth := bits.OnesCount8(b[4])
	if control != 0x37f && control != 0xf7f || status&^0x4700 != uint16((8-depth)&7)<<11 ||
		b[4] != byte(0xff<<(8-depth)) || le.Uint32(b[24:]) != defaultMXCSR {
		return fmt.Errorf("unsupported floating point state at %#x", addr)
	}
	c.control, c.depth = control, depth
	c.fpCondition = status & 0x4700
	if inst.Op == x86asm.FXRSTOR64 {
		c.fpIP, c.fpData = le.Uint64(b[8:]), le.Uint64(b[16:])
	} else {
		c.fpIP, c.fpData = uint64(le.Uint32(b[8:])), uint64(le.Uint32(b[16:]))
	}
	clear(c.fp[:])
	for i := 0; i < depth; i++ {
		copy(c.fp[depth-1-i][:], b[32+i*16:])
	}
	for i := range c.xmm {
		copy(c.xmm[i][:], b[160+i*16:])
	}
	return nil
}
