// Command import-compliance screens import carts against a sample set of
// Trinidad and Tobago import licensing, restricted and prohibited goods rules.
//
// Usage:
//
//	import-compliance serve                      # HTTP API (default)
//	import-compliance check [file|-] [--format json|text] [--strict]
//	import-compliance rules [--format json|text]
//	import-compliance healthcheck
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/natalia-79/caribbean-skybox-calc/services/import-compliance/internal/api"
	"github.com/natalia-79/caribbean-skybox-calc/services/import-compliance/internal/check"
	"github.com/natalia-79/caribbean-skybox-calc/services/import-compliance/internal/rules"
)

var version = "dev"

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func loadRuleset(stderr io.Writer) (*rules.Ruleset, error) {
	if path := env("COMPLIANCE_RULES", ""); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read rules override %s: %w", path, err)
		}
		return rules.Parse(raw)
	}
	return rules.Load()
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd = args[0]
		args = args[1:]
	}
	switch cmd {
	case "serve":
		return serve(args, stderr)
	case "check":
		return checkCmd(args, stdin, stdout, stderr)
	case "rules":
		return rulesCmd(args, stdout, stderr)
	case "healthcheck", "-healthcheck", "--healthcheck":
		return probe()
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	case "version", "--version":
		fmt.Fprintln(stdout, version)
		return 0
	}
	fmt.Fprintf(stderr, "unknown command %q\n", cmd)
	usage(stderr)
	return 2
}

func usage(w io.Writer) {
	fmt.Fprint(w, `import-compliance: screen import carts against sample T&T import compliance rules

Usage:
  import-compliance serve                         start the HTTP API (default port 8086)
  import-compliance check [file|-] [flags]        screen a JSON cart from a file or stdin
  import-compliance rules [--format json|text]    list the loaded rules
  import-compliance healthcheck                   probe the local /healthz endpoint

check flags:
  --format json|text   output format (default json)
  --strict             exit 1 when the cart is restricted, prohibited or needs review
`)
}

func serve(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	healthcheck := fs.Bool("healthcheck", false, "probe the local /healthz endpoint and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *healthcheck {
		return probe()
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	rs, err := loadRuleset(stderr)
	if err != nil {
		logger.Error("load ruleset", "error", err)
		return 1
	}
	addr := env("IMPORT_COMPLIANCE_ADDR", "")
	if addr == "" {
		addr = ":" + env("PORT", "8086")
	}
	origins := strings.Split(env("CORS_ALLOWED_ORIGINS", "*"), ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}
	cfg := api.Config{AllowedOrigins: origins, Version: env("APP_VERSION", version), Logger: logger}
	srv := api.NewServer(check.New(rs), cfg)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       duration("HTTP_READ_TIMEOUT", 10*time.Second),
		WriteTimeout:      duration("HTTP_WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	failed := make(chan struct{})
	go func() {
		logger.Info("import compliance listening", "addr", addr, "version", cfg.Version, "ruleset", rs.ID, "ruleset_version", rs.Version, "rules", len(rs.Rules))
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			close(failed)
		}
	}()
	select {
	case <-ctx.Done():
	case <-failed:
		return 1
	}
	stop()
	srv.SetReady(false)
	logger.Info("shutdown signal received")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), duration("SHUTDOWN_TIMEOUT", 15*time.Second))
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		return 1
	}
	logger.Info("server stopped")
	return 0
}

func checkCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "json", "output format: json or text")
	strict := fs.Bool("strict", false, "exit 1 when the cart is not clear")
	// Allow flags before or after the file argument.
	var files []string
	reordered := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(a, "-") && a != "-":
			reordered = append(reordered, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && name == "format" && i+1 < len(args) {
				i++
				reordered = append(reordered, args[i])
			}
		default:
			files = append(files, a)
		}
	}
	if err := fs.Parse(reordered); err != nil {
		return 2
	}
	if len(files) > 1 {
		fmt.Fprintln(stderr, "check accepts at most one input file")
		return 2
	}
	if *format != "json" && *format != "text" {
		fmt.Fprintf(stderr, "unknown format %q (want json or text)\n", *format)
		return 2
	}
	var raw []byte
	var err error
	if len(files) == 0 || files[0] == "-" {
		raw, err = io.ReadAll(io.LimitReader(stdin, api.MaxBodyBytes+1))
	} else {
		raw, err = os.ReadFile(files[0])
	}
	if err != nil {
		fmt.Fprintln(stderr, "read input:", err)
		return 2
	}
	if len(raw) > api.MaxBodyBytes {
		fmt.Fprintln(stderr, "input too large")
		return 2
	}
	rs, err := loadRuleset(stderr)
	if err != nil {
		fmt.Fprintln(stderr, "load ruleset:", err)
		return 1
	}
	var req check.Request
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		fmt.Fprintln(stderr, "invalid JSON input:", err)
		return 2
	}
	res, err := check.New(rs).Check(req)
	if err != nil {
		var ve *check.ValidationError
		if errors.As(err, &ve) {
			for _, p := range ve.Problems {
				fmt.Fprintln(stderr, "invalid request:", p)
			}
			return 2
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return 1
		}
	} else {
		writeText(stdout, res)
	}
	if *strict && res.Outcome != rules.OutcomeClear {
		return 1
	}
	return 0
}

func writeText(w io.Writer, res *check.Result) {
	fmt.Fprintf(w, "Ruleset: %s %s (%s)\n", res.Ruleset.ID, res.Ruleset.Version, res.Ruleset.Status)
	fmt.Fprintf(w, "Overall outcome: %s\n", res.Outcome)
	fmt.Fprintf(w, "Items: %d (clear %d, review %d, restricted %d, prohibited %d)\n\n",
		res.Summary.Items, res.Summary.Clear, res.Summary.Review, res.Summary.Restricted, res.Summary.Prohibited)
	for _, it := range res.Items {
		label := it.Description
		if label == "" {
			label = it.HSCode
		}
		fmt.Fprintf(w, "[%d] %s", it.Index, label)
		if it.HSCode != "" && it.Description != "" {
			fmt.Fprintf(w, " (HS %s)", it.HSCode)
		}
		fmt.Fprintf(w, ": %s\n", it.Outcome)
		for _, m := range it.MatchedRules {
			fmt.Fprintf(w, "    - %s [%s] via %s\n", m.Title, m.Outcome, strings.Join(m.MatchedBy, ", "))
			if len(m.Permits) > 0 {
				fmt.Fprintf(w, "      permits: %s\n", strings.Join(m.Permits, "; "))
			}
			if len(m.Agencies) > 0 {
				fmt.Fprintf(w, "      agencies: %s\n", strings.Join(m.Agencies, "; "))
			}
		}
		for _, warn := range it.Warnings {
			fmt.Fprintf(w, "    ! %s\n", warn)
		}
	}
	if len(res.Permits) > 0 {
		fmt.Fprintln(w, "\nRequired permits:")
		for _, p := range res.Permits {
			fmt.Fprintf(w, "  - %s (items %v)\n", p.Permit, p.Items)
		}
	}
	fmt.Fprintln(w, "\nWarnings:")
	for _, warn := range res.Warnings {
		fmt.Fprintf(w, "  - %s\n", warn)
	}
	fmt.Fprintln(w, "\nChecklist:")
	for _, c := range res.Checklist {
		fmt.Fprintf(w, "  [ ] %s\n", c)
	}
	fmt.Fprintf(w, "\n%s\n", res.Ruleset.Disclaimer)
}

func rulesCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("rules", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: json or text")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rs, err := loadRuleset(stderr)
	if err != nil {
		fmt.Fprintln(stderr, "load ruleset:", err)
		return 1
	}
	switch *format {
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rs)
	case "text":
		fmt.Fprintf(stdout, "Ruleset %s %s (%s), %d rules\n", rs.ID, rs.Version, rs.Status, len(rs.Rules))
		for _, r := range rs.Rules {
			fmt.Fprintf(stdout, "  %-20s %-10s %s\n", r.ID, r.Outcome, r.Title)
		}
		fmt.Fprintf(stdout, "\n%s\n", rs.Disclaimer)
	default:
		fmt.Fprintf(stderr, "unknown format %q (want json or text)\n", *format)
		return 2
	}
	return 0
}

func duration(key string, def time.Duration) time.Duration {
	v := env(key, "")
	if v == "" {
		return def
	}
	if secs, err := strconv.Atoi(v); err == nil {
		return time.Duration(secs) * time.Second
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	return def
}

// probe performs an HTTP GET against the local health endpoint.
func probe() int {
	port := env("PORT", "8086")
	if addr := env("IMPORT_COMPLIANCE_ADDR", ""); addr != "" {
		if _, p, err := net.SplitHostPort(addr); err == nil && p != "" {
			port = p
		}
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%s/healthz", port))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
