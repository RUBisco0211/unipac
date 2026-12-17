package util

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
	askpassFlag      = "--unipac-askpass"
	askpassTokenEnv  = "UNIPAC_ASKPASS_TOKEN"
	askpassPromptEnv = "UNIPAC_ASKPASS_PROMPT"
)

// ErrElevationCancelled reports that the user declined or cancelled an
// administrator privilege request.
var ErrElevationCancelled = errors.New("elevation cancelled")

// ErrElevationUnsupported reports that this platform has no native password
// prompt for non-interactive sudo elevation.
var ErrElevationUnsupported = errors.New("elevation prompt not supported on this platform")

// ElevationRequest describes a running package action that asked for elevated
// privileges. It carries only user-facing facts about the task — never
// manager-specific command details — so the UI handles elevation uniformly for
// every package manager.
type ElevationRequest struct {
	Action  string
	Package string
	Manager string
	Prompt  string
	Attempt int
	// Retry is true only when the command explicitly reported an authentication
	// rejection (e.g. sudo's "Sorry, try again") before this prompt, rather than
	// on a second unrelated privileged call within the same command.
	Retry bool
}

// ElevationHandler answers an elevation request for a running command. It
// returns the password to feed to the elevating tool, or an error (such as
// ErrElevationCancelled) when the user declines or the context ends.
type ElevationHandler func(ctx context.Context, req ElevationRequest) (string, error)

type elevationConfig struct {
	base    ElevationRequest
	handler ElevationHandler
}

type elevationKey struct{}

// WithElevation attaches a generic privilege-elevation handler to ctx. Any
// command executed through Run / RunAllowExitCodes with this context receives a
// temporary SUDO_ASKPASS helper wired back to handler, without the caller or
// adapter knowing which tool might invoke sudo.
func WithElevation(ctx context.Context, req ElevationRequest, handler ElevationHandler) context.Context {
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

// askpassExecutable resolves the binary the SUDO_ASKPASS wrapper execs. Tests
// may override it when exercising the protocol without spawning the test binary.
var askpassExecutable = os.Executable

// askpassServer exposes a one-command Unix domain socket and a 0700 wrapper
// script for SUDO_ASKPASS. The helper is created on demand and removed as soon
// as the command exits.
type askpassServer struct {
	dir        string
	scriptPath string
	ln         net.Listener
	cancel     context.CancelFunc
	mu         sync.Mutex
	closed     bool
	conns      map[net.Conn]struct{}
	rejected   atomic.Bool
	wg         sync.WaitGroup
	closeOnce  sync.Once
}

// markRejected records that the elevating tool explicitly rejected the previous
// credential (for example, sudo printing "Sorry, try again").
func (s *askpassServer) markRejected() {
	s.rejected.Store(true)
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

func startAskpass(ctx context.Context, cfg elevationConfig) (*askpassServer, error) {
	exe, err := askpassExecutable()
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
		shellSingleQuote(askpassFlag),
		shellSingleQuote(sockPath),
	)
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		_ = ln.Close()
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("write askpass script: %w", err)
	}

	srvCtx, srvCancel := context.WithCancel(ctx)
	srv := &askpassServer{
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

func (s *askpassServer) trackConn(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.conns[conn] = struct{}{}
	return true
}

func (s *askpassServer) untrackConn(conn net.Conn) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
}

func (s *askpassServer) handleConn(ctx context.Context, conn net.Conn, expectedToken string, cfg elevationConfig, attempts *atomic.Int32) {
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
	req.Retry = s.rejected.Swap(false)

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

func (s *askpassServer) Close() {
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

func isElevationRejection(line string) bool {
	lower := strings.ToLower(StripANSI(line))
	return strings.Contains(lower, "sorry, try again") ||
		strings.Contains(lower, "incorrect password")
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// HandleAskpass runs the SUDO_ASKPASS client mode when the app binary is
// invoked with "--unipac-askpass <socket>". Call it at the very start of main()
// before initializing any UI or storage. It returns true if it handled the
// invocation (and exits the process with status 0 on success or 1 on failure).
func HandleAskpass(args []string) bool {
	if len(args) != 2 || args[0] != askpassFlag {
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
		return "", ErrElevationCancelled
	}
	return reply.Secret, nil
}
