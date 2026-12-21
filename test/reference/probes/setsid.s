.bss
status: .skip 4
.text
.global _start
_start:
    mov $57, %eax
    syscall
    test %rax, %rax
    js fail
    jz child
    mov %eax, %ebx
    mov %eax, %edi
    lea status(%rip), %rsi
    xor %edx, %edx
    xor %r10d, %r10d
    mov $61, %eax
    syscall
    cmp %ebx, %eax
    jne fail
    cmpl $0, status(%rip)
    jne fail
    jmp success
child:
    mov $39, %eax
    syscall
    mov %eax, %ebx
    mov $112, %eax
    syscall
    cmp %ebx, %eax
    jne fail
    mov $112, %eax
    syscall
    cmp $-1, %rax
    jne fail
success:
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
