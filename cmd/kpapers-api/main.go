package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode"

	_ "golang.org/x/crypto/x509roots/fallback"

	"github.com/kiberdruzhinnik/kpapers/internal/auth"
	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/db"
	"github.com/kiberdruzhinnik/kpapers/internal/httpapi"
	"github.com/kiberdruzhinnik/kpapers/internal/logging"
	"github.com/kiberdruzhinnik/kpapers/internal/pdf"
	"github.com/kiberdruzhinnik/kpapers/internal/proxy"
	"github.com/kiberdruzhinnik/kpapers/internal/services"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, input io.Reader, stdout, stderr io.Writer) int {
	return runWithServe(args, input, stdout, stderr, serve)
}

func runWithServe(args []string, input io.Reader, stdout, stderr io.Writer, serveFn func() error) int {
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
	logging.InitWithWriter(stdout)
	if err := serveFn(); err != nil {
		logging.InitializationFailed(err)
		return 1
	}
	return 0
}

func serve() error {
	runtime := config.InitializeRuntime()
	if err := proxy.ValidateSetting(runtime.ProxyURL); err != nil {
		return fmt.Errorf("invalid KPAPERS_PROXY_URL: %w", err)
	}
	database, err := db.ConnectAndMigrate(context.Background(), runtime.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := pdf.Initialize(); err != nil {
		return fmt.Errorf("initialize PDF engine: %w", err)
	}
	authentication, err := auth.FromConfig(*runtime)
	if err != nil {
		return err
	}
	processor := services.NativePDFProcessor{}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go services.RunScheduler(ctx, services.RefreshService{Database: database, Runtime: *runtime, Processor: processor})
	listener, err := net.Listen("tcp", "0.0.0.0:8080")
	if err != nil {
		return err
	}
	logging.Started(listener.Addr())
	server := &http.Server{Handler: httpapi.NewRouter(database, *runtime, authentication, processor), ReadHeaderTimeout: 10 * time.Second}
	serveError := make(chan error, 1)
	go func() { serveError <- server.Serve(listener) }()
	select {
	case err := <-serveError:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			return err
		}
		return nil
	}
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
