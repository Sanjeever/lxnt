.text
.global _start
_start:
    mov $1, %eax
    mov $-1, %edi
    lea _start(%rip), %rsi
    mov $1, %edx
    syscall
    mov $1, %edi
    cmp $-9, %rax
    jne finish
    mov $11, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
