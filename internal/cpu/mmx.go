package cpu

import (
	"encoding/binary"
	"math"

	"golang.org/x/arch/x86/x86asm"
)

func isMMX(arg x86asm.Arg) bool {
	reg, ok := arg.(x86asm.Reg)
	return ok && reg >= x86asm.M0 && reg <= x86asm.M7
}

// MM0 至 MM7 按物理编号访问 x87 寄存器，内部栈从数组低端向高端增长。
func (c *CPU) mmRegister(arg x86asm.Arg) *[10]byte {
	return &c.fp[7-(arg.(x86asm.Reg)-x86asm.M0)]
}

func (c *CPU) mmx(inst x86asm.Inst, next uint64) error {
	le := binary.LittleEndian
	dst, src := inst.Args[0], inst.Args[1]
	var value uint64
	if isMMX(src) {
		value = le.Uint64(c.mmRegister(src)[:])
	} else {
		var err error
		value, err = c.readOperand(&inst, 1, next)
		if err != nil {
			return err
		}
	}
	if inst.Op == x86asm.MOVD {
		value = uint64(uint32(value))
	}
	if isMMX(dst) {
		reg := c.mmRegister(dst)
		result, ok := packed64(inst.Op, le.Uint64(reg[:]), value)
		if !ok {
			return unsupported(c.IP, inst)
		}
		le.PutUint64(reg[:], result)
		reg[8], reg[9] = 0xff, 0xff
	} else if inst.Op != x86asm.MOVD && inst.Op != x86asm.MOVQ {
		return unsupported(c.IP, inst)
	} else if mem, ok := dst.(x86asm.Mem); ok {
		if err := c.writeValue(&inst, mem, next, value); err != nil {
			return err
		}
	} else if r, ok := c.register(dst); ok {
		r.write(value)
	} else {
		return unsupported(c.IP, inst)
	}
	// MMX 指令完成后 TOP 为零，所有标签有效。EMMS 再将栈标记为空。
	c.depth = 8
	return nil
}

func packed64(op x86asm.Op, a, b uint64) (uint64, bool) {
	var width uint
	switch op {
	case x86asm.MOVD, x86asm.MOVQ:
		return b, true
	case x86asm.PXOR:
		return a ^ b, true
	case x86asm.POR:
		return a | b, true
	case x86asm.PAND:
		return a & b, true
	case x86asm.PANDN:
		return b &^ a, true
	case x86asm.PSLLQ:
		return a << b, true
	case x86asm.PSRLQ:
		return a >> b, true
	case x86asm.PADDB, x86asm.PSUBB, x86asm.PADDSB, x86asm.PADDUSB, x86asm.PSUBSB, x86asm.PSUBUSB,
		x86asm.PCMPEQB, x86asm.PCMPGTB, x86asm.PUNPCKHBW, x86asm.PUNPCKLBW, x86asm.PACKSSWB, x86asm.PACKUSWB:
		width = 8
	case x86asm.PADDW, x86asm.PSUBW, x86asm.PADDSW, x86asm.PADDUSW, x86asm.PSUBSW, x86asm.PSUBUSW,
		x86asm.PCMPEQW, x86asm.PCMPGTW, x86asm.PUNPCKHWD, x86asm.PUNPCKLWD, x86asm.PACKSSDW,
		x86asm.PMULLW, x86asm.PMULHW, x86asm.PMADDWD, x86asm.PSLLW, x86asm.PSRLW, x86asm.PSRAW:
		width = 16
	case x86asm.PADDD, x86asm.PSUBD, x86asm.PCMPEQD, x86asm.PCMPGTD, x86asm.PUNPCKHDQ, x86asm.PUNPCKLDQ,
		x86asm.PSLLD, x86asm.PSRLD, x86asm.PSRAD:
		width = 32
	default:
		return 0, false
	}
	mask := uint64(1)<<width - 1
	sign := int64(1) << (width - 1)
	signed := func(v uint64) int64 { return int64(v<<(64-width)) >> (64 - width) }
	clamp := func(v int64) uint64 { return uint64(min(max(v, -sign), sign-1)) }
	var result uint64
	for at := uint(0); at < 64; at += width {
		x, y := (a>>at)&mask, (b>>at)&mask
		var v uint64
		switch op {
		case x86asm.PADDB, x86asm.PADDW, x86asm.PADDD:
			v = x + y
		case x86asm.PSUBB, x86asm.PSUBW, x86asm.PSUBD:
			v = x - y
		case x86asm.PADDSB, x86asm.PADDSW:
			v = clamp(signed(x) + signed(y))
		case x86asm.PSUBSB, x86asm.PSUBSW:
			v = clamp(signed(x) - signed(y))
		case x86asm.PADDUSB, x86asm.PADDUSW:
			v = min(x+y, mask)
		case x86asm.PSUBUSB, x86asm.PSUBUSW:
			v = max(x, y) - y
		case x86asm.PCMPEQB, x86asm.PCMPEQW, x86asm.PCMPEQD:
			if x == y {
				v = mask
			}
		case x86asm.PCMPGTB, x86asm.PCMPGTW, x86asm.PCMPGTD:
			if signed(x) > signed(y) {
				v = mask
			}
		case x86asm.PSLLW, x86asm.PSLLD:
			v = x << b
		case x86asm.PSRLW, x86asm.PSRLD:
			v = x >> b
		case x86asm.PSRAW, x86asm.PSRAD:
			v = uint64(signed(x) >> b)
		case x86asm.PMULLW:
			v = x * y
		case x86asm.PMULHW:
			v = uint64(signed(x) * signed(y) >> 16)
		case x86asm.PMADDWD:
			sum := signed(x)*signed(y) + signed(a>>(at+16))*signed(b>>(at+16))
			result |= uint64(uint32(sum)) << at
			at += 16
			continue
		case x86asm.PUNPCKLBW, x86asm.PUNPCKLWD, x86asm.PUNPCKLDQ, x86asm.PUNPCKHBW, x86asm.PUNPCKHWD, x86asm.PUNPCKHDQ:
			offset := at / 2
			if op == x86asm.PUNPCKHBW || op == x86asm.PUNPCKHWD || op == x86asm.PUNPCKHDQ {
				offset += 32
			}
			result |= ((a>>offset)&mask)<<at | ((b>>offset)&mask)<<(at+width)
			at += width
			continue
		case x86asm.PACKSSWB, x86asm.PACKUSWB, x86asm.PACKSSDW:
			source := a
			if at >= 32 {
				source = b
			}
			n := int64((source>>(2*(at%32)))<<(64-2*width)) >> (64 - 2*width)
			if op == x86asm.PACKUSWB {
				v = uint64(min(max(n, 0), math.MaxUint8))
			} else {
				v = clamp(n)
			}
		}
		result |= (v & mask) << at
	}
	return result, true
}
