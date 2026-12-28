.data
.balign 8
interrupt: .quad outer, 0x14000004, restorer, 0
child: .quad inner, 0x14000005, restorer, 0
mask: .quad 0x400000
.bss
stage: .skip 8
.text
.global _start
_start:
    mov $14, %eax
    mov $2, %edi
    lea mask(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $13, %eax
    mov $2, %edi
    lea interrupt(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    mov $13, %eax
    mov $17, %edi
    lea child(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    mov $39, %eax
    syscall
    mov %eax, %ebx
    mov %rsp, %r12
    mov %ebx, %edi
    mov $2, %esi
    mov $62, %eax
    syscall
    test %rax, %rax
    jne fail
    cmp %r12, %rsp
    jne fail
    cmpq $3, stage(%rip)
    jne fail
    mov $14, %eax
    xor %edi, %edi
    xor %esi, %esi
    lea mask(%rip), %rdx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    cmpq $0x400000, mask(%rip)
    jne fail
    xor %edi, %edi
    jmp finish
outer:
    cmp $2, %edi
    jne fail
    cmpq $0x400000, 296(%rdx)
    jne fail
    movq $1, stage(%rip)
    movq $0x55, -128(%rsp)
    mov %rsp, %r13
    mov %ebx, %edi
    mov $17, %esi
    mov $62, %eax
    syscall
    test %rax, %rax
    jne fail
    cmp %r13, %rsp
    jne fail
    cmpq $0x55, -128(%rsp)
    jne fail
    cmpq $2, stage(%rip)
    jne fail
    movq $3, stage(%rip)
    ret
inner:
    cmp $17, %edi
    jne fail
    cmpq $0x400002, 296(%rdx)
    jne fail
    cmp %r13, 160(%rdx)
    jne fail
    cmpq $1, stage(%rip)
    jne fail
    movq $2, stage(%rip)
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
