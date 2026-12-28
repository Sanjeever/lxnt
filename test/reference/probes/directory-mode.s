.section .rodata
path: .asciz "work"
config: .asciz "work/config"
.bss
info: .skip 144
.text
.global _start
_start:
    mov $83, %eax
    lea path(%rip), %rdi
    mov $0755, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $268, %eax
    mov $-100, %edi
    lea path(%rip), %rsi
    mov $0700, %edx
    syscall
    test %rax, %rax
    jne fail
    mov $102, %eax
    syscall
    mov %eax, %edx
    mov %eax, %ebx
    mov $-1, %r10d
    xor %r8d, %r8d
    mov $260, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $262, %eax
    lea info(%rip), %rdx
    mov $0x100, %r10d
    syscall
    test %rax, %rax
    jne fail
    cmpl $040700, 24(%rdx)
    jne fail
    cmp %ebx, 28(%rdx)
    jne fail
    mov $262, %eax
    mov $0x800, %r10d
    syscall
    test %rax, %rax
    jne fail
    cmpl $040700, 24(%rdx)
    jne fail
    mov $21, %eax
    lea path(%rip), %rdi
    mov $7, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $89, %eax
    lea info(%rip), %rsi
    mov $32, %edx
    syscall
    cmp $-22, %rax
    jne fail
    mov $90, %eax
    mov $0750, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $4, %eax
    lea info(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    cmpl $040750, 24(%rsi)
    jne fail
    mov $2, %eax
    lea config(%rip), %rdi
    mov $0xc1, %esi
    mov $0644, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %edi
    mov $3, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $90, %eax
    lea config(%rip), %rdi
    mov $0600, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $4, %eax
    lea info(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    cmpl $0100600, 24(%rsi)
    jne fail
    # tar 使用 AT_SYMLINK_NOFOLLOW 恢复目录权限和归属。
    mov $-100, %edi
    lea path(%rip), %rsi
    mov %ebx, %edx
    mov $-1, %r10d
    mov $0x100, %r8d
    mov $260, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $0755, %edx
    mov $0x100, %r10d
    mov $452, %eax
    syscall
    test %rax, %rax
    jne fail
    lea info(%rip), %rdx
    mov $262, %eax
    syscall
    test %rax, %rax
    jne fail
    cmpl $040755, 24(%rdx)
    jne fail
    cmp %ebx, 28(%rdx)
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
