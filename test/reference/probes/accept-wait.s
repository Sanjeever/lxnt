.data
addr:
    .short 2, 0
    .byte 127, 0, 0, 1
    .quad 0
length: .long 16
status: .long -1
.text
.global _start
_start:
    call socket
    mov %eax, %ebx
    mov %eax, %edi
    lea addr(%rip), %rsi
    mov $16, %edx
    mov $49, %eax
    syscall
    test %rax, %rax
    jne fail
    lea length(%rip), %rdx
    mov $51, %eax
    syscall
    test %rax, %rax
    jne fail
    cmpw $0, addr+2(%rip)
    je fail
    mov $1, %esi
    mov $50, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $57, %eax
    syscall
    test %rax, %rax
    js fail
    jz child
    mov %eax, %r12d
    call socket
    mov %eax, %edi
    lea addr(%rip), %rsi
    mov $16, %edx
    mov $42, %eax
    syscall
    test %rax, %rax
    jne fail
    mov %r12d, %edi
    lea status(%rip), %rsi
    xor %edx, %edx
    xor %r10d, %r10d
    mov $61, %eax
    syscall
    cmp %r12d, %eax
    jne fail
    cmpl $0, status(%rip)
    jne fail
    jmp success
child:
    # 父进程发起连接前，子进程在继承的监听器上等待。
    mov %ebx, %edi
    xor %esi, %esi
    xor %edx, %edx
    mov $0x80800, %r10d
    mov $288, %eax
    syscall
    test %rax, %rax
    js fail
    mov %eax, %edi
    mov $1, %esi
    mov $72, %eax
    syscall
    cmp $1, %rax
    jne fail
    mov $3, %esi
    mov $72, %eax
    syscall
    cmp $0x802, %rax
    jne fail
success:
    xor %edi, %edi
    jmp finish
socket:
    mov $2, %edi
    mov $1, %esi
    xor %edx, %edx
    mov $41, %eax
    syscall
    test %rax, %rax
    js fail
    ret
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
