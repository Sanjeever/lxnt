.intel_syntax noprefix
.section .rodata
path: .asciz "sample.bin"
.text
.global _start
_start:
    sub rsp, 64
    mov eax, 2
    lea rdi, [rip+path]
    xor esi, esi
    syscall
    test rax, rax
    js failed
    mov edi, eax
    mov eax, 19
    mov rsi, rsp
    mov edx, 1025
    syscall
    cmp rax, -22
    jne failed
    mov eax, 19
    xor esi, esi
    mov edx, 2
    syscall
    cmp rax, -14
    jne failed
    lea rax, [rsp+48]
    mov [rsp], rax
    mov qword ptr [rsp+8], 2
    lea rax, [rsp+32]
    mov [rsp+16], rax
    mov qword ptr [rsp+24], 16
    mov eax, 19
    mov rsi, rsp
    syscall
    cmp rax, 8
    jne failed
    cmp word ptr [rsp+48], 0x584c
    jne failed
    cmp dword ptr [rsp+32], 0xff00544e
    jne failed
    cmp word ptr [rsp+36], 0x0a0d
    jne failed
    mov eax, 19
    syscall
    test rax, rax
    jne failed
    mov eax, 19
    mov edi, -1
    syscall
    cmp rax, -9
    jne failed
    mov edi, 36
    jmp finish
failed:
    mov edi, 1
finish:
    mov eax, 60
    syscall
.section .note.GNU-stack,"",@progbits
