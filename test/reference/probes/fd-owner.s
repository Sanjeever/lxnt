.section .rodata
path: .asciz "fd-owner-file"
.bss
info: .skip 144
.text
.global _start
_start:
    mov $102, %eax
    syscall
    test %eax, %eax
    jz fail
    mov %eax, %r12d
    mov $104, %eax
    syscall
    mov %eax, %r13d
    mov $2, %eax
    lea path(%rip), %rdi
    mov $0xc2, %esi
    mov $0600, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %ebx
    # 解除链接后仍通过同一描述符操作已打开的节点。
    mov $87, %eax
    lea path(%rip), %rdi
    syscall
    test %rax, %rax
    jne fail
    mov %ebx, %edi
    mov $93, %eax
    mov %r12d, %esi
    mov %r13d, %edx
    syscall
    test %rax, %rax
    jne fail
    mov $91, %eax
    mov $0644, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $5, %eax
    lea info(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    cmpl $0100644, 24(%rsi)
    jne fail
    cmp %r12d, 28(%rsi)
    jne fail
    cmp %r13d, 32(%rsi)
    jne fail
    cmpq $0, 16(%rsi)
    jne fail
    mov $3, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $91, %eax
    mov $0600, %esi
    syscall
    cmp $-9, %rax
    jne fail
    mov $93, %eax
    mov %r12d, %esi
    mov %r13d, %edx
    syscall
    cmp $-9, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
