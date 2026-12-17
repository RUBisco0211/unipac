package elevation

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	// AskpassFlag is the CLI flag passed to the SUDO_ASKPASS helper binary.
	AskpassFlag      = "--unipac-askpass"
	askpassTokenEnv  = "UNIPAC_ASKPASS_TOKEN"
	askpassPromptEnv = "UNIPAC_ASKPASS_PROMPT"
)

// ErrCancelled reports that the user declined or cancelled an administrator
// privilege request.
var ErrCancelled = errors.New("elevation cancelled")

// ErrUnsupported reports that this platform has no native password prompt for
// non-interactive sudo elevation.
var ErrUnsupported = errors.New("elevation prompt not supported on this platform")

// Request describes a running package action that asked for elevated
// privileges. It carries only user-facing facts about the task — never
// manager-specific command details — so the UI handles elevation uniformly for
// every package manager.
type Request struct {
	Action  string
	Package string
	Manager string
	Prompt  string
	Attempt int
}

// Handler answers an elevation request for a running command. It returns the
// password to feed to the elevating tool, or an error (such as ErrCancelled)
// when the user declines or the context ends.
type Handler func(ctx context.Context, req Request) (string, error)

type elevationConfig struct {
	base    Request
	handler Handler
}

type elevationKey struct{}

// With attaches a generic privilege-elevation handler to ctx. Any command
// executed through util.Run / util.RunAllowExitCodes with this context receives
// a temporary SUDO_ASKPASS helper wired back to handler, without the caller or
// adapter knowing which tool might invoke sudo.
func With(ctx context.Context, req Request, handler Handler) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if handler == nil {
		return ctx
	}
	return context.WithValue(ctx, elevationKey{}, elevationConfig{
		base:    req,
		handler: handler,
	})
}

// Has reports whether ctx carries an elevation handler.
func Has(ctx context.Context) bool {
	_, ok := elevationFrom(ctx)
	return ok
}

// Clear removes any elevation handler from ctx.
func Clear(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	if !Has(ctx) {
		return ctx
	}
	return context.WithValue(ctx, elevationKey{}, elevationConfig{})
}

func elevationFrom(ctx context.Context) (elevationConfig, bool) {
	if ctx == nil {
		return elevationConfig{}, false
	}
	cfg, ok := ctx.Value(elevationKey{}).(elevationConfig)
	return cfg, ok && cfg.handler != nil
}

type askpassPayload struct {
	Token  string `json:"token"`
	Prompt string `json:"prompt"`
}

type askpassReply struct {
	OK     bool   `json:"ok"`
	Secret string `json:"secret,omitempty"`
}

var (
	askpassExecMu     sync.RWMutex
	askpassExecutable = os.Executable
)

// SetAskpassExecutable overrides how the SUDO_ASKPASS wrapper resolves the
// helper binary and returns a function that restores the previous resolver.
// Passing nil resets to os.Executable. Intended for tests.
func SetAskpassExecutable(fn func() (string, error)) func() {
	if fn == nil {
		fn = os.Executable
	}
	askpassExecMu.Lock()
	prev := askpassExecutable
	askpassExecutable = fn
	askpassExecMu.Unlock()
	return func() {
		askpassExecMu.Lock()
		askpassExecutable = prev
		askpassExecMu.Unlock()
	}
}

func resolveAskpassExecutable() (string, error) {
	askpassExecMu.RLock()
	fn := askpassExecutable
	askpassExecMu.RUnlock()
	return fn()
}

// AskpassServer exposes a one-command Unix domain socket and a 0700 wrapper
// script for SUDO_ASKPASS. The helper is created on demand and removed as soon
// as the command exits.
type AskpassServer struct {
	dir        string
	scriptPath string
	ln         net.Listener
	cancel     context.CancelFunc
	mu         sync.Mutex
	closed     bool
	conns      map[net.Conn]struct{}
	wg         sync.WaitGroup
	closeOnce  sync.Once
}

func askpassTempBase() string {
	// Unix domain socket paths on macOS are capped at 104 bytes; fall back to
	// /tmp when the ambient TMPDIR is long enough to risk exceeding that limit.
	tmp := os.TempDir()
	if len(tmp) > 64 {
		if info, err := os.Stat("/tmp"); err == nil && info.IsDir() {
			return "/tmp"
		}
	}
	return tmp
}

// ScriptPath returns the path to the generated SUDO_ASKPASS wrapper script.
func (s *AskpassServer) ScriptPath() string {
	return s.scriptPath
}

// StartAskpass starts a temporary SUDO_ASKPASS server if ctx carries an
// elevation handler. It returns (nil, nil) when elevation is not configured.
func StartAskpass(ctx context.Context) (*AskpassServer, error) {
	cfg, ok := elevationFrom(ctx)
	if !ok {
		return nil, nil
	}
	return startAskpass(ctx, cfg)
}

func startAskpass(ctx context.Context, cfg elevationConfig) (*AskpassServer, error) {
	exe, err := resolveAskpassExecutable()
	if err != nil {
		return nil, fmt.Errorf("resolve executable for askpass: %w", err)
	}
	dir, err := os.MkdirTemp(askpassTempBase(), "unipac-askpass-*")
	if err != nil {
		return nil, fmt.Errorf("create askpass dir: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("chmod askpass dir: %w", err)
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("generate askpass token: %w", err)
	}
	token := hex.EncodeToString(tokenBytes)

	sockPath := filepath.Join(dir, "askpass.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("listen askpass socket: %w", err)
	}
	_ = os.Chmod(sockPath, 0o600)

	// sudo resets the environment by default, so the 0700 wrapper passes the
	// token via its own environment and execs the app binary directly.
	scriptPath := filepath.Join(dir, "askpass.sh")
	script := fmt.Sprintf("#!/bin/sh\n%s=%s %s=\"$*\" exec %s %s %s\n",
		askpassTokenEnv, shellSingleQuote(token),
		askpassPromptEnv,
		shellSingleQuote(exe),
		shellSingleQuote(AskpassFlag),
		shellSingleQuote(sockPath),
	)
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		_ = ln.Close()
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("write askpass script: %w", err)
	}

	srvCtx, srvCancel := context.WithCancel(ctx)
	srv := &AskpassServer{
		dir:        dir,
		scriptPath: scriptPath,
		ln:         ln,
		cancel:     srvCancel,
		conns:      make(map[net.Conn]struct{}),
	}
	var attempts atomic.Int32
	srv.wg.Add(1)
	go func() {
		defer srv.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			if !srv.trackConn(conn) {
				_ = conn.Close()
				return
			}
			srv.handleConn(srvCtx, conn, token, cfg, &attempts)
			srv.untrackConn(conn)
		}
	}()
	return srv, nil
}

func (s *AskpassServer) trackConn(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.conns[conn] = struct{}{}
	return true
}

func (s *AskpassServer) untrackConn(conn net.Conn) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
}

func (s *AskpassServer) handleConn(ctx context.Context, conn net.Conn, expectedToken string, cfg elevationConfig, attempts *atomic.Int32) {
	defer func() { _ = conn.Close() }()

	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return
	}
	var payload askpassPayload
	if err := json.Unmarshal(line, &payload); err != nil || payload.Token != expectedToken {
		_ = writeAskpassReply(conn, askpassReply{OK: false})
		return
	}

	req := cfg.base
	req.Prompt = strings.TrimSpace(payload.Prompt)
	req.Attempt = int(attempts.Add(1))

	secret, err := cfg.handler(ctx, req)
	if err != nil {
		_ = writeAskpassReply(conn, askpassReply{OK: false})
		return
	}
	_ = writeAskpassReply(conn, askpassReply{OK: true, Secret: secret})
}

func writeAskpassReply(conn net.Conn, reply askpassReply) error {
	data, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = conn.Write(data)
	return err
}

func (s *AskpassServer) Close() {
	s.closeOnce.Do(func() {
		s.cancel()
		s.mu.Lock()
		s.closed = true
		for conn := range s.conns {
			_ = conn.Close()
		}
		s.mu.Unlock()
		_ = s.ln.Close()
		s.wg.Wait()
		_ = os.RemoveAll(s.dir)
	})
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// HandleAskpass runs the SUDO_ASKPASS client mode when the app binary is
// invoked with "--unipac-askpass <socket>". Call it at the very start of main()
// before initializing any UI or storage. It returns true if it handled the
// invocation (and exits the process with status 0 on success or 1 on failure).
func HandleAskpass(args []string) bool {
	if len(args) != 2 || args[0] != AskpassFlag {
		return false
	}
	secret, err := requestAskpass(args[1], os.Getenv(askpassTokenEnv), os.Getenv(askpassPromptEnv))
	if err != nil {
		os.Exit(1)
	}
	if _, err := fmt.Fprintln(os.Stdout, secret); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
	return true
}

func requestAskpass(sockPath, token, prompt string) (string, error) {
	if sockPath == "" || token == "" {
		return "", errors.New("missing askpass parameters")
	}
	conn, err := net.Dial("unix", sockPath)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close() }()

	data, err := json.Marshal(askpassPayload{Token: token, Prompt: prompt})
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if _, err := conn.Write(data); err != nil {
		return "", err
	}

	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return "", err
	}
	var reply askpassReply
	if err := json.Unmarshal(line, &reply); err != nil {
		return "", err
	}
	if !reply.OK {
		return "", ErrCancelled
	}
	return reply.Secret, nil
}
