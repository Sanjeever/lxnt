.section .rodata
file: .asciz "sample.bin"
.text
.global _start
_start:
    mov $2, %eax
    lea file(%rip), %rdi
    xor %esi, %esi
    syscall
    test %rax, %rax
    js fail
    mov %eax, %edi
    mov $32, %eax
    syscall
    test %rax, %rax
    js fail
    mov %eax, %ebx
    mov $8, %eax
    mov $-2, %rsi
    mov $2, %edx
    syscall
    cmp $6, %rax
    jne fail
    mov %ebx, %edi
    mov $8, %eax
    mov $-6, %rsi
    mov $1, %edx
    syscall
    test %rax, %rax
    jne fail
    mov $8, %eax
    movabs $0x100000001, %rsi
    xor %edx, %edx
    syscall
    cmp %rsi, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
