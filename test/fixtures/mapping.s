.text
.global _start
_start:
    mov $9, %eax
    xor %edi, %edi
    mov $1, %esi
    cmp $2, %esi
    adc $0, %esi
    movsbl %sil, %esi
    mov $1, %ecx
    cmp %ecx, %esi
    cmovbe %ecx, %esi
    seta %cl
    test %cl, %cl
    je failed
    shl $12, %esi
    mov $3, %edx
    mov $0x22, %r10d
    push $-1
    pop %r8
    cmp $-1, %r8
    jne failed
    xor %r9d, %r9d
    syscall
    test %rax, %rax
    js failed
    mov %rax, %r12
    cmpq $0, (%rax)
    jne failed
    movq $43, 4096(%r12)
    decq 4096(%r12)
    mov %rsi, %rax
    xor %edx, %edx
    mov $4096, %r15d
    div %r15
    cmp $2, %rax
    jne failed
    test %rdx, %rdx
    jne failed
    movw %ax, 4098(%r12)
    andw $0, 4098(%r12)
    mov $10, %eax
    lea 4096(%r12), %rdi
    mov $1, %esi
    mov $1, %edx
    syscall
    test %rax, %rax
    jne failed
    mov $228, %eax
    xor %edi, %edi
    lea 4096(%r12), %rsi
    syscall
    cmp $-14, %rax
    jne failed
    cmpq $42, 4096(%r12)
    jne failed
    mov $10, %eax
    lea 4097(%r12), %rdi
    xor %esi, %esi
    xor %edx, %edx
    syscall
    cmp $-22, %rax
    jne failed
    mov $10, %eax
    lea 4096(%r12), %rdi
    mov $4096, %esi
    mov $3, %edx
    syscall
    test %rax, %rax
    jne failed
    movq $42, 4096(%r12)
    mov $9, %eax
    mov %r12, %rdi
    mov $4096, %esi
    xor %edx, %edx
    mov $0x32, %r10d
    syscall
    cmp %r12, %rax
    jne failed
    call check_fault
    cmpq $42, 4096(%r12)
    jne failed
    mov 4096(%r12), %eax
    mov $33, %ecx
    bt %ecx, %eax
    jae failed
    bt $0, %rax
    jb failed
    mov $11, %eax
    mov %r12, %rdi
    mov $8192, %esi
    syscall
    test %rax, %rax
    jne failed
    add $4096, %r12
    call check_fault
    mov $10, %eax
    mov %r12, %rdi
    mov $4096, %esi
    mov $1, %edx
    syscall
    cmp $-12, %rax
    jne failed
    mov $22, %edi
    jmp finish
check_fault:
    mov $1, %eax
    mov $1, %edi
    mov %r12, %rsi
    mov $1, %edx
    syscall
    cmp $-14, %rax
    jne failed
    ret
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
