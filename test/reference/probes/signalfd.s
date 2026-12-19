.data
mask: .quad 512
watch: .long 1
       .quad 123
.bss
event: .skip 12
info: .skip 128
.text
.global _start
_start:
    mov $14, %eax
    xor %edi, %edi
    lea mask(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $289, %eax
    mov $-1, %edi
    mov $8, %edx
    mov $0x80800, %r10d
    syscall
    test %rax, %rax
    js fail
    mov %eax, %r12d
    mov $291, %eax
    xor %edi, %edi
    syscall
    mov %eax, %r13d
    mov %eax, %edi
    mov $233, %eax
    mov $1, %esi
    mov %r12d, %edx
    lea watch(%rip), %r10
    syscall
    test %rax, %rax
    jne fail
    mov $39, %eax
    syscall
    mov %eax, %edi
    mov %eax, %ebx
    mov $10, %esi
    mov $62, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $232, %eax
    mov %r13d, %edi
    lea event(%rip), %rsi
    mov $1, %edx
    xor %r10d, %r10d
    syscall
    cmp $1, %rax
    jne fail
    cmpq $123, 4(%rsi)
    jne fail
    xor %eax, %eax
    mov %r12d, %edi
    lea info(%rip), %rsi
    mov $128, %edx
    syscall
    cmp $128, %rax
    jne fail
    cmpl $10, (%rsi)
    jne fail
    cmp %ebx, 12(%rsi)
    jne fail
    xor %eax, %eax
    syscall
    cmp $-11, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
