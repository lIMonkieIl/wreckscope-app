package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"wreckscope/internal/settings"
)

// startLAN binds the phone companion HTTP server when Device view is enabled.
// Safe to call when already running. Serve runs in the background.
func (a *App) startLAN(parent context.Context) {
	a.httpMu.Lock()
	if a.httpServer != nil {
		a.httpMu.Unlock()
		return
	}
	if parent == nil || parent.Err() != nil {
		a.httpMu.Unlock()
		a.setHTTPListen(false, "LAN dashboard is not listening")
		return
	}

	web, err := fs.Sub(a.assets, "ui/dist")
	if err != nil {
		a.httpMu.Unlock()
		log.Printf("LAN assets: %v", err)
		a.setHTTPListen(false, "LAN dashboard assets missing")
		return
	}

	bindHost := "127.0.0.1"
	if a.lan {
		bindHost = "0.0.0.0"
	}
	addr := fmt.Sprintf("%s:%d", bindHost, a.httpPort)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		a.httpMu.Unlock()
		msg := "LAN dashboard port " + fmt.Sprintf("%d", a.httpPort) + " busy"
		log.Printf("LAN dashboard bind failed: %v", err)
		a.setHTTPListen(false, msg)
		return
	}
	if tcp, ok := listener.Addr().(*net.TCPAddr); ok && a.httpPort == 0 {
		a.httpPort = tcp.Port
		addr = fmt.Sprintf("%s:%d", bindHost, a.httpPort)
	}

	ctx, cancel := context.WithCancel(parent)
	mux := a.lanMux(ctx, web)
	server := &http.Server{Addr: addr, Handler: mux}
	a.httpServer = server
	a.httpCancel = cancel
	a.httpMu.Unlock()

	a.setHTTPListen(true, "")
	log.Printf("LAN dashboard on %s (interactive)", addr)

	a.wg.Add(2)
	go func() {
		defer a.wg.Done()
		<-ctx.Done()
		shutdownCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shutCancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	go func() {
		defer a.wg.Done()
		err := server.Serve(listener)
		a.httpMu.Lock()
		if a.httpServer == server {
			a.httpServer = nil
			a.httpCancel = nil
		}
		a.httpMu.Unlock()
		if err != nil && err != http.ErrServerClosed {
			log.Printf("LAN dashboard stopped: %v", err)
		}
		if a.lan {
			a.setHTTPListen(false, "LAN dashboard stopped")
		} else {
			a.setHTTPListen(false, "")
		}
	}()
}

// stopLAN shuts down the phone companion server (Disable Device view).
func (a *App) stopLAN() {
	a.httpMu.Lock()
	cancel := a.httpCancel
	server := a.httpServer
	a.httpMu.Unlock()
	if cancel != nil {
		cancel()
	} else if server != nil {
		shutdownCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = server.Shutdown(shutdownCtx)
		shutCancel()
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		a.httpMu.Lock()
		running := a.httpServer != nil
		a.httpMu.Unlock()
		if !running {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	a.setHTTPListen(false, "")
}

func (a *App) lanMux(ctx context.Context, web fs.FS) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/stream", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowPeer(w, r) {
			return
		}
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "stream unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store, no-transform")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		ch := make(chan struct{}, 1)
		a.addSSEWake(ch)
		defer a.removeSSEWake(ch)
		send := func() bool {
			b := a.snapshotJSON()
			if len(b) == 0 {
				b = append([]byte(nil), a.refreshSnapshotFrame()...)
			}
			if len(b) == 0 {
				return false
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return false
			}
			fl.Flush()
			return true
		}
		if !send() {
			return
		}
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ctx.Done():
				return
			case <-ch:
				if !send() {
					return
				}
			}
		}
	})

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowPeer(w, r) {
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(a.engine.Snapshot())
	})

	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if !a.allowPeer(w, r) {
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(a.GetSettings())
		case http.MethodPost:
			if !a.allowControl(w, r) {
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			defer r.Body.Close()
			var prefs settings.Settings
			if err := json.NewDecoder(r.Body).Decode(&prefs); err != nil {
				http.Error(w, "invalid JSON", http.StatusBadRequest)
				return
			}
			saved, err := a.SaveSettings(prefs)
			if err != nil {
				log.Printf("Save settings: %v", err)
				http.Error(w, "Could not save settings to disk.", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(saved)
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/appearance", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowControl(w, r) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		defer r.Body.Close()
		var appearance struct {
			Theme string `json:"theme"`
			Mode  string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&appearance); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		saved, err := a.SaveAppearance(appearance.Theme, appearance.Mode)
		if err != nil {
			log.Printf("Save appearance: %v", err)
			http.Error(w, "Could not save settings to disk.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(saved)
	})

	mux.HandleFunc("/api/mode", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowControl(w, r) {
			return
		}
		var v struct {
			Mode string `json:"mode"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil || (v.Mode != "demo" && v.Mode != "live") {
			http.Error(w, "invalid mode", http.StatusBadRequest)
			return
		}
		if err := a.SetMode(v.Mode); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("/api/medic", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowControl(w, r) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		defer r.Body.Close()
		var v struct {
			Slot *int   `json:"slot"`
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		var medics []int
		switch {
		case strings.TrimSpace(v.Name) != "":
			medics = a.UnmarkMedic(v.Name)
		case v.Slot != nil:
			if *v.Slot < 0 || *v.Slot >= 36 {
				http.Error(w, "invalid slot", http.StatusBadRequest)
				return
			}
			medics = a.ToggleMedic(*v.Slot)
		default:
			http.Error(w, "slot or name required", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"medics": medics})
	})

	mux.HandleFunc("/api/access", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowPeer(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(a.PhoneAccess())
	})

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowPeer(w, r) {
			return
		}
		_, _ = io.WriteString(w, "ok")
	})

	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowPeer(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{"version": a.AppVersion()})
	})

	fileServer := http.FileServer(http.FS(web))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowPeer(w, r) {
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(web, path); err != nil {
				r = r.Clone(r.Context())
				r.URL.Path = "/"
			}
		}
		fileServer.ServeHTTP(w, r)
	})

	return mux
}

func (a *App) peerAllowed(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	return a.lan && ip.IsPrivate()
}

func (a *App) allowPeer(w http.ResponseWriter, r *http.Request) bool {
	if a.peerAllowed(r) {
		return true
	}
	http.Error(w, "forbidden", http.StatusForbidden)
	return false
}

func (a *App) allowControl(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return false
	}
	if !a.peerAllowed(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	host := r.Host
	if address, _, err := net.SplitHostPort(host); err == nil {
		host = address
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	localHost := strings.EqualFold(host, "localhost") ||
		(ip != nil && (ip.IsLoopback() || (a.lan && ip.IsPrivate())))
	origin := r.Header.Get("Origin")
	if !localHost || (origin != "" && origin != "http://"+r.Host) {
		http.Error(w, "Open the dashboard using its local address to change settings", http.StatusForbidden)
		return false
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
		return false
	}
	return true
}
