.text
.global _start
_start:
    sub $48, %rsp
    mov $291, %eax
    mov $0x80000, %edi
    syscall
    test %rax, %rax
    js failed
    mov %eax, %r12d
    mov $72, %eax
    mov %r12d, %edi
    mov $1, %esi
    syscall
    cmp $1, %rax
    jne failed
    mov $293, %eax
    mov %rsp, %rdi
    mov $0x80800, %esi
    syscall
    test %rax, %rax
    jne failed
    mov $72, %eax
    mov 4(%rsp), %edi
    mov $1, %esi
    syscall
    cmp $1, %rax
    jne failed
    mov $72, %eax
    mov $3, %esi
    syscall
    cmp $0x801, %rax
    jne failed
    xor %eax, %eax
    mov (%rsp), %edi
    lea 8(%rsp), %rsi
    mov $1, %edx
    syscall
    cmp $-11, %rax
    jne failed
    mov $72, %eax
    mov $4, %esi
    mov $0x8000, %edx
    syscall
    test %rax, %rax
    jne failed
    mov $72, %eax
    mov $3, %esi
    syscall
    test %rax, %rax
    jne failed
    movl $1, 8(%rsp)
    movabs $0x1234567887654321, %r13
    mov %r13, 12(%rsp)
    mov $233, %eax
    mov %r12d, %edi
    mov $1, %esi
    mov (%rsp), %edx
    lea 8(%rsp), %r10
    syscall
    test %rax, %rax
    jne failed
    mov $233, %eax
    syscall
    cmp $-17, %rax
    jne failed
    call poll
    test %rax, %rax
    jne failed
    mov $1, %eax
    mov 4(%rsp), %edi
    lea 8(%rsp), %rsi
    mov $1, %edx
    syscall
    cmp $1, %rax
    jne failed
    call poll
    cmp $1, %rax
    jne failed
    cmpl $1, 24(%rsp)
    jne failed
    cmp %r13, 28(%rsp)
    jne failed
    mov $3, %eax
    mov 4(%rsp), %edi
    syscall
    test %rax, %rax
    jne failed
    call poll
    cmp $1, %rax
    jne failed
    cmpl $17, 24(%rsp)
    jne failed
    mov $233, %eax
    mov %r12d, %edi
    mov $2, %esi
    mov (%rsp), %edx
    xor %r10d, %r10d
    syscall
    test %rax, %rax
    jne failed
    call poll
    test %rax, %rax
    jne failed
    mov $30, %edi
    jmp finish
poll:
    mov $232, %eax
    mov %r12d, %edi
    lea 32(%rsp), %rsi
    mov $1, %edx
    xor %r10d, %r10d
    syscall
    ret
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
