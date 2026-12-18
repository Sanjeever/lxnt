.intel_syntax noprefix
.section .bss
.balign 16
stack: .skip 16384
stack_end:
tid: .long 0
go: .long 0
result: .long 0
.section .data
tls: .quad 0x12345678
.text
.global _start
_start:
    mov eax, 39
    syscall
    mov r12d, eax
    mov eax, 32
    mov edi, 1
    syscall
    test eax, eax
    js failed
    mov r13d, eax
    mov eax, 56
    mov edi, 0x7d0f00
    lea rsi, [rip + stack_end]
    lea rdx, [rip + tid]
    mov r10, rdx
    lea r8, [rip + tls]
    syscall
    test eax, eax
    js failed
    jz child
    cmp eax, [rip + tid]
    jne failed
    mov dword ptr [rip + go], 1
    mov eax, 202
    lea rdi, [rip + go]
    mov esi, 129
    mov edx, 1
    syscall
    test eax, eax
    js failed
join:
    mov edx, [rip + tid]
    test edx, edx
    jz joined
    mov eax, 202
    lea rdi, [rip + tid]
    xor esi, esi
    xor r10d, r10d
    syscall
    test eax, eax
    jz join
    cmp eax, -11
    je join
    jmp failed
joined:
    cmp dword ptr [rip + result], 42
    jne failed
    mov eax, 72
    mov edi, r13d
    mov esi, 1
    syscall
    cmp eax, -9
    jne failed
    mov edi, 35
    jmp finish
child:
    lea rax, [rip + stack_end]
    cmp rsp, rax
    jne failed
    cmp dword ptr fs:[0], 0x12345678
    jne failed
    mov eax, 39
    syscall
    cmp eax, r12d
    jne failed
    mov eax, 186
    syscall
    cmp eax, r12d
    je failed
    cmp eax, [rip + tid]
    jne failed
    mov eax, 202
    lea rdi, [rip + go]
    mov esi, 128
    xor edx, edx
    xor r10d, r10d
    syscall
    test eax, eax
    jz awake
    cmp eax, -11
    jne failed
awake:
    cmp dword ptr [rip + go], 1
    jne failed
    mov eax, 3
    mov edi, r13d
    syscall
    test eax, eax
    jne failed
    mov dword ptr [rip + result], 42
    mov eax, 60
    xor edi, edi
    syscall
failed:
    mov edi, 1
finish:
    mov eax, 231
    syscall
.section .note.GNU-stack,"",@progbits
