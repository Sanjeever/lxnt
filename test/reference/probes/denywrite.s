.section .rodata
path: .asciz "sample.bin"
.text
.global _start
_start:
    mov $2, %eax
    lea path(%rip), %rdi
    xor %esi, %esi
    syscall
    test %rax, %rax
    js fail
    mov %rax, %r8
    mov $9, %eax
    xor %edi, %edi
    mov $4096, %esi
    mov $3, %edx
    mov $0x802, %r10d
    xor %r9d, %r9d
    syscall
    test %rax, %rax
    js fail
    cmpl $0x544e584c, (%rax)
    jne fail
    movl $0, (%rax)
    mov %rax, %rdi
    mov $9, %eax
    mov $1, %edx
    mov $0x812, %r10d
    syscall
    cmp %rdi, %rax
    jne fail
    cmpl $0x544e584c, (%rax)
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
