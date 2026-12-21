.section .rodata
addr:
    .short 1
path:
    .asciz "local.sock"
    .zero 97
.data
length: .long 110
peer: .zero 110
.text
.global _start
_start:
    mov $41, %eax
    mov $1, %edi
    mov $1, %esi
    xor %edx, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %ebx
    mov %eax, %edi
    lea addr(%rip), %rsi
    mov $110, %edx
    mov $49, %eax
    syscall
    test %rax, %rax
    jne fail
    lea path(%rip), %rdi
    mov $0777, %esi
    mov $90, %eax
    syscall
    test %rax, %rax
    jne fail
    mov %ebx, %edi
    mov $16, %esi
    mov $50, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $41, %eax
    mov $1, %edi
    mov $0x80801, %esi
    xor %edx, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %r12d
    mov %eax, %edi
    lea addr(%rip), %rsi
    mov $13, %edx
    mov $42, %eax
    syscall
    test %rax, %rax
    jne fail
    mov %ebx, %edi
    lea peer(%rip), %rsi
    lea length(%rip), %rdx
    mov $43, %eax
    syscall
    test %rax, %rax
    js fail
    mov %eax, %r13d
    cmpl $2, length(%rip)
    jne fail
    cmpw $1, peer(%rip)
    jne fail
    lea path(%rip), %rdi
    mov $87, %eax
    syscall
    test %rax, %rax
    jne fail
    mov %r12d, %edi
    lea path(%rip), %rsi
    mov $5, %edx
    mov $1, %eax
    syscall
    cmp $5, %rax
    jne fail
    mov %r13d, %edi
    lea peer(%rip), %rsi
    xor %eax, %eax
    syscall
    cmp $5, %rax
    jne fail
    cmpl $0x61636f6c, peer(%rip)
    jne fail
    cmpb $108, peer+4(%rip)
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
