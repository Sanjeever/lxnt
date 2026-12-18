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
    cmpq $0, tail+4088(%rip)
    jne finish
    movq %r13, tail+4088(%rip)
    cmp tail+4088(%rip), %r13
    jne finish
    xor %eax, %eax
    xchg %eax, tail+4088(%rip)
    jne finish
    cmp %r13d, %eax
    jne finish
    cmpl $0, tail+4088(%rip)
    jne finish
    mov $24, %edi
finish:
    mov $60, %eax
    syscall
.bss
.balign 4096
tail:
    .skip 1
.section .note.GNU-stack,"",@progbits
