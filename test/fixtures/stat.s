.section .rodata
root:
    .asciz "/"
absent:
    .asciz "/lxnt-missing-entry/.."
.text
.global _start
_start:
    sub $144, %rsp
    mov %rsp, %rsi
    mov $4, %eax
    lea root(%rip), %rdi
    syscall
    test %rax, %rax
    jne failed
    mov 24(%rsp), %eax
    and $0xf000, %eax
    cmp $0x4000, %eax
    jne failed
    mov $4, %eax
    lea absent(%rip), %rdi
    syscall
    cmp $-2, %rax
    jne failed
    mov $4, %eax
    lea root(%rip), %rdi
    xor %esi, %esi
    syscall
    cmp $-14, %rax
    jne failed
    mov $20, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
