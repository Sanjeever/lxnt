.data
.balign 8
timeout: .quad 0, 2000000
entry: .long -1
       .short 1, -1
.bss
pair: .skip 8
.text
.global _start
_start:
    mov $53, %eax
    mov $1, %edi
    mov $1, %esi
    xor %edx, %edx
    lea pair(%rip), %r10
    syscall
    test %rax, %rax
    jne fail
    mov pair(%rip), %eax
    mov %eax, entry(%rip)
    call wait
    test %rax, %rax
    jne fail
    cmpw $0, entry+6(%rip)
    jne fail
    cmpq $0, timeout(%rip)
    jne fail
    cmpq $0, timeout+8(%rip)
    jne fail
    movq $1000000000, timeout+8(%rip)
    call wait
    cmp $-22, %rax
    jne fail
    movq $0, timeout+8(%rip)
    mov $1, %eax
    mov pair+4(%rip), %edi
    lea entry(%rip), %rsi
    mov $1, %edx
    syscall
    cmp $1, %rax
    jne fail
    call wait
    cmp $1, %rax
    jne fail
    cmpw $1, entry+6(%rip)
    jne fail
    xor %edi, %edi
    jmp finish
wait:
    mov $271, %eax
    lea entry(%rip), %rdi
    mov $1, %esi
    lea timeout(%rip), %rdx
    xor %r10d, %r10d
    mov $8, %r8d
    syscall
    ret
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
