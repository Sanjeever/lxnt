.section .rodata
message:
    .ascii "LXNT\n"
    .equ message_size, . - message
diagnostic:
    .ascii "ok\n"
    .equ diagnostic_size, . - diagnostic

.text
.global _start
_start:
    mov $1, %eax
    mov $1, %edi
    lea message(%rip), %rsi
    mov $message_size, %edx
    syscall
    cmp $message_size, %rax
    jne failed

    mov $1, %eax
    mov $2, %edi
    lea diagnostic(%rip), %rsi
    mov $diagnostic_size, %edx
    syscall
    cmp $diagnostic_size, %rax
    jne failed

    mov $42, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
