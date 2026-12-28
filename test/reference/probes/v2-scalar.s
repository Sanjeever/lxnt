.data
.balign 16
pair: .quad 0xf000000080010000, 0x8000000000000001
.bss
result: .skip 96
.text
.global _start
_start:
    # F3 0F BD 的含义由扩展叶的 LZCNT 位决定。两种处理器对 8 的结果不同。
    mov $0x80000001, %eax
    cpuid
    mov $8, %eax
    lzcnt %eax, %eax
    test $32, %ecx
    jz legacy
    cmp $28, %eax
    jne fail
    jmp scalar
legacy:
    cmp $3, %eax
    jne fail
scalar:
    lea result(%rip), %rsi
    lea pair(%rip), %rdi
    mov $0x7fffffff, %edx
    add $1, %edx
    movabs $0x123456789abcffef, %rax
    sahf
    lahf
    jno fail
    mov %rax, (%rsi)

    mov $-1, %rcx
    popcntw (%rdi), %cx
    jnz fail
    jo fail
    lahf
    mov %rcx, 8(%rsi)
    mov %rax, 16(%rsi)
    popcntl (%rdi), %ecx
    mov %rcx, 24(%rsi)
    mov (%rdi), %rdx
    popcntq %rdx, %rcx
    lahf
    mov %rcx, 32(%rsi)
    mov %rax, 40(%rsi)

    mov (%rdi), %rax
    mov 8(%rdi), %rdx
    movabs $0x123456789abcdef0, %rbx
    movabs $0x1020304050607080, %rcx
    lock cmpxchg16b (%rdi)
    jne fail
    mov %rax, 48(%rsi)
    mov %rdx, 56(%rsi)
    cmpxchg16b (%rdi)
    je fail
    mov %rax, 64(%rsi)
    mov %rdx, 72(%rsi)
    mov (%rdi), %rax
    mov 8(%rdi), %rdx
    mov %rax, 80(%rsi)
    mov %rdx, 88(%rsi)
    mov $1, %eax
    mov $1, %edi
    mov $96, %edx
    syscall
    cmp $96, %rax
    jne fail
    xor %edi, %edi
    jmp done
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
