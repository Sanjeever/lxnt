package cpu

import (
	"bytes"

	"golang.org/x/arch/x86/x86asm"
)

const decodeBits = 16
const decodeSlots = 1 << decodeBits

// x86asm v0.20.0 未识别这些指令。来宾未启用 CET，ENDBR64 和 RDSSPD/Q
// 均不改变寄存器或标志，32 位形式也保留目标寄存器的高位。
func disabledCETLen(b []byte) uint64 {
	if len(b) < 4 || b[0] != 0xf3 {
		return 0
	}
	if b[1] == 0x0f && b[2] == 0x1e && b[3] == 0xfa {
		return 4 // ENDBR64
	}
	i := 1
	if b[i]&0xf0 == 0x40 { // 可选 REX，W 选择位宽，B 扩展目标寄存器。
		i++
	}
	// RDSSP 的 ModR/M 必须指定寄存器且操作码扩展为 /1。
	if len(b) >= i+3 && b[i] == 0x0f && b[i+1] == 0x1e && b[i+2]&0xf8 == 0xc8 {
		return uint64(i + 3)
	}
	return 0
}

type decoded struct {
	bytes [15]byte       // 上次成功解码时取到的完整指令窗口
	probe bool           // 首次命中时检查后续指令是否已解码
	block *registerBlock // 完全落在取指窗口内的连续寄存器操作
	inst  x86asm.Inst    // 操作数仍使用相对位移和寄存器编号
}

type decoder struct {
	seen  int                   // 短程序无需分配整张表
	slots *[decodeSlots]decoded // 进程树共用，缓存已检查前缀的指令
}

func (d *decoder) slot(ip uint64) *decoded {
	return &d.slots[(ip^(ip>>decodeBits))&(decodeSlots-1)]
}

// 返回只读指令，生命周期到同一进程树下一次解码为止。
func (d *decoder) decode(ip uint64, buf []byte, fault error, scratch *decoded) (*decoded, error) {
	// 每次先由来宾内存检查执行权限。跨页取指不完整时，保留解码器的截断诊断。
	if len(buf) == 15 && d.slots == nil {
		d.seen++
		if d.seen == decodeSlots {
			d.slots = new([decodeSlots]decoded)
		}
	}
	// 地址只用于选槽。自修改代码、重映射和 exec 后都必须重新比较全部字节。
	var slot *decoded
	if len(buf) == 15 && d.slots != nil {
		slot = d.slot(ip)
		if slot.inst.Len != 0 && slot.bytes == [15]byte(buf) {
			if slot.probe {
				slot.probe = false
				slot.block = d.registerBlock(ip, buf)
			}
			return slot, nil
		}
	}
	if err := decodeInstruction(ip, buf, fault, &scratch.inst); err != nil {
		return nil, err
	}
	if slot != nil {
		*slot = decoded{bytes: [15]byte(buf), inst: scratch.inst, probe: registerDestination(&scratch.inst) != 0}
	}
	return scratch, nil
}

func registerDestination(inst *x86asm.Inst) x86asm.Reg {
	if inst.Op == x86asm.MOV || inst.Op == x86asm.ADD || inst.Op == x86asm.ADC {
		if r, ok := inst.Args[0].(x86asm.Reg); ok && r >= x86asm.RAX && r <= x86asm.R15 {
			return r
		}
	}
	return 0
}

type registerOp struct {
	imm uint64     // 源为立即数时的完整值
	op  x86asm.Op  // MOV、ADD 或 ADC
	dst x86asm.Reg // 64 位通用寄存器
	src x86asm.Reg // 零表示立即数
}

type registerBlock struct {
	ops   [5]registerOp // 每条指令至少占三个字节
	count uint8         // 实际指令数
	size  uint8         // 已验证的指令总字节数
}

// 只合并已经执行过的指令。相邻槽可能来自不同映像，逐条比对本次取到的字节。
func (d *decoder) registerBlock(ip uint64, buf []byte) *registerBlock {
	var b registerBlock
	for i := range b.ops {
		slot := d.slot(ip + uint64(b.size))
		inst := &slot.inst
		if inst.Len == 0 || inst.Len > len(buf) || !bytes.Equal(slot.bytes[:inst.Len], buf[:inst.Len]) {
			break
		}
		dst := registerDestination(inst)
		if dst == 0 {
			break
		}
		op := registerOp{op: inst.Op, dst: dst}
		if imm, ok := inst.Args[1].(x86asm.Imm); ok {
			op.imm = uint64(imm)
		} else {
			op.src, _ = inst.Args[1].(x86asm.Reg)
			if op.src < x86asm.RAX || op.src > x86asm.R15 {
				break
			}
		}
		b.ops[i] = op
		b.count++
		b.size += uint8(inst.Len)
		buf = buf[inst.Len:]
	}
	if b.count < 2 {
		return nil
	}
	// 单条寄存器操作不分配额外缓存。
	block := b
	return &block
}
