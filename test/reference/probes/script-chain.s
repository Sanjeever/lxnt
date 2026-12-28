.global _start
.text
_start:
    cmpq $1, (%rsp)
    jne verify
    # 六个脚本超过限制。失败后仍可从第二个脚本重新执行。
    lea first(%rip), %rdi
    call replace
    cmp $-40, %rax
    jne failed
    lea second(%rip), %rdi
    call replace
failed:
    mov $1, %edi
    jmp done
replace:
    mov $59, %eax
    lea args(%rip), %rsi
    xor %edx, %edx
    syscall
    ret
verify:
    cmpq $9, (%rsp)
    jne failed
    lea expected(%rip), %rsi
    mov $1, %ecx
next:
    mov (%rsp,%rcx,8), %rdi
compare:
    mov (%rsi), %al
    cmp (%rdi), %al
    jne failed
    inc %rsi
    inc %rdi
    test %al, %al
    jne compare
    inc %ecx
    cmp $10, %ecx
    jne next
    xor %edi, %edi
done:
    mov $60, %eax
    syscall

.section .rodata
first:  .asciz "./a"
second: .asciz "./b"
tail:   .asciz "tail"
args:   .quad first, tail, 0
expected:
    .asciz "./script-chain", "inner flag", "./f", "./e", "./d", "./c", "outer", "./b", "tail"
.section .note.GNU-stack,"",@progbits
