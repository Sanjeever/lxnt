.text
.global _start
_start:
    cmpq $2, (%rsp)
    je replaced
    mov $33, %eax
    mov $1, %edi
    mov $42, %esi
    syscall
    cmp $42, %rax
    jne failed
    mov $72, %eax
    mov $42, %edi
    mov $2, %esi
    mov $1, %edx
    syscall
    test %rax, %rax
    jne failed
    mov $59, %eax
    lea missing(%rip), %rdi
    lea args(%rip), %rsi
    lea env(%rip), %rdx
    syscall
    cmp $-2, %rax
    jne failed
    call check_fd
    cmp $1, %rax
    jne failed
    mov $59, %eax
    lea path(%rip), %rdi
    lea args(%rip), %rsi
    lea env(%rip), %rdx
    syscall
    jmp failed
replaced:
    mov 8(%rsp), %rax
    cmpl $0x0077656e, (%rax)
    jne failed
    mov 16(%rsp), %rax
    cmpb $0, (%rax)
    jne failed
    cmpq $0, 24(%rsp)
    jne failed
    mov 32(%rsp), %rax
    cmpl $0x00313d58, (%rax)
    jne failed
    cmpq $0, 40(%rsp)
    jne failed
    call check_fd
    cmp $-9, %rax
    jne failed
    mov $72, %eax
    mov $1, %edi
    mov $1, %esi
    syscall
    test %rax, %rax
    jne failed
    mov $26, %edi
    jmp finish
check_fd:
    mov $72, %eax
    mov $42, %edi
    mov $1, %esi
    syscall
    ret
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .rodata
path: .asciz "./exec"
missing: .asciz "./missing"
name: .asciz "new"
empty: .asciz ""
value: .asciz "X=1"
args: .quad name, empty, 0
env: .quad value, 0
.section .note.GNU-stack,"",@progbits
