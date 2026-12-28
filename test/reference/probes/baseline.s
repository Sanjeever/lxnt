.data
.balign 16
pair: .quad 7
.balign 16
one: .float 1.0, 2.0, 3.0, 4.0
.balign 16
two: .double 2.0, 3.0
.bss
.balign 16
state: .skip 512
result: .skip 64
.text
.global _start
_start:
    mov $1, %eax
    cpuid
    and $0x07808101, %edx
    cmp $0x07808101, %edx
    jne fail
    lea result(%rip), %rsi
    prefetchnta 0x1c0(%rsi)
    mov $7, %eax
    xor %edx, %edx
    mov $11, %ebx
    xor %ecx, %ecx
    lock cmpxchg8b pair(%rip)
    jne fail
    cmove pair(%rip), %rax
    mov %rax, (%rsi)
    movq %rax, %mm0
    paddw %mm0, %mm0
    movq %mm0, 8(%rsi)
    emms
    # 字节比较失败只更新 AL，成功只写入一个字节。
    movabs $0x123456789abcde01, %rax
    mov $0x142, %edx
    lock cmpxchgb %dl, pair(%rip)
    je fail
    movabs $0x123456789abcde0b, %rcx
    cmp %rcx, %rax
    jne fail
    lock cmpxchgb %dl, pair(%rip)
    jne fail
    cmpq $0x42, pair(%rip)
    jne fail
    mov $3, %eax
    movabs $0x8000000000000000, %r14
    .byte 0x67
    mul %r14
    jnc fail
    jno fail
    cmp $1, %rdx
    jne fail
    cmp %r14, %rax
    jne fail
    movabs $0xc000000000000000, %r10
    .byte 0x67
    shr $63, %r10
    jnc fail
    cmp $1, %r10
    jne fail
    lea pair(%rip), %rdi
    .byte 0x66, 0x66
    mov %r14, (%rdi)
    .byte 0x66
    mov (%rdi), %rbx
    cmp %r14, %rbx
    jne fail
    mov %rbx, %r8
    .byte 0x66
    add (%rdi), %r8
    jne fail
    jnc fail
    jno fail
    .byte 0x66, 0x66
    adc %r8, (%rdi)
    inc %rbx
    cmp %rbx, (%rdi)
    jne fail
    fld1
    fldz
    fcmove %st(1), %st
    faddp %st, %st(1)
    movaps one(%rip), %xmm3
    .byte 0x67, 0x67
    movdqa %xmm3, %xmm2
    pxor %xmm3, %xmm3
    movdqa %xmm2, %xmm3
    addps %xmm3, %xmm3
    lea state+16(%rip), %rdi
    movntdq %xmm3, -16(%rdi)
    sfence
    pxor %xmm3, %xmm3
    movdqa state(%rip), %xmm3
    movapd two(%rip), %xmm4
    mulpd %xmm4, %xmm4
    fxsave64 state(%rip)
    pxor %xmm3, %xmm3
    pxor %xmm4, %xmm4
    fstp %st(0)
    fxrstor64 state(%rip)
    fstpl 16(%rsi)
    movups %xmm3, 24(%rsi)
    movups %xmm4, 40(%rsi)
    mov $1, %eax
    mov $1, %edi
    mov $56, %edx
    syscall
    cmp $56, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
