.bss
.balign 8
deadline: .skip 16
now: .skip 16
word: .skip 4
.text
.global _start
_start:
    mov $1, %r12d
    mov $0x89, %r13d
check_clock:
    movq $0, deadline(%rip)
    movq $0, deadline+8(%rip)
    # 绝对时刻为零。值失配先返回 EAGAIN，匹配才返回 ETIMEDOUT。
    mov $1, %edx
    call wait
    cmp $-11, %rax
    jne fail
    xor %edx, %edx
    call wait
    cmp $-110, %rax
    jne fail
    movq $1000000000, deadline+8(%rip)
    call wait
    cmp $-22, %rax
    jne fail

    # 分别按来宾单调时钟和实时时钟计算 5 毫秒后的绝对时刻。
    lea deadline(%rip), %rsi
    call clock
    addq $5000000, deadline+8(%rip)
    cmpq $1000000000, deadline+8(%rip)
    jb ready
    subq $1000000000, deadline+8(%rip)
    incq deadline(%rip)
ready:
    xor %edx, %edx
    call wait
    cmp $-110, %rax
    jne fail
    lea now(%rip), %rsi
    call clock
    mov now(%rip), %rax
    cmp deadline(%rip), %rax
    jb fail
    ja success
    mov now+8(%rip), %rax
    cmp deadline+8(%rip), %rax
    jb fail
success:
    test %r12d, %r12d
    je passed
    xor %r12d, %r12d
    mov $0x189, %r13d
    jmp check_clock
passed:
    xor %edi, %edi
    jmp done
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
clock:
    mov $228, %eax
    mov %r12d, %edi
    syscall
    test %rax, %rax
    jne fail
    ret
wait:
    mov $202, %eax
    lea word(%rip), %rdi
    mov %r13d, %esi
    lea deadline(%rip), %r10
    xor %r8d, %r8d
    mov $-1, %r9d
    syscall
    ret
.section .note.GNU-stack,"",@progbits
