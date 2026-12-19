.section .rodata
dividend: .double -17.5
divisor: .double 4.0
large: .double 1.70141183460469231731687303715884105728e38
three: .double 3.0
.bss
result: .skip 24
.text
.global _start
_start:
    lea result(%rip), %rsi
    fldl divisor(%rip)
    fldl dividend(%rip)
    fprem
    fnstsw %ax
    and $0x4700, %ax
    mov %ax, (%rsi)
    fstp %st(1)
    fstpl 8(%rsi)
    fldl three(%rip)
    fldl large(%rip)
again:
    fprem
    fnstsw %ax
    test $4, %ah
    jne again
    fstp %st(1)
    fstpl 16(%rsi)
    mov $1, %eax
    mov $1, %edi
    mov $24, %edx
    syscall
    cmp $24, %rax
    jne failed
    xor %edi, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
