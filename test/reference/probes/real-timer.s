.data
.balign 8
mask: .quad 8192
empty: .quad 0
action: .quad handler, 0x04000000, restorer, 0
timer: .quad 0, 0, 0, 10000
delay: .quad 0, 2000000
invalid: .quad 0, 1000000000
.bss
previous: .skip 32
seen: .skip 4
.text
.global _start
_start:
    mov $230, %eax
    xor %edi, %edi
    xor %esi, %esi
    lea invalid(%rip), %rdx
    xor %r10d, %r10d
    syscall
    cmp $-22, %rax
    jne fail
    mov $230, %eax
    lea delay(%rip), %rdx
    syscall
    test %rax, %rax
    jne fail
    mov $14, %eax
    xor %edi, %edi
    lea mask(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $13, %eax
    mov $14, %edi
    lea action(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    mov $38, %eax
    xor %edi, %edi
    lea timer(%rip), %rsi
    lea previous(%rip), %rdx
    syscall
    test %rax, %rax
    jne fail
    cmpq $0, previous+16(%rip)
    jne fail
    cmpq $0, previous+24(%rip)
    jne fail
    mov $130, %eax
    lea empty(%rip), %rdi
    mov $8, %esi
    syscall
    cmp $-4, %rax
    jne fail
    cmpl $14, seen(%rip)
    jne fail
    xor %edi, %edi
    jmp finish
handler:
    mov %edi, seen(%rip)
    ret
restorer:
    mov $15, %eax
    syscall
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
