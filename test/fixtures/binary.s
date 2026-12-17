.section .rodata
payload:
    .byte 0x00, 0xff, 0x0d, 0x0a

.text
.global _start
_start:
    mov %rsp, %r8
    and $-16, %r8
    cmp %rsp, %r8
    jne failed
    mov $7, %r9d
    xor $3, %r9d
    mov $1, %eax
    mov $1, %edi
    lea payload(%rip), %rsi
    mov %r9d, %edx
    syscall
    cmp $4, %rax
    jne failed
    mov $97, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
