.text
.global _start
_start:
    xor %edi, %edi
    mov $12, %eax
    syscall
    mov %rax, %r12
    lea 8192(%r12), %rdi
    call resize
    movq $123, 4096(%r12)
    mov %r12, %rdi
    call resize
    lea 8192(%r12), %rdi
    call resize
    cmpq $0, 4096(%r12)
    jne failed
    mov $-1, %rdi
    mov $12, %eax
    syscall
    lea 8192(%r12), %rdx
    cmp %rdx, %rax
    jne failed
    mov $21, %edi
    jmp finish
resize:
    mov $12, %eax
    syscall
    cmp %rdi, %rax
    jne failed
    ret
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
