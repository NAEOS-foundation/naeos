// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/NAEOS-foundation/naeos/internal/dashboard"
	ws "github.com/NAEOS-foundation/naeos/internal/websocket"
)

var (
	dashPort string
)

func dashboardListenAddr(value string) (string, error) {
	if value == "" {
		value = "3000"
	}
	if !containsHostPortSeparator(value) {
		return net.JoinHostPort("127.0.0.1", value), nil
	}
	host, port, err := net.SplitHostPort(value)
	if err != nil {
		return "", fmt.Errorf("invalid dashboard listen address %q: %w", value, err)
	}
	if port == "" {
		return "", fmt.Errorf("dashboard listen address %q has no port", value)
	}
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return "", fmt.Errorf("dashboard only supports loopback listeners; got host %q", host)
		}
	}
	return net.JoinHostPort(host, port), nil
}

func containsHostPortSeparator(value string) bool {
	for _, r := range value {
		if r == ':' {
			return true
		}
	}
	return false
}

func dashboardAllowedOrigins(addr string) []string {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil
	}
	return []string{
		"http://localhost:" + port,
		"http://127.0.0.1:" + port,
		"http://[::1]:" + port,
	}
}

func dashboardReadOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newDashboardHTTPHandler(
	dash *dashboard.Dashboard,
	activity *dashboard.ActivityLog,
	health *dashboard.ComponentHealth,
	wsServer *ws.Server,
) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		dash.ServeHTTP(w, r)
	})

	apiHandler := dashboard.NewAPIHandler(dash, activity, health, dashboard.DefaultConfig())
	for _, path := range []string{"/api/stats", "/api/activity", "/api/health", "/api/settings"} {
		mux.Handle(path, dashboardReadOnly(apiHandler))
	}
	mux.HandleFunc("/ws", wsServer.HandleWebSocket)
	return mux
}

func newDashboardCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dashboard",
		Short: "Start NAEOS web dashboard",
		Long:  `Start the read-only NAEOS web dashboard. The listener is loopback-only.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			addr, err := dashboardListenAddr(dashPort)
			if err != nil {
				return err
			}
			dash, err := dashboard.New()
			if err != nil {
				return err
			}

			wsServer := ws.NewServer()
			wsServer.SetAllowedOrigins(dashboardAllowedOrigins(addr))
			go wsServer.Run()

			activity := dashboard.NewActivityLog(500)
			health := dashboard.NewComponentHealth()
			handler := newDashboardHTTPHandler(dash, activity, health, wsServer)

			broadcaster := ws.NewEventBroadcaster(wsServer)
			activity.SetLogCallback(func(entry dashboard.LogEntry) {
				level := string(entry.Level)
				if level == "" {
					level = "info"
				}
				broadcaster.LogMessage(level, entry.Message)
			})

			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			srv := &http.Server{
				Addr: addr, Handler: handler,
				ReadHeaderTimeout: 10 * time.Second,
				ReadTimeout:       15 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       60 * time.Second,
			}
			go func() {
				<-ctx.Done()
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = srv.Shutdown(shutdownCtx)
				wsServer.Stop()
			}()

			go func() {
				ticker := time.NewTicker(5 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						wsServer.Broadcast("stats_update", dashboard.GetStats())
					}
				}
			}()
			go func() {
				ticker := time.NewTicker(30 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						activity.Add(dashboard.LevelInfo, "Dashboard running")
					}
				}
			}()

			health.Set("Dashboard", dashboard.Healthy, "Running")
			health.Set("Parser", dashboard.Healthy, "Ready")
			health.Set("Compiler", dashboard.Healthy, "Ready")
			health.Set("MCP Server", dashboard.Degraded, "Stopped")

			fmt.Fprintf(cmd.OutOrStdout(), "NAEOS dashboard listening on %s (read-only)\n", addr)
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				return fmt.Errorf("dashboard server error: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dashPort, "port", "p", "3000", "loopback dashboard port")
	return cmd
}
