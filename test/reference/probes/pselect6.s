.data
timeout: .quad 0, 2000000
mask: .quad 0, 8
.bss
now: .skip 16
.text
.global _start
_start:
    call clock
    mov %rax, %rbx
    xor %r9d, %r9d
    call wait
    test %rax, %rax
    jne fail
    cmpq $0, timeout(%rip)
    jne fail
    cmpq $0, timeout+8(%rip)
    jne fail
    call clock
    sub %rbx, %rax
    cmp $2000000, %rax
    jl fail
    # 空掩码指针也可以封装在第六个参数所指的结构中。
    lea mask(%rip), %r9
    call wait
    test %rax, %rax
    jne fail
    movq $1000000000, timeout+8(%rip)
    call wait
    cmp $-22, %rax
    jne fail
    xor %edi, %edi
    jmp done
wait:
    mov $270, %eax
    xor %edi, %edi
    xor %esi, %esi
    xor %edx, %edx
    xor %r10d, %r10d
    lea timeout(%rip), %r8
    syscall
    ret
clock:
    mov $228, %eax
    mov $1, %edi
    lea now(%rip), %rsi
    syscall
    test %rax, %rax
    jne fail
    imul $1000000000, now(%rip), %rax
    add now+8(%rip), %rax
    ret
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
