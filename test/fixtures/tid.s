.text
.global _start
_start:
    mov $39, %eax
    syscall
    test %rax, %rax
    jle failed
    mov %rax, %r12
    mov $110, %eax
    syscall
    test %rax, %rax
    js failed
    cmp %r12, %rax
    je failed
    mov %rax, %r13
    mov $110, %eax
    syscall
    cmp %r13, %rax
    jne failed
    mov $186, %eax
    syscall
    cmp %r12, %rax
    jne failed
    sub $8, %rsp
    movl $123, (%rsp)
    mov %rsp, %rdi
    call register_tid
    mov (%rsp), %eax
    cmp $123, %eax
    jne failed
    cmp $124, %eax
    sbb %ecx, %ecx
    lock cmpxchg %ecx, (%rsp)
    jne failed
    lock cmpxchg %ecx, (%rsp)
    je failed
    cmp $-1, %eax
    jne failed
    cmp $0, %eax
    jge failed
    mov $-1, %rdi
    call register_tid
    xor %edi, %edi
    call register_tid
    mov $17, %edi
    jmp finish
register_tid:
    mov $218, %eax
    syscall
    cmp %r12, %rax
    jne failed
    ret
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
