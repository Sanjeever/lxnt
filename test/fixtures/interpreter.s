.text
.global _start
_start:
    mov (%rsp), %rcx
    lea 16(%rsp,%rcx,8), %rsi
env:
    mov (%rsi), %rax
    add $8, %rsi
    test %rax, %rax
    jne env
    xor %r12d, %r12d
    xor %r13d, %r13d
    xor %r14d, %r14d
aux:
    mov (%rsi), %rax
    mov 8(%rsi), %rdx
    add $16, %rsi
    test %rax, %rax
    je check
    cmp $7, %rax
    cmove %rdx, %r12
    cmp $9, %rax
    cmove %rdx, %r13
    cmp $3, %rax
    cmove %rdx, %r14
    jmp aux
check:
    lea __ehdr_start(%rip), %rax
    cmp %rax, %r12
    jne failed
    test %r13, %r13
    je failed
    jmp *%r13
failed:
    mov $60, %eax
    mov $1, %edi
    syscall
.section .note.GNU-stack,"",@progbits
