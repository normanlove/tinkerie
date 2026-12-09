// Updatie — driver checker and updater.
// Part of the free nrmluvdev maker suite Tinkerie. Created by nrmluvdev.
//
// Updatie scans the computer it runs on, lists every device and peripheral
// Windows knows about, and finds the ones whose drivers are missing or out of
// date. One button then downloads and installs them all from Windows Update
// (the drivers that Microsoft and the makers publish there), and leaves the
// restart until the very end, and then up to you: Updatie never restarts the
// computer by itself.
//
// Like the other Tinkerie apps, Updatie is a small local web server (127.0.0.1
// only) with its interface embedded, shown in its own app window.
package updatie

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

const (
	appName     = "Updatie"
	appVersion  = "0.2.0-alpha"
	appAuthor   = "nrmluvdev"
	defaultPort = 47826
)

type server struct {
	mu       sync.Mutex
	clients  int
	ever     bool
	lastGone time.Time
	started  time.Time
	host     string
	url      string
	dataDir  string
	stay     bool
	eng      *engine
	be       backend
	osEng    *osEngine
}

// Main runs Updatie.
func Main() {
	port := flag.Int("port", defaultPort, "local port for the interface")
	noBrowser := flag.Bool("no-browser", false, "don't open a window (use your own browser)")
	flag.Parse()

	dir := dataDir()
	setupLog(dir)
	be := newBackend(dir)
	// Installing drivers needs administrator rights. Ask once, up front, so the
	// one click that follows has nothing more to ask.
	if relaunchElevated() {
		return
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			fatal("Updatie could not start its local server:\n" + err.Error())
		}
	}
	s := &server{started: time.Now(), host: ln.Addr().String(), dataDir: dir, be: be, eng: newEngine(be), osEng: newOSEngine(newOSBackend(dir)),
		stay: *noBrowser || os.Getenv("UPDATIE_NO_WINDOW") != ""}
	s.url = "http://" + s.host + "/"
	log.Printf("Updatie %s (%s backend, admin=%v) listening on %s", appVersion, be.Name(), be.Admin(), s.url)
	srv := &http.Server{Handler: s.guard(s.routes()), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server: %v", err)
		}
	}()
	if !s.stay {
		if err := openAppWindow(s.url, filepath.Join(dir, "window")); err != nil {
			log.Printf("window: %v", err)
		}
	}
	s.waitForExit()
	log.Printf("Updatie closed")
}

func dataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	d := filepath.Join(base, "nrmluvdev", "Updatie")
	_ = os.MkdirAll(d, 0o755)
	return d
}

func setupLog(dir string) {
	p := filepath.Join(dir, "updatie.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
		_ = os.Remove(p)
	}
	if f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
}

// waitForExit returns once the window has been gone for a few seconds, but
// never while drivers are being installed.
func (s *server) waitForExit() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for range t.C {
		s.mu.Lock()
		n, ever, gone := s.clients, s.ever, s.lastGone
		s.mu.Unlock()
		if s.stay || s.eng.busy() || s.osEng.busy() {
			continue
		}
		if ever && n == 0 && time.Since(gone) > 6*time.Second {
			return
		}
		if !ever && time.Since(s.started) > 3*time.Minute {
			return
		}
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// guard keeps other websites out: the Host must be ours, and API calls must
// carry a custom header that browsers won't send cross-site.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		port := s.host[strings.LastIndex(s.host, ":"):]
		if h := r.Host; h != s.host && h != "localhost"+port && h != "127.0.0.1"+port {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/ping" && r.URL.Path != "/api/events" && r.Header.Get("X-Updatie") != "1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(sub))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	}))
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"app": appName, "version": appVersion})
	})
	mux.HandleFunc("/api/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"app": appName, "version": appVersion, "author": appAuthor,
			"os": runtime.GOOS, "backend": s.be.Name(), "admin": s.be.Admin(), "canInstall": s.be.CanInstall(),
			"demo": s.be.Name() == "demo"})
	})
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, s.eng.snapshot())
	})
	post := func(h func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "POST only", http.StatusMethodNotAllowed)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("/api/check", post(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": s.eng.Check()})
	}))
	mux.HandleFunc("/api/fix", post(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []string `json:"ids"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
		writeJSON(w, map[string]bool{"ok": s.eng.Fix(req.IDs)})
	}))
	mux.HandleFunc("/api/cancel", post(func(w http.ResponseWriter, r *http.Request) {
		s.eng.Cancel()
		writeJSON(w, map[string]bool{"ok": true})
	}))
	// The restart only ever happens because the person pressed the button.
	mux.HandleFunc("/api/reboot", post(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Delay int `json:"delay"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req)
		if req.Delay == 0 {
			req.Delay = 60
		}
		if err := s.eng.Reboot(req.Delay); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/reboot-cancel", post(func(w http.ResponseWriter, r *http.Request) {
		if err := s.eng.CancelReboot(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
	// ---- the System update tab ----
	mux.HandleFunc("/api/os/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, s.osEng.snapshot())
	})
	mux.HandleFunc("/api/os/check", post(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": s.osEng.Check()})
	}))
	mux.HandleFunc("/api/os/fix", post(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []string `json:"ids"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
		writeJSON(w, map[string]bool{"ok": s.osEng.FixBlockers(req.IDs)})
	}))
	mux.HandleFunc("/api/os/install", post(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []string `json:"ids"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
		writeJSON(w, map[string]bool{"ok": s.osEng.Install(req.IDs)})
	}))
	mux.HandleFunc("/api/os/cancel", post(func(w http.ResponseWriter, r *http.Request) {
		s.osEng.Cancel()
		writeJSON(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/os/restart", post(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Delay int `json:"delay"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&req)
		if req.Delay == 0 {
			req.Delay = 60
		}
		if err := s.osEng.Restart(req.Delay); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("/api/os/restart-cancel", post(func(w http.ResponseWriter, r *http.Request) {
		if err := s.osEng.CancelRestart(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))
	// Everything both tabs logged, to save and send to a helper when something fails.
	mux.HandleFunc("/api/log", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="updatie-log.txt"`)
		d, o := s.eng.snapshot(), s.osEng.snapshot()
		fmt.Fprintf(w, "Updatie %s log, %s (%s, %s)\n\n== Drivers ==\n%s\n\n== System update ==\n%s\n", appVersion,
			time.Now().Format("2006-01-02 15:04"), runtime.GOOS, runtime.GOARCH, strings.Join(d.Log, "\n"), strings.Join(o.Log, "\n"))
		for _, u := range d.Updates {
			if u.State == "failed" {
				fmt.Fprintf(w, "\nFAILED driver: %s — %s\n", u.Title, u.Message)
			}
		}
		for _, u := range o.Updates {
			if u.State == "failed" {
				fmt.Fprintf(w, "\nFAILED update: %s — %s\n", u.Title, u.Message)
			}
		}
	})
	mux.HandleFunc("/api/report", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="updatie-report.txt"`)
		io.WriteString(w, textReport(s.eng.snapshot()))
	})
	// The window keeps this stream open; when it closes, Updatie quits.
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		s.mu.Lock()
		s.clients++
		s.ever = true
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			s.clients--
			s.lastGone = time.Now()
			s.mu.Unlock()
		}()
		fmt.Fprint(w, "event: hello\ndata: {}\n\n")
		fl.Flush()
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-t.C:
				fmt.Fprint(w, ": keep-alive\n\n")
				fl.Flush()
			}
		}
	})
	return mux
}

// textReport is the plain-text list of devices people can save or send to a helper.
func textReport(st State) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Updatie %s report, %s\n\n", appVersion, time.Now().Format("2006-01-02 15:04"))
	cat := ""
	for _, d := range st.Devices {
		if !d.Peripheral {
			continue
		}
		if d.Category != cat {
			cat = d.Category
			fmt.Fprintf(&b, "\n== %s ==\n", cat)
		}
		fmt.Fprintf(&b, "%-8s %s", strings.ToUpper(d.Status), d.Name)
		if d.Version != "" {
			fmt.Fprintf(&b, "  [driver %s, %s, %s]", d.Version, d.Date, d.Provider)
		}
		if d.Problem != "" && d.Status != "ok" {
			fmt.Fprintf(&b, "  (%s)", d.Problem)
		}
		b.WriteString("\n")
		if d.Status == "missing" && len(d.HWIDs) > 0 {
			fmt.Fprintf(&b, "         hardware ID: %s\n", d.HWIDs[0])
		}
	}
	if st.Summary != nil {
		fmt.Fprintf(&b, "\n%s\n", st.Summary.Text)
	}
	return b.String()
}
