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
    mov $1, %edi
    mov $1, %eax
    mov $8, %edx
    syscall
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
