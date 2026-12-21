.data
.balign 8
action: .quad handler, 0x04000004, restorer, 0
.text
.global _start
_start:
    mov $13, %eax
    mov $23, %edi
    lea action(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov %rsp, %r12
    xor %r13d, %r13d
    mov $39, %eax
    syscall
    mov %eax, %edi
    mov $23, %esi
    mov $62, %eax
    syscall
resume:
    test %rax, %rax
    jne fail
    cmp %r12, %rsp
    jne fail
    cmp $1, %r13d
    jne fail
    xor %edi, %edi
    jmp finish
handler:
    mov 160(%rdx), %rax
    sub $8, %rax
    mov 168(%rdx), %rcx
    mov %rcx, (%rax)
    mov %rax, 160(%rdx)
    lea redirected(%rip), %rcx
    mov %rcx, 168(%rdx)
    ret
restorer:
    mov $15, %eax
    syscall
    jmp fail
redirected:
    inc %r13d
    ret
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
