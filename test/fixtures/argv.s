.text
.global _start
_start:
    mov (%rsp), %rax
    cmp $4, %rax
    jne failed
    mov 8(%rsp,%rax,8), %r8
    cmp $0, %r8
    jne failed

    mov 16(%rsp), %rsi
    mov $6, %edx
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
    mov $1, %eax
    mov $1, %edi
    syscall
    cmp %rdx, %rax
    jne failed
    ret
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
