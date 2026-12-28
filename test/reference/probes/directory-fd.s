.section .rodata
path: .asciz "subdir"
nested: .asciz "subdir/nested"
child: .asciz "nested"
created: .asciz "created/"
file: .asciz "item"
.bss
info: .skip 144
.text
.global _start
_start:
    mov $83, %eax
    lea path(%rip), %rdi
    mov $0700, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $83, %eax
    lea nested(%rip), %rdi
    mov $0700, %esi
    syscall
    test %rax, %rax
    jne fail
    mov $257, %eax
    mov $-100, %edi
    lea path(%rip), %rsi
    mov $0x30900, %edx
    syscall
    test %rax, %rax
    js fail
    mov %eax, %edi
    mov $72, %eax
    mov $3, %esi
    syscall
    cmp $0x38800, %rax
    jne fail
    # 当前目录还没有切换，子项只能通过刚打开的目录描述符找到。
    mov %edi, %ebx
    mov $258, %eax
    lea created(%rip), %rsi
    mov $0700, %edx
    syscall
    test %rax, %rax
    jne fail
    mov $258, %eax
    syscall
    cmp $-17, %rax
    jne fail
    mov $262, %eax
    lea info(%rip), %rdx
    xor %r10d, %r10d
    syscall
    test %rax, %rax
    jne fail
    cmpl $040700, 24(%rdx)
    jne fail
    # 在目录描述符下创建并解除文件名，再删除同一路径应返回 ENOENT。
    mov $257, %eax
    lea file(%rip), %rsi
    mov $0xc2, %edx
    mov $0600, %r10d
    syscall
    test %rax, %rax
    js fail
    mov %eax, %ebp
    mov $263, %eax
    xor %edx, %edx
    syscall
    test %rax, %rax
    jne fail
    mov $263, %eax
    syscall
    cmp $-2, %rax
    jne fail
    mov $3, %eax
    mov %ebp, %edi
    syscall
    test %rax, %rax
    jne fail
    mov %ebx, %edi
    mov $257, %eax
    lea child(%rip), %rsi
    mov $0xb0900, %edx
    xor %r10d, %r10d
    syscall
    test %rax, %rax
    js fail
    mov %eax, %edi
    mov $72, %eax
    mov $1, %esi
    syscall
    cmp $1, %rax
    jne fail
    mov $3, %eax
    syscall
    test %rax, %rax
    jne fail
    mov %ebx, %edi
    mov $262, %eax
    lea child(%rip), %rsi
    lea info(%rip), %rdx
    mov $0x100, %r10d
    syscall
    test %rax, %rax
    jne fail
    cmpl $040700, 24(%rdx)
    jne fail
    mov $81, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $3, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $262, %eax
    syscall
    cmp $-9, %rax
    jne fail
    mov $83, %eax
    lea path(%rip), %rdi
    mov $0700, %esi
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
