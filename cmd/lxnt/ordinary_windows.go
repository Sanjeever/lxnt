//go:build lxntcheck

package main

import (
	"fmt"
	"log"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 验收构建在进程内核对宿主令牌，记录与来宾输出及运行时诊断分开。
func init() {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		log.Fatal(err)
	}
	if user.User.Sid.String() != os.Getenv("LXNT_CHECK_SID") {
		log.Fatal("unexpected Windows account")
	}
	// TOKEN_ELEVATION 必须按 DWORD 对齐。
	var elevation, size uint32
	if err := windows.GetTokenInformation(token, windows.TokenElevation, (*byte)(unsafe.Pointer(&elevation)), 4, &size); err != nil || size != 4 {
		log.Fatalf("TokenElevation returned %d bytes, error %v", size, err)
	}
	groups, err := token.GetTokenGroups()
	if err != nil {
		log.Fatal(err)
	}
	var users, admins bool
	for _, group := range groups.AllGroups() {
		if group.Attributes&windows.SE_GROUP_ENABLED != 0 {
			users = users || group.Sid.IsWellKnown(windows.WinBuiltinUsersSid)
			admins = admins || group.Sid.IsWellKnown(windows.WinBuiltinAdministratorsSid)
		}
	}
	elevated := elevation != 0
	record := fmt.Sprintf("lxnt pid=%d elevated=%t Users=%t Administrators=%t", os.Getpid(), elevated, users, admins)
	if elevated || admins || !users {
		log.Fatal(record)
	}
	f, err := os.OpenFile(".tmp/token.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := fmt.Fprintln(f, record); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
