package cpu

import "golang.org/x/arch/x86/x86asm"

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
	bytes [15]byte    // 上次成功解码时取到的完整指令窗口
	inst  x86asm.Inst // 操作数仍使用相对位移和寄存器编号
}

type decoder struct {
	seen  int                   // 短程序无需分配整张表
	slots *[decodeSlots]decoded // 进程树共用，缓存已检查前缀的指令
}

// 返回只读指令，生命周期到同一进程树下一次解码为止。
func (d *decoder) decode(ip uint64, buf []byte, fault error, scratch *x86asm.Inst) (*x86asm.Inst, error) {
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
		slot = &d.slots[(ip^(ip>>decodeBits))&(decodeSlots-1)]
		if slot.inst.Len != 0 && slot.bytes == [15]byte(buf) {
			return &slot.inst, nil
		}
	}
	if err := decodeInstruction(ip, buf, fault, scratch); err != nil {
		return nil, err
	}
	if slot != nil {
		*slot = decoded{[15]byte(buf), *scratch}
	}
	return scratch, nil
}
