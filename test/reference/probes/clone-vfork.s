.bss
marker: .skip 8
status: .skip 4
.text
.global _start
_start:
    mov $9, %eax
    xor %edi, %edi
    mov $36864, %esi
    mov $3, %edx
    mov $0x20022, %r10d
    mov $-1, %r8d
    xor %r9d, %r9d
    syscall
    test %rax, %rax
    js fail
    lea 36848(%rax), %rsi
    mov %rsp, %rbx
    mov $56, %eax
    mov $0x4111, %edi
    xor %edx, %edx
    xor %r10d, %r10d
    xor %r8d, %r8d
    syscall
    test %rax, %rax
    js fail
    jz child
    cmp %rsp, %rbx
    jne fail
    cmp marker(%rip), %rsi
    jne fail
    mov %eax, %edi
    lea status(%rip), %rsi
    mov $61, %eax
    syscall
    cmp %edi, %eax
    jne fail
    cmpl $0x2500, status(%rip)
    jne fail
    xor %edi, %edi
    jmp finish
child:
    mov %rsp, marker(%rip)
    mov $37, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
