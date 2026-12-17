.text
.global _start
_start:
    sub $16, %rsp
    mov $40, %eax
    mov $1, %edi
    xor %esi, %esi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    cmp $-22, %rax
    jne failed
    call read_input
    cmp $8, %rax
    jne failed
    sub $32, %rsp
    mov %rsi, (%rsp)
    movq $4, 8(%rsp)
    add $4, %rsi
    mov %rsi, 16(%rsp)
    movq $4, 24(%rsp)
    mov %rsp, %rsi
    mov $1, %edi
    mov $20, %eax
    mov $2, %edx
    syscall
    add $32, %rsp
    cmp $8, %rax
    jne failed
    call read_input
    test %rax, %rax
    jne failed
    xor %edi, %edi
    jmp finish
read_input:
    xor %eax, %eax
    xor %edi, %edi
    lea 8(%rsp), %rsi
    mov $16, %edx
    syscall
    ret
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
