.bss
uts: .skip 390
.text
.global _start
_start:
    lea uts(%rip), %rdi
    mov $63, %eax
    syscall
    test %rax, %rax
    jne fail
    # new_utsname.release 位于第三个 65 字节字段。检查数字前缀及 ABI 下限。
    lea 130(%rdi), %rsi
    lea 65(%rsi), %rdi
    call component
    mov %eax, %r8d
    call dot
    call component
    mov %eax, %r9d
    call dot
    call component
    cmp $3, %r8d
    jb fail
    ja pass
    cmp $2, %r9d
    jb fail
pass:
    xor %edi, %edi
    jmp done
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
dot:
    cmpb $'.', (%rsi)
    jne fail
    inc %rsi
    ret
component:
    mov %rsi, %rdx
    xor %eax, %eax
digit:
    cmp %rdi, %rsi
    jae fail
    movzbl (%rsi), %ecx
    sub $'0', %ecx
    cmp $9, %ecx
    ja end
    imul $10, %eax, %eax
    add %ecx, %eax
    inc %rsi
    jmp digit
end:
    cmp %rdx, %rsi
    je fail
    ret
.section .note.GNU-stack,"",@progbits
