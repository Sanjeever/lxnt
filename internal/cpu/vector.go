package cpu

import (
	"encoding/binary"
	"fmt"

	"golang.org/x/arch/x86/x86asm"
)

func (c *CPU) vector(inst x86asm.Inst, next uint64) error {
	var value [16]byte
	width := 16
	switch inst.Op {
	case x86asm.MOVD:
		width = 4
	case x86asm.MOVQ:
		width = 8
	}
	aligned := width == 16 && inst.Op != x86asm.MOVUPS && inst.Op != x86asm.MOVDQU
	switch src := inst.Args[1].(type) {
	case x86asm.Imm:
		switch inst.Op {
		case x86asm.PSRLW, x86asm.PSLLW, x86asm.PSRLD, x86asm.PSLLD, x86asm.PSRLDQ:
			value[0] = byte(src)
		default:
			return unsupported(c.IP, inst)
		}
	case x86asm.Reg:
		if src >= x86asm.X0 && src <= x86asm.X15 {
			copy(value[:width], c.xmm[src-x86asm.X0][:width])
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
		if reg, ok := c.register(dst); ok && width <= 8 {
			reg.write(binary.LittleEndian.Uint64(value[:]))
			return nil
		}
		if dst < x86asm.X0 || dst > x86asm.X15 {
			return unsupported(c.IP, inst)
		}
		reg := &c.xmm[dst-x86asm.X0]
		switch inst.Op {
		case x86asm.PSHUFD:
			control := byte(inst.Args[2].(x86asm.Imm))
			for i := 0; i < 16; i += 4 {
				start := (control & 3) * 4
				copy(reg[i:i+4], value[start:start+4])
				control >>= 2
			}
		case x86asm.PUNPCKHBW, x86asm.PUNPCKLBW:
			unpack(reg, value, 1, inst.Op == x86asm.PUNPCKHBW)
		case x86asm.PUNPCKHWD, x86asm.PUNPCKLWD:
			unpack(reg, value, 2, inst.Op == x86asm.PUNPCKHWD)
		case x86asm.PUNPCKHDQ, x86asm.PUNPCKLDQ:
			unpack(reg, value, 4, inst.Op == x86asm.PUNPCKHDQ)
		case x86asm.PUNPCKHQDQ, x86asm.PUNPCKLQDQ:
			unpack(reg, value, 8, inst.Op == x86asm.PUNPCKHQDQ)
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
		case x86asm.PADDD:
			for i := 0; i < 16; i += 4 {
				sum := binary.LittleEndian.Uint32(reg[i:]) + binary.LittleEndian.Uint32(value[i:])
				binary.LittleEndian.PutUint32(reg[i:], sum)
			}
		case x86asm.PSRLDQ:
			n := copy(reg[:], reg[min(value[0], 16):])
			clear(reg[n:])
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
			for half, words := range [2][16]byte{*reg, value} {
				for i := 0; i < 8; i++ {
					word := int16(binary.LittleEndian.Uint16(words[2*i:]))
					reg[half*8+i] = byte(min(max(word, 0), 255))
				}
			}
		case x86asm.POR:
			for i, b := range value {
				reg[i] |= b
			}
		case x86asm.PAND:
			for i, b := range value {
				reg[i] &= b
			}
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
