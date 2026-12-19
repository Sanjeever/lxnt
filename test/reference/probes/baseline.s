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
    fld1
    fldz
    fcmove %st(1), %st
    faddp %st, %st(1)
    movaps one(%rip), %xmm3
    addps %xmm3, %xmm3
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
