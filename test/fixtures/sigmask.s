.text
.global _start
_start:
    sub $32, %rsp
    movq $-1, (%rsp)
    mov $8, %r10d
    mov $14, %eax
    mov $2, %edi
    mov %rsp, %rsi
    lea 8(%rsp), %rdx
    syscall
    test %rax, %rax
    jne failed
    mov $14, %eax
    mov $2, %edi
    lea 8(%rsp), %rsi
    lea 16(%rsp), %rdx
    syscall
    test %rax, %rax
    jne failed
    mov 16(%rsp), %rax
    cmp $-262401, %rax
    jne failed
    mov $14, %eax
    mov $0, %edi
    mov %rsp, %rsi
    mov $-1, %rdx
    syscall
    cmp $-14, %rax
    jne failed
    mov $14, %eax
    mov $2, %edi
    lea 8(%rsp), %rsi
    lea 24(%rsp), %rdx
    syscall
    test %rax, %rax
    jne failed
    mov 24(%rsp), %rax
    cmp 16(%rsp), %rax
    jne failed
    mov $19, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
