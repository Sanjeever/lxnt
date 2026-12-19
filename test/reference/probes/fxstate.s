.bss
.balign 16
state: .skip 512

.text
.global _start
_start:
    lea state(%rip), %rdi
    movb $42, 464(%rdi)
    mov $123, %eax
    movd %eax, %xmm15
    fldz
    fxsave64 (%rdi)
    cmpb $42, 464(%rdi)
    jne fail
    cmpb $128, 4(%rdi)
    jne fail
    cmpl $123, 400(%rdi)
    jne fail
    pxor %xmm15, %xmm15
    fstp %st(0)
    fxrstor64 (%rdi)
    movd %xmm15, %eax
    cmp $123, %eax
    jne fail
    fstpl 480(%rdi)
    cmpq $0, 480(%rdi)
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
