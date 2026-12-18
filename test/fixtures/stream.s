.intel_syntax noprefix
.text
.global _start
_start:
    sub rsp, 48
    mov eax, 41
    mov edi, 2
    mov esi, 0x80801
    mov edx, 6
    syscall
    test rax, rax
    js failed
    mov r12d, eax
    mov edi, eax
    mov eax, 72
    mov esi, 1
    syscall
    cmp eax, 1
    jne failed
    mov eax, 72
    mov esi, 3
    syscall
    cmp eax, 0x802
    jne failed
    mov eax, 51
    mov rsi, rsp
    lea rdx, [rsp+16]
    mov dword ptr [rdx], 16
    syscall
    test eax, eax
    jne failed
    cmp qword ptr [rsp], 2
    jne failed
    cmp dword ptr [rsp+16], 16
    jne failed
    mov eax, 52
    syscall
    cmp eax, -107
    jne failed
    mov eax, 54
    mov esi, 1
    mov edx, 2
    mov r10, rsp
    mov dword ptr [r10], 1
    mov r8d, 4
    syscall
    test eax, eax
    jne failed
    mov eax, 32
    syscall
    test eax, eax
    js failed
    mov r13d, eax
    mov eax, 3
    syscall
    test eax, eax
    jne failed
    mov edi, r13d
    mov eax, 55
    mov esi, 1
    mov edx, 2
    mov r10, rsp
    mov dword ptr [rsp], 0
    lea r8, [rsp+16]
    mov dword ptr [r8], 4
    syscall
    test eax, eax
    jne failed
    cmp dword ptr [rsp], 1
    jne failed
    cmp dword ptr [rsp+16], 4
    jne failed
    mov eax, 55
    mov edx, 38
    syscall
    test eax, eax
    jne failed
    cmp dword ptr [rsp], 6
    jne failed
    mov edi, 33
    jmp finish
failed:
    mov edi, 1
finish:
    mov eax, 60
    syscall
.section .note.GNU-stack,"",@progbits
