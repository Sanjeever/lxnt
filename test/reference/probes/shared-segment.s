.text
.global _start
_start:
    mov $29, %eax
    xor %edi, %edi
    mov $48, %esi
    mov $0600, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %ebx
    mov %eax, %edi
    xor %esi, %esi
    xor %edx, %edx
    mov $30, %eax
    syscall
    test %rax, %rax
    js fail
    mov %rax, %r12
    movl $123, (%r12)
    mov $30, %eax
    syscall
    test %rax, %rax
    js fail
    mov %rax, %r13
    cmp %r12, %r13
    je fail
    mov $31, %eax
    mov %ebx, %edi
    syscall
    test %rax, %rax
    jne fail
    mov $67, %eax
    mov %r12, %rdi
    syscall
    test %rax, %rax
    jne fail
    cmpl $123, (%r13)
    jne fail
    mov $67, %eax
    mov %r13, %rdi
    syscall
    test %rax, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
