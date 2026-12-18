.text
.global _start
_start:
    cmpq $2, (%rsp)
    jne failed
    mov 16(%rsp), %r12
    cmpl $0x74617473, (%r12)
    jne failed
    cmpw $0x65, 4(%r12)
    jne failed
    mov 32(%rsp), %r13
    cmpl $0x4b4f3d58, (%r13)
    jne failed
    cmpb $0, 4(%r13)
    jne failed
    cmpq $0, 40(%rsp)
    jne failed
    mov $2, %eax
    mov %r12, %rdi
    xor %esi, %esi
    syscall
    cmp $-2, %rax
    jne failed
    mov $2, %eax
    mov %r12, %rdi
    mov $65, %esi
    mov $0600, %edx
    syscall
    test %rax, %rax
    js failed
    mov %eax, %edi
    mov $1, %eax
    lea 2(%r13), %rsi
    mov $2, %edx
    syscall
    cmp $2, %rax
    jne failed
    mov $3, %eax
    syscall
    test %rax, %rax
    jne failed
    mov $2, %eax
    mov %r12, %rdi
    xor %esi, %esi
    syscall
    test %rax, %rax
    js failed
    mov %eax, %esi
    mov $40, %eax
    mov $1, %edi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    cmp $2, %rax
    jne failed
    mov $28, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
