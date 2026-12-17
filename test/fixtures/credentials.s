.text
.global _start
_start:
    mov $102, %eax
    syscall
    mov %eax, %r12d
    mov $104, %eax
    syscall
    mov %eax, %r13d

    mov %r13d, %edi
    mov $106, %eax
    syscall
    test %rax, %rax
    jne failed
    mov %r12d, %edi
    mov $105, %eax
    syscall
    test %rax, %rax
    jne failed

    xor %edi, %edi
    mov $105, %eax
    syscall
    cmp $-1, %rax
    jne failed
    mov $-1, %edi
    mov $106, %eax
    syscall
    cmp $-22, %rax
    jne failed
    mov $107, %eax
    syscall
    cmp %r12, %rax
    jne failed
    mov $108, %eax
    syscall
    cmp %r13, %rax
    jne failed
    mov $18, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
