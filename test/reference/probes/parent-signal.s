.data
.balign 8
action: .quad handler, 0x04000004, restorer, 0
mask: .quad 0x20000000
empty: .quad 0
signal: .long -1
msg: .byte 42
.bss
ready: .skip 8
result: .skip 8
buf: .skip 1
.text
.global _start
_start:
    mov $22, %eax
    lea ready(%rip), %rdi
    syscall
    test %rax, %rax
    jne fail
    mov $22, %eax
    lea result(%rip), %rdi
    syscall
    test %rax, %rax
    jne fail
    mov $57, %eax
    syscall
    test %rax, %rax
    js fail
    jz parent
    mov result(%rip), %edi
    jmp receive
parent:
    mov $39, %eax
    syscall
    mov %eax, %ebx
    mov $157, %eax
    mov $1, %edi
    mov $10, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $57, %eax
    syscall
    test %rax, %rax
    js fail
    jz child
    # 子进程安装处理器并设置通知后，父进程才能退出。
    mov ready(%rip), %edi
receive:
    xor %eax, %eax
    lea buf(%rip), %rsi
    mov $1, %edx
    syscall
    cmp $1, %rax
    jne fail
    cmpb $42, buf(%rip)
    jne fail
    jmp success
child:
    mov $157, %eax
    mov $2, %edi
    lea signal(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    cmpl $0, signal(%rip)
    jne fail
    mov $13, %eax
    mov $30, %edi
    lea action(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $14, %eax
    xor %edi, %edi
    lea mask(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    mov $157, %eax
    mov $1, %edi
    mov $30, %esi
    syscall
    test %rax, %rax
    jne fail
    mov ready+4(%rip), %edi
    call send
    mov $130, %eax
    lea empty(%rip), %rdi
    mov $8, %esi
    syscall
    jmp fail
handler:
    cmp $30, %edi
    jne fail
    cmp %ebx, 16(%rsi)
    jne fail
    mov result+4(%rip), %edi
    call send
success:
    xor %edi, %edi
    jmp finish
send:
    mov $1, %eax
    lea msg(%rip), %rsi
    mov $1, %edx
    syscall
    cmp $1, %rax
    jne fail
    ret
restorer:
    mov $15, %eax
    syscall
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
