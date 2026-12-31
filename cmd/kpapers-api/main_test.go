package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/auth"
)

func TestStartupFailureEmitsOnePlainTextErrorLineToStdout(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runWithServe(nil, strings.NewReader(""), &stdout, &stderr, func() error {
		return errors.New("database unavailable")
	})
	if code != 1 || stderr.Len() != 0 {
		t.Fatalf("startup failure returned code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	assertPlainTextStartupFailure(t, stdout.String())
}

func TestStartupFailureSubprocessHelper(t *testing.T) {
	if os.Getenv("KPAPERS_API_TEST_HELPER") != "startup-failure" {
		return
	}
	code := runWithServe(nil, strings.NewReader(""), os.Stdout, os.Stderr, func() error {
		return errors.New("database unavailable")
	})
	os.Exit(code)
}

func TestStartupFailureSubprocessExitsOneWithPlainTextOnlyOnStdout(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestStartupFailureSubprocessHelper$")
	command.Env = make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "KPAPERS_API_TEST_HELPER=") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, "KPAPERS_API_TEST_HELPER=startup-failure")
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 1 || stderr.Len() != 0 {
		t.Fatalf("startup subprocess returned err=%v stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	assertPlainTextStartupFailure(t, stdout.String())
}

func assertPlainTextStartupFailure(t *testing.T, output string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 1 {
		t.Fatalf("startup failure wrote %d stdout lines: %q", len(lines), output)
	}
	line := lines[0]
	if strings.HasPrefix(line, "{") {
		t.Fatalf("startup failure log is JSON, want plain text: %q", line)
	}
	for _, want := range []string{"level=ERROR", `msg="API initialization failed"`, "event=api_initialization_failed", `error="database unavailable"`} {
		if !strings.Contains(line, want) {
			t.Errorf("startup failure line %q does not contain %q", line, want)
		}
	}
}

func TestHashPasswordFlagReadsOneLineAndPrintsPHC(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--hash-password"}, strings.NewReader("correct horse\r\nignored second line\n"), &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("run returned code=%d stderr=%q", code, stderr.String())
	}
	phc := strings.TrimSuffix(stdout.String(), "\n")
	if strings.Contains(phc, "\n") || !auth.VerifyPassword("correct horse", phc) {
		t.Fatalf("hash output did not verify or included extra lines: %q", stdout.String())
	}
}

func TestHashPasswordFlagRejectsEmptyInputWithExactStderr(t *testing.T) {
	for _, input := range []string{"", "\n", "\r\n", " \t\r\n"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{"--hash-password"}, strings.NewReader(input), &stdout, &stderr)
		if code != 1 || stdout.Len() != 0 || stderr.String() != "kpapers-api: password must not be empty\n" {
			t.Errorf("empty input %q returned code=%d stdout=%q stderr=%q", input, code, stdout.String(), stderr.String())
		}
	}
}

func TestHashPasswordFlagReportsReadFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--hash-password"}, failingReader{}, &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "kpapers-api: could not read password: ") {
		t.Fatalf("read failure returned code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestHealthcheckFlagSucceedsOnAny2xxAndWritesNoOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	t.Setenv("HEALTHCHECK_URL", server.URL)
	var stdout, stderr bytes.Buffer
	code := run([]string{"--healthcheck"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 || stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("healthy run returned code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestHealthcheckFlagReturnsExactStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	t.Setenv("HEALTHCHECK_URL", server.URL)
	var stdout, stderr bytes.Buffer
	code := run([]string{"--healthcheck"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 || stderr.String() != "kpapers-api: API health check failed with status 503 Service Unavailable\n" {
		t.Fatalf("unhealthy run returned code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestHealthcheckFlagReportsConnectionFailure(t *testing.T) {
	t.Setenv("HEALTHCHECK_URL", "http://127.0.0.1:1/healthz")
	var stdout, stderr bytes.Buffer
	code := run([]string{"--healthcheck"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "kpapers-api: health check request failed: ") {
		t.Fatalf("connection failure returned code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestHashPasswordFlagTakesPrecedence(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--healthcheck", "--hash-password"}, strings.NewReader("password\n"), &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 || !auth.VerifyPassword("password", strings.TrimSpace(stdout.String())) {
		t.Fatalf("flag precedence returned code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("input failed") }

var _ io.Reader = failingReader{}
