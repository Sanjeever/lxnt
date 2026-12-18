.section .rodata
path:
    .asciz "."
.text
.global _start
_start:
    sub $4096, %rsp
    mov $79, %eax
    mov %rsp, %rdi
    mov $1, %esi
    syscall
    cmp $-34, %rax
    jne failed
    mov $79, %eax
    mov $4096, %esi
    syscall
    cmp $2, %rax
    jl failed
    cmp $4096, %rax
    ja failed
    cmpb $47, (%rsp)
    jne failed
    cmpb $0, -1(%rsp,%rax)
    jne failed
    add $4096, %rsp
    sub $64, %rsp
    mov $2, %eax
    lea path(%rip), %rdi
    mov $0x90000, %esi
    syscall
    test %rax, %rax
    js failed
    mov %eax, %edi
    mov $72, %eax
    mov $3, %esi
    syscall
    cmp $0x18000, %rax
    jne failed
    mov $72, %eax
    mov $1, %esi
    syscall
    cmp $1, %rax
    jne failed
    mov $72, %eax
    mov $2, %esi
    xor %edx, %edx
    syscall
    test %rax, %rax
    jne failed
    mov %rsp, %rsi
    mov $48, %edx
    mov $217, %eax
    syscall
    cmp $48, %rax
    jne failed
    bsf %rax, %r8
    je failed
    cmp $4, %r8
    jne failed
    cmpw $24, 16(%rsp)
    jne failed
    cmpw $24, 40(%rsp)
    jne failed
    cmpb $4, 18(%rsp)
    jne failed
    cmpb $4, 42(%rsp)
    jne failed
    mov $217, %eax
    syscall
    test %rax, %rax
    jne failed
    movl $1, 48(%rsp)
    mov $2, %r8d
    lock or %r8d, 48(%rsp)
    cmpl $3, 48(%rsp)
    jne failed
    mov $3, %eax
    syscall
    test %rax, %rax
    jne failed
    mov $23, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
