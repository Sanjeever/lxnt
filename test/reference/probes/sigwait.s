.data
mask: .quad 0x2a00
timer: .quad 0, 0, 0, 5000
.bss
info: .skip 128
.text
.global _start
_start:
    # 同时屏蔽 SIGUSR1、SIGUSR2 和 SIGALRM。
    mov $14, %eax
    xor %edi, %edi
    lea mask(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $39, %eax
    syscall
    mov %eax, %ebx
    mov %eax, %edi
    mov $10, %esi
    mov $62, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $234, %eax
    mov %ebx, %edi
    mov %ebx, %esi
    mov $12, %edx
    syscall
    test %rax, %rax
    jne fail
    # 先消费线程队列的 SIGUSR2，再消费进程队列的 SIGUSR1。
    call receive
    cmp $12, %rax
    jne fail
    cmpl $-6, 8(%rsi)
    jne fail
    cmp %ebx, 16(%rsi)
    jne fail
    call receive
    cmp $10, %rax
    jne fail
    cmpl $0, 8(%rsi)
    jne fail
    cmp %ebx, 16(%rsi)
    jne fail
    # 没有匹配的待处理信号时，等待计时器到期。
    mov $38, %eax
    xor %edi, %edi
    lea timer(%rip), %rsi
    xor %edx, %edx
    syscall
    test %rax, %rax
    jne fail
    call receive
    cmp $14, %rax
    jne fail
    xor %edi, %edi
    jmp done
receive:
    mov $128, %eax
    lea mask(%rip), %rdi
    lea info(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    cmp %eax, (%rsi)
    jne fail
    ret
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
