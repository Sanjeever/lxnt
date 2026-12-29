package cpu

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math/bits"

	"golang.org/x/arch/x86/x86asm"
)

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// LEA 只计算偏移量，实际访问内存时再加段基址。
func (c *CPU) address(m x86asm.Mem, next uint64) uint64 {
	addr := uint64(m.Disp)
	// x86asm 将 disp32 解码为无符号数。无基址、无 SIB 的 moffs64 保留完整地址。
	if m.Base != 0 || m.Scale != 0 {
		addr = uint64(int64(int32(m.Disp)))
	}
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

func (c *CPU) linear(m x86asm.Mem, next uint64) uint64 {
	addr := c.address(m, next)
	if m.Segment == x86asm.FS {
		addr += c.Regs[FSBase]
	}
	return addr
}

type register struct {
	word  *uint64
	mask  uint64
	shift uint
}

func (c *CPU) register(arg x86asm.Arg) (register, bool) {
	r, ok := arg.(x86asm.Reg)
	if !ok {
		return register{}, false
	}
	switch {
	case r >= x86asm.AL && r <= x86asm.BL:
		return register{&c.Regs[r-x86asm.AL], 0xff, 0}, true
	case r >= x86asm.AH && r <= x86asm.BH:
		return register{&c.Regs[r-x86asm.AH], 0xff, 8}, true
	case r >= x86asm.SPB && r <= x86asm.R15B:
		return register{&c.Regs[RSP+r-x86asm.SPB], 0xff, 0}, true
	case r >= x86asm.AX && r <= x86asm.R15W:
		return register{&c.Regs[r-x86asm.AX], 0xffff, 0}, true
	case r >= x86asm.EAX && r <= x86asm.R15L:
		return register{&c.Regs[r-x86asm.EAX], 0xffffffff, 0}, true
	case r >= x86asm.RAX && r <= x86asm.R15:
		return register{&c.Regs[r-x86asm.RAX], ^uint64(0), 0}, true
	}
	return register{}, false
}

func (r register) read() uint64 { return (*r.word >> r.shift) & r.mask }

func (r register) write(value uint64) {
	if r.mask <= 0xffff {
		*r.word = (*r.word &^ (r.mask << r.shift)) | ((value & r.mask) << r.shift)
		return
	}
	*r.word = value & r.mask
}

func (c *CPU) executeData(inst *x86asm.Inst, next uint64) error {
	// 这三种操作写入整个通用寄存器时无需构造子寄存器掩码和移位量。
	if inst.Op == x86asm.MOV || inst.Op == x86asm.ADD || inst.Op == x86asm.ADC {
		if r, ok := inst.Args[0].(x86asm.Reg); ok && r >= x86asm.RAX && r <= x86asm.R15 {
			value, err := c.readOperand(inst, 1, next)
			if err != nil {
				return err
			}
			dst := &c.Regs[r-x86asm.RAX]
			if inst.Op == x86asm.MOV {
				*dst = value
				return nil
			}
			var carry uint64
			if inst.Op == x86asm.ADC {
				carry = c.flags & 1
			}
			*dst, c.flags = arithmeticWithCarry(*dst, value, ^uint64(0), true, carry)
			return nil
		}
	}
	if dest, ok := inst.Args[0].(x86asm.Mem); ok {
		switch inst.Op {
		case x86asm.MOV:
			return c.store(inst, dest, next)
		case x86asm.CMPXCHG, x86asm.CMPXCHG8B:
			return c.compareExchange(inst, dest, next)
		case x86asm.CMPXCHG16B:
			return c.compareExchange16(c.linear(dest, next))
		case x86asm.BT, x86asm.BTR, x86asm.BTS, x86asm.BTC:
			if index, ok := c.register(inst.Args[1]); ok {
				// 有符号位偏移先定位包含该位的字，字内位号仍由 operate 取模。
				shift := 64 - 8*inst.MemBytes
				offset := int64(index.read()<<shift) >> shift
				delta := (offset >> 3) &^ int64(inst.MemBytes-1)
				dest = x86asm.Mem{Disp: int64(c.linear(dest, next)) + delta}
			}
			fallthrough
		default:
			// 寄存器决定的位偏移仅用于本次访存，不能写入共享的解码结果。
			left, err := c.readValue(inst, dest, next)
			if err != nil {
				return err
			}
			mask := ^uint64(0) >> (64 - 8*inst.MemBytes)
			flags := c.flags
			if err := c.operate(inst, next, register{word: &left, mask: mask}); err != nil {
				return err
			}
			if inst.Op == x86asm.TEST || inst.Op == x86asm.CMP || inst.Op == x86asm.BT {
				return nil
			}
			// 写回失败时撤销运算生成的标志位。
			if err := c.writeValue(inst, dest, next, left); err != nil {
				c.flags = flags
				return err
			}
			return nil
		}
	}
	dst, ok := c.register(inst.Args[0])
	if !ok {
		return unsupported(c.IP, *inst)
	}
	return c.operate(inst, next, dst)
}

func (c *CPU) operate(inst *x86asm.Inst, next uint64, dst register) error {
	switch inst.Op {
	case x86asm.LEA:
		mem, ok := inst.Args[1].(x86asm.Mem)
		if !ok {
			return unsupported(c.IP, *inst)
		}
		if inst.AddrSize == 32 {
			// 有效地址先在 32 位内回绕，再按目标寄存器宽度写入。
			addr := uint32(mem.Disp)
			if mem.Base == x86asm.EIP {
				addr += uint32(next)
			} else if mem.Base != 0 {
				base, ok := c.register(mem.Base)
				if !ok {
					return unsupported(c.IP, *inst)
				}
				addr += uint32(base.read())
			}
			if mem.Index != 0 {
				index, ok := c.register(mem.Index)
				if !ok {
					return unsupported(c.IP, *inst)
				}
				addr += uint32(index.read()) * uint32(mem.Scale)
			}
			dst.write(uint64(addr))
			return nil
		}
		dst.write(c.address(mem, next))
		return nil
	case x86asm.INC, x86asm.DEC:
		result, flags := arithmetic(dst.read(), 1, dst.mask, inst.Op == x86asm.INC)
		c.flags = flags&^1 | c.flags&1
		dst.write(result)
		return nil
	case x86asm.NEG:
		result, flags := arithmetic(0, dst.read(), dst.mask, false)
		c.flags = flags
		dst.write(result)
		return nil
	case x86asm.NOT:
		dst.write(^dst.read())
		return nil
	}
	value, err := c.readOperand(inst, 1, next)
	if err != nil {
		return err
	}
	value &= dst.mask
	switch inst.Op {
	case x86asm.MOV, x86asm.MOVZX:
		dst.write(value)
	case x86asm.CRC32:
		width := inst.MemBytes
		if src, ok := c.register(inst.Args[1]); ok {
			width = bits.Len64(src.mask) / 8
			binary.LittleEndian.PutUint64(c.scalar[:], value)
		}
		// 内存源已由 readOperand 读入 scalar。指令直接使用未取反的 CRC-32C 累加值。
		dst.write(uint64(^crc32.Update(^uint32(dst.read()), castagnoli, c.scalar[:width])))
	case x86asm.POPCNT:
		c.flags &^= ahFlags | overflowFlag
		if value == 0 {
			c.flags |= zeroFlag
		}
		dst.write(uint64(bits.OnesCount64(value)))
	case x86asm.BT, x86asm.BTR, x86asm.BTS, x86asm.BTC:
		bit := value & uint64(bits.Len64(dst.mask)-1)
		c.flags = c.flags&^1 | dst.read()>>bit&1
		switch inst.Op {
		case x86asm.BTC:
			dst.write(dst.read() ^ (uint64(1) << bit))
		case x86asm.BTR:
			dst.write(dst.read() &^ (uint64(1) << bit))
		case x86asm.BTS:
			dst.write(dst.read() | (uint64(1) << bit))
		}
	case x86asm.BSF, x86asm.BSR:
		if value == 0 {
			c.flags |= zeroFlag
		} else {
			c.flags &^= zeroFlag
			if inst.Op == x86asm.BSR {
				dst.write(uint64(bits.Len64(value) - 1))
			} else {
				dst.write(uint64(bits.TrailingZeros64(value)))
			}
		}
	case x86asm.MOVSXD:
		dst.write(uint64(int64(int32(value))))
	case x86asm.MOVSX:
		reg, _ := inst.Args[1].(x86asm.Reg)
		if inst.MemBytes == 2 || reg >= x86asm.AX && reg <= x86asm.R15W {
			dst.write(uint64(int64(int16(value))))
		} else {
			dst.write(uint64(int64(int8(value))))
		}
	case x86asm.SHLD, x86asm.SHRD:
		count, err := c.readOperand(inst, 2, next)
		if err != nil {
			return err
		}
		width := uint64(bits.Len64(dst.mask))
		count &= width - 1
		old := dst.read()
		if count == 0 {
			dst.write(old)
			return nil
		}
		var result, carry uint64
		if inst.Op == x86asm.SHLD {
			result = old<<count | value>>(width-count)
			carry = old >> (width - count) & 1
		} else {
			result = old>>count | value<<(width-count)
			carry = old >> (count - 1) & 1
		}
		result &= dst.mask
		c.flags = resultFlags(result, dst.mask) | carry
		if count == 1 && (old^result)>>(width-1) != 0 {
			c.flags |= overflowFlag
		}
		dst.write(result)
	case x86asm.ROL, x86asm.ROR:
		c.rotate(dst, value, inst.Op == x86asm.ROL)
	case x86asm.RCR:
		width := uint64(bits.Len64(dst.mask))
		count := value & (max(width, 32) - 1)
		n := count % (width + 1)
		v := dst.read()
		if n == 0 {
			dst.write(v)
			break
		}
		result := v>>n | (c.flags&1)<<(width-n) | v<<(width+1-n)
		dst.write(result & dst.mask)
		c.flags = c.flags&^1 | (v>>(n-1))&1
		if count == 1 {
			c.flags &^= overflowFlag
			if (result^(result<<1))&(1<<(width-1)) != 0 {
				c.flags |= overflowFlag
			}
		}
	case x86asm.SAR, x86asm.SHR, x86asm.SHL:
		c.shift(dst, value, inst.Op)
	case x86asm.CMP, x86asm.SUB, x86asm.ADD, x86asm.SBB, x86asm.ADC:
		var input uint64
		if inst.Op == x86asm.SBB || inst.Op == x86asm.ADC {
			input = c.flags & 1
		}
		add := inst.Op == x86asm.ADD || inst.Op == x86asm.ADC
		result, flags := arithmeticWithCarry(dst.read(), value, dst.mask, add, input)
		c.flags = flags
		if inst.Op != x86asm.CMP {
			dst.write(result)
		}
	case x86asm.XOR:
		result := dst.read() ^ value
		dst.write(result)
		c.flags = resultFlags(result, dst.mask)
	case x86asm.OR:
		result := dst.read() | value
		dst.write(result)
		c.flags = resultFlags(result, dst.mask)
	case x86asm.AND, x86asm.TEST:
		result := dst.read() & value
		c.flags = resultFlags(result, dst.mask)
		if inst.Op == x86asm.AND {
			dst.write(result)
		}
	default:
		return unsupported(c.IP, *inst)
	}
	return nil
}

func (c *CPU) rotate(dst register, count uint64, left bool) {
	width := uint64(bits.Len64(dst.mask))
	count &= max(width, 32) - 1
	v := dst.read()
	if count == 0 {
		dst.write(v)
		return
	}
	n := count % width
	if !left {
		n = width - n
	}
	result := (v<<n | v>>(width-n)) & dst.mask
	dst.write(result)
	msb := result >> (width - 1)
	carry, other := msb, result>>(width-2)&1
	if left {
		carry, other = result&1, result&1
	}
	c.flags = c.flags&^1 | carry
	if count == 1 {
		c.flags &^= overflowFlag
		if msb != other {
			c.flags |= overflowFlag
		}
	}
}

func (c *CPU) shift(dst register, count uint64, op x86asm.Op) {
	if dst.mask == ^uint64(0) {
		count &= 63
	} else {
		count &= 31
	}
	v := dst.read()
	if count == 0 {
		dst.write(v)
		return
	}
	sign := dst.mask ^ (dst.mask >> 1)
	if op == x86asm.SHL {
		result := v << count & dst.mask
		dst.write(result)
		c.flags = resultFlags(result, dst.mask)
		if v<<(count-1)&sign != 0 {
			c.flags |= 1
		}
		if count == 1 && (result^v)&sign != 0 {
			c.flags |= overflowFlag
		}
		return
	}
	signed := op == x86asm.SAR
	if signed && v&sign != 0 {
		v |= ^dst.mask
	}
	result := v >> count
	if signed {
		result = uint64(int64(v)>>count) & dst.mask
	}
	dst.write(result)
	c.flags = resultFlags(result, dst.mask) | (v>>(count-1))&1
	if !signed && count == 1 && v&sign != 0 {
		c.flags |= overflowFlag
	}
}

func (c *CPU) multiply(inst *x86asm.Inst, next uint64) error {
	dst, ok := c.register(inst.Args[0])
	source := 1
	if inst.Args[1] == nil {
		if inst.DataSize != 64 {
			return unsupported(c.IP, *inst)
		}
		dst, ok = c.register(x86asm.RAX)
		source = 0
	}
	if !ok || dst.mask == 0xff {
		return unsupported(c.IP, *inst)
	}
	a := dst.read()
	b, err := c.readOperand(inst, source, next)
	if err != nil {
		return err
	}
	if inst.Args[2] != nil {
		a = b
		b, err = c.readOperand(inst, 2, next)
		if err != nil {
			return err
		}
	}
	var overflow bool
	if dst.mask == 0xffffffff {
		full := int64(int32(a)) * int64(int32(b))
		overflow = int64(int32(full)) != full
		dst.write(uint64(full))
	} else {
		hi, lo := bits.Mul64(a, b)
		// 将无符号乘积的高半部修正为有符号乘积。
		if int64(a) < 0 {
			hi -= b
		}
		if int64(b) < 0 {
			hi -= a
		}
		overflow = hi != uint64(int64(lo)>>63)
		if source == 0 {
			c.Regs[RDX] = hi
		}
		dst.write(lo)
	}
	c.flags &^= 1 | overflowFlag
	if overflow {
		c.flags |= 1 | overflowFlag
	}
	return nil
}

func (c *CPU) readOperand(inst *x86asm.Inst, index int, next uint64) (uint64, error) {
	switch src := inst.Args[index].(type) {
	case x86asm.Imm:
		return uint64(src), nil
	case x86asm.Reg:
		if reg, ok := c.register(src); ok {
			return reg.read(), nil
		}
	case x86asm.Mem:
		return c.readValue(inst, src, next)
	}
	return 0, unsupported(c.IP, *inst)
}

func (c *CPU) readValue(inst *x86asm.Inst, src x86asm.Mem, next uint64) (uint64, error) {
	if inst.MemBytes != 1 && inst.MemBytes != 2 && inst.MemBytes != 4 && inst.MemBytes != 8 {
		return 0, unsupported(c.IP, *inst)
	}
	// 窄读前清掉上次访存留下的高位，保留零扩展语义。
	c.scalar = [8]byte{}
	if err := c.mem.Read(c.linear(src, next), c.scalar[:inst.MemBytes]); err != nil {
		return 0, fmt.Errorf("read at IP %#x: %w", c.IP, err)
	}
	return binary.LittleEndian.Uint64(c.scalar[:]), nil
}

func (c *CPU) store(inst *x86asm.Inst, dst x86asm.Mem, next uint64) error {
	if inst.MemBytes != 1 && inst.MemBytes != 2 && inst.MemBytes != 4 && inst.MemBytes != 8 {
		return unsupported(c.IP, *inst)
	}
	value, err := c.readOperand(inst, 1, next)
	if err != nil {
		return err
	}
	return c.writeValue(inst, dst, next, value)
}

func (c *CPU) writeValue(inst *x86asm.Inst, dst x86asm.Mem, next, value uint64) error {
	binary.LittleEndian.PutUint64(c.scalar[:], value)
	if err := c.mem.Write(c.linear(dst, next), c.scalar[:inst.MemBytes]); err != nil {
		return fmt.Errorf("write at IP %#x: %w", c.IP, err)
	}
	return nil
}

// 来宾内存由单个执行线程独占。写回成功后再改寄存器，保留原寻址基址。
func (c *CPU) exchange(inst *x86asm.Inst, next uint64) error {
	src, ok := c.register(inst.Args[1])
	if !ok {
		return unsupported(c.IP, *inst)
	}
	old, err := c.readOperand(inst, 0, next)
	if err != nil {
		return err
	}
	value, flags := src.read(), c.flags
	if inst.Op == x86asm.XADD {
		value, flags = arithmetic(old, value, src.mask, true)
	}
	if mem, ok := inst.Args[0].(x86asm.Mem); ok {
		if err := c.writeValue(inst, mem, next, value); err != nil {
			return err
		}
		src.write(old)
	} else if dst, ok := c.register(inst.Args[0]); ok {
		src.write(old)
		dst.write(value)
	} else {
		return unsupported(c.IP, *inst)
	}
	c.flags = flags
	return nil
}

// CMPXCHG16B 整段写回，失配时也检查写权限。访存失败时保留原有寄存器和标志。
func (c *CPU) compareExchange16(addr uint64) error {
	if addr%16 != 0 {
		return fmt.Errorf("unaligned CMPXCHG16B at %#x, IP %#x", addr, c.IP)
	}
	var pair [16]byte
	if err := c.mem.Read(addr, pair[:]); err != nil {
		return fmt.Errorf("read at IP %#x: %w", c.IP, err)
	}
	lo := binary.LittleEndian.Uint64(pair[:])
	hi := binary.LittleEndian.Uint64(pair[8:])
	equal := c.Regs[RAX] == lo && c.Regs[RDX] == hi
	if equal {
		binary.LittleEndian.PutUint64(pair[:], c.Regs[RBX])
		binary.LittleEndian.PutUint64(pair[8:], c.Regs[RCX])
	}
	if err := c.mem.Write(addr, pair[:]); err != nil {
		return fmt.Errorf("write at IP %#x: %w", c.IP, err)
	}
	if equal {
		c.flags |= zeroFlag
	} else {
		c.flags &^= zeroFlag
		c.Regs[RAX], c.Regs[RDX] = lo, hi
	}
	return nil
}

// 来宾内存由单个执行线程独占。即使比较失败，目标也必须可写。
func (c *CPU) compareExchange(inst *x86asm.Inst, dst x86asm.Mem, next uint64) error {
	if inst.MemBytes != 1 && inst.MemBytes != 4 && inst.MemBytes != 8 {
		return unsupported(c.IP, *inst)
	}
	old, err := c.readOperand(inst, 0, next)
	if err != nil {
		return err
	}
	var value, flags uint64
	if inst.Op == x86asm.CMPXCHG8B {
		// 两对寄存器各取低 32 位。与普通 CMPXCHG 不同，只更新 ZF。
		flags = c.flags &^ zeroFlag
		if c.Regs[RDX]<<32|uint64(uint32(c.Regs[RAX])) == old {
			flags |= zeroFlag
			value = c.Regs[RCX]<<32 | uint64(uint32(c.Regs[RBX]))
		}
	} else {
		value, err = c.readOperand(inst, 1, next)
		if err != nil {
			return err
		}
		mask := ^uint64(0) >> (64 - 8*inst.MemBytes)
		_, flags = arithmetic(c.Regs[RAX]&mask, old, mask, false)
	}
	if flags&zeroFlag == 0 {
		value = old
	}
	if err := c.writeValue(inst, dst, next, value); err != nil {
		return err
	}
	if flags&zeroFlag == 0 {
		if inst.Op == x86asm.CMPXCHG8B {
			c.Regs[RDX], c.Regs[RAX] = old>>32, uint64(uint32(old))
		} else if inst.MemBytes == 1 {
			c.Regs[RAX] = c.Regs[RAX]&^0xff | old
		} else {
			c.Regs[RAX] = old
		}
	}
	c.flags = flags
	return nil
}
