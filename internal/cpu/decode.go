package cpu

import "golang.org/x/arch/x86/x86asm"

const decodeSlots = 4096

type decoded struct {
	bytes [15]byte    // 上次成功解码时取到的完整指令窗口
	inst  x86asm.Inst // 操作数仍使用相对位移和寄存器编号
}

type decoder struct {
	seen  int                   // 短程序无需分配整张表
	slots *[decodeSlots]decoded // 进程树共用，命中时复制指令再处理前缀
}

func (d *decoder) decode(ip uint64, buf []byte) (x86asm.Inst, error) {
	// 每次先由来宾内存检查执行权限。跨页取指不完整时，保留解码器的截断诊断。
	if len(buf) < 15 {
		return x86asm.Decode(buf, 64)
	}
	if d.slots == nil {
		d.seen++
		if d.seen < decodeSlots {
			return x86asm.Decode(buf, 64)
		}
		d.slots = new([decodeSlots]decoded)
	}
	// 地址只用于选槽。自修改代码、重映射和 exec 后都必须重新比较全部字节。
	slot := &d.slots[(ip^(ip>>12))&(decodeSlots-1)]
	key := [15]byte(buf)
	if slot.inst.Len != 0 && slot.bytes == key {
		return slot.inst, nil
	}
	inst, err := x86asm.Decode(buf, 64)
	if err == nil && inst.Op != 0 {
		*slot = decoded{key, inst}
	}
	return inst, err
}
