.section .rodata
path: .asciz "/dev/fd/63"
.bss
fds: .skip 8
original: .skip 144
metadata: .skip 144
.text
.global _start
_start:
    mov $22, %eax
    lea fds(%rip), %rdi
    syscall
    test %rax, %rax
    jne fail
    mov $33, %eax
    mov fds(%rip), %edi
    mov $63, %esi
    syscall
    cmp $63, %rax
    jne fail
    mov $5, %eax
    mov fds(%rip), %edi
    lea original(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    call path_stat
    test %rax, %rax
    jne fail
    mov original(%rip), %rax
    cmp metadata(%rip), %rax
    jne fail
    mov original+8(%rip), %rax
    cmp metadata+8(%rip), %rax
    jne fail
    cmpl $010600, metadata+24(%rip)
    jne fail
    mov $3, %eax
    mov $63, %edi
    syscall
    test %rax, %rax
    jne fail
    call path_stat
    cmp $-2, %rax
    jne fail
    xor %edi, %edi
    jmp done
path_stat:
    mov $262, %eax
    mov $-100, %edi
    lea path(%rip), %rsi
    lea metadata(%rip), %rdx
    xor %r10d, %r10d
    syscall
    ret
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
