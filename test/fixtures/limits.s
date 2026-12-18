.text
.global _start
_start:
    sub $48, %rsp
    mov $228, %eax
    mov $1, %edi
    mov %rsp, %rsi
    syscall
    test %rax, %rax
    jne failed
    cmpq $1000000000, 8(%rsp)
    jae failed
    mov $228, %eax
    lea 16(%rsp), %rsi
    syscall
    test %rax, %rax
    jne failed
    cmpq $1000000000, 24(%rsp)
    jae failed
    mov 16(%rsp), %rax
    cmp (%rsp), %rax
    jb failed
    ja limits
    mov 24(%rsp), %rax
    cmp 8(%rsp), %rax
    jb failed
limits:
    mov $97, %eax
    mov $7, %edi
    mov %rsp, %rsi
    syscall
    test %rax, %rax
    jne failed
    cmpq $1024, (%rsp)
    jne failed
    cmpq $1024, 8(%rsp)
    jne failed
    movq $3, 16(%rsp)
    movq $1024, 24(%rsp)
    mov $302, %eax
    xor %edi, %edi
    mov $7, %esi
    lea 16(%rsp), %rdx
    lea 32(%rsp), %r10
    syscall
    test %rax, %rax
    jne failed
    cmpq $1024, 32(%rsp)
    jne failed
    mov $32, %eax
    mov $1, %edi
    syscall
    cmp $-24, %rax
    jne failed
    mov $160, %eax
    mov $7, %edi
    mov %rsp, %rsi
    syscall
    test %rax, %rax
    jne failed
    movq $1025, 8(%rsp)
    mov $160, %eax
    syscall
    cmp $-1, %rax
    jne failed
    mov $29, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
