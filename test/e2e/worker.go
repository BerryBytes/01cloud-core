//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"k8s.io/apimachinery/pkg/util/wait"
)

const workerReadyLine = "Client service listening for pubsub message"

// workerEnvFile is the committed, non-secret base configuration for the worker.
var workerEnvFile = filepath.Join("testdata", "worker.env")

// loadWorkerEnv parses testdata/worker.env (KEY=VALUE lines, # comments).
func loadWorkerEnv() (map[string]string, error) {
	f, err := os.Open(workerEnvFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s: bad line %q", workerEnvFile, line)
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out, sc.Err()
}

// workerEnvValue returns one value from testdata/worker.env (empty if missing).
func workerEnvValue(key string) string {
	m, err := loadWorkerEnv()
	if err != nil {
		return ""
	}
	return m[key]
}

// syncBuffer is a goroutine-safe append-only log buffer.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func (s *syncBuffer) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Len()
}

// Worker is the 01cloud-core binary under test.
type Worker struct {
	Bin     string
	Dir     string // working directory; holds .env
	LogPath string

	cmd     *exec.Cmd
	logFile *os.File
	log     syncBuffer
	done    chan struct{}
	exitErr error
}

// BuildWorker compiles the repository's main package into tmp. E2E_RACE=1 adds -race.
func BuildWorker(ctx context.Context, repoRoot, tmp string) (*Worker, error) {
	dir := filepath.Join(tmp, "worker")
	if err := os.MkdirAll(filepath.Join(dir, "home"), 0o755); err != nil {
		return nil, err
	}
	w := &Worker{Bin: filepath.Join(dir, "01cloud-core"), Dir: dir, LogPath: filepath.Join(dir, "worker.log")}
	args := []string{"build", "-o", w.Bin}
	if os.Getenv("E2E_RACE") == "1" {
		args = append(args, "-race")
	}
	args = append(args, ".")
	if _, err := run(ctx, repoRoot, "go", args...); err != nil {
		return nil, err
	}
	return w, nil
}

// Start writes .env (static file + extra) and launches the worker with CWD = w.Dir.
// The process environment is built from scratch so a developer's shell (MESSAGE_TYPE,
// KUBECONFIG, GOOGLE_APPLICATION_CREDENTIALS, ...) cannot leak in; godotenv never overrides
// variables that are already set.
func (w *Worker) Start(ctx context.Context, extra map[string]string) error {
	vals, err := loadWorkerEnv()
	if err != nil {
		return err
	}
	for k, v := range extra {
		vals[k] = v
	}
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var dotenv strings.Builder
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + filepath.Join(w.Dir, "home")}
	for _, k := range keys {
		fmt.Fprintf(&dotenv, "%s=%s\n", k, vals[k])
		env = append(env, k+"="+vals[k])
	}
	if err := os.WriteFile(filepath.Join(w.Dir, ".env"), []byte(dotenv.String()), 0o600); err != nil {
		return err
	}
	w.logFile, err = os.Create(w.LogPath)
	if err != nil {
		return err
	}
	// Not CommandContext: the worker must outlive Up's context and is stopped by Stop.
	w.cmd = exec.Command(w.Bin)
	w.cmd.Dir = w.Dir
	w.cmd.Env = env
	out := io.MultiWriter(w.logFile, &w.log)
	w.cmd.Stdout, w.cmd.Stderr = out, out
	w.cmd.SysProcAttr = workerSysProcAttr()
	if err := w.cmd.Start(); err != nil {
		return err
	}
	logf("worker started (pid %d), log %s", w.cmd.Process.Pid, w.LogPath)
	w.done = make(chan struct{})
	go func() {
		w.exitErr = w.cmd.Wait()
		close(w.done)
	}()
	return nil
}

// Exited reports whether the worker process has terminated, with its exit error.
func (w *Worker) Exited() (bool, error) {
	if w.done == nil {
		return false, nil
	}
	select {
	case <-w.done:
		return true, w.exitErr
	default:
		return false, nil
	}
}

// WaitReady waits for the startup log line and for a consumer on every queue. The log line
// alone is not enough: main.go prints it before the subscribe goroutines finish.
func (w *Worker) WaitReady(ctx context.Context, bus *Bus, timeout time.Duration, queues []string) error {
	err := wait.PollUntilContextTimeout(ctx, 500*time.Millisecond, timeout, true, func(context.Context) (bool, error) {
		if exited, err := w.Exited(); exited {
			return false, fmt.Errorf("worker exited during startup: %v", err)
		}
		if !strings.Contains(w.log.String(), workerReadyLine) {
			return false, nil
		}
		for _, q := range queues {
			n, err := bus.Consumers(q)
			if err != nil || n == 0 {
				return false, nil
			}
		}
		return true, nil
	})
	if err != nil {
		return fmt.Errorf("worker not ready: %w\n--- worker log ---\n%s", err, w.Tail(80))
	}
	return nil
}

// Offset marks the current end of the log; use with LogSince.
func (w *Worker) Offset() int { return w.log.Len() }

// LogSince returns log output written after offset.
func (w *Worker) LogSince(offset int) string {
	s := w.log.String()
	if offset > len(s) {
		return ""
	}
	return s[offset:]
}

// Tail returns the last n lines of the log.
func (w *Worker) Tail(n int) string {
	lines := strings.Split(strings.TrimRight(w.log.String(), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// Stop terminates the worker (SIGTERM, then SIGKILL after 5s).
func (w *Worker) Stop() {
	if w == nil || w.cmd == nil || w.cmd.Process == nil {
		return
	}
	if exited, _ := w.Exited(); !exited {
		_ = w.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-w.done:
		case <-time.After(5 * time.Second):
			_ = w.cmd.Process.Kill()
			<-w.done
		}
	}
	if w.logFile != nil {
		_ = w.logFile.Close()
	}
}

// CopyLogToArtifacts copies the worker log into $E2E_ARTIFACTS_DIR when set (used by CI).
func (w *Worker) CopyLogToArtifacts() {
	dir := os.Getenv("E2E_ARTIFACTS_DIR")
	if dir == "" || w == nil || w.LogPath == "" {
		return
	}
	data, err := os.ReadFile(w.LogPath)
	if err != nil {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "worker.log"), data, 0o644)
}
