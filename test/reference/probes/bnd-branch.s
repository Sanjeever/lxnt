.section .rodata
.balign 8
target: .quad body
.text
.global _start
_start:
    mov %rsp, %rdi
    xor %eax, %eax
    .byte 0xf2
    call stub
resume:
    jne fail
    cmp %rdi, %rsp
    jne fail
    cmp $42, %eax
    jne fail
    xor %edi, %edi
    jmp done
stub:
    .byte 0xf2
    jmp *target(%rip)
body:
    .byte 0xf2
    jne fail
    lea resume(%rip), %rax
    cmp %rax, (%rsp)
    jne fail
    mov $42, %eax
    .byte 0xf2
    ret
fail:
    mov $1, %edi
done:
    mov $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
