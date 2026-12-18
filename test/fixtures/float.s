.intel_syntax noprefix
.section .rodata
large: .quad 9007199254740993
base: .quad 9007199254740992
factor: .float 1.75
.text
.global _start
_start:
    sub rsp, 32
    fild qword ptr [rip + large]
    fild qword ptr [rip + base]
    fsubp st(1), st(0)
    fadd st(0), st(0)
    fmul dword ptr [rip + factor]
    fldz
    fucomip st(0), st(1)
    jp failed
    jae failed
    fld st(0)
    fistp qword ptr [rsp]
    cmp qword ptr [rsp], 4
    jne failed
    fnstcw word ptr [rsp+16]
    movzx eax, word ptr [rsp+16]
    or eax, 0xc00
    mov word ptr [rsp+18], ax
    fldcw word ptr [rsp+18]
    fchs
    fistp qword ptr [rsp+8]
    fldcw word ptr [rsp+16]
    cmp qword ptr [rsp+8], -3
    jne failed
    mov edi, 32
    jmp finish
failed:
    mov edi, 1
finish:
    mov eax, 60
    syscall
.section .note.GNU-stack,"",@progbits
