.section .rodata
path: .asciz "/dev/shm/lxnt-shared-probe"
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
    mov %ebx, %edi
    mov $1, %eax
    lea path(%rip), %rsi
    mov $8, %edx
    syscall
    cmp $8, %rax
    jne fail
    mov $74, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $75, %eax
    syscall
    test %rax, %rax
    jne fail
    lea path(%rip), %rdi
    mov $87, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $285, %eax
    mov %ebx, %edi
    xor %esi, %esi
    xor %edx, %edx
    mov $4097, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $9, %eax
    xor %edi, %edi
    mov $4097, %esi
    mov $3, %edx
    mov $1, %r10d
    mov %ebx, %r8d
    xor %r9d, %r9d
    syscall
    test %rax, %rax
    js fail
    mov %rax, %r12
    mov $9, %eax
    mov $1, %esi
    mov $4096, %r9d
    syscall
    test %rax, %rax
    js fail
    mov %rax, %r13
    mov $3, %eax
    mov %ebx, %edi
    syscall
    test %rax, %rax
    jne fail
    movb $31, 4096(%r12)
    mov $11, %eax
    mov %r12, %rdi
    mov $4097, %esi
    syscall
    test %rax, %rax
    jne fail
    cmpb $31, (%r13)
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
