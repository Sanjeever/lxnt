.text
.global _start
_start:
    sub $32, %rsp
    lea 8(%rsp), %r12
    mov $158, %eax
    mov $0x1002, %edi
    mov %r12, %rsi
    syscall
    mov %eax, %r8d
    or $-1, %eax
    jns failed
    test %r8d, %r8d
    js failed
    jne failed
    mov %r12, %fs:8
    mov 16(%rsp), %rax
    cmp %r12, %rax
    jne failed
    mov $158, %eax
    mov $0x1002, %edi
    mov $-1, %rsi
    syscall
    test %rax, %rax
    jns failed
    cmp $-1, %rax
    jne failed
    mov $158, %eax
    mov $0x1003, %edi
    xor %esi, %esi
    syscall
    cmp $-14, %rax
    jne failed
    mov $158, %eax
    mov $0x1003, %edi
    mov %rsp, %rsi
    syscall
    test %rax, %rax
    jne failed
    mov %fs:-8, %rax
    cmp %r12, %rax
    jne failed
    mov $16, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
