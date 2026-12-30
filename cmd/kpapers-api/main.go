package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/kiberdruzhinnik/kpapers/internal/auth"
	"github.com/kiberdruzhinnik/kpapers/internal/config"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, input io.Reader, stdout, stderr io.Writer) int {
	if hasFlag(args, "--hash-password") {
		if err := hashPassword(input, stdout); err != nil {
			_, _ = fmt.Fprintf(stderr, "kpapers-api: %s\n", err)
			return 1
		}
		return 0
	}
	if hasFlag(args, "--healthcheck") {
		client := healthcheckClient()
		defer client.CloseIdleConnections()
		if err := checkHealth(client, config.FromEnv().HealthcheckURL); err != nil {
			_, _ = fmt.Fprintf(stderr, "kpapers-api: %s\n", err)
			return 1
		}
		return 0
	}
	return 0
}

func hasFlag(args []string, flag string) bool {
	for _, arg := range args {
		if arg == flag {
			return true
		}
	}
	return false
}

func hashPassword(input io.Reader, stdout io.Writer) error {
	line, err := bufio.NewReader(input).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("could not read password: %w", err)
	}
	password := strings.TrimRightFunc(line, unicode.IsSpace)
	if password == "" {
		return errors.New("password must not be empty")
	}
	phc, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("could not hash password: %w", err)
	}
	_, err = fmt.Fprintln(stdout, phc)
	return err
}

func healthcheckClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &http.Client{Transport: transport, Timeout: 30 * time.Second}
}

func checkHealth(client *http.Client, endpoint string) error {
	response, err := client.Get(endpoint)
	if err != nil {
		return fmt.Errorf("health check request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("API health check failed with status %s", response.Status)
	}
	return nil
}
