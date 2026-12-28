package cpu

import "golang.org/x/arch/x86/x86asm"

const decodeBits = 14
const decodeSlots = 1 << decodeBits

type decoded struct {
	bytes [15]byte    // 上次成功解码时取到的完整指令窗口
	inst  x86asm.Inst // 操作数仍使用相对位移和寄存器编号
}

type decoder struct {
	seen  int                   // 短程序无需分配整张表
	slots *[decodeSlots]decoded // 进程树共用，命中时复制指令再处理前缀
}

func (d *decoder) decode(ip uint64, buf []byte, inst *x86asm.Inst) error {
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
			*inst = slot.inst
			return nil
		}
	}
	var err error
	*inst, err = x86asm.Decode(buf, 64)
	if slot != nil && err == nil && inst.Op != 0 {
		*slot = decoded{[15]byte(buf), *inst}
	}
	return err
}
