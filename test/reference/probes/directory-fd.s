.section .rodata
path: .asciz "subdir"
.text
.global _start
_start:
    mov $83, %eax
    lea path(%rip), %rdi
    mov $0700, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $257, %eax
    mov $-100, %edi
    lea path(%rip), %rsi
    mov $0x30900, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %edi
    mov $72, %eax
    mov $3, %esi
    syscall
    cmp $0x38800, %rax
    jne fail
    mov $81, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $3, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $83, %eax
    lea path(%rip), %rdi
    mov $0700, %esi
    syscall
    test %rax, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
