.data
.balign 16
.byte 0
samples:
    # 左侧为空，右侧第一个字节非零。
    .zero 16
    .ascii "abcdefghijklmnop"
    # 两端均无终止符，且最后一个字符不同。
    .ascii "abcdefghijklmnop"
    .ascii "abcdefghijklmnoq"
    # 字符串在寄存器末尾部分匹配。
    .ascii "opqr"
    .zero 12
    .ascii "abcdefghijklmnop"
    # 有符号和无符号区间的交叉边界，包含未配对的下界。
    .byte 0x81, 0x7f, 0x20, 0x30, 0xf0, 0
    .zero 10
    .byte 0xff, 0x21, 0x7f, 0x81, 0x30, 0x20, 0, 0xf0
    .zero 8
    # 字中存在零字节，以第一个零字结束。
    .short 0x8001, 0x7fff, 0x100, 0x1ff, 0, 0x8000, 0x7fff, 1
    .short 0xffff, 0x101, 0x7fff, 0x8001, 0x100, 0x1ff, 0, 1

.bss
output: .skip 3840
.text
.global _start
_start:
    call compare
    mov %rax, %rsi
    mov $3840, %edx
    mov $1, %edi
    mov $1, %eax
    syscall
    cmp %rdx, %rax
    setne %dil
    mov $60, %eax
    syscall

compare:
    lea samples(%rip), %r8
    lea output(%rip), %r9
    mov $5, %edx
next:
    movdqu (%r8), %xmm1
    movdqu 16(%r8), %xmm2
    # 每组输入遍历全部有效控制位，记录索引和条件码。
    .set mode, 0
    .rept 128
        .if mode & 2
            pcmpistri $mode, 16(%r8), %xmm1
        .else
            pcmpistri $mode, %xmm2, %xmm1
        .endif
        mov %cl, (%r9)
        setc 1(%r9)
        seto 2(%r9)
        setz 3(%r9)
        sets 4(%r9)
        setp 5(%r9)
        add $6, %r9
        .set mode, mode+1
    .endr
    add $32, %r8
    dec %edx
    jne next
    lea output(%rip), %rax
    ret
.section .note.GNU-stack,"",@progbits
