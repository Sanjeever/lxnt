.section .rodata
addr:
    .short 1
path:
    .asciz "local.sock"
    .zero 97
.data
length: .long 110
peer: .zero 110
pair: .zero 8
status: .long -1
.text
.global _start
_start:
    mov $41, %eax
    mov $1, %edi
    mov $1, %esi
    xor %edx, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %ebx
    mov %eax, %edi
    lea addr(%rip), %rsi
    mov $110, %edx
    mov $49, %eax
    syscall
    test %rax, %rax
    jne fail
    lea path(%rip), %rdi
    mov $0777, %esi
    mov $90, %eax
    syscall
    test %rax, %rax
    jne fail
    mov %ebx, %edi
    mov $16, %esi
    mov $50, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $41, %eax
    mov $1, %edi
    mov $0x80801, %esi
    xor %edx, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %r12d
    mov %eax, %edi
    lea addr(%rip), %rsi
    mov $13, %edx
    mov $42, %eax
    syscall
    test %rax, %rax
    jne fail
    call socket_error
    test %eax, %eax
    jne fail
    movl $110, length(%rip)
    mov %ebx, %edi
    lea peer(%rip), %rsi
    lea length(%rip), %rdx
    mov $43, %eax
    syscall
    test %rax, %rax
    js fail
    mov %eax, %r13d
    cmpl $2, length(%rip)
    jne fail
    cmpw $1, peer(%rip)
    jne fail
    lea path(%rip), %rdi
    mov $87, %eax
    syscall
    test %rax, %rax
    jne fail
    mov %r12d, %edi
    lea path(%rip), %rsi
    mov $5, %edx
    mov $0x4000, %r10d
    xor %r8d, %r8d
    xor %r9d, %r9d
    mov $44, %eax
    syscall
    cmp $5, %rax
    jne fail
    mov %r13d, %edi
    lea peer(%rip), %rsi
    xor %eax, %eax
    syscall
    cmp $5, %rax
    jne fail
    cmpl $0x61636f6c, peer(%rip)
    jne fail
    cmpb $108, peer+4(%rip)
    jne fail
    # 对端关闭时留下未读数据，两个查询应依次得到 ECONNRESET 和 0。
    mov %r12d, %edi
    lea path(%rip), %rsi
    mov $1, %edx
    mov $1, %eax
    syscall
    cmp $1, %rax
    jne fail
    mov %r13d, %edi
    mov $3, %eax
    syscall
    test %rax, %rax
    jne fail
    call socket_error
    cmp $104, %eax
    jne fail
    call socket_error
    test %eax, %eax
    jne fail
    mov %r12d, %edi
    lea path(%rip), %rsi
    mov $1, %edx
    mov $0x4000, %r10d
    xor %r8d, %r8d
    mov $44, %eax
    syscall
    cmp $-32, %rax
    jne fail
    # 子进程先等待套接字输入，父进程发送一字节后关闭对端。
    mov $53, %eax
    mov $1, %edi
    mov $1, %esi
    xor %edx, %edx
    lea pair(%rip), %r10
    syscall
    test %rax, %rax
    jne fail
    mov $45, %eax
    mov pair(%rip), %edi
    lea peer(%rip), %rsi
    mov $1, %edx
    mov $0x40, %r10d
    xor %r8d, %r8d
    xor %r9d, %r9d
    syscall
    cmp $-11, %rax
    jne fail
    mov $57, %eax
    syscall
    test %rax, %rax
    js fail
    jz receive
    mov %eax, %ebx
    mov pair+4(%rip), %edi
    mov $44, %eax
    lea path(%rip), %rsi
    mov $1, %edx
    mov $0x40, %r10d
    xor %r8d, %r8d
    xor %r9d, %r9d
    syscall
    cmp $1, %rax
    jne fail
    # MSG_DONTWAIT 不得改变共享的 O_NONBLOCK。
    mov $72, %eax
    mov $3, %esi
    syscall
    test $0x800, %eax
    jne fail
    mov $3, %eax
    syscall
    test %rax, %rax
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
    jmp success
receive:
    mov $3, %eax
    mov pair+4(%rip), %edi
    syscall
    test %rax, %rax
    jne fail
    mov $45, %eax
    mov pair(%rip), %edi
    lea peer(%rip), %rsi
    mov $1, %edx
    xor %r10d, %r10d
    xor %r8d, %r8d
    xor %r9d, %r9d
    syscall
    cmp $1, %rax
    jne fail
    cmpb $108, peer(%rip)
    jne fail
    xor %eax, %eax
    syscall
    test %rax, %rax
    jne fail
success:
    xor %edi, %edi
    jmp finish
socket_error:
    movl $4, length(%rip)
    mov %r12d, %edi
    mov $1, %esi
    mov $4, %edx
    lea peer(%rip), %r10
    lea length(%rip), %r8
    mov $55, %eax
    syscall
    test %rax, %rax
    jne fail
    cmpl $4, length(%rip)
    jne fail
    mov peer(%rip), %eax
    ret
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
