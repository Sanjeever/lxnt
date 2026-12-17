.section .rodata
payload:
    .byte 0x00, 0xff, 0x0d, 0x0a

.text
.global _start
_start:
    mov $1, %eax
    mov $1, %edi
    lea payload(%rip), %rsi
    mov $4, %edx
    syscall
    mov $1, %edi
    cmp $4, %rax
    jne finish
    mov $97, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
