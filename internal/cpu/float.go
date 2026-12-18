package cpu

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"

	"golang.org/x/arch/x86/x86asm"
)

// binary64 到 x87 扩展格式的转换不需要舍入。扩展格式显式保存整数位。
func extendDouble(raw uint64) [10]byte {
	const bias = 16383 - 1023
	sign := uint16(raw>>48) & 0x8000
	exp := uint16(raw>>52) & 0x7ff
	fraction := (raw & (1<<52 - 1)) << 11
	switch exp {
	case 0:
		if fraction != 0 {
			shift := bits.LeadingZeros64(fraction)
			fraction <<= shift
			exp = bias + 1 - uint16(shift)
		}
	case 0x7ff:
		exp = 0x7fff
		if fraction != 0 {
			fraction |= 1 << 62 // 默认屏蔽无效操作异常，信号 NaN 转为静默 NaN。
		}
		fraction |= 1 << 63
	default:
		exp += bias
		fraction |= 1 << 63
	}
	var dst [10]byte
	binary.LittleEndian.PutUint64(dst[:], fraction)
	binary.LittleEndian.PutUint16(dst[8:], sign|exp)
	return dst
}

func (c *CPU) floatTransfer(inst x86asm.Inst, next uint64) error {
	if inst.Op == x86asm.FLD && c.depth == len(c.fp) {
		return fmt.Errorf("x87 stack overflow at %#x", c.IP)
	}
	if r, ok := inst.Args[0].(x86asm.Reg); ok && r >= x86asm.F0 && r <= x86asm.F7 {
		at := c.depth - 1 - int(r-x86asm.F0)
		if at < 0 {
			return fmt.Errorf("x87 stack underflow at %#x", c.IP)
		}
		switch inst.Op {
		case x86asm.FLD:
			c.fp[c.depth] = c.fp[at]
			c.depth++
		case x86asm.FSTP:
			c.depth--
			c.fp[at] = c.fp[c.depth]
		case x86asm.FXCH:
			c.fp[at], c.fp[c.depth-1] = c.fp[c.depth-1], c.fp[at]
		}
		return nil
	}
	mem, ok := inst.Args[0].(x86asm.Mem)
	if !ok {
		return unsupported(c.IP, inst)
	}
	addr := c.linear(mem, next)
	// x86asm v0.20.0 的长度表缺少 m80fp。FLD 和 FSTP 的 DB 内存形式均为 80 位。
	if inst.Opcode>>24 == 0xdb {
		inst.MemBytes = 10
	}
	if inst.Op == x86asm.FLD {
		if inst.MemBytes != 4 && inst.MemBytes != 8 && inst.MemBytes != 10 {
			return unsupported(c.IP, inst)
		}
		var v [10]byte
		if err := c.mem.Read(addr, v[:inst.MemBytes]); err != nil {
			return fmt.Errorf("x87 read at IP %#x: %w", c.IP, err)
		}
		if inst.MemBytes == 4 {
			v = extendDouble(math.Float64bits(float64(math.Float32frombits(binary.LittleEndian.Uint32(v[:])))))
		} else if inst.MemBytes == 8 {
			v = extendDouble(binary.LittleEndian.Uint64(v[:]))
		}
		c.fp[c.depth] = v
		c.depth++
		return nil
	}
	if c.depth == 0 {
		return fmt.Errorf("x87 stack underflow at %#x", c.IP)
	}
	data := c.fp[c.depth-1][:]
	if inst.MemBytes == 8 && c.control == 0x37f {
		v, err := unpackFloat(c.fp[c.depth-1])
		if err != nil {
			return fmt.Errorf("x87 conversion at IP %#x: %w", c.IP, err)
		}
		d, _ := v.Float64()
		var raw [8]byte
		binary.LittleEndian.PutUint64(raw[:], math.Float64bits(d))
		data = raw[:]
	} else if inst.MemBytes != 10 {
		return unsupported(c.IP, inst)
	}
	if err := c.mem.Write(addr, data); err != nil {
		return fmt.Errorf("x87 write at IP %#x: %w", c.IP, err)
	}
	c.depth--
	return nil
}
