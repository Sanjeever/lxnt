.text
.global _start
_start:
    mov $231, %eax
    mov $270, %edi
    syscall
    mov $60, %eax
    mov $1, %edi
    syscall

.section .note.GNU-stack,"",@progbits
