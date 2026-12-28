.equ bytes, 135168
.data
vectors: .quad buf, 70000, buf+70000, bytes-70000
.bss
fds: .skip 8
reply: .skip 8
status: .skip 4
buf: .skip bytes
result: .skip bytes
.text
.global _start
_start:
    mov $22, %eax
    lea fds(%rip), %rdi
    syscall
    test %rax, %rax
    jne fail
    mov $22, %eax
    lea reply(%rip), %rdi
    syscall
    test %rax, %rax
    jne fail
    mov $57, %eax
    syscall
    test %rax, %rax
    js fail
    jz child
    mov %eax, %ebx
    mov $3, %eax
    mov fds+4(%rip), %edi
    syscall
    test %rax, %rax
    jne fail
    mov fds(%rip), %edi
    call receive
    mov $1, %eax
    mov reply+4(%rip), %edi
    lea result(%rip), %rsi
    mov $bytes, %edx
    syscall
    cmp $bytes, %rax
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
receive:
    lea result(%rip), %rsi
    mov $bytes, %r12d
read_more:
    mov $10240, %edx
    cmp %rdx, %r12
    cmovb %r12, %rdx
    xor %eax, %eax
    syscall
    test %rax, %rax
    jle fail
    add %rax, %rsi
    sub %rax, %r12
    jne read_more
    lea result(%rip), %rsi
    mov $1, %edx
    xor %eax, %eax
    syscall
    test %rax, %rax
    jne fail
    mov $bytes, %edx
check:
    cmp %edx, (%rsi)
    jne fail
    add $4, %rsi
    sub $4, %edx
    jne check
    ret
child:
    mov $3, %eax
    mov reply+4(%rip), %edi
    syscall
    test %rax, %rax
    jne fail
    lea buf(%rip), %rsi
    mov $bytes, %edx
fill:
    mov %edx, (%rsi)
    add $4, %rsi
    sub $4, %edx
    jne fill
    mov $20, %eax
    mov fds+4(%rip), %edi
    lea vectors(%rip), %rsi
    mov $2, %edx
    syscall
    cmp $bytes, %rax
    jne fail
    mov $3, %eax
    syscall
    test %rax, %rax
    jne fail
    mov reply(%rip), %edi
    call receive
success:
    xor %edi, %edi
    jmp finish
fail:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
