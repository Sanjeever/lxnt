.text
.global _start
_start:
    movabs $0x123456789abcdef0, %rdx
    mov %rdx, %rax
    mov %rdx, %r15
    cmp %rdx, %rax
    rdsspq %rax
    jne fail
    cmp %rdx, %rax
    jne fail
    rdsspd %r15d
    jne fail
    cmp %rdx, %r15
    jne fail
    xor %edi, %edi
    jmp done
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
