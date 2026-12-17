.text
.global _start
_start:
    mov $1, %edi
    lea _start(%rip), %rax
    cmp %rax, %r13
    jne finish
    lea __ehdr_start+64(%rip), %rax
    cmp %rax, %r14
    jne finish
    mov $24, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
