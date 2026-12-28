.bss
.align 8
stamp: .skip 16
.data
usage: .quad -1, -1, -1, -1
.text
.global _start
_start:
    mov $100, %eax
    lea usage(%rip), %rdi
    syscall
    test %rax, %rax
    js fail
    mov %rax, %r12
    mov (%rdi), %rax
    or 8(%rdi), %rax
    js fail
    mov 16(%rdi), %rax
    or 24(%rdi), %rax
    jne fail

    call thread_clock
    mov (%rsi), %r8
    mov 8(%rsi), %r9
    mov $20000, %ecx
work:
    dec %ecx
    jne work
    call thread_clock
    cmp %r8, (%rsi)
    jb fail
    ja advanced
    cmp %r9, 8(%rsi)
    jbe fail
advanced:
    mov $100, %eax
    xor %edi, %edi
    syscall
    cmp %r12, %rax
    jl fail
    xor %edi, %edi
    jmp finish
thread_clock:
    mov $228, %eax
    mov $3, %edi
    lea stamp(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    cmpq $1000000000, 8(%rsi)
    jae fail
    ret
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
