.section .rodata
payload:
    .byte 0x00, 0xff, 0x0d, 0x0a

.text
.global _start
_start:
    cmpb $0, payload(%rip)
    jne failed
    testb $0x80, payload+1(%rip)
    je failed
    mov payload(%rip), %eax
    not %eax
    .byte 0x66, 0x90
    cmp $0xf5f200ff, %eax
    jne failed
    movzbl payload+1(%rip), %edx
    cmp $255, %rdx
    jne failed
    lea _start(%rip), %rax
    mov $_start, %r8d
    cmp %r8, %rax
    jne failed
    mov %rsp, %r8
    and $-16, %r8
    cmp %rsp, %r8
    jne failed
    lea payload_size(%rip), %rax
    call *%rax
    cmp %rsp, %r8
    jne failed
    mov $1, %eax
    mov $1, %edi
    lea payload(%rip), %rsi
    syscall
    cmp $4, %rax
    jne failed
    mov $97, %edi
    lea finish(%rip), %r10
    jmp *%r10
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

payload_size:
    lea 8(%rsp), %r10
    mov (%r10), %rax
    cmp $1, %rax
    jne failed
    mov $-17, %eax
    cdq
    mov $4, %ecx
    idiv %ecx
    cmp $-1, %edx
    jne failed
    cltq
    neg %rax
    mov $7, %r9d
    xor $3, %r9d
    cmp %r9, %rax
    jne failed
    push %r9
    mov (%rsp), %rdx
    mov %r10, (%rsp)
    pop %r8
    ret

.section .note.GNU-stack,"",@progbits
