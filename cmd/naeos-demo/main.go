// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

// Demo server — WebSocket writes and temp-file cleanup are best-effort.
//
//nolint:errcheck
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/NAEOS-foundation/naeos/internal/demoobs"
	"github.com/NAEOS-foundation/naeos/internal/investordemo"
	"github.com/NAEOS-foundation/naeos/internal/observability"
)

var (
	addr      = flag.String("addr", "127.0.0.1:9090", "listen address (remote binding is unsafe until operator authentication is implemented)")
	binary    = flag.String("binary", "naeos", "path to naeos binary")
	maxSess   = flag.Int("max-sessions", 10, "max concurrent sessions")
	sessTTL   = flag.Duration("session-ttl", 5*time.Minute, "session idle timeout")
	allowOrig = flag.String("allow-origin", "*", "allowed origin (or * for all)")
	whitelist = flag.String("whitelist", "init,validate,compile,run,version,help,spec", "comma-separated allowed subcommands")

	siemEndpoint = flag.String("siem-endpoint", "", "SIEM collector URL to forward audit events (CEF)")
	siemFormat   = flag.String("siem-format", "cef", "SIEM framing format: cef or json")
	otlpEndpoint = flag.String("otlp-endpoint", "", "OTLP/HTTP collector base URL for request tracing")
	tenantID     = flag.String("tenant-id", "", "tenant identifier attached to exported events")
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		if *allowOrig == "*" {
			return true
		}
		origin := r.Header.Get("Origin")
		return origin == *allowOrig || strings.HasPrefix(origin, *allowOrig)
	},
}

type session struct {
	id      string
	dir     string
	lastUse time.Time
	cmd     *exec.Cmd
	mu      sync.Mutex
}

type demoServer struct {
	mu       sync.Mutex
	sessions map[string]*session
	naeosBin string
	allowed  map[string]bool
}

func newDemoServer() *demoServer {
	allowed := make(map[string]bool)
	for _, s := range strings.Split(*whitelist, ",") {
		allowed[strings.TrimSpace(s)] = true
	}
	return &demoServer{
		sessions: make(map[string]*session),
		naeosBin: *binary,
		allowed:  allowed,
	}
}

func (s *demoServer) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, sess := range s.sessions {
		if time.Since(sess.lastUse) > *sessTTL {
			sess.kill()
			os.RemoveAll(sess.dir)
			delete(s.sessions, id)
		}
	}
}

func (s *demoServer) createSession() (*session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.sessions) >= *maxSess {
		for id, sess := range s.sessions {
			if time.Since(sess.lastUse) > *sessTTL {
				sess.kill()
				os.RemoveAll(sess.dir)
				delete(s.sessions, id)
			}
		}
	}
	if len(s.sessions) >= *maxSess {
		return nil, fmt.Errorf("max sessions (%d) reached, try again later", *maxSess)
	}

	dir, err := os.MkdirTemp("", "naeos-demo-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}

	sess := &session{
		id:      filepath.Base(dir),
		dir:     dir,
		lastUse: time.Now(),
	}
	s.sessions[sess.id] = sess
	return sess, nil
}

func (sess *session) kill() {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.cmd != nil && sess.cmd.Process != nil {
		sess.cmd.Process.Kill()
	}
}

func (sess *session) touch() {
	sess.mu.Lock()
	sess.lastUse = time.Now()
	sess.mu.Unlock()
}

func (s *demoServer) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("upgrade: %v", err)
		return
	}
	defer conn.Close()

	sess, err := s.createSession()
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("!error "+err.Error()))
		return
	}
	defer func() {
		sess.kill()
		os.RemoveAll(sess.dir)
		s.mu.Lock()
		delete(s.sessions, sess.id)
		s.mu.Unlock()
	}()

	conn.WriteMessage(websocket.TextMessage, []byte("!ready Session created in "+sess.dir))
	conn.WriteMessage(websocket.TextMessage, []byte("!prompt"))

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			break
		}

		line := strings.TrimSpace(string(msg))
		if line == "" {
			continue
		}

		if line == "!reset" {
			sess.kill()
			newDir, err := os.MkdirTemp("", "naeos-demo-*")
			if err != nil {
				conn.WriteMessage(websocket.TextMessage, []byte("!error "+err.Error()))
				continue
			}
			os.RemoveAll(sess.dir)
			sess.dir = newDir
			conn.WriteMessage(websocket.TextMessage, []byte("!ready Session reset"))
			conn.WriteMessage(websocket.TextMessage, []byte("!prompt"))
			continue
		}

		sess.touch()

		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}

		if len(parts) >= 2 && parts[0] == "naeos" {
			if !s.allowed[parts[1]] {
				conn.WriteMessage(websocket.TextMessage, []byte("!error Command '"+parts[1]+"' not allowed in demo mode"))
				conn.WriteMessage(websocket.TextMessage, []byte("!prompt"))
				continue
			}
			s.runCommand(conn, sess, parts[1:])
		} else if parts[0] == "naeos" {
			conn.WriteMessage(websocket.TextMessage, []byte("!error Usage: naeos <command> [args]"))
			conn.WriteMessage(websocket.TextMessage, []byte("!prompt"))
		} else {
			conn.WriteMessage(websocket.TextMessage, []byte("!error Unknown command. Try: naeos init, naeos validate, naeos compile"))
			conn.WriteMessage(websocket.TextMessage, []byte("!prompt"))
		}
	}
}

func (s *demoServer) runCommand(conn *websocket.Conn, sess *session, args []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, s.naeosBin, args...)
	cmd.Dir = sess.dir

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("!error "+err.Error()))
		conn.WriteMessage(websocket.TextMessage, []byte("!prompt"))
		return
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("!error "+err.Error()))
		conn.WriteMessage(websocket.TextMessage, []byte("!prompt"))
		return
	}

	sess.mu.Lock()
	sess.cmd = cmd
	sess.mu.Unlock()

	if err := cmd.Start(); err != nil {
		conn.WriteMessage(websocket.TextMessage, []byte("!error "+err.Error()))
		conn.WriteMessage(websocket.TextMessage, []byte("!prompt"))
		return
	}

	done := make(chan struct{})
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				conn.WriteMessage(websocket.TextMessage, buf[:n])
			}
			if err != nil {
				break
			}
		}
	}()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stderr.Read(buf)
			if n > 0 {
				conn.WriteMessage(websocket.TextMessage, buf[:n])
			}
			if err != nil {
				break
			}
		}
	}()

	go func() {
		cmd.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		conn.WriteMessage(websocket.TextMessage, []byte("\n!error Command timed out"))
	}

	conn.WriteMessage(websocket.TextMessage, []byte("\n!prompt"))
}

func main() {
	flag.Parse()

	dashboardURL, apiURL, websocketURL, err := demoURLs(*addr)
	if err != nil {
		log.Fatalf("invalid demo listen address %q: %v", *addr, err)
	}

	if _, err := exec.LookPath(*binary); err != nil {
		log.Printf("WARNING: naeos binary not found in PATH (%v). Demo will fail on command execution.", err)
	}

	// Create the traditional demo server
	server := newDemoServer()

	go func() {
		for range time.Tick(30 * time.Second) {
			server.cleanup()
		}
	}()

	// Setup the investor demo control plane
	investorDemoSetup := investordemo.SetupDemoEnvironment()

	logger := slog.Default()
	obsCfg := demoobs.Config{
		OTLPEndpoint: *otlpEndpoint,
		SIEMEndpoint: *siemEndpoint,
		SIEMFormat:   *siemFormat,
		TenantID:     *tenantID,
	}

	var siem *demoobs.SIEMForwarder
	if obsCfg.HasSIEM() {
		siem = demoobs.NewSIEMForwarder(
			obsCfg.SIEMEndpoint,
			obsCfg.SIEMFormatValue(),
			demoobs.WithTenant(obsCfg.TenantID),
			demoobs.WithLogger(logger),
		)
		defer siem.Close()
		investorDemoSetup.AuditLedger.SetObserver(siem)
	}

	var tracer *observability.Tracer
	var otlpExp observability.Exporter
	if obsCfg.HasOTLP() {
		tracer = demoobs.NewDemoTracer()
		otlpExp = observability.NewOTLPHTTPExporter(obsCfg.OTLPEndpoint)
	}

	apiServer := investordemo.NewAPIServer(investorDemoSetup)

	// Register existing WebSocket handlers
	http.HandleFunc("/ws", server.handleWS)
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Register investor demo API handlers
	http.Handle("/api/", apiServer)

	// Serve the investor demo dashboard and static files
	http.HandleFunc("/", handleDashboard)
	http.HandleFunc("/dashboard", handleDashboard)
	http.HandleFunc("/index.html", handleDashboard)

	var handler http.Handler = http.DefaultServeMux
	if tracer != nil && otlpExp != nil {
		handler = demoobs.TracingMiddleware(tracer, otlpExp, logger)(handler)
	}

	fmt.Printf("NAEOS Demo Server (with Investor Demo) listening on %s\n", *addr)
	fmt.Printf("  - Traditional WebSocket demo: %s\n", websocketURL)
	fmt.Printf("  - Investor Demo Dashboard: %s\n", dashboardURL)
	fmt.Printf("  - Investor Demo API: %s\n", apiURL)
	if siem != nil {
		fmt.Printf("  - SIEM forwarding: %s (%s)\n", obsCfg.SIEMEndpoint, obsCfg.SIEMFormatName())
	}
	if otlpExp != nil {
		fmt.Printf("  - OTLP tracing: %s/v1/traces\n", obsCfg.OTLPEndpoint)
	}

	log.Fatal(http.ListenAndServe(*addr, handler))
}

// demoURLs derives browser-connectable URLs from the server's listen address.
// Wildcard bind addresses are presented as localhost because they are not
// valid destination addresses for a local browser.
func demoURLs(listenAddr string) (dashboardURL, apiURL, websocketURL string, err error) {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "", "", "", fmt.Errorf("parse host and port: %w", err)
	}
	if port == "" {
		return "", "", "", fmt.Errorf("listen port is empty")
	}
	if host == "" {
		host = "localhost"
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		host = "localhost"
	}

	hostPort := net.JoinHostPort(host, port)
	httpBase := url.URL{Scheme: "http", Host: hostPort}
	websocketBase := url.URL{Scheme: "ws", Host: hostPort}

	return httpBase.String() + "/", httpBase.String() + "/api/", websocketBase.String() + "/ws", nil
}

// handleDashboard serves the investor demo dashboard HTML
func handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/dashboard" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeFile(w, r, "cmd/naeos-demo/dashboard.html")
}
