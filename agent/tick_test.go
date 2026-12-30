//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const kidSid, parentSid = "S-1-5-21-1-1001", "S-1-5-21-1-1000"

func rig(t *testing.T, at string, sid string) (*Agent, func(string), func() string, *time.Time) {
	d := t.TempDir()
	sim := filepath.Join(d, "sim.json")
	t.Setenv("HR_DATA", d)
	t.Setenv("HR_SIM", sim)
	now, _ := time.Parse("2006-01-02 15:04", at)
	a := newAgent()
	a.now = func() time.Time { return now }
	a.booted = now.Add(-time.Hour)
	a.last = now
	a.s.Token = "x"
	a.s.Config = cfg()
	a.s.Config.Tz = "UTC"
	a.s.Config.Child = &Child{kidSid, "Kid"}
	who := func(s string) {
		os.WriteFile(sim, []byte(`{"Sid":"`+s+`","Name":"x","Procs":[{"PID":7,"Exe":"RobloxPlayerBeta.exe","Busy":true}]}`), 0o600)
	}
	who(sid)
	return a, who, func() string { b, _ := os.ReadFile(sim + ".log"); os.Remove(sim + ".log"); return string(b) }, &now
}
func has(t *testing.T, log, want string, yes bool) {
	t.Helper()
	if strings.Contains(log, want) != yes {
		t.Errorf("want %q present=%v in:\n%s", want, yes, log)
	}
}

func TestBedtimeShutdown(t *testing.T) {
	a, who, log, now := rig(t, "2026-12-28 21:05", kidSid)
	a.booted = *now
	a.tick()
	has(t, log(), "shutdown", false) // just started: time for a parent to sign in
	*now = now.Add(70 * time.Second)
	a.tick()
	*now = now.Add(115 * time.Second)
	a.tick()
	has(t, log(), "\nshutdown", true)
	*now = now.Add(30 * time.Second)
	a.tick()
	has(t, log(), "shutdown", false) // counting down, not asked twice
	*now = now.Add(70 * time.Second)
	a.tick()
	has(t, log(), "shutdown", true) // she cancelled it: starts again
	a.s.Day.BedExtra = 60
	*now = now.Add(10 * time.Second)
	a.tick()
	has(t, log(), "cancel shutdown", true)
	a.s.Day.BedExtra = 0
	who(parentSid)
	a.tick()
	has(t, log(), "shutdown", false) // never on the parent
}
func TestRemoteShutdownOnce(t *testing.T) {
	a, _, log, now := rig(t, "2026-12-28 17:00", kidSid)
	a.s.Switches.Cmd = &Cmd{ID: 5, Until: now.Add(time.Minute).UnixMilli(), Type: "shutdown"}
	a.tick()
	has(t, log(), "shutdown", true)
	b := newAgent() // after a restart the same command must not fire again
	b.now, b.last, b.booted = a.now, *now, now.Add(-time.Hour)
	b.tick()
	has(t, log(), "shutdown", false)
	c, _, log2, n2 := rig(t, "2026-12-28 17:00", kidSid)
	c.s.Switches.Cmd = &Cmd{ID: 5, Until: n2.Add(-time.Minute).UnixMilli(), Type: "shutdown"}
	c.tick()
	has(t, log2(), "shutdown", false) // stale
}
func TestPlayTime(t *testing.T) {
	a, _, log, now := rig(t, "2026-12-28 17:00", kidSid)
	a.tick()
	has(t, log(), "kill 7", true) // list not done
	a.s.Day.Approved = map[string]bool{"homework": true, "chores": true}
	for i := 0; i < 11; i++ {
		*now = now.Add(5 * time.Second)
		a.tick()
	}
	if u := a.s.Usage["roblox"]; u != 50 && u != 55 {
		t.Error("usage", u)
	}
	has(t, log(), "kill", false)
	*now = now.Add(3 * time.Hour) // asleep: not play time
	a.tick()
	if u := a.s.Usage["roblox"]; u > 70 {
		t.Error("sleep counted", u)
	}
	a.s.Usage["roblox"] = 3595
	log()
	*now = now.Add(5 * time.Second)
	a.tick()
	*now = now.Add(5 * time.Second)
	a.tick()
	has(t, log(), "kill 7", true)
	*now = now.Add(24 * time.Hour)
	a.tick()
	if a.s.Usage["roblox"] > 15 || a.s.Day.Approved["homework"] {
		t.Error("new day did not reset")
	}
}
func TestInternetAtNight(t *testing.T) {
	a, _, log, now := rig(t, "2026-12-28 20:25", kidSid)
	a.tick()
	l := log()
	has(t, l, "internet off=false", true)
	has(t, l, "turns off in 5 minutes", true)
	*now = now.Add(5 * time.Minute)
	a.tick()
	has(t, log(), "internet off=true", true)
	*now = now.Add(5 * time.Second)
	a.tick()
	has(t, log(), "internet", false)
}
