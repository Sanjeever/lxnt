.section .rodata
path: .asciz "lock"
.text
.global _start
_start:
    mov $2, %eax
    lea path(%rip), %rdi
    mov $0xc2, %esi
    mov $0600, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %ebx
    mov $2, %eax
    syscall
    cmp $-17, %rax
    jne fail
    mov $87, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $2, %eax
    syscall
    test %rax, %rax
    js fail
    mov $87, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $1, %eax
    mov %ebx, %edi
    lea path(%rip), %rsi
    mov $4, %edx
    syscall
    cmp $4, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
