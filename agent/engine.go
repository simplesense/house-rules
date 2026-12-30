package main

// The rules, with no Windows in them, so they can be tested anywhere.

import (
	"path"
	"strings"
	"time"
)

type Times struct{ Off, On string }
type Sched struct {
	On              bool
	School, Weekend Times
}
type App struct {
	ID, Name        string
	Match           []string
	School, Weekend int // minutes a day; -1 is no limit
	Chores          bool
}
type Chore struct {
	ID, Name string
	Days     []int
}
type Child struct{ Sid, Name string }
type Config struct {
	Tz                string
	Child             *Child
	Bedtime, Internet Sched
	Apps              []App
	Chores            []Chore
}
type Day struct {
	Date               string
	Approved           map[string]bool
	Rejected           map[string]int64
	Extra              map[string]int
	Answers            map[string]bool
	Unlocked, Free     bool
	BedExtra, NetExtra int
}
type Cmd struct {
	ID, Until int64
	Type      string
}
type Switches struct {
	InternetOff, GamesOff bool
	Cmd                   *Cmd
}
type Request struct {
	ID  string `json:"id"`
	App string `json:"app"`
	Min int    `json:"min"`
	At  int64  `json:"at"`
}

type AppState struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Allowed bool   `json:"allowed"`
	Why     string `json:"why"`  // chores, time, bedtime, paused
	Left    int    `json:"left"` // seconds; -1 is no limit
}
type ChoreState struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"` // todo, waiting, done
}
type Decision struct {
	Bedtime     bool         `json:"bedtime"`
	BedIn       int          `json:"bedIn"` // minutes; -1 is none
	InternetOff bool         `json:"internetOff"`
	NetIn       int          `json:"netIn"`
	Apps        []AppState   `json:"apps"`
	Chores      []ChoreState `json:"chores"`
}

func mins(s string) int {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}

// off reports whether we are inside the off window, and otherwise the minutes until it starts.
// Friday and Saturday evenings use the weekend times, and so do the mornings after them.
func (s Sched) off(now time.Time, extra int) (bool, int) {
	if !s.On {
		return false, -1
	}
	evening := func(d time.Weekday) Times {
		if d == time.Friday || d == time.Saturday {
			return s.Weekend
		}
		return s.School
	}
	m := now.Hour()*60 + now.Minute()
	offAt, onAt := mins(evening(now.Weekday()).Off), mins(evening((now.Weekday()+6)%7).On)
	if offAt < 0 || onAt < 0 {
		return false, -1
	}
	offAt = min(offAt+extra, 1440)
	if m < onAt || m >= offAt {
		return true, 0
	}
	return false, offAt - m
}

func decide(c Config, d Day, sw Switches, now time.Time, usage map[string]int, claims map[string]int64) Decision {
	var r Decision
	r.Bedtime, r.BedIn = c.Bedtime.off(now, d.BedExtra)
	r.InternetOff, r.NetIn = c.Internet.off(now, d.NetExtra)
	r.InternetOff = r.InternetOff || sw.InternetOff || r.Bedtime
	allDone := true
	for _, ch := range c.Chores {
		today := false
		for _, w := range ch.Days {
			today = today || time.Weekday(w) == now.Weekday()
		}
		if !today {
			continue
		}
		st := "todo"
		if d.Approved[ch.ID] {
			st = "done"
		} else if claims[ch.ID] > d.Rejected[ch.ID] {
			st = "waiting"
		}
		allDone = allDone && st == "done"
		r.Chores = append(r.Chores, ChoreState{ch.ID, ch.Name, st})
	}
	weekend := now.Weekday() == time.Saturday || now.Weekday() == time.Sunday
	for _, a := range c.Apps {
		lim := a.School
		if weekend {
			lim = a.Weekend
		}
		s := AppState{ID: a.ID, Name: a.Name, Allowed: true, Left: -1}
		if lim >= 0 && !d.Free {
			s.Left = max(0, (lim+d.Extra[a.ID])*60-usage[a.ID])
		}
		switch {
		case r.Bedtime:
			s.Allowed, s.Why = false, "bedtime"
		case sw.GamesOff:
			s.Allowed, s.Why = false, "paused"
		case d.Free:
		case a.Chores && !allDone && !d.Unlocked:
			s.Allowed, s.Why = false, "chores"
		case s.Left == 0:
			s.Allowed, s.Why = false, "time"
		}
		r.Apps = append(r.Apps, s)
	}
	return r
}

func (a App) matches(exe string) bool {
	exe = strings.ToLower(exe)
	for _, m := range a.Match {
		if ok, _ := path.Match(m, exe); ok {
			return true
		}
	}
	return false
}
