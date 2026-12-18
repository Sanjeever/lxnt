.section .rodata
values:
    .quad 0x3ff0000000000000, 0xbff8000000000000
    .quad 0x8000000000000000, 0x0000000000000001
    .quad 0x7fefffffffffffff, 0x7ff0000000000000
    .quad 0x7ff8000000000001, 0x7ff0000000000001
.text
.global _start
_start:
    sub $96, %rsp
    lea values(%rip), %rsi
    mov %rsp, %rdi
    mov $8, %ecx
convert:
    fldl (%rsi)
    fstpt (%rdi)
    add $8, %rsi
    add $10, %rdi
    dec %ecx
    jne convert
    fldt 10(%rsp)
    fldt (%rsp)
    fstpt 80(%rsp)
    fstpt 10(%rsp)
    mov $1, %eax
    mov $1, %edi
    mov %rsp, %rsi
    mov $90, %edx
    syscall
    cmp $90, %rax
    jne failed
    mov $31, %edi
failed:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
