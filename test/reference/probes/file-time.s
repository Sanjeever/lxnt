.section .rodata
path: .asciz "file-time-item"
.balign 8
initial: .quad 1700000000, 123456789, 1700000001, 987654321
partial: .quad 0, 0x3ffffffe, 1700000002, 42
invalid: .quad 17, 0, 23, 1000000000
omit: .quad 0, 0x3ffffffe, 0, 0x3ffffffe
.bss
info: .skip 144
.text
.global _start
_start:
    mov $2, %eax
    lea path(%rip), %rdi
    mov $0xc2, %esi
    mov $0644, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %ebx
    # futimens 使用空路径指针。通过路径查询同一文件的时间。
    mov $280, %eax
    mov %ebx, %edi
    xor %esi, %esi
    lea initial(%rip), %rdx
    xor %r10d, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $4, %eax
    lea path(%rip), %rdi
    lea info(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    cmpq $1700000000, 72(%rsi)
    jne fail
    cmpq $123456789, 80(%rsi)
    jne fail
    cmpq $1700000001, 88(%rsi)
    jne fail
    cmpq $987654321, 96(%rsi)
    jne fail
    # 按路径更新 mtime，非法纳秒不能部分提交。
    mov $280, %eax
    mov $-100, %edi
    lea path(%rip), %rsi
    lea partial(%rip), %rdx
    mov $0x100, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $280, %eax
    lea invalid(%rip), %rdx
    syscall
    cmp $-22, %rax
    jne fail
    mov $280, %eax
    mov $-1, %edi
    xor %esi, %esi
    lea omit(%rip), %rdx
    xor %r10d, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $5, %eax
    mov %ebx, %edi
    lea info(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    cmpq $1700000000, 72(%rsi)
    jne fail
    cmpq $123456789, 80(%rsi)
    jne fail
    cmpq $1700000002, 88(%rsi)
    jne fail
    cmpq $42, 96(%rsi)
    jne fail
    mov $3, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $87, %eax
    lea path(%rip), %rdi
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
.section .note.GNU-stack,"",@progbits
