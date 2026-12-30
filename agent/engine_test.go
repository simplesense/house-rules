package main

import (
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func cfg() Config {
	s := Sched{true, Times{"21:00", "06:30"}, Times{"22:30", "08:00"}}
	return Config{Bedtime: s, Internet: Sched{true, Times{"20:30", "06:30"}, Times{"22:00", "08:00"}},
		Apps:   []App{{"roblox", "Roblox", []string{"robloxplayer*"}, 60, 120, true}},
		Chores: []Chore{{"homework", "Homework", []int{1, 2, 3, 4, 5}}, {"chores", "Chores", []int{0, 1, 2, 3, 4, 5, 6}}}}
}

func TestSchedule(t *testing.T) {
	c := cfg() // 2026-12-28 is a Monday
	for _, x := range []struct {
		at    string
		extra int
		off   bool
		in    int
	}{
		{"2026-12-28 20:59", 0, false, 1}, {"2026-12-28 21:00", 0, true, 0}, {"2026-12-28 21:10", 30, false, 20},
		{"2026-12-29 03:00", 0, true, 0}, {"2026-12-29 06:29", 0, true, 0}, {"2026-12-29 06:30", 0, false, 870},
		{"2027-01-01 21:30", 0, false, 60},                                    // Friday night is a weekend night
		{"2027-01-02 07:00", 0, true, 0}, {"2027-01-02 08:00", 0, false, 870}, // Saturday morning too
		{"2027-01-03 07:00", 0, true, 0}, {"2027-01-03 21:00", 0, true, 0}, // Sunday night is a school night
		{"2027-01-04 06:30", 0, false, 870}, {"2026-12-28 23:59", 720, false, 1}, {"2026-12-29 00:00", 720, true, 0},
	} {
		if off, in := c.Bedtime.off(at(x.at), x.extra); off != x.off || in != x.in {
			t.Errorf("%s +%d: got %v %d, want %v %d", x.at, x.extra, off, in, x.off, x.in)
		}
	}
}

func TestGames(t *testing.T) {
	c, mon, sat := cfg(), at("2026-12-28 17:00"), at("2027-01-02 17:00")
	both := map[string]bool{"homework": true, "chores": true}
	for _, x := range []struct {
		name string
		d    Day
		sw   Switches
		now  time.Time
		used int
		ok   bool
		why  string
		left int
	}{
		{"nothing done", Day{}, Switches{}, mon, 0, false, "chores", 3600},
		{"one of two done", Day{Approved: map[string]bool{"homework": true}}, Switches{}, mon, 0, false, "chores", 3600},
		{"all done", Day{Approved: both}, Switches{}, mon, 600, true, "", 3000},
		{"no homework on Saturday", Day{Approved: map[string]bool{"chores": true}}, Switches{}, sat, 0, true, "", 7200},
		{"unlocked by parent", Day{Unlocked: true}, Switches{}, mon, 0, true, "", 3600},
		{"out of time", Day{Approved: both}, Switches{}, mon, 3600, false, "time", 0},
		{"extra time", Day{Approved: both, Extra: map[string]int{"roblox": 15}}, Switches{}, mon, 3600, true, "", 900},
		{"free day", Day{Free: true}, Switches{}, mon, 9999, true, "", -1},
		{"paused beats free day", Day{Free: true}, Switches{GamesOff: true}, mon, 0, false, "paused", -1},
		{"bedtime beats all", Day{Free: true}, Switches{}, at("2026-12-28 22:00"), 0, false, "bedtime", -1},
	} {
		g := decide(c, x.d, x.sw, x.now, map[string]int{"roblox": x.used}, nil).Apps[0]
		if g.Allowed != x.ok || g.Why != x.why || g.Left != x.left {
			t.Errorf("%s: got %+v", x.name, g)
		}
	}
	// a rejected chore goes back to "todo" until she marks it again
	d := Day{Rejected: map[string]int64{"chores": 100}}
	if s := decide(c, d, Switches{}, sat, nil, map[string]int64{"chores": 50}).Chores[0].State; s != "todo" {
		t.Error(s)
	}
	if s := decide(c, d, Switches{}, sat, nil, map[string]int64{"chores": 150}).Chores[0].State; s != "waiting" {
		t.Error(s)
	}
	if !c.Apps[0].matches("RobloxPlayerBeta.exe") || c.Apps[0].matches("RobloxStudioBeta.exe") {
		t.Error("match")
	}
}
