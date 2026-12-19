.data
marker: .long 0
status: .long 0

.text
.global _start
_start:
    mov $58, %eax
    syscall
    test %rax, %rax
    js fail
    jz child
    cmpl $123, marker(%rip)
    jne fail
    mov %eax, %edi
    lea status(%rip), %rsi
    xor %edx, %edx
    xor %r10d, %r10d
    mov $61, %eax
    syscall
    cmp %edi, %eax
    jne fail
    cmpl $0x2500, status(%rip)
    jne fail
    xor %edi, %edi
    jmp finish
child:
    movl $123, marker(%rip)
    mov $37, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
