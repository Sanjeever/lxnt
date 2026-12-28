.bss
status: .skip 4
.text
.global _start
_start:
    mov $9, %eax
    xor %edi, %edi
    mov $4096, %esi
    mov $3, %edx
    mov $0x21, %r10d
    mov $-1, %r8
    xor %r9d, %r9d
    syscall
    test %rax, %rax
    js fail
    lea 8(%rax), %r12
    mov $57, %eax
    syscall
    test %rax, %rax
    js fail
    jz child
    mov %eax, %ebx
    # Linux 可能先调度父进程。必须实际唤醒一个等待者才能通过。
wake:
    mov $202, %eax
    mov %r12, %rdi
    mov $1, %esi
    mov $1, %edx
    syscall
    test %rax, %rax
    jz wake
    cmp $1, %rax
    jne fail
    mov $61, %eax
    mov %ebx, %edi
    lea status(%rip), %rsi
    xor %edx, %edx
    xor %r10d, %r10d
    syscall
    cmp %ebx, %eax
    jne fail
    cmpl $0, status(%rip)
    jne fail
    cmpl $42, (%r12)
    jne fail
    movabs $0x8000000000000001, %rax
    cmp %rax, 24(%r12)
    jne fail
    lock xorq %rax, 24(%r12)
    jne fail
    jmp success
child:
    mov $202, %eax
    mov %r12, %rdi
    mov $0x109, %esi
    xor %edx, %edx
    xor %r10d, %r10d
    mov $-1, %r9d
    syscall
    test %rax, %rax
    jne fail
    movl $42, (%r12)
    movabs $0x8000000000000001, %rax
    lock xorq %rax, 24(%r12)
    jns fail
success:
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
