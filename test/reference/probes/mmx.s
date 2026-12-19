.section .rodata
left:  .quad 0x80007fff00ff0180
right: .quad 0x800000010203fe80

.bss
output: .skip 512

.text
.global _start
.macro record op, source
    movq left(%rip), %mm1
    \op \source, %mm1
    movq %mm1, (%rsi)
    add $8, %rsi
.endm
_start:
    lea output(%rip), %rsi
    movq right(%rip), %mm7
    .irp op,paddb,paddw,paddd,psubb,psubw,psubd,paddsb,paddsw,paddusb,paddusw,psubsb,psubsw,psubusb,psubusw
        record \op, %mm7
    .endr
    .irp op,pcmpeqb,pcmpeqw,pcmpeqd,pcmpgtb,pcmpgtw,pcmpgtd,pmullw,pmulhw,pmaddwd,pand,pandn,por,pxor
        record \op, %mm7
    .endr
    .irp op,punpcklbw,punpcklwd,punpckldq,punpckhbw,punpckhwd,punpckhdq,packsswb,packuswb,packssdw
        record \op, %mm7
    .endr
    .irp op,psllw,pslld,psllq,psrlw,psrld,psrlq,psraw,psrad
        record \op, $5
        record \op, %mm7
    .endr
    emms
    mov %rsi, %rdx
    lea output(%rip), %rsi
    sub %rsi, %rdx
    mov $1, %eax
    mov $1, %edi
    syscall
    cmp %rdx, %rax
    jne failed
    xor %edi, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
