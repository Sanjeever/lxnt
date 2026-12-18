.intel_syntax noprefix
.text
.global _start
_start:
    sub rsp, 64
    mov dword ptr [rsp], 2
    mov dword ptr [rsp+4], 0x0100007f
    mov qword ptr [rsp+8], 0
    call stream
    mov r12d, eax
    mov edi, eax
    mov eax, 49
    mov rsi, rsp
    mov edx, 16
    syscall
    test eax, eax
    jne failed
    mov eax, 51
    lea rdx, [rsp+16]
    mov dword ptr [rdx], 16
    syscall
    test eax, eax
    jne failed
    mov eax, 50
    mov esi, 4
    syscall
    test eax, eax
    jne failed
    call stream
    mov r13d, eax
    mov edi, eax
    mov eax, 42
    mov rsi, rsp
    mov edx, 16
    syscall
    test eax, eax
    jne failed
    mov dword ptr [rsp+24], r12d
    mov dword ptr [rsp+28], 1
    mov eax, 7
    lea rdi, [rsp+24]
    mov esi, 1
    xor edx, edx
    syscall
    cmp eax, 1
    jne failed
    cmp word ptr [rsp+30], 1
    jne failed
    mov eax, 288
    mov edi, r12d
    lea rsi, [rsp+32]
    lea rdx, [rsp+16]
    mov r10d, 0x80800
    syscall
    test eax, eax
    js failed
    mov r14d, eax
    cmp dword ptr [rsp+36], 0x0100007f
    jne failed
    cmp word ptr [rsp+34], 0
    je failed
    mov edi, r14d
    xor eax, eax
    lea rsi, [rsp+48]
    mov edx, 4
    syscall
    cmp eax, -11
    jne failed
    mov dword ptr [rsp+48], 0x544e584c
    mov edi, r13d
    call send
    call ready
    mov edi, r14d
    call receive
    call send
    mov edi, r13d
    call receive
    mov eax, 48
    mov esi, 1
    syscall
    test eax, eax
    jne failed
    call ready
    mov edi, r14d
    xor eax, eax
    syscall
    test eax, eax
    jne failed
    mov edi, 34
    jmp finish
ready:
    mov dword ptr [rsp+32], r14d
    mov dword ptr [rsp+36], 1
    mov eax, 7
    lea rdi, [rsp+32]
    mov esi, 1
    mov edx, 1000
    syscall
    cmp eax, 1
    jne failed
    lea rsi, [rsp+56]
    mov edx, 4
    ret
stream:
    mov eax, 41
    mov edi, 2
    mov esi, 1
    xor edx, edx
    syscall
    test eax, eax
    js failed
    ret
send:
    mov eax, 1
    syscall
    cmp eax, 4
    jne failed
    ret
receive:
    mov dword ptr [rsi], 0
    xor eax, eax
    syscall
    cmp eax, 4
    jne failed
    cmp dword ptr [rsi], 0x544e584c
    jne failed
    ret
failed:
    mov edi, 1
finish:
    mov eax, 60
    syscall
.section .note.GNU-stack,"",@progbits
