.text
.global _start
_start:
    mov $0x7fffffff, %eax
    syscall
    mov $1, %edi
    cmp $-38, %rax
    jne finish
    mov $13, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
