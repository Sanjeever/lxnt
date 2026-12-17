.text
.global _start
_start:
    mov (%rsp), %rcx
    lea 16(%rsp,%rcx,8), %rsi
env:
    mov (%rsi), %rax
    add $8, %rsi
    test %rax, %rax
    jne env
    xor %edi, %edi
next:
    mov (%rsi), %rax
    mov 8(%rsi), %rdx
    add $16, %rsi
    test %rax, %rax
    je done
    cmp $3, %rax
    je phdr
    cmp $4, %rax
    je phent
    cmp $5, %rax
    je phnum
    cmp $6, %rax
    je pagesz
    cmp $25, %rax
    je random_bytes
    cmp $9, %rax
    jne next
    lea _start(%rip), %r8
    cmp %r8, %rdx
    jne failed
    jmp checked
random_bytes:
    mov (%rdx), %r8
    mov 8(%rdx), %r9
    push %rsi
    push %rdi
    sub $16, %rsp
    mov %rdx, %rsi
    mov %rsp, %rdi
    mov $2, %ecx
    rep movsq
    cmp (%rsp), %r8
    jne failed
    cmp 8(%rsp), %r9
    jne failed
    add $16, %rsp
    pop %rdi
    pop %rsi
    jmp checked
phdr:
    lea __ehdr_start+64(%rip), %r8
    cmp %r8, %rdx
    jne failed
    mov %rdx, %r12
    jmp checked
phent:
    cmp $56, %rdx
    jne failed
    imul $2, %rdx, %r10
    cmp $112, %r10
    jne failed
    jmp checked
phnum:
    mov 56+__ehdr_start(%rip), %eax
    and $65535, %eax
    cmp %rax, %rdx
    jne failed
    mov %rdx, %r13
    jmp checked
pagesz:
    cmp $4096, %rdx
    jne failed
    neg %rdx
    mov %rdx, %rcx
    shr $63, %rcx
    cmp $1, %rcx
    jne failed
    mov %rdx, %rcx
    sar $12, %rcx
    cmp $-1, %rcx
    jne failed
    mov $8191, %eax
    and %rdx, %rax
    cmp $4096, %rax
    jne failed
checked:
    inc %edi
    jmp next
done:
    cmp $6, %edi
    jne failed
    cmp $0, %r13
    jbe failed
    cmp $65535, %r13
    ja failed
    xor %ecx, %ecx
headers:
    mov (%r12), %eax
    cmp $1, %eax
    jne skip
    inc %ecx
skip:
    add $56, %r12
    dec %r13
    jne headers
    test %ecx, %ecx
    je failed
    mov $15, %edi
    jmp finish
failed:
    mov $1, %edi
finish:
    mov $60, %eax
    syscall

.section .note.GNU-stack,"",@progbits
