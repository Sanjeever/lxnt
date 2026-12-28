.text
.global _start
_start:
    # 与 PCRE 的代码缓冲区使用相同的私有匿名映射。
    mov $9, %eax
    xor %edi, %edi
    mov $65536, %esi
    mov $7, %edx
    mov $0x22, %r10d
    mov $-1, %r8
    xor %r9d, %r9d
    syscall
    test %rax, %rax
    js fail
    mov %rax, %rbx
    lea answer(%rip), %rsi
    mov %rbx, %rdi
    mov $(end-answer), %ecx
    rep movsb
    call *%rbx
    cmp $42, %eax
    jne fail
    mov %rbx, %rdi
    mov $65536, %esi
    mov $11, %eax
    syscall
    test %rax, %rax
    jne fail
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
answer:
    mov $42, %eax
    ret
end:
.section .note.GNU-stack,"",@progbits
