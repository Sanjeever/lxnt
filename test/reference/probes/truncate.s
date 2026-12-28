.section .rodata
path: .asciz "session"
.bss
buf: .skip 8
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
    xor %esi, %esi
    syscall
    test %rax, %rax
    js fail
    mov %eax, %ebp
    mov $87, %eax
    syscall
    test %rax, %rax
    jne fail

    mov $1, %eax
    mov %ebx, %edi
    lea path(%rip), %rsi
    mov $7, %edx
    syscall
    cmp $7, %rax
    jne fail
    mov $77, %eax
    mov $2, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $77, %eax
    mov $4, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $8, %eax
    xor %esi, %esi
    mov $1, %edx
    syscall
    cmp $7, %rax
    jne fail

    mov $77, %eax
    mov $-1, %rsi
    syscall
    cmp $-22, %rax
    jne fail
    mov $77, %eax
    mov %ebp, %edi
    xor %esi, %esi
    syscall
    cmp $-22, %rax
    jne fail
    xor %eax, %eax
    lea buf(%rip), %rsi
    mov $8, %edx
    syscall
    cmp $4, %rax
    jne fail
    cmpl $0x6573, buf(%rip)
    jne fail

    mov $77, %eax
    mov %ebx, %edi
    xor %esi, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $8, %eax
    mov $2, %edx
    syscall
    test %rax, %rax
    jne fail
    mov $77, %eax
    mov $-1, %edi
    syscall
    cmp $-9, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
