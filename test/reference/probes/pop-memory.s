.text
.global _start
_start:
    mov %rsp, %rdi
    movabs $0xfedcba9876543210, %rax
    pushq $0
    push %rax
    cmp %rax, %rax
    popq (%rsp)
    jne fail
    cmp %rax, (%rsp)
    jne fail
    popq result(%rip)
    cmp %rax, result(%rip)
    jne fail
    cmp %rdi, %rsp
    jne fail

    pushq $0
    push %rax
    popq -4(%rsp)
    cmp %rax, -4(%rsp)
    jne fail
    add $8, %rsp
    cmp %rdi, %rsp
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.bss
result: .skip 8
.section .note.GNU-stack,"",@progbits
