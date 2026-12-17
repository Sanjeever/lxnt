.text
.global _start
_start:
    movslq (%rsp), %rax
    cmp $4, %rax
    jne failed
    mov 8(%rsp,%rax,8), %r8
    cmp $0, %r8
    jne failed

    mov 16(%rsp), %rsi
    xor %edx, %edx
scan:
    mov (%rsi,%rdx), %al
    inc %rdx
    test %al, %al
    jne scan
    call emit
    mov 24(%rsp), %rsi
    mov $1, %edx
    call emit
    mov 32(%rsp), %rsi
    mov $4, %edx
    call emit
    mov $0, %edi
    jmp finish
emit:
    sub $8, %rsp
    mov %rsp, %rdi
    mov $2, %ecx
    mov $-1, %eax
    rep stosl
    mov (%rsp), %rax
    cmp $-1, %rax
    jne failed
    mov %rdx, (%rsp)
    mov $1, %eax
    mov $1, %edi
    syscall
    cmp (%rsp), %rax
    jne failed
    add $8, %rsp
    ret
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
