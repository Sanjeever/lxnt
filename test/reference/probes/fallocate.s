.section .rodata
path: .asciz "allocated"
.bss
buf: .skip 2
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
    mov $87, %eax
    syscall
    test %rax, %rax
    jne fail
    mov %ebx, %edi
    mov $1, %eax
    lea path(%rip), %rsi
    mov $1, %edx
    syscall
    cmp $1, %rax
    jne fail
    mov $285, %eax
    xor %esi, %esi
    mov $4095, %edx
    mov $2, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $8, %eax
    mov $1, %edx
    syscall
    cmp $1, %rax
    jne fail
    mov $8, %eax
    mov $2, %edx
    syscall
    cmp $4097, %rax
    jne fail
    mov $17, %eax
    lea buf(%rip), %rsi
    xor %r10d, %r10d
    syscall
    cmp $2, %rax
    jne fail
    cmpw $97, buf(%rip)
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
