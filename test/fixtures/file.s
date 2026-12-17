.section .rodata
path:
    .asciz "sample.bin"
.text
.global _start
_start:
    sub $160, %rsp
    mov $2, %eax
    lea path(%rip), %rdi
    xor %esi, %esi
    syscall
    test %rax, %rax
    js failed
    mov %eax, %r12d
    mov %eax, %edi
    mov %rsp, %rsi
    mov $5, %eax
    syscall
    test %rax, %rax
    jne failed
    cmpl $0x8124, 24(%rsp)
    jne failed
    cmpq $8, 48(%rsp)
    jne failed
    xor %eax, %eax
    mov $2, %edx
    syscall
    cmp $2, %rax
    jne failed
    cmpw $0x584c, (%rsp)
    jne failed
    mov $1, %eax
    mov $1, %edi
    syscall
    cmp $2, %rax
    jne failed
    mov $40, %eax
    mov %r12d, %esi
    xor %edx, %edx
    mov $16, %r10d
    syscall
    cmp $6, %rax
    jne failed
    mov $3, %eax
    mov %r12d, %edi
    syscall
    test %rax, %rax
    jne failed
    xor %edi, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
