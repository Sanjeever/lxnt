.bss
value: .skip 16
.text
.global _start
_start:
    mov $201, %eax
    xor %edi, %edi
    syscall
    test %rax, %rax
    jle fail
    mov %rax, %rbx
    mov $96, %eax
    lea value(%rip), %rdi
    xor %esi, %esi
    syscall
    test %rax, %rax
    jne fail
    mov (%rdi), %rdx
    cmp %rbx, %rdx
    jl fail
    cmpq $1000000, 8(%rdi)
    jae fail
    mov $201, %eax
    syscall
    cmp (%rdi), %rax
    jne fail
    cmp %rdx, %rax
    jl fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
