package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

const version = "1.0.0"
const kidAddr = "127.0.0.1:47613"

// Server is set when the installer is built: -ldflags "-X main.Server=https://..."
var Server = "http://127.0.0.1:8899"

//go:embed kid.html
var kidPage []byte

type Proc struct {
	PID int
	Exe string
	Sid string        // whose it is; empty if Windows will not say
	CPU time.Duration // processor time used so far
}
type Account struct {
	Sid   string `json:"sid"`
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
}

// State is kept on disk so the rules still work with no internet and after a restart.
type State struct {
	Token    string
	Config   Config
	Day      Day
	Switches Switches
	Offset   int64 // server clock minus this clock, ms: changing the PC clock gains nothing
	Date     string
	Usage    map[string]int
	Claims   map[string]int64
	Requests []Request
	LastCmd  int64
}

type Agent struct {
	mu      sync.Mutex
	s       State
	dir     string
	now     func() time.Time
	cpu     map[int]time.Duration
	warned  map[string]bool
	dec     Decision
	online  bool
	lastErr string
	netErr  string
	user    string
	active  bool // the child is the one at the screen
	admin   bool
	playing string
	running map[string]bool
	accts   []Account
	netSet  string
	netAt   time.Time
	shut    string // why a shutdown is counting down: bed, cmd or empty
	shutAt  time.Time
	booted  time.Time
	last    time.Time
	poke    chan struct{}
}

func dataDir() string {
	if d := os.Getenv("HR_DATA"); d != "" {
		return d
	}
	return filepath.Join(os.Getenv("ProgramData"), "House Rules")
}
func newAgent() *Agent {
	a := &Agent{dir: dataDir(), now: time.Now, cpu: map[int]time.Duration{}, warned: map[string]bool{}, running: map[string]bool{}, booted: time.Now().Round(0), poke: make(chan struct{}, 1)}
	if b, err := os.ReadFile(filepath.Join(a.dir, "state.json")); err == nil {
		json.Unmarshal(b, &a.s)
	}
	a.fill()
	return a
}
func (a *Agent) fill() {
	if a.s.Usage == nil {
		a.s.Usage = map[string]int{}
	}
	if a.s.Claims == nil {
		a.s.Claims = map[string]int64{}
	}
}
func (a *Agent) save() error {
	b, _ := json.Marshal(a.s)
	p := filepath.Join(a.dir, "state.json")
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

func (a *Agent) clock() time.Time {
	z, err := time.LoadLocation(a.s.Config.Tz)
	if err != nil {
		z = time.Local
	}
	return a.now().Add(time.Duration(a.s.Offset) * time.Millisecond).In(z)
}

func post(token string, body, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", Server+"/api", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return errors.New("could not reach the House Rules server")
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != 200 {
		var e struct{ Error string }
		json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = res.Status
		}
		return errors.New(e.Error)
	}
	return json.Unmarshal(data, out)
}

func (a *Agent) sync() {
	a.mu.Lock()
	if a.s.Token == "" {
		a.mu.Unlock()
		return
	}
	run := make([]string, 0, len(a.running))
	for k := range a.running {
		run = append(run, k)
	}
	sort.Strings(run)
	errs := strings.TrimSpace(a.netErr + " " + a.lastErr)
	date := a.clock().Format("2006-01-02")
	host, _ := os.Hostname()
	body := map[string]any{"action": "sync", "version": version, "host": host, "date": date, "user": a.user, "childActive": a.active, "childAdmin": a.admin,
		"accounts": a.accts, "usage": a.s.Usage, "claims": a.s.Claims, "requests": a.s.Requests, "playing": a.playing, "internetOff": a.netSet == "off", "error": errs, "running": run}
	raw, _ := json.Marshal(body)
	tok := a.s.Token
	a.mu.Unlock()

	var r struct {
		Now      int64
		Config   Config
		Day      Day
		Switches Switches
	}
	err := post(tok, json.RawMessage(raw), &r)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.online = err == nil
	if err != nil {
		return
	}
	a.s.Offset = r.Now - a.now().UnixMilli()
	a.s.Config, a.s.Switches = r.Config, r.Switches
	if r.Day.Date == a.clock().Format("2006-01-02") {
		for _, q := range a.s.Requests {
			if yes, ok := r.Day.Answers[q.ID]; ok && !a.warned["ans"+q.ID] {
				a.warned["ans"+q.ID] = true
				if yes {
					say(fmt.Sprintf("You got %d more minutes of %s.", q.Min, a.appName(q.App)))
				} else {
					say(fmt.Sprintf("No extra %s time right now.", a.appName(q.App)))
				}
			}
		}
		keep := a.s.Requests[:0]
		for _, q := range a.s.Requests {
			if _, ok := r.Day.Answers[q.ID]; !ok {
				keep = append(keep, q)
			}
		}
		a.s.Requests, a.s.Day = keep, r.Day
	}
	if err := a.save(); err != nil {
		a.lastErr = "Could not save: " + err.Error()
	}
}
func (a *Agent) appName(id string) string {
	for _, x := range a.s.Config.Apps {
		if x.ID == id {
			return x.Name
		}
	}
	return id
}

// tick looks at what is running and enforces the rules. It runs every few seconds.
func (a *Agent) tick() {
	procs, perr := processes()
	sid, name, admin := activeUser()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lastErr = ""
	if perr != nil {
		a.lastErr = "Could not list programs: " + perr.Error()
	}
	real := a.now().Round(0) // wall clock, so sleeping shows up as a gap
	gap := real.Sub(a.last)
	a.last = real
	if gap > 2*time.Minute {
		a.booted = real // woken from sleep counts as a fresh start
	}
	gap = max(0, min(gap, 15*time.Second)) // asleep time is not play time
	now := a.clock()
	if d := now.Format("2006-01-02"); d != a.s.Date {
		a.s.Date, a.s.Usage, a.s.Claims, a.s.Requests = d, map[string]int{}, map[string]int64{}, nil
		a.warned = map[string]bool{}
		if a.s.Day.Date != d {
			a.s.Day = Day{Date: d}
		}
	}
	child := a.s.Config.Child
	a.user, a.active = name, child != nil && sid == child.Sid
	if a.active {
		a.admin = admin
	}
	if a.s.Token == "" || child == nil {
		return
	}
	mine := func(p Proc) bool { return p.Sid == child.Sid || p.Sid == "" && a.active }
	a.dec = decide(a.s.Config, a.s.Day, a.s.Switches, now, a.s.Usage, a.s.Claims)

	// A game counts while it is actually working, not while it sits in the tray.
	seen, playing := map[int]time.Duration{}, ""
	busy := map[string]bool{}
	for _, p := range procs {
		if !mine(p) {
			continue
		}
		seen[p.PID] = p.CPU
		if p.Sid == child.Sid && len(a.running) < 300 {
			a.running[strings.ToLower(p.Exe)] = true
		}
		for i, app := range a.s.Config.Apps {
			if !app.matches(p.Exe) {
				continue
			}
			if i < len(a.dec.Apps) && !a.dec.Apps[i].Allowed {
				if err := kill(p.PID); err != nil {
					a.lastErr = "Could not close " + app.Name + ": " + err.Error()
				}
				a.tell("blocked-"+app.ID+"-"+a.dec.Apps[i].Why, blockedText(a.dec.Apps[i]))
				continue
			}
			if old, ok := a.cpu[p.PID]; ok && gap > 0 && p.CPU-old >= gap/20 {
				busy[app.ID] = true
			}
		}
	}
	a.cpu = seen
	for i, app := range a.s.Config.Apps {
		if !busy[app.ID] {
			continue
		}
		playing = app.ID
		a.s.Usage[app.ID] += int(gap.Round(time.Second) / time.Second)
		if l := a.dec.Apps[i].Left; l >= 0 {
			for _, m := range []int{1, 5, 10} {
				if l <= m*60 {
					a.tell(fmt.Sprintf("left-%s-%d-%d", app.ID, m, a.s.Day.Extra[app.ID]), fmt.Sprintf("%s: %s left today.", app.Name, minutes((l+59)/60)))
					break
				}
			}
		}
	}
	a.playing = playing

	want := "on"
	if a.dec.InternetOff {
		want = "off"
	}
	if want != a.netSet || real.Sub(a.netAt) > 10*time.Minute {
		if err := setInternet(child.Sid, want == "off"); err != nil {
			a.netErr = "Internet switch: " + err.Error()
			a.netAt = real.Add(-9 * time.Minute) // try again in a minute
			a.netSet = ""
		} else {
			if want == "off" && a.netSet == "on" && a.active {
				say("The internet is off now.")
			}
			a.netErr, a.netSet, a.netAt = "", want, real
		}
	}
	if n := a.dec.NetIn; want == "on" && n > 0 && n <= 10 && a.active {
		a.tell(fmt.Sprintf("net-%d", a.s.Day.NetExtra), fmt.Sprintf("The internet turns off in %s.", minutes(n)))
	}

	// Turning the laptop off. Never while a grown-up is signed in at the screen, and never in the first
	// three minutes after starting, so there is always time to sign in and change something.
	if !a.active && sid != "" {
		if a.shut != "" {
			a.shut = ""
			cancelShutdown()
		}
		return
	}
	if n := a.dec.BedIn; !a.dec.Bedtime && n > 0 && n <= 10 && a.active {
		k := 10
		if n <= 2 {
			k = 2
		}
		a.tell(fmt.Sprintf("bed-%d-%d", k, a.s.Day.BedExtra), fmt.Sprintf("The laptop turns off in %s. Save your work.", minutes(n)))
	}
	c := a.s.Switches.Cmd
	fresh := c != nil && c.Type == "shutdown" && c.ID != a.s.LastCmd && now.UnixMilli() < c.Until
	if a.shut != "" && real.Sub(a.shutAt) > 90*time.Second {
		// Still on: someone cancelled the countdown (Windows lets any account do that). Start it again.
		if a.shut == "cmd" && now.UnixMilli() < c.untilOr(0)+10*60000 {
			fresh = true
		}
		a.shut = ""
	}
	bed := a.dec.Bedtime && real.Sub(a.booted) > 3*time.Minute
	if a.shut == "" && (bed || fresh) {
		if err := shutdown("The laptop is turning off in one minute. Save your work."); err != nil {
			a.lastErr = "Could not turn off: " + err.Error()
			return
		}
		a.shut, a.shutAt = "bed", real
		if fresh {
			a.shut, a.s.LastCmd = "cmd", c.ID
			a.save()
		}
	} else if a.shut == "bed" && !a.dec.Bedtime {
		a.shut = ""
		cancelShutdown() // more time was given during the last minute
	}
}
func (c *Cmd) untilOr(d int64) int64 {
	if c == nil {
		return d
	}
	return c.Until
}
func minutes(n int) string {
	if n == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", n)
}
func blockedText(s AppState) string {
	switch s.Why {
	case "chores":
		return s.Name + " unlocks when today's list is done and approved. Open My Time to see it."
	case "time":
		return "That's all the " + s.Name + " time for today. You can ask for more in My Time."
	case "paused":
		return "Games are paused right now."
	}
	return s.Name + " is off for the night."
}
func (a *Agent) tell(key, msg string) {
	if !a.warned[key] {
		a.warned[key] = true
		say(msg)
	}
}

// ---- the child's own page, only reachable from this PC ----

func (a *Agent) kid() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(kidPage)
	})
	m.HandleFunc("GET /state", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.s.Config.Child != nil {
			a.dec = decide(a.s.Config, a.s.Day, a.s.Switches, a.clock(), a.s.Usage, a.s.Claims)
		}
		asked := map[string]bool{}
		for _, q := range a.s.Requests {
			asked[q.App] = true
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ready": a.s.Config.Child != nil, "online": a.online, "d": a.dec, "asked": asked, "free": a.s.Day.Free})
	})
	act := func(f func(id string, min int) bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var b struct {
				ID  string
				Min int
			}
			json.NewDecoder(io.LimitReader(r.Body, 1000)).Decode(&b)
			a.mu.Lock()
			ok := f(b.ID, b.Min)
			if ok {
				a.save()
			}
			a.mu.Unlock()
			if !ok {
				w.WriteHeader(400)
				return
			}
			select {
			case a.poke <- struct{}{}:
			default:
			}
			w.Write([]byte("{}"))
		}
	}
	m.HandleFunc("POST /done", act(func(id string, _ int) bool {
		for _, c := range a.s.Config.Chores {
			if c.ID == id {
				a.s.Claims[id] = a.clock().UnixMilli()
				return true
			}
		}
		return false
	}))
	m.HandleFunc("POST /ask", act(func(id string, n int) bool {
		if len(a.s.Requests) >= 5 || n < 5 || n > 60 {
			return false
		}
		for _, q := range a.s.Requests {
			if q.App == id {
				return false
			}
		}
		for _, x := range a.s.Config.Apps {
			if x.ID == id {
				t := a.clock().UnixMilli()
				a.s.Requests = append(a.s.Requests, Request{ID: fmt.Sprintf("r%d", t), App: id, Min: n, At: t})
				return true
			}
		}
		return false
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// other web pages must not be able to use this
		if r.Host != kidAddr || r.Method != "GET" && r.Header.Get("X-House-Rules") != "1" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-store")
		m.ServeHTTP(w, r)
	})
}

func (a *Agent) run(stop <-chan struct{}) {
	os.MkdirAll(a.dir, 0o700)
	go func() {
		for {
			(&http.Server{Addr: kidAddr, Handler: a.kid(), ReadHeaderTimeout: 5 * time.Second}).ListenAndServe()
			time.Sleep(10 * time.Second)
		}
	}()
	every, syncEvery := 5*time.Second, 30*time.Second
	if d, err := time.ParseDuration(os.Getenv("HR_TICK")); err == nil {
		every, syncEvery = d, 2*d
	}
	go func() {
		for i := 0; ; i++ {
			if i%60 == 0 {
				ac := accounts()
				a.mu.Lock()
				a.accts = ac
				a.mu.Unlock()
			}
			a.sync()
			select {
			case <-stop:
				return
			case <-a.poke:
			case <-time.After(syncEvery):
			}
		}
	}()
	t := time.NewTicker(every)
	defer t.Stop()
	for i := 1; ; i++ {
		select {
		case <-stop:
			a.mu.Lock()
			a.save()
			a.mu.Unlock()
			return
		case <-t.C:
			a.tick()
			if i%6 == 0 {
				a.mu.Lock()
				a.save()
				a.mu.Unlock()
			}
		}
	}
}

// pair swaps the code from the dashboard for this laptop's own key.
func pair(code string) error {
	var r struct{ Token string }
	if err := post("", map[string]string{"action": "pair", "code": code}, &r); err != nil {
		return err
	}
	if err := prepareDir(dataDir()); err != nil {
		return err
	}
	a := newAgent()
	a.s.Token = r.Token
	return a.save()
}

func main() {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "pair":
		if len(os.Args) < 3 {
			err = errors.New("type the pairing code")
		} else {
			err = pair(os.Args[2])
		}
	case "install":
		err = install()
	case "uninstall":
		err = uninstall()
	default:
		err = serve()
	}
	if err != nil {
		fmt.Print(err)
		os.Exit(1)
	}
}
