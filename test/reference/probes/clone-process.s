.data
tid: .long -1
status: .long 0
.text
.global _start
_start:
    mov $56, %eax
    mov $0x1200011, %edi
    xor %esi, %esi
    xor %edx, %edx
    lea tid(%rip), %r10
    xor %r8d, %r8d
    syscall
    test %rax, %rax
    js fail
    jz child
    mov %eax, %edi
    lea status(%rip), %rsi
    xor %edx, %edx
    xor %r10d, %r10d
    mov $61, %eax
    syscall
    cmp %edi, %eax
    jne fail
    cmpl $-1, tid(%rip)
    jne fail
    cmpl $0x2500, status(%rip)
    jne fail
    xor %edi, %edi
    jmp finish
child:
    mov $186, %eax
    syscall
    cmp %eax, tid(%rip)
    jne fail
    mov $37, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
