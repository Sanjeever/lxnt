package cpu

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"slices"

	"golang.org/x/arch/x86/x86asm"
)

func (c *CPU) pcmpistri(inst x86asm.Inst, next uint64) error {
	var right [16]byte
	switch src := inst.Args[1].(type) {
	case x86asm.Reg:
		right = c.xmm[src-x86asm.X0]
	case x86asm.Mem:
		// 允许非对齐地址。即使开头就是终止符，也要检查整个 128 位操作数。
		if err := c.mem.Read(c.linear(src, next), right[:]); err != nil {
			return fmt.Errorf("PCMPISTRI read at IP %#x: %w", c.IP, err)
		}
	default:
		return unsupported(c.IP, inst)
	}
	mode := byte(inst.Args[2].(x86asm.Imm))
	count := 16 >> (mode & 1)
	var first, second [16]int32
	a := packedString(c.xmm[inst.Args[0].(x86asm.Reg)-x86asm.X0], mode, first[:count])
	b := packedString(right, mode, second[:count])
	var matches uint16
	for i := range count {
		var match bool
		switch mode & 12 {
		case 0: // 任一元素相等
			match = i < len(b) && slices.Contains(a, b[i])
		case 4: // 范围成对出现，忽略缺少上界的末项。
			for j := 1; i < len(b) && j < len(a); j += 2 {
				if a[j-1] <= b[i] && b[i] <= a[j] {
					match = true
					break
				}
			}
		case 8: // 逐项比较时，两个无效元素也相等。
			match = i >= len(a) && i >= len(b) || i < len(a) && i < len(b) && a[i] == b[i]
		case 12: // 有序查找在寄存器末尾允许部分匹配，遇到字符串终止符则不允许。
			n := min(len(a), count-i)
			match = n == 0 || i+n <= len(b) && slices.Equal(a[:n], b[i:i+n])
		}
		if match {
			matches |= 1 << i
		}
	}
	switch mode & 0x30 {
	case 0x10:
		matches ^= uint16(1<<count - 1)
	case 0x30:
		// 掩码负极性只反转第二个操作数的有效位置。
		matches ^= uint16(1<<len(b) - 1)
	}

	c.flags &^= 0x8d5
	index := count
	if matches != 0 {
		c.flags |= 1
		if mode&0x40 != 0 {
			index = bits.Len16(matches) - 1
		} else {
			index = bits.TrailingZeros16(matches)
		}
	}
	if matches&1 != 0 {
		c.flags |= overflowFlag
	}
	if len(a) < count {
		c.flags |= signFlag
	}
	if len(b) < count {
		c.flags |= zeroFlag
	}
	c.Regs[RCX] = uint64(index)
	return nil
}

// 按控制字选择有符号或无符号的字节或字。零元素及后续位置均无效。
func packedString(src [16]byte, mode byte, dst []int32) []int32 {
	for i := range dst {
		switch mode & 3 {
		case 0:
			dst[i] = int32(src[i])
		case 1:
			dst[i] = int32(binary.LittleEndian.Uint16(src[2*i:]))
		case 2:
			dst[i] = int32(int8(src[i]))
		case 3:
			dst[i] = int32(int16(binary.LittleEndian.Uint16(src[2*i:])))
		}
		if dst[i] == 0 {
			return dst[:i]
		}
	}
	return dst
}
