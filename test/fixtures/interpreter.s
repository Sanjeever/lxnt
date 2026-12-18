.text
.global _start
_start:
    .byte 0x66, 0x66, 0x2e, 0x0f, 0x1f, 0x84, 0x00, 0, 0, 0, 0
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
    mov $17, %eax
    xor %edx, %edx
    mov $5, %ecx
    div %ecx
    cmp $2, %edx
    jne failed
    movq %r13, %xmm0
    punpcklqdq %xmm0, %xmm0
    sub $16, %rsp
    movdqa %xmm0, (%rsp)
    cmp 8(%rsp), %r13
    jne failed
    movd %eax, %xmm0
    movd %edx, %xmm1
    punpckldq %xmm1, %xmm0
    movdqa %xmm0, (%rsp)
    cmpl $3, (%rsp)
    jne failed
    cmpl $2, 4(%rsp)
    jne failed
    cmpq $0, 8(%rsp)
    jne failed
    pushq (%rsp)
    pop %rax
    cmp (%rsp), %rax
    jne failed
    add $16, %rsp
    test %r13, %r13
    je failed
    jmp *%r13
failed:
    mov $60, %eax
    mov $1, %edi
    syscall
.section .note.GNU-stack,"",@progbits
