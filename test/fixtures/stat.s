.section .rodata
root:
    .asciz "/"
absent:
    .asciz "/lxnt-missing-entry/.."
.text
.global _start
_start:
    sub $144, %rsp
    mov %rsp, %rdi
    mov $18, %eax
    mov $8, %ecx
    mul %rcx
    jo failed
    mov %rax, %rcx
    mov $-1, %eax
    rep stosb
    cmpq $-1, 136(%rsp)
    jne failed
    mov %rsp, %rdi
    mov $18, %ecx
    mov $-2, %rax
    rep stosq
    cmpq $-2, 136(%rsp)
    jne failed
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
    mov $2, %eax
    lea absent(%rip), %rdi
    syscall
    cmp $-2, %rax
    jne failed
    mov $2, %eax
    lea root(%rip), %rdi
    syscall
    test %rax, %rax
    js failed
    mov %eax, %edi
    mov %rsp, %rsi
    mov $1, %edx
    xor %eax, %eax
    syscall
    cmp $-21, %rax
    jne failed
    mov $3, %eax
    syscall
    test %rax, %rax
    jne failed
    mov $3, %eax
    syscall
    cmp $-9, %rax
    jne failed
    mov $228, %eax
    xor %edi, %edi
    mov %rsp, %rsi
    syscall
    test %rax, %rax
    jne failed
    cmpq $0, (%rsp)
    jle failed
    cmpq $1000000000, 8(%rsp)
    jae failed
    mov $228, %eax
    xor %esi, %esi
    syscall
    cmp $-14, %rax
    jne failed
    mov $228, %eax
    mov $999, %edi
    mov %rsp, %rsi
    syscall
    cmp $-22, %rax
    jne failed
    mov $20, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
