.section .rodata
.balign 16
left:  .short -32768, 32767, -1, 0, 2, -2, -1, 32767
right: .short 32767, -32768, 0, -1, 2, -1, -2, 32767
mask:  .long 0x80000000, 0, 0x7fffffff, 0xffffffff
order: .byte 0xf, 0x1, 0x80, 0xff, 0x31, 0x7e, 5, 4, 3, 2, 0, 0, 2, 4, 6, 8
signaling: .long 0x7f800042
.bss
.balign 16
result: .skip 4560
.text
.global _start
_start:
    lea result(%rip), %rsi
    movdqa left(%rip), %xmm5
    movdqa right(%rip), %xmm3
    pcmpgtw %xmm3, %xmm5
    movdqa %xmm5, (%rsi)
    lddqu left+1(%rip), %xmm1
    movdqa %xmm1, 16(%rsi)
    palignr $11, %xmm3, %xmm1
    movdqa %xmm1, 32(%rsi)
    pshufb order(%rip), %xmm1
    movdqa %xmm1, 48(%rsi)
    movdqa left(%rip), %xmm2
    pminud right(%rip), %xmm2
    movdqa %xmm2, 64(%rsi)
    pmaxud %xmm1, %xmm2
    movdqa %xmm2, 80(%rsi)
    movdqa mask(%rip), %xmm0
    blendvps %xmm0, %xmm1, %xmm3
    movdqa %xmm3, 96(%rsi)
    blendvpd %xmm0, left(%rip), %xmm0
    movdqa %xmm0, 112(%rsi)
    ptest %xmm0, %xmm0
    jnc fail
    jz fail
    movdqa mask(%rip), %xmm0
    movdqa right(%rip), %xmm1
    pmaxsd %xmm1, %xmm0
    movdqa %xmm0, 128(%rsi)
    jnc fail
    jz fail
    movabs $0xfedcba9876543210, %rax
    pinsrq $1, %rax, %xmm3
    movdqa %xmm3, 144(%rsi)
    pinsrq $0xfe, order+1(%rip), %xmm3
    movdqa %xmm3, 160(%rsi)
    jnc fail
    jz fail
    movddup %xmm2, %xmm1
    movdqa %xmm1, 176(%rsi)
    movddup order+3(%rip), %xmm1
    movdqa %xmm1, 192(%rsi)
    jnc fail
    jz fail
    movabs $0x12345678fedcba98, %r13
    pinsrd $1, %r13d, %xmm0
    movdqa %xmm0, 208(%rsi)
    pinsrd $0xfe, order+5(%rip), %xmm0
    movdqa %xmm0, 224(%rsi)
    jnc fail
    jz fail
    pextrq $1, %xmm0, %rcx
    mov %rcx, 240(%rsi)
    pextrq $0xfe, %xmm0, 248(%rsi)
    jnc fail
    jz fail
    pmovsxdq mask+1(%rip), %xmm0
    movdqa %xmm0, 256(%rsi)
    movdqa mask(%rip), %xmm1
    pmovsxdq %xmm1, %xmm1
    movdqa %xmm1, 272(%rsi)
    jnc fail
    jz fail
    pmovzxdq mask+1(%rip), %xmm0
    movdqa %xmm0, 288(%rsi)
    movdqa mask(%rip), %xmm1
    pmovzxdq %xmm1, %xmm1
    movdqa %xmm1, 304(%rsi)
    jnc fail
    jz fail
    movdqa mask(%rip), %xmm0
    movdqa left(%rip), %xmm1
    movss mask+4(%rip), %xmm2
    movss %xmm2, %xmm1
    maxss %xmm0, %xmm1
    movdqa %xmm1, 320(%rsi)
    maxss signaling(%rip), %xmm1
    movdqa %xmm1, 336(%rsi)
    jnc fail
    jz fail
    movdqa order(%rip), %xmm0
    movdqa left(%rip), %xmm1
    movdqa right(%rip), %xmm2
    pblendvb %xmm0, %xmm2, %xmm1
    movdqa %xmm1, 352(%rsi)
    pblendvb %xmm0, left(%rip), %xmm0
    movdqa %xmm0, 368(%rsi)
    jnc fail
    jz fail
    mov $-1, %rax
    pextrd $1, %xmm1, %eax
    mov %rax, 384(%rsi)
    pextrd $0xfe, %xmm1, 392(%rsi)
    pextrd $3, %xmm1, 396(%rsi)
    jnc fail
    jz fail
    # 交替使用寄存器和内存源，遍历八个字的全部选择掩码。
    movdqa order(%rip), %xmm1
    .set selection, 0
    .rept 256
        movdqa left(%rip), %xmm0
        .if selection & 1
            pblendw $selection, order(%rip), %xmm0
        .else
            pblendw $selection, %xmm1, %xmm0
        .endif
        movdqa %xmm0, 400+16*selection(%rsi)
        .set selection, selection+1
    .endr
    jnc fail
    jz fail
    movdqa mask(%rip), %xmm0
    pminsd %xmm1, %xmm0
    movdqa %xmm0, 4496(%rsi)
    pminsd right(%rip), %xmm0
    movdqa %xmm0, 4512(%rsi)
    jnc fail
    jz fail
    psllq $4, %xmm0
    movdqa %xmm0, 4528(%rsi)
    psllq mask(%rip), %xmm0
    movdqa %xmm0, 4544(%rsi)
    jnc fail
    jz fail
    mov $1, %eax
    mov $1, %edi
    mov $4560, %edx
    syscall
    cmp $4560, %rax
    jne fail
    xor %edi, %edi
    jmp done
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
