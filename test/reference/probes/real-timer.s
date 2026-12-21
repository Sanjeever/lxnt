.data
.balign 8
mask: .quad 8192
empty: .quad 0
action: .quad handler, 0x04000000, restorer, 0
timer: .quad 0, 0, 0, 10000
delay: .quad 0, 2000000
invalid: .quad 0, 1000000000
event:
    .quad 0x1234567887654321
    .long 35, 4
tid: .long 0
    .zero 44
threadmask: .quad 0x400000000
thread_action: .quad thread_handler, 0x04000004, restorer, 0
duration: .quad 0, 0, 0, 10000000
.bss
previous: .skip 32
seen: .skip 4
timer_id: .skip 4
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
    mov $186, %eax
    syscall
    mov %eax, tid(%rip)
    mov $14, %eax
    xor %edi, %edi
    lea threadmask(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $13, %eax
    mov $35, %edi
    lea thread_action(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    mov $222, %eax
    mov $7, %edi
    lea event(%rip), %rsi
    lea timer_id(%rip), %rdx
    syscall
    test %rax, %rax
    jne fail
    mov $223, %eax
    mov timer_id(%rip), %edi
    xor %esi, %esi
    lea duration(%rip), %rdx
    xor %r10d, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $130, %eax
    lea empty(%rip), %rdi
    mov $8, %esi
    syscall
    cmp $-4, %rax
    jne fail
    cmpl $35, seen(%rip)
    jne fail
    mov $226, %eax
    mov timer_id(%rip), %edi
    syscall
    test %rax, %rax
    jne fail
    xor %edi, %edi
    jmp finish
thread_handler:
    cmpl $-2, 8(%rsi)
    jne fail
    mov timer_id(%rip), %eax
    cmp %eax, 16(%rsi)
    jne fail
    mov event(%rip), %rax
    cmp %rax, 24(%rsi)
    jne fail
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
