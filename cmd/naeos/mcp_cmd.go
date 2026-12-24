// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/NAEOS-foundation/naeos/internal/compiler"
	contextbundle "github.com/NAEOS-foundation/naeos/internal/context/bundle"
	"github.com/NAEOS-foundation/naeos/internal/mcp"
)

func mcpListenAddr(port int) string {
	return fmt.Sprintf("127.0.0.1:%d", port)
}

func newMCPCommand() *cobra.Command {
	var port int

	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Start MCP (Model Context Protocol) server",
		Long: `Start an MCP server that exposes NAEOS tools to AI agents.

The server implements the Model Context Protocol and provides:
  Tools:
    - parse_spec: Parse a NAEOS specification
    - validate_spec: Validate a specification
    - generate_context: Generate AI context bundle
    - compile_spec: Compile spec to AI instruction sets
    - explain_concept: Explain NAEOS concepts
  Resources (naeos:// scheme):
    - naeos://docs/{concept}: NAEOS concept documentation
    - naeos://artifacts/{path}: Artifact contents from the store
    - naeos://jobs/{id}: Pipeline job status
  Prompts:
    - review-spec, enrich-spec, explain-architecture, generate-spec

The server listens on loopback by default.

Example:
  naeos mcp --port 8080
  naeos mcp`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			compiler := compiler.New()
			bundle := contextbundle.NewGenerator(nil)
			server := mcp.NewServer(compiler, bundle)

			addr := mcpListenAddr(port)
			fmt.Fprintf(cmd.OutOrStdout(), "NAEOS MCP server starting on %s (loopback only)\n", addr)
			fmt.Fprintf(cmd.OutOrStdout(), "Tools, resources (docs/artifacts/jobs), and prompts: review-spec, enrich-spec, explain-architecture, generate-spec\n")
			fmt.Fprintf(cmd.OutOrStdout(), "Health check: http://localhost:%d/health\n", port)

			srv := &http.Server{
				Addr:              addr,
				Handler:           server.Handler(),
				ReadHeaderTimeout: 10 * time.Second,
				ReadTimeout:       15 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       60 * time.Second,
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			go func() {
				<-ctx.Done()
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = srv.Shutdown(shutdownCtx)
			}()

			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				return fmt.Errorf("MCP server error: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "MCP server stopped.")
			return nil
		},
	}

	cmd.Flags().IntVar(&port, "port", 3000, "loopback port for MCP server")
	return cmd
}
