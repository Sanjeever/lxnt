.data
ignore: .quad 1, 0, 0, 0
vector: .quad ignore, 1
.bss
fds: .skip 8
.text
.global _start
_start:
    mov $13, %eax
    mov $13, %edi
    lea ignore(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $22, %eax
    lea fds(%rip), %rdi
    syscall
    test %rax, %rax
    jne fail
    mov $3, %eax
    mov fds(%rip), %edi
    syscall
    test %rax, %rax
    jne fail
    mov $1, %eax
    mov fds+4(%rip), %edi
    lea ignore(%rip), %rsi
    xor %edx, %edx
    syscall
    test %rax, %rax
    jne fail
    mov $1, %eax
    mov $1, %edx
    syscall
    cmp $-32, %rax
    jne fail
    mov $20, %eax
    lea vector(%rip), %rsi
    syscall
    cmp $-32, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
