//go:build !windows

package main

// A pretend PC for testing: programs come from a file, and actions are written to a log.

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type sim struct {
	Sid, Name string
	Admin     bool
	Procs     []struct {
		PID  int
		Exe  string
		Busy bool
	}
}

var used = map[int]time.Duration{}

func read() (s sim) { b, _ := os.ReadFile(os.Getenv("HR_SIM")); json.Unmarshal(b, &s); return }
func note(f string, x ...any) {
	h, _ := os.OpenFile(os.Getenv("HR_SIM")+".log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	fmt.Fprintf(h, f+"\n", x...)
	h.Close()
}
func processes() ([]Proc, error) {
	s := read()
	var out []Proc
	for _, p := range s.Procs {
		if p.Busy {
			used[p.PID] += time.Second
		}
		out = append(out, Proc{p.PID, p.Exe, s.Sid, used[p.PID]})
	}
	return out, nil
}
func activeUser() (string, string, bool) { s := read(); return s.Sid, s.Name, s.Admin }
func accounts() []Account {
	return []Account{{"S-1-5-21-1-1001", "Kid", false}, {"S-1-5-21-1-1000", "Parent", true}}
}
func kill(pid int) error                     { note("kill %d", pid); return nil }
func say(m string)                           { note("say %s", m) }
func setInternet(sid string, off bool) error { note("internet off=%v", off); return nil }
func shutdown(m string) error                { note("shutdown"); return nil }
func cancelShutdown()                        { note("cancel shutdown") }
func prepareDir(d string) error              { return os.MkdirAll(d, 0o700) }
func install() error                         { return nil }
func uninstall() error                       { return nil }
func serve() error                           { newAgent().run(make(chan struct{})); return nil }
