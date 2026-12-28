package cpu

import (
	"encoding/binary"
	"fmt"
	"math"

	"golang.org/x/arch/x86/x86asm"
)

func (c *CPU) vector(inst x86asm.Inst, next uint64) error {
	value := &c.xmmBuf
	*value = [16]byte{}
	width := 16
	switch inst.Op {
	case x86asm.MOVNTDQ:
		if _, ok := inst.Args[0].(x86asm.Mem); !ok {
			return unsupported(c.IP, inst)
		}
	case x86asm.PINSRW, x86asm.PEXTRW:
		width = 2
	case x86asm.CVTSI2SD, x86asm.CVTSI2SS:
		width = inst.DataSize / 8
		if width != 4 && width != 8 {
			return unsupported(c.IP, inst)
		}
	case x86asm.PINSRD, x86asm.PEXTRD, x86asm.MOVD, x86asm.MOVSS, x86asm.UCOMISS, x86asm.COMISS, x86asm.DIVSS, x86asm.CVTSS2SD, x86asm.ADDSS, x86asm.SUBSS, x86asm.MULSS, x86asm.MINSS, x86asm.MAXSS, x86asm.CVTTSS2SI, x86asm.CMPSS:
		width = 4
	case x86asm.MOVLPD, x86asm.MOVHPD:
		if inst.MemBytes != 8 {
			return unsupported(c.IP, inst)
		}
		width = 8
	case x86asm.PINSRQ, x86asm.PEXTRQ, x86asm.MOVQ, x86asm.MOVSD_XMM, x86asm.CMPSD_XMM, x86asm.DIVSD, x86asm.ADDSD, x86asm.SUBSD, x86asm.MULSD, x86asm.MINSD, x86asm.MAXSD, x86asm.SQRTSD,
		x86asm.MOVHPS, x86asm.MOVHLPS, x86asm.MOVDDUP, x86asm.PMOVSXDQ, x86asm.PMOVZXDQ, x86asm.CVTTSD2SI, x86asm.CVTSD2SI, x86asm.CVTSD2SS, x86asm.UCOMISD, x86asm.COMISD, x86asm.ROUNDSD:
		width = 8
	}
	aligned := width == 16 && inst.Op != x86asm.MOVUPS && inst.Op != x86asm.MOVUPD && inst.Op != x86asm.MOVDQU && inst.Op != x86asm.LDDQU
	switch src := inst.Args[1].(type) {
	case x86asm.Imm:
		switch inst.Op {
		case x86asm.PSRLW, x86asm.PSLLW, x86asm.PSRLD, x86asm.PSLLD, x86asm.PSLLQ, x86asm.PSRLQ, x86asm.PSRLDQ, x86asm.PSLLDQ:
			value[0] = byte(src)
		default:
			return unsupported(c.IP, inst)
		}
	case x86asm.Reg:
		if src >= x86asm.X0 && src <= x86asm.X15 {
			offset := 0
			switch inst.Op {
			case x86asm.PEXTRW, x86asm.PEXTRD, x86asm.PEXTRQ:
				offset = laneOffset(inst.Args[2].(x86asm.Imm), width)
			case x86asm.MOVHPS, x86asm.MOVHPD, x86asm.MOVHLPS:
				offset = 8
			}
			copy(value[:width], c.xmm[src-x86asm.X0][offset:])
		} else if reg, ok := c.register(src); ok && width <= 8 {
			binary.LittleEndian.PutUint64(value[:], reg.read())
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
		if inst.Op == x86asm.PMOVMSKB {
			reg, ok := c.register(dst)
			if !ok {
				return unsupported(c.IP, inst)
			}
			var mask uint64
			for i, b := range value {
				mask |= uint64(b>>7) << i
			}
			reg.write(mask)
			return nil
		}
		if reg, ok := c.register(dst); ok && width <= 8 {
			if inst.Op == x86asm.CVTTSD2SI || inst.Op == x86asm.CVTTSS2SI || inst.Op == x86asm.CVTSD2SI {
				v := math.Float64frombits(binary.LittleEndian.Uint64(value[:]))
				if width == 4 {
					v = float64(math.Float32frombits(binary.LittleEndian.Uint32(value[:])))
				} else if inst.Op == x86asm.CVTSD2SI {
					v = math.RoundToEven(v)
				}
				reg.write(truncateSigned(v, inst.DataSize))
				return nil
			}
			reg.write(binary.LittleEndian.Uint64(value[:]))
			return nil
		}
		if dst < x86asm.X0 || dst > x86asm.X15 {
			return unsupported(c.IP, inst)
		}
		reg := &c.xmm[dst-x86asm.X0]
		switch inst.Op {
		case x86asm.PINSRW, x86asm.PINSRD, x86asm.PINSRQ:
			offset := laneOffset(inst.Args[2].(x86asm.Imm), width)
			copy(reg[offset:], value[:width])
		case x86asm.CVTTPS2DQ:
			for i := 0; i < 16; i += 4 {
				v := math.Float32frombits(binary.LittleEndian.Uint32(value[i:]))
				binary.LittleEndian.PutUint32(reg[i:], uint32(truncateSigned(float64(v), 32)))
			}
		case x86asm.MOVHPS, x86asm.MOVHPD:
			copy(reg[8:], value[:8])
		case x86asm.MOVLPD, x86asm.MOVHLPS:
			copy(reg[:8], value[:8])
		case x86asm.MOVDDUP:
			copy(reg[:8], value[:8])
			copy(reg[8:], value[:8])
		case x86asm.CVTSI2SD, x86asm.CVTSI2SS:
			n := int64(binary.LittleEndian.Uint64(value[:]))
			if width == 4 {
				n = int64(int32(n))
			}
			if inst.Op == x86asm.CVTSI2SS {
				binary.LittleEndian.PutUint32(reg[:], math.Float32bits(float32(n)))
			} else {
				binary.LittleEndian.PutUint64(reg[:], math.Float64bits(float64(n)))
			}
		case x86asm.ADDSS, x86asm.SUBSS, x86asm.MULSS, x86asm.DIVSS, x86asm.MINSS, x86asm.MAXSS, x86asm.ADDPS, x86asm.SUBPS, x86asm.MULPS, x86asm.DIVPS:
			for i := 0; i < width; i += 4 {
				a := math.Float32frombits(binary.LittleEndian.Uint32(reg[i:]))
				b := math.Float32frombits(binary.LittleEndian.Uint32(value[i:]))
				binary.LittleEndian.PutUint32(reg[i:], math.Float32bits(laneArithmetic(inst.Op, a, b)))
			}
		case x86asm.CVTSS2SD:
			v := math.Float32frombits(binary.LittleEndian.Uint32(value[:]))
			binary.LittleEndian.PutUint64(reg[:], math.Float64bits(float64(v)))
		case x86asm.CVTSD2SS:
			v := math.Float64frombits(binary.LittleEndian.Uint64(value[:]))
			binary.LittleEndian.PutUint32(reg[:], math.Float32bits(float32(v)))
		case x86asm.UCOMISS, x86asm.COMISS, x86asm.UCOMISD, x86asm.COMISD:
			a := math.Float64frombits(binary.LittleEndian.Uint64(reg[:]))
			b := math.Float64frombits(binary.LittleEndian.Uint64(value[:]))
			if width == 4 {
				a = float64(math.Float32frombits(binary.LittleEndian.Uint32(reg[:])))
				b = float64(math.Float32frombits(binary.LittleEndian.Uint32(value[:])))
			}
			c.flags &^= 0x8d5
			switch {
			case math.IsNaN(a) || math.IsNaN(b):
				c.flags |= zeroFlag | 4 | 1
			case a < b:
				c.flags |= 1
			case a == b:
				c.flags |= zeroFlag
			}
		case x86asm.ROUNDSD:
			bits := binary.LittleEndian.Uint64(value[:])
			x := math.Float64frombits(bits)
			// 位 2 选择默认 MXCSR 的就近取偶。位 3 只影响未模拟的精度异常。
			mode := inst.Args[2].(x86asm.Imm) & 7
			switch {
			case math.IsNaN(x):
				bits |= 1 << 51
			case mode == 1:
				bits = math.Float64bits(math.Floor(x))
			case mode == 2:
				bits = math.Float64bits(math.Ceil(x))
			case mode == 3:
				bits = math.Float64bits(math.Trunc(x))
			default:
				bits = math.Float64bits(math.RoundToEven(x))
			}
			binary.LittleEndian.PutUint64(reg[:], bits)
		case x86asm.SQRTSD:
			bits := binary.LittleEndian.Uint64(value[:])
			x := math.Float64frombits(bits)
			// 宿主对无效运算产生的 NaN 位模式可能与 x86 不同。
			switch {
			case math.IsNaN(x):
				bits |= 1 << 51
			case x < 0:
				bits = 0xfff8000000000000
			default:
				bits = math.Float64bits(math.Sqrt(x))
			}
			binary.LittleEndian.PutUint64(reg[:], bits)
		case x86asm.DIVSD, x86asm.ADDSD, x86asm.SUBSD, x86asm.MULSD, x86asm.MINSD, x86asm.MAXSD, x86asm.ADDPD, x86asm.SUBPD, x86asm.MULPD, x86asm.DIVPD:
			for i := 0; i < width; i += 8 {
				a := math.Float64frombits(binary.LittleEndian.Uint64(reg[i:]))
				b := math.Float64frombits(binary.LittleEndian.Uint64(value[i:]))
				binary.LittleEndian.PutUint64(reg[i:], math.Float64bits(laneArithmetic(inst.Op, a, b)))
			}
		case x86asm.CMPSD_XMM, x86asm.CMPSS:
			a := math.Float64frombits(binary.LittleEndian.Uint64(reg[:]))
			b := math.Float64frombits(binary.LittleEndian.Uint64(value[:]))
			if width == 4 {
				a = float64(math.Float32frombits(binary.LittleEndian.Uint32(reg[:])))
				b = float64(math.Float32frombits(binary.LittleEndian.Uint32(value[:])))
			}
			predicate := byte(inst.Args[2].(x86asm.Imm)) & 7
			tests := [4]bool{a == b, a < b, a <= b, math.IsNaN(a) || math.IsNaN(b)}
			var mask uint64
			if tests[predicate&3] != (predicate >= 4) {
				mask = ^uint64(0)
			}
			if width == 4 {
				binary.LittleEndian.PutUint32(reg[:], uint32(mask))
			} else {
				binary.LittleEndian.PutUint64(reg[:], mask)
			}
		case x86asm.MOVSS, x86asm.MOVSD_XMM:
			if _, memory := inst.Args[1].(x86asm.Mem); memory {
				clear(reg[width:])
			}
			copy(reg[:width], value[:width])
		case x86asm.SHUFPD:
			control := byte(inst.Args[2].(x86asm.Imm))
			copy(reg[:8], reg[(control&1)*8:])
			copy(reg[8:], value[(control&2)*4:])
		case x86asm.PSHUFLW:
			control := byte(inst.Args[2].(x86asm.Imm))
			copy(reg[8:], value[8:])
			for i := 0; i < 8; i += 2 {
				start := (control & 3) * 2
				copy(reg[i:i+2], value[start:start+2])
				control >>= 2
			}
		case x86asm.PSHUFD, x86asm.SHUFPS:
			control := byte(inst.Args[2].(x86asm.Imm))
			left := *reg
			for i := 0; i < 16; i += 4 {
				start := (control & 3) * 4
				if inst.Op == x86asm.SHUFPS && i < 8 {
					copy(reg[i:i+4], left[start:start+4])
				} else {
					copy(reg[i:i+4], value[start:start+4])
				}
				control >>= 2
			}
		case x86asm.PUNPCKHBW, x86asm.PUNPCKLBW:
			unpack(reg, *value, 1, inst.Op == x86asm.PUNPCKHBW)
		case x86asm.PUNPCKHWD, x86asm.PUNPCKLWD:
			unpack(reg, *value, 2, inst.Op == x86asm.PUNPCKHWD)
		case x86asm.PUNPCKHDQ, x86asm.PUNPCKLDQ, x86asm.UNPCKLPS:
			unpack(reg, *value, 4, inst.Op == x86asm.PUNPCKHDQ)
		case x86asm.PUNPCKHQDQ, x86asm.PUNPCKLQDQ, x86asm.UNPCKLPD, x86asm.UNPCKHPD:
			unpack(reg, *value, 8, inst.Op == x86asm.PUNPCKHQDQ || inst.Op == x86asm.UNPCKHPD)
		case x86asm.PSRLW, x86asm.PSLLW:
			count := min(binary.LittleEndian.Uint64(value[:8]), 16)
			for i := 0; i < 16; i += 2 {
				word := binary.LittleEndian.Uint16(reg[i:])
				if inst.Op == x86asm.PSRLW {
					word >>= count
				} else {
					word <<= count
				}
				binary.LittleEndian.PutUint16(reg[i:], word)
			}
		case x86asm.PMULHUW, x86asm.PMULLW:
			for i := 0; i < 16; i += 2 {
				a := binary.LittleEndian.Uint16(reg[i:])
				b := binary.LittleEndian.Uint16(value[i:])
				product := uint32(a) * uint32(b)
				if inst.Op == x86asm.PMULHUW {
					product >>= 16
				}
				binary.LittleEndian.PutUint16(reg[i:], uint16(product))
			}
		case x86asm.PALIGNR:
			// 低半部是源操作数。超过拼接结果的部分补零。
			var joined [48]byte
			copy(joined[:16], value[:])
			copy(joined[16:32], reg[:])
			start := min(byte(inst.Args[2].(x86asm.Imm)), 32)
			copy(reg[:], joined[start:])
		case x86asm.PSHUFB:
			input := *reg
			for i, index := range value {
				reg[i] = input[index&15]
				if index&0x80 != 0 {
					reg[i] = 0
				}
			}
		case x86asm.PBLENDW:
			mask := byte(inst.Args[2].(x86asm.Imm))
			for i := range 8 {
				if mask&(1<<i) != 0 {
					copy(reg[2*i:], value[2*i:2*i+2])
				}
			}
		case x86asm.PBLENDVB, x86asm.BLENDVPS, x86asm.BLENDVPD:
			lane := 4
			switch inst.Op {
			case x86asm.PBLENDVB:
				lane = 1
			case x86asm.BLENDVPD:
				lane = 8
			}
			for i := 0; i < 16; i += lane {
				if c.xmm[0][i+lane-1]&0x80 != 0 {
					copy(reg[i:i+lane], value[i:i+lane])
				}
			}
		case x86asm.PTEST:
			c.flags &^= 0x8d5 // OF、SF、ZF、AF、PF、CF
			c.flags |= zeroFlag | 1
			for i, b := range value {
				if b&reg[i] != 0 {
					c.flags &^= zeroFlag
				}
				if b&^reg[i] != 0 {
					c.flags &^= 1
				}
			}
		case x86asm.PMOVSXDQ, x86asm.PMOVZXDQ:
			for i := range 2 {
				v := binary.LittleEndian.Uint32(value[4*i:])
				extended := uint64(v)
				if inst.Op == x86asm.PMOVSXDQ {
					extended = uint64(int32(v))
				}
				binary.LittleEndian.PutUint64(reg[8*i:], extended)
			}
		case x86asm.PMINUD, x86asm.PMAXUD, x86asm.PMINSD, x86asm.PMAXSD:
			for i := 0; i < 16; i += 4 {
				a := binary.LittleEndian.Uint32(reg[i:])
				b := binary.LittleEndian.Uint32(value[i:])
				switch inst.Op {
				case x86asm.PMINUD:
					a = min(a, b)
				case x86asm.PMAXUD:
					a = max(a, b)
				case x86asm.PMINSD:
					a = uint32(min(int32(a), int32(b)))
				case x86asm.PMAXSD:
					a = uint32(max(int32(a), int32(b)))
				}
				binary.LittleEndian.PutUint32(reg[i:], a)
			}
		case x86asm.PMINUB:
			for i, b := range value {
				reg[i] = min(reg[i], b)
			}
		case x86asm.PMAXUB:
			for i, b := range value {
				reg[i] = max(reg[i], b)
			}
		case x86asm.PADDB:
			for i, b := range value {
				reg[i] += b
			}
		case x86asm.PSUBB:
			for i := range reg {
				reg[i] -= value[i]
			}
		case x86asm.PCMPEQB, x86asm.PCMPGTB:
			for i, b := range value {
				if inst.Op == x86asm.PCMPEQB && reg[i] == b || inst.Op == x86asm.PCMPGTB && int8(reg[i]) > int8(b) {
					reg[i] = 0xff
				} else {
					reg[i] = 0
				}
			}
		case x86asm.PCMPGTW:
			for i := 0; i < 16; i += 2 {
				a := int16(binary.LittleEndian.Uint16(reg[i:]))
				b := int16(binary.LittleEndian.Uint16(value[i:]))
				var mask uint16
				if a > b {
					mask = 0xffff
				}
				binary.LittleEndian.PutUint16(reg[i:], mask)
			}
		case x86asm.PCMPEQD, x86asm.PCMPGTD:
			for i := 0; i < 16; i += 4 {
				a := int32(binary.LittleEndian.Uint32(reg[i:]))
				b := int32(binary.LittleEndian.Uint32(value[i:]))
				var mask uint32
				if inst.Op == x86asm.PCMPEQD && a == b || inst.Op == x86asm.PCMPGTD && a > b {
					mask = ^uint32(0)
				}
				binary.LittleEndian.PutUint32(reg[i:], mask)
			}
		case x86asm.PADDQ, x86asm.PSUBQ:
			for i := 0; i < 16; i += 8 {
				a, b := binary.LittleEndian.Uint64(reg[i:]), binary.LittleEndian.Uint64(value[i:])
				if inst.Op == x86asm.PSUBQ {
					b = -b
				}
				binary.LittleEndian.PutUint64(reg[i:], a+b)
			}
		case x86asm.PADDD, x86asm.PSUBD:
			for i := 0; i < 16; i += 4 {
				a, b := binary.LittleEndian.Uint32(reg[i:]), binary.LittleEndian.Uint32(value[i:])
				if inst.Op == x86asm.PSUBD {
					b = -b
				}
				binary.LittleEndian.PutUint32(reg[i:], a+b)
			}
		case x86asm.PSRLDQ:
			n := copy(reg[:], reg[min(value[0], 16):])
			clear(reg[n:])
		case x86asm.PSLLDQ:
			count := min(value[0], 16)
			copy(reg[count:], reg[:])
			clear(reg[:count])
		case x86asm.PSRLQ, x86asm.PSLLQ:
			count := binary.LittleEndian.Uint64(value[:8])
			for i := 0; i < 16; i += 8 {
				word := binary.LittleEndian.Uint64(reg[i:])
				if inst.Op == x86asm.PSRLQ {
					word >>= count
				} else {
					word <<= count
				}
				binary.LittleEndian.PutUint64(reg[i:], word)
			}
		case x86asm.PSRLD, x86asm.PSLLD:
			count := binary.LittleEndian.Uint64(value[:8])
			for i := 0; i < 16; i += 4 {
				word := binary.LittleEndian.Uint32(reg[i:])
				if inst.Op == x86asm.PSRLD {
					word >>= count
				} else {
					word <<= count
				}
				binary.LittleEndian.PutUint32(reg[i:], word)
			}
		case x86asm.PACKUSWB:
			for half, words := range [2][16]byte{*reg, *value} {
				for i := 0; i < 8; i++ {
					word := int16(binary.LittleEndian.Uint16(words[2*i:]))
					reg[half*8+i] = byte(min(max(word, 0), 255))
				}
			}
		case x86asm.ANDNPD, x86asm.ANDNPS, x86asm.PANDN:
			for i, b := range value {
				reg[i] = b &^ reg[i]
			}
		case x86asm.POR, x86asm.ORPD, x86asm.ORPS:
			for i, b := range value {
				reg[i] |= b
			}
		case x86asm.PAND, x86asm.ANDPD, x86asm.ANDPS:
			for i, b := range value {
				reg[i] &= b
			}
		case x86asm.XORPS, x86asm.XORPD, x86asm.PXOR:
			for i, b := range value {
				reg[i] ^= b
			}
		default:
			*reg = *value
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

// 立即数选择元素，字节偏移在 16 字节的 XMM 寄存器内回绕。
func laneOffset(index x86asm.Imm, width int) int {
	return (int(index) * width) & 15
}

// 默认屏蔽浮点异常。无效转换返回目标宽度的最小有符号整数。
func truncateSigned(v float64, bits int) uint64 {
	v = math.Trunc(v)
	limit := uint64(1) << (bits - 1)
	if math.IsNaN(v) || v < -float64(limit) || v >= float64(limit) {
		return limit
	}
	return uint64(int64(v))
}

func laneArithmetic[T float32 | float64](op x86asm.Op, a, b T) T {
	switch op {
	case x86asm.ADDSS, x86asm.ADDPS, x86asm.ADDSD, x86asm.ADDPD:
		return a + b
	case x86asm.SUBSS, x86asm.SUBPS, x86asm.SUBSD, x86asm.SUBPD:
		return a - b
	case x86asm.MULSS, x86asm.MULPS, x86asm.MULSD, x86asm.MULPD:
		return a * b
	case x86asm.DIVSS, x86asm.DIVPS, x86asm.DIVSD, x86asm.DIVPD:
		return a / b
	case x86asm.MINSS, x86asm.MINSD:
		// 相等或无序时保留第二个操作数的符号位和 NaN 载荷。
		if a < b {
			return a
		}
		return b
	case x86asm.MAXSS, x86asm.MAXSD:
		if a > b {
			return a
		}
		return b
	}
	panic("unexpected floating point operation")
}

func unpack(dst *[16]byte, src [16]byte, width int, high bool) {
	start := 0
	if high {
		start = 8
	}
	left := *dst
	for i := 0; i < 8; i += width {
		at := start + i
		copy(dst[2*i:], left[at:at+width])
		copy(dst[2*i+width:], src[at:at+width])
	}
}
