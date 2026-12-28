package main

import (
	"bytes"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func exec(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheckCLI(t *testing.T) {
	cart := `{"items":[{"description":"wifi router","hs_code":"8517.62"},{"description":"cotton t-shirt"}]}`
	file := writeTemp(t, "cart.json", cart)
	cases := []struct {
		name   string
		stdin  string
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{"stdin json", cart, []string{"check", "-"}, 0, `"outcome": "restricted"`, ""},
		{"file json", "", []string{"check", file}, 0, `"required_permits"`, ""},
		{"text after file", "", []string{"check", file, "--format", "text"}, 0, "Overall outcome: restricted", ""},
		{"text before file", "", []string{"check", "--format=text", file}, 0, "Required permits:", ""},
		{"strict", "", []string{"check", file, "--strict"}, 1, `"outcome": "restricted"`, ""},
		{"bad format", "", []string{"check", file, "--format", "xml"}, 2, "", "unknown format"},
		{"too many files", "", []string{"check", file, file}, 2, "", "at most one"},
		{"missing file", "", []string{"check", "/nonexistent/cart.json"}, 2, "", "read input"},
		{"invalid json", "{", []string{"check"}, 2, "", "invalid JSON input"},
		{"unknown field", `{"items":[],"x":1}`, []string{"check"}, 2, "", "unknown field"},
		{"invalid cart", `{"items":[]}`, []string{"check"}, 2, "", "at least one item"},
		{"unknown flag", "", []string{"check", "--bogus"}, 2, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errb := exec(t, tc.stdin, tc.args...)
			if code != tc.code {
				t.Fatalf("exit = %d, want %d\nstdout: %s\nstderr: %s", code, tc.code, out, errb)
			}
			if tc.stdout != "" && !strings.Contains(out, tc.stdout) {
				t.Fatalf("stdout missing %q:\n%s", tc.stdout, out)
			}
			if tc.stderr != "" && !strings.Contains(errb, tc.stderr) {
				t.Fatalf("stderr missing %q:\n%s", tc.stderr, errb)
			}
		})
	}
}

func TestRulesCLI(t *testing.T) {
	code, out, _ := exec(t, "", "rules")
	if code != 0 || !strings.Contains(out, "firearms") || !strings.Contains(out, "(sample)") {
		t.Fatalf("rules = %d\n%s", code, out)
	}
	code, out, _ = exec(t, "", "rules", "--format", "json")
	if code != 0 || !strings.Contains(out, `"status": "sample"`) {
		t.Fatalf("rules json = %d\n%s", code, out)
	}
	if code, _, errb := exec(t, "", "rules", "--format", "yaml"); code != 2 || !strings.Contains(errb, "unknown format") {
		t.Fatalf("rules bad format = %d %s", code, errb)
	}
}

func TestHelpVersionAndUnknown(t *testing.T) {
	if code, out, _ := exec(t, "", "help"); code != 0 || !strings.Contains(out, "Usage:") {
		t.Fatalf("help = %d", code)
	}
	if code, out, _ := exec(t, "", "version"); code != 0 || strings.TrimSpace(out) != version {
		t.Fatalf("version = %d %q", code, out)
	}
	if code, _, errb := exec(t, "", "frobnicate"); code != 2 || !strings.Contains(errb, "unknown command") {
		t.Fatalf("unknown = %d %s", code, errb)
	}
}

func TestRulesOverride(t *testing.T) {
	bad := writeTemp(t, "bad.json", `{"id":"x"}`)
	t.Setenv("COMPLIANCE_RULES", bad)
	if code, _, errb := exec(t, "", "rules"); code != 1 || !strings.Contains(errb, "load ruleset") {
		t.Fatalf("bad override = %d %s", code, errb)
	}
	t.Setenv("COMPLIANCE_RULES", filepath.Join(t.TempDir(), "missing.json"))
	if code, _, _ := exec(t, `{"items":[{"description":"rum"}]}`, "check"); code != 1 {
		t.Fatalf("missing override = %d", code)
	}
	custom := writeTemp(t, "custom.json", `{"id":"custom","version":"9","status":"sample","disclaimer":"sample","rules":[{"id":"widgets","title":"Widgets","outcome":"restricted","keywords":["widget"],"permits":["Widget permit"]}]}`)
	t.Setenv("COMPLIANCE_RULES", custom)
	code, out, errb := exec(t, `{"items":[{"description":"blue widget"}]}`, "check")
	if code != 0 || !strings.Contains(out, "Widget permit") {
		t.Fatalf("custom override = %d\n%s\n%s", code, out, errb)
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	return port
}

func TestServeAndHealthcheck(t *testing.T) {
	port := freePort(t)
	t.Setenv("PORT", port)
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://landedtt.example, *")
	t.Setenv("HTTP_READ_TIMEOUT", "7")
	t.Setenv("HTTP_WRITE_TIMEOUT", "9s")
	if code := probe(); code != 1 {
		t.Fatalf("probe before start = %d, want 1", code)
	}
	done := make(chan int, 1)
	go func() { done <- run(nil, strings.NewReader(""), os.Stdout, os.Stderr) }()
	deadline := time.Now().Add(5 * time.Second)
	for probe() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("server did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if code, _, _ := exec(t, "", "healthcheck"); code != 0 {
		t.Fatalf("healthcheck = %d", code)
	}
	if code, _, _ := exec(t, "", "--healthcheck"); code != 0 {
		t.Fatalf("--healthcheck = %d", code)
	}
	if code, _, _ := exec(t, "", "serve", "-healthcheck"); code != 0 {
		t.Fatalf("serve -healthcheck = %d", code)
	}
	resp, err := http.Post("http://127.0.0.1:"+port+"/api/v1/compliance/check", "application/json", strings.NewReader(`{"items":[{"description":"fireworks"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("check status = %d", resp.StatusCode)
	}
	p, _ := os.FindProcess(os.Getpid())
	if err := p.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("serve exit = %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestServeFailures(t *testing.T) {
	port := freePort(t)
	l, err := net.Listen("tcp", ":"+port)
	if err != nil {
		t.Skip("cannot bind port")
	}
	defer l.Close()
	t.Setenv("PORT", port)
	if code, _, _ := exec(t, "", "serve"); code != 1 {
		t.Fatalf("serve on busy port = %d, want 1", code)
	}
	t.Setenv("COMPLIANCE_RULES", filepath.Join(t.TempDir(), "missing.json"))
	if code, _, _ := exec(t, "", "serve"); code != 1 {
		t.Fatalf("serve with bad rules = %d, want 1", code)
	}
	if code, _, _ := exec(t, "", "serve", "--bogus"); code != 2 {
		t.Fatalf("serve bad flag = %d, want 2", code)
	}
}

func TestDurationAndAddr(t *testing.T) {
	t.Setenv("X_DUR", "")
	if duration("X_DUR", time.Second) != time.Second {
		t.Fatal("default")
	}
	t.Setenv("X_DUR", "3")
	if duration("X_DUR", time.Second) != 3*time.Second {
		t.Fatal("seconds")
	}
	t.Setenv("X_DUR", "250ms")
	if duration("X_DUR", time.Second) != 250*time.Millisecond {
		t.Fatal("duration")
	}
	t.Setenv("X_DUR", "junk")
	if duration("X_DUR", time.Second) != time.Second {
		t.Fatal("invalid")
	}
	t.Setenv("IMPORT_COMPLIANCE_ADDR", "127.0.0.1:1")
	if probe() != 1 {
		t.Fatal("probe on closed port should fail")
	}
}
