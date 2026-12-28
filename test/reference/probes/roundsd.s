.section .rodata
.balign 16
seed: .quad 0, 0x123456789abcdef0
samples:
    .double -2.5, 3.5, -0.5
    .quad 0x8000000000000000, 0x8000000000000001, 0x7ff0000000000000
    .quad 0xfff0000000000042, 0x7ff8000000000043
.bss
.balign 16
result: .skip 2176
.text
.global _start
_start:
    lea samples(%rip), %rdi
    lea result(%rip), %rsi
    mov %rsi, %rdx
    mov $8, %ecx
next:
    movdqa seed(%rip), %xmm0
    .set mode, 0
    .rept 16
        .if mode & 1
            movlpd (%rdi), %xmm0
            roundsd $mode, %xmm0, %xmm0
        .else
            roundsd $mode, (%rdi), %xmm0
        .endif
        movdqa %xmm0, (%rdx)
        add $16, %rdx
        .set mode, mode+1
    .endr
    mov $-1, %rax
    cvtsd2si (%rdi), %eax
    mov %rax, (%rdx)
    movlpd (%rdi), %xmm0
    cvtsd2si %xmm0, %rax
    mov %rax, 8(%rdx)
    add $16, %rdx
    add $8, %rdi
    dec %ecx
    jne next
    mov $1, %eax
    mov $1, %edi
    mov $2176, %edx
    syscall
    cmp $2176, %rax
    setne %dil
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
