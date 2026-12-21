.data
.balign 8
action: .quad handler, 0x14000000, restorer, 0
timer: .quad 0, 0, 0, 50000
msg: .ascii "x"
.bss
fds: .skip 8
status: .skip 4
buf: .skip 1
.text
.global _start
_start:
    mov $22, %eax
    lea fds(%rip), %rdi
    syscall
    test %rax, %rax
    jne fail
    mov $57, %eax
    syscall
    test %rax, %rax
    js fail
    jz child
    mov %eax, %ebx
    mov %eax, %edi
    lea status(%rip), %rsi
    xor %edx, %edx
    xor %r10d, %r10d
    mov $61, %eax
    syscall
    cmp %ebx, %eax
    jne fail
    cmpl $0, status(%rip)
    jne fail
    jmp success
child:
    mov $13, %eax
    mov $14, %edi
    lea action(%rip), %rsi
    xor %edx, %edx
    mov $8, %r10d
    syscall
    test %rax, %rax
    jne fail
    mov $38, %eax
    xor %edi, %edi
    lea timer(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    xor %eax, %eax
    mov fds(%rip), %edi
    lea buf(%rip), %rsi
    mov $1, %edx
    syscall
    cmp $1, %rax
    jne fail
    cmpb $120, buf(%rip)
    jne fail
success:
    xor %edi, %edi
    jmp finish
handler:
    mov $1, %eax
    mov fds+4(%rip), %edi
    lea msg(%rip), %rsi
    mov $1, %edx
    syscall
    cmp $1, %rax
    jne fail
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
