.text
.global _start
_start:
    mov $1, %eax
    mov $1, %edi
    mov $0, %esi
    mov $1, %edx
    syscall
    mov $1, %edi
    cmp $-14, %rax
    jne finish
    mov $12, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
