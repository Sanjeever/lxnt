package cpu

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"

	"golang.org/x/arch/x86/x86asm"
)

// 按 64 位有效数执行运算。栈上保留原始字节，避免 fork 共享可变指针。
func unpackFloat(b [10]byte) (*big.Float, error) {
	exp := int(binary.LittleEndian.Uint16(b[8:]) & 0x7fff)
	mant := binary.LittleEndian.Uint64(b[:])
	if exp == 0x7fff || exp != 0 && mant>>63 == 0 {
		return nil, fmt.Errorf("unsupported extended operand %x", b)
	}
	v := new(big.Float).SetPrec(64).SetUint64(mant)
	v.SetMantExp(v, max(exp, 1)-16383-63)
	if b[9]&0x80 != 0 {
		v.Neg(v)
	}
	return v, nil
}

func packFloat(v *big.Float) ([10]byte, error) {
	var b [10]byte
	if v.Sign() != 0 {
		var fraction big.Float
		exp := v.MantExp(&fraction) + 16382
		if exp <= 0 || exp >= 0x7fff {
			return b, fmt.Errorf("extended result exponent out of range: %d", exp)
		}
		fraction.Abs(&fraction)
		mant, _ := fraction.SetMantExp(&fraction, 64).Uint64()
		binary.LittleEndian.PutUint64(b[:], mant)
		binary.LittleEndian.PutUint16(b[8:], uint16(exp))
	}
	if v.Signbit() {
		b[9] |= 0x80
	}
	return b, nil
}

func (c *CPU) storeInteger(addr uint64) error {
	v, err := unpackFloat(c.fp[c.depth-1])
	if err != nil {
		return err
	}
	n, _ := v.Int(nil)
	if c.control == 0x37f {
		// 默认舍入到最近的整数，中点取偶数。
		diff := new(big.Float).Sub(v, new(big.Float).SetInt(n))
		cmp := diff.Abs(diff).Cmp(big.NewFloat(0.5))
		if cmp > 0 || cmp == 0 && n.Bit(0) != 0 {
			n.Add(n, big.NewInt(int64(v.Sign())))
		}
	}
	if !n.IsInt64() {
		return errors.New("integer result out of range")
	}
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(n.Int64()))
	if err := c.mem.Write(addr, b[:]); err != nil {
		return err
	}
	c.depth--
	return nil
}

func (c *CPU) floatOp(inst x86asm.Inst, next uint64) error {
	mem, memory := inst.Args[0].(x86asm.Mem)
	var addr uint64
	var b [8]byte
	if memory {
		addr = c.linear(mem, next)
	}
	switch inst.Op {
	case x86asm.FNSTCW:
		binary.LittleEndian.PutUint16(b[:], c.control)
		return c.mem.Write(addr, b[:2])
	case x86asm.FLDCW:
		if err := c.mem.Read(addr, b[:2]); err != nil {
			return err
		}
		cw := binary.LittleEndian.Uint16(b[:])
		if cw != 0x37f && cw != 0xf7f {
			return fmt.Errorf("unsupported control word %#x", cw)
		}
		c.control = cw
		return nil
	case x86asm.FLDZ, x86asm.FLD1, x86asm.FILD:
		if c.depth == len(c.fp) {
			return errors.New("stack overflow")
		}
		var value [10]byte
		if inst.Op == x86asm.FLD1 {
			value = extendDouble(math.Float64bits(1))
		}
		if inst.Op == x86asm.FILD {
			if inst.MemBytes != 8 && inst.MemBytes != 4 {
				return unsupported(c.IP, inst)
			}
			if err := c.mem.Read(addr, b[:inst.MemBytes]); err != nil {
				return err
			}
			n := int64(binary.LittleEndian.Uint64(b[:]))
			if inst.MemBytes == 4 {
				n = int64(int32(n))
			}
			v := new(big.Float).SetInt64(n)
			var err error
			value, err = packFloat(v)
			if err != nil {
				return err
			}
		}
		c.fp[c.depth] = value
		c.depth++
		return nil
	}
	top := c.depth - 1
	if top < 0 {
		return errors.New("stack underflow")
	}
	switch inst.Op {
	case x86asm.FCHS:
		c.fp[top][9] ^= 0x80
		return nil
	case x86asm.FISTP:
		if inst.MemBytes != 8 {
			return unsupported(c.IP, inst)
		}
		return c.storeInteger(addr)
	}
	dst := top
	var right *big.Float
	if memory {
		if inst.MemBytes != 4 {
			return unsupported(c.IP, inst)
		}
		if err := c.mem.Read(addr, b[:4]); err != nil {
			return err
		}
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[:])))
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return errors.New("nonfinite memory operand")
		}
		right = big.NewFloat(v)
	} else {
		a, ok1 := inst.Args[0].(x86asm.Reg)
		src, ok2 := inst.Args[1].(x86asm.Reg)
		if !ok1 || !ok2 || a < x86asm.F0 || a > x86asm.F7 || src < x86asm.F0 || src > x86asm.F7 {
			return unsupported(c.IP, inst)
		}
		dst = top - int(a-x86asm.F0)
		idx := top - int(src-x86asm.F0)
		if dst < 0 || idx < 0 {
			return errors.New("stack underflow")
		}
		switch inst.Op {
		case x86asm.FCMOVB, x86asm.FCMOVBE, x86asm.FCMOVE, x86asm.FCMOVU, x86asm.FCMOVNB, x86asm.FCMOVNBE, x86asm.FCMOVNE, x86asm.FCMOVNU:
			if c.condition(inst.Op) {
				c.fp[dst] = c.fp[idx]
			}
			return nil
		}
		var err error
		right, err = unpackFloat(c.fp[idx])
		if err != nil {
			return err
		}
	}
	left, err := unpackFloat(c.fp[dst])
	if err != nil {
		return err
	}
	if c.control == 0xf7f {
		left.SetMode(big.ToZero)
	}
	switch inst.Op {
	case x86asm.FUCOMI, x86asm.FUCOMIP:
		c.flags &^= 0x8d5
		switch left.Cmp(right) {
		case -1:
			c.flags |= 1
		case 0:
			c.flags |= zeroFlag
		}
		if inst.Op == x86asm.FUCOMIP {
			c.depth--
		}
		return nil
	case x86asm.FADD, x86asm.FADDP:
		left.Add(left, right)
	case x86asm.FMUL, x86asm.FMULP:
		left.Mul(left, right)
	case x86asm.FSUBP:
		left.Sub(left, right)
	default:
		return unsupported(c.IP, inst)
	}
	value, err := packFloat(left)
	if err != nil {
		return err
	}
	c.fp[dst] = value
	if inst.Op == x86asm.FADDP || inst.Op == x86asm.FSUBP || inst.Op == x86asm.FMULP {
		c.depth--
	}
	return nil
}
