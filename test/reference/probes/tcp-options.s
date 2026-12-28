.data
value: .long 1
length: .long 4
.text
.global _start
_start:
    mov $41, %eax
    mov $2, %edi
    mov $0x80801, %esi
    mov $6, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %edi
    # 在 connect 之前启用 TCP_NODELAY 和 SO_KEEPALIVE，再读回状态。
    mov $6, %esi
    mov $1, %edx
    call enable
    mov $1, %esi
    mov $9, %edx
    call enable
    xor %edi, %edi
    jmp finish
enable:
    mov $54, %eax
    lea value(%rip), %r10
    mov $4, %r8d
    syscall
    test %rax, %rax
    jne fail
    movl $0, value(%rip)
    mov $55, %eax
    lea length(%rip), %r8
    syscall
    test %rax, %rax
    jne fail
    cmpl $1, value(%rip)
    jne fail
    cmpl $4, length(%rip)
    jne fail
    ret
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
