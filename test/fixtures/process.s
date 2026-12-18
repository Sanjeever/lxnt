.text
.global _start
_start:
    sub $32, %rsp
    movl $42, 8(%rsp)
    mov $39, %eax
    syscall
    mov %eax, %r12d
    mov $22, %eax
    mov %rsp, %rdi
    syscall
    test %rax, %rax
    jne failed
    mov $57, %eax
    syscall
    test %rax, %rax
    js failed
    je child
    mov %eax, %r13d
    mov 4(%rsp), %edi
    call close
    mov $61, %eax
    mov %r13d, %edi
    lea 12(%rsp), %rsi
    xor %edx, %edx
    xor %r10d, %r10d
    syscall
    cmp %r13, %rax
    jne failed
    cmpl $0x2500, 12(%rsp)
    jne failed
    cmpl $42, 8(%rsp)
    jne failed
    mov $61, %eax
    mov $-1, %edi
    mov $1, %edx
    syscall
    cmp $-10, %rax
    jne failed
    mov (%rsp), %edi
    mov %edi, 16(%rsp)
    movl $1, 20(%rsp)
    mov $7, %eax
    lea 16(%rsp), %rdi
    mov $1, %esi
    xor %edx, %edx
    syscall
    cmp $1, %rax
    jne failed
    cmpw $17, 22(%rsp)
    jne failed
    xor %eax, %eax
    mov (%rsp), %edi
    lea 24(%rsp), %rsi
    mov $8, %edx
    syscall
    cmp $4, %rax
    jne failed
    cmpl $99, 24(%rsp)
    jne failed
    xor %eax, %eax
    syscall
    test %rax, %rax
    jne failed
    mov $25, %edi
    jmp finish
child:
    mov $110, %eax
    syscall
    cmp %r12, %rax
    jne failed
    mov $39, %eax
    syscall
    cmp %r12, %rax
    je failed
    mov (%rsp), %edi
    call close
    mov $32, %eax
    mov 4(%rsp), %edi
    syscall
    test %rax, %rax
    js failed
    mov %eax, %r14d
    call close
    movl $99, 8(%rsp)
    mov $1, %eax
    mov %r14d, %edi
    lea 8(%rsp), %rsi
    mov $4, %edx
    syscall
    cmp $4, %rax
    jne failed
    mov $37, %edi
    jmp finish
close:
    mov $3, %eax
    syscall
    test %rax, %rax
    jne failed
    ret
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
