.bss
.balign 8
deadline: .skip 16
now: .skip 16
word: .skip 4
.text
.global _start
_start:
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

    # 按来宾 CLOCK_MONOTONIC 计算 5 毫秒后的绝对时刻。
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
    xor %edi, %edi
    jmp done
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
clock:
    mov $228, %eax
    mov $1, %edi
    syscall
    test %rax, %rax
    jne fail
    ret
wait:
    mov $202, %eax
    lea word(%rip), %rdi
    mov $0x89, %esi
    lea deadline(%rip), %r10
    xor %r8d, %r8d
    mov $-1, %r9d
    syscall
    ret
.section .note.GNU-stack,"",@progbits
