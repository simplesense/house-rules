package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const svcName = "HouseRules"

var sendMessage = windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSSendMessageW")

func sys32(p ...string) string {
	d, err := windows.GetSystemDirectory()
	if err != nil {
		d = `C:\Windows\System32`
	}
	return filepath.Join(append([]string{d}, p...)...)
}
func runCmd(limit time.Duration, name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	t := time.AfterFunc(limit, func() {
		if c.Process != nil {
			c.Process.Kill()
		}
	})
	defer t.Stop()
	b, err := c.CombinedOutput()
	s := strings.TrimSpace(string(b))
	if err != nil {
		if len(s) > 160 {
			s = s[:160]
		}
		return s, fmt.Errorf("%v %s", err, s)
	}
	return s, nil
}
func ps(script string) (string, error) {
	return runCmd(40*time.Second, sys32("WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", "$ErrorActionPreference='Stop'; "+script)
}

func processes() ([]Proc, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []Proc
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID < 8 {
			continue
		}
		p := Proc{PID: int(e.ProcessID), Exe: windows.UTF16ToString(e.ExeFile[:])}
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID); err == nil {
			var c, x, k, u windows.Filetime
			if windows.GetProcessTimes(h, &c, &x, &k, &u) == nil {
				ticks := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
				p.CPU = time.Duration((ticks(k) + ticks(u)) * 100)
			}
			var t windows.Token
			if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &t) == nil {
				if tu, err := t.GetTokenUser(); err == nil {
					p.Sid = tu.User.Sid.String()
				}
				t.Close()
			}
			windows.CloseHandle(h)
		}
		out = append(out, p)
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return out, err
	}
	return out, nil
}

// activeUser is who is signed in at the screen, or empty at the sign-in page.
func activeUser() (sid, name string, admin bool) {
	id := windows.WTSGetActiveConsoleSessionId()
	if id == 0xFFFFFFFF {
		return
	}
	var t windows.Token
	if windows.WTSQueryUserToken(id, &t) != nil {
		return
	}
	defer t.Close()
	tu, err := t.GetTokenUser()
	if err != nil {
		return
	}
	sid = tu.User.Sid.String()
	name, _, _, _ = tu.User.Sid.LookupAccount("")
	// 1 = ordinary account; 2 and 3 = an administrator, with or without its powers switched on
	var kind, n uint32
	if windows.GetTokenInformation(t, windows.TokenElevationType, (*byte)(unsafe.Pointer(&kind)), 4, &n) == nil {
		admin = kind == 2 || kind == 3
	}
	return
}

func accounts() []Account {
	out, err := ps(`[Console]::OutputEncoding=[Text.Encoding]::UTF8; $a=@(); try { $a=@(Get-LocalGroupMember -SID 'S-1-5-32-544' | ForEach-Object { $_.SID.Value }) } catch {}; ConvertTo-Json -Compress @(Get-LocalUser | Where-Object Enabled | ForEach-Object { @{ sid=$_.SID.Value; name=$(if ($_.FullName) { $_.FullName } else { $_.Name }); admin=($a -contains $_.SID.Value) } })`)
	var r []Account
	if err == nil {
		json.Unmarshal([]byte(out), &r)
	}
	return r
}

func kill(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil // already gone
		}
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

// say shows a small Windows message on the screen. It does not wait for an answer.
func say(m string) {
	id := windows.WTSGetActiveConsoleSessionId()
	if id == 0xFFFFFFFF {
		return
	}
	t, _ := windows.UTF16FromString("House Rules")
	b, _ := windows.UTF16FromString(m)
	var r uint32
	const infoOnTop = 0x40 | 0x10000 | 0x40000
	sendMessage.Call(0, uintptr(id), uintptr(unsafe.Pointer(&t[0])), uintptr((len(t)-1)*2), uintptr(unsafe.Pointer(&b[0])), uintptr((len(b)-1)*2), infoOnTop, 30, uintptr(unsafe.Pointer(&r)), 0)
}

var sidOK = regexp.MustCompile(`^S-1-[\d-]{5,180}$`)

// setInternet blocks the child's account only. This service and a parent's account stay online.
func setInternet(sid string, off bool) error {
	if !sidOK.MatchString(sid) {
		return errors.New("no account chosen")
	}
	s := `Get-NetFirewallRule -Name 'HouseRules-Internet' -ErrorAction SilentlyContinue | Remove-NetFirewallRule; `
	if off {
		s += `New-NetFirewallRule -Name 'HouseRules-Internet' -DisplayName 'House Rules: internet off' -Direction Outbound -Action Block -Profile Any -LocalUser 'D:(A;;CC;;;` + sid + `)' | Out-Null; `
	}
	s += `if (@(Get-NetFirewallProfile | Where-Object { "$($_.Enabled)" -ne 'True' }).Count) { 'OFF' }`
	out, err := ps(s)
	if err == nil && off && strings.Contains(out, "OFF") {
		return errors.New("Windows Firewall is turned off on this laptop, so the internet cannot be blocked")
	}
	return err
}

func shutdown(m string) error {
	_, err := runCmd(20*time.Second, sys32("shutdown.exe"), "/s", "/f", "/t", "60", "/c", m)
	return err
}
func cancelShutdown() { runCmd(20*time.Second, sys32("shutdown.exe"), "/a") }

// prepareDir makes the settings folder readable by Windows and administrators only.
func prepareDir(d string) error {
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	_, err := runCmd(20*time.Second, sys32("icacls.exe"), d, "/inheritance:r", "/grant:r", "*S-1-5-18:(OI)(CI)F", "*S-1-5-32-544:(OI)(CI)F")
	return err
}

func install() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(svcName)
	if err != nil {
		s, err = m.CreateService(svcName, exe, mgr.Config{DisplayName: "House Rules", Description: "Screen time rules set by a parent.", StartType: mgr.StartAutomatic})
		if err != nil {
			return err
		}
	}
	defer s.Close()
	again := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	s.SetRecoveryActions([]mgr.RecoveryAction{again, again, again}, 86400)
	s.SetRecoveryActionsOnNonCrashFailures(true)
	return s.Start()
}

func stopService() {
	m, err := mgr.Connect()
	if err != nil {
		return
	}
	defer m.Disconnect()
	s, err := m.OpenService(svcName)
	if err != nil {
		return
	}
	defer s.Close()
	s.Control(svc.Stop)
	for i := 0; i < 50; i++ {
		if q, err := s.Query(); err != nil || q.State == svc.Stopped {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func uninstall() error {
	stopService()
	cancelShutdown()
	ps(`Get-NetFirewallRule -Name 'HouseRules-Internet' -ErrorAction SilentlyContinue | Remove-NetFirewallRule`)
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(svcName)
	if err != nil {
		return nil
	}
	defer s.Close()
	return s.Delete()
}

type service struct{}

func (service) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	stop, done := make(chan struct{}), make(chan struct{})
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	go func() { newAgent().run(stop); close(done) }()
	for {
		select {
		case <-done:
			return true, 1
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				st <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending}
				close(stop)
				select {
				case <-done:
				case <-time.After(5 * time.Second):
				}
				return false, 0
			}
		}
	}
}

func serve() error {
	is, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !is {
		return errors.New("House Rules runs in the background. Use the installer to set it up.")
	}
	return svc.Run(svcName, service{})
}
