.data
msg: .ascii "xy"
.bss
fds: .skip 8
buf: .skip 2
status: .skip 4
metadata: .skip 144
.text
.global _start
_start:
    mov $22, %eax
    lea fds(%rip), %rdi
    syscall
    test %rax, %rax
    jne fail
    mov $5, %eax
    mov fds(%rip), %edi
    lea metadata(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    cmpl $010600, metadata+24(%rip)
    jne fail
    mov metadata(%rip), %r12
    mov metadata+8(%rip), %r13
    mov $5, %eax
    mov fds+4(%rip), %edi
    syscall
    test %rax, %rax
    jne fail
    cmp %r12, metadata(%rip)
    jne fail
    cmp %r13, metadata+8(%rip)
    jne fail
    mov $57, %eax
    syscall
    test %rax, %rax
    js fail
    jz child
    mov %eax, %ebx
    mov $3, %eax
    mov fds(%rip), %edi
    syscall
    test %rax, %rax
    jne fail
    mov $1, %eax
    mov fds+4(%rip), %edi
    lea msg(%rip), %rsi
    mov $2, %edx
    syscall
    cmp $2, %rax
    jne fail
    mov $3, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $61, %eax
    mov %ebx, %edi
    lea status(%rip), %rsi
    xor %edx, %edx
    xor %r10d, %r10d
    syscall
    cmp %ebx, %eax
    jne fail
    cmpl $0, status(%rip)
    jne fail
    jmp success
child:
    mov $3, %eax
    mov fds+4(%rip), %edi
    syscall
    test %rax, %rax
    jne fail
    xor %eax, %eax
    mov fds(%rip), %edi
    lea buf(%rip), %rsi
    mov $2, %edx
    syscall
    cmp $2, %rax
    jne fail
    cmpw $0x7978, buf(%rip)
    jne fail
    xor %eax, %eax
    syscall
    test %rax, %rax
    jne fail
success:
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
