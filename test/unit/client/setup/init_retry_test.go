package setup

import (
	"bytes"
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-mass/internal/common/constant"
)

const initRetryDriver = `
import errno, fcntl, json, os, pty, select, struct, subprocess, sys, termios, time, urllib.request

steps = json.loads(sys.argv[1])
counts_url = sys.argv[2]
args = sys.argv[3:]

def current_counts():
    try:
        with urllib.request.urlopen(counts_url, timeout=2) as rsp:
            data = json.loads(rsp.read().decode())
            return (data["health"], data["key"])
    except Exception:
        return (-1, -1)

master, slave = pty.openpty()
fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack('HHHH', 32, 160, 0, 0))
proc = subprocess.Popen(args, stdin=slave, stdout=slave)
os.close(slave)
pending = bytearray()
epoch = (-1, -1)
deadline = time.monotonic() + 12
exit_code = 3
try:
    while True:
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            break
        ready = select.select([master], [], [], min(0.05, remaining))[0]
        if proc.poll() is not None and not ready:
            exit_code = proc.returncode if not steps else 4
            break
        data = b''
        if ready:
            try:
                data = os.read(master, 8192)
            except OSError as exc:
                if exc.errno != errno.EIO:
                    raise
                data = b''
            if not data and proc.poll() is not None:
                exit_code = proc.returncode if not steps else 4
                break
        if data:
            sys.stdout.buffer.write(data)
            sys.stdout.buffer.flush()
        counts = current_counts()
        if counts != epoch:
            epoch = counts
            pending.clear()
        if data:
            pending.extend(data)
        if steps:
            step = steps[0]
            if epoch[step["counter"]] == step["n"] and step["prompt"].encode() in pending:
                os.write(master, bytes.fromhex(step["hex"]))
                steps.pop(0)
                pending.clear()
    if proc.poll() is None:
        proc.kill()
        proc.wait()
    sys.exit(exit_code)
finally:
    os.close(master)
`

type initRetryStep struct {
	counter int // 0 = health requests, 1 = API key check requests
	n       int // required request count before prompt match
	prompt  string
	hexIn   string
}

type initRetryCase struct {
	name            string
	healthFailUntil int32 // <0 always 503, otherwise fail first N health calls
	keyFailUntil    int32 // <0 always 401, otherwise fail first N API key calls
	steps           []initRetryStep
	wantExit        int
	wantHealthHits  int32
	wantKeyHits     int32
	wantPrompt      string
	wantPromptSeen  bool
	lastMessage     string
	wantLastCount   int
	wantStderr      string
}

type retryStepWire struct {
	Counter int    `json:"counter"`
	N       int    `json:"n"`
	Prompt  string `json:"prompt"`
	HexIn   string `json:"hex"`
}

func buildInitBinary(t *testing.T) (pythonPath, binaryPath string) {
	t.Helper()
	pythonBin, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 required for PTY test")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "aris-init")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./cmd/client") //nolint:gosec // 固定参数构建本地 CLI 到测试私有临时目录
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return pythonBin, binary
}

func TestInitRetryLoops(t *testing.T) {
	t.Parallel()
	pythonBin, binary := buildInitBinary(t)

	enterRetry := func(counter, n int, prompt string) initRetryStep {
		return initRetryStep{counter: counter, n: n, prompt: prompt, hexIn: hex.EncodeToString([]byte("\r"))}
	}
	cancelRetry := func(counter, n int, prompt string) initRetryStep {
		return initRetryStep{counter: counter, n: n, prompt: prompt, hexIn: hex.EncodeToString([]byte("\x1b[C\r"))}
	}

	healthPrompt := "Connection failed. Retry?"
	keyPrompt := "Retry API key?"
	healthLast := "Too many failed attempts. Check the address"
	keyLast := "Too many failed attempts. Run `aris init --interactive` again"
	health503 := "health check rejected with status 503"
	key401 := "API key check rejected with status 401"
	doneMsg := "Configuration completed"

	repeatSteps := func(step initRetryStep, count int) []initRetryStep {
		out := make([]initRetryStep, 0, count)
		for i := range count {
			s := step
			s.n = i + 1
			out = append(out, s)
		}
		return out
	}

	cases := []initRetryCase{
		{
			name: "health succeeds first try", healthFailUntil: 0, keyFailUntil: 0,
			wantExit: 0, wantHealthHits: 1, wantKeyHits: 1, lastMessage: doneMsg, wantLastCount: 1,
		},
		{
			name: "health succeeds on third attempt", healthFailUntil: 2, keyFailUntil: 0,
			steps:    []initRetryStep{enterRetry(0, 1, healthPrompt), enterRetry(0, 2, healthPrompt)},
			wantExit: 0, wantHealthHits: 3, wantKeyHits: 1,
			wantPrompt: healthPrompt, wantPromptSeen: true, lastMessage: doneMsg, wantLastCount: 1,
		},
		{
			name: "health exhausts five attempts prints last key once and original error", healthFailUntil: -1, keyFailUntil: 0,
			steps:    repeatSteps(enterRetry(0, 0, healthPrompt), 4),
			wantExit: 1, wantHealthHits: 5, wantKeyHits: 0,
			lastMessage: healthLast, wantLastCount: 1, wantStderr: health503,
		},
		{
			name: "health confirm cancel returns current check error", healthFailUntil: -1, keyFailUntil: 0,
			steps:    []initRetryStep{cancelRetry(0, 1, healthPrompt)},
			wantExit: 1, wantHealthHits: 1, wantKeyHits: 0, lastMessage: healthLast, wantLastCount: 0, wantStderr: health503,
		},
		{
			name: "health confirm abort returns confirm error instead of check error", healthFailUntil: -1, keyFailUntil: 0,
			steps:    []initRetryStep{{counter: 0, n: 1, prompt: healthPrompt, hexIn: hex.EncodeToString([]byte{3})}},
			wantExit: 1, wantHealthHits: 1, wantKeyHits: 0, lastMessage: healthLast, wantLastCount: 0, wantStderr: "setup canceled",
		},
		{
			name: "api key succeeds on third attempt", healthFailUntil: 0, keyFailUntil: 2,
			steps:    []initRetryStep{enterRetry(1, 1, keyPrompt), enterRetry(1, 2, keyPrompt)},
			wantExit: 0, wantHealthHits: 1, wantKeyHits: 3,
			wantPrompt: keyPrompt, wantPromptSeen: true, lastMessage: doneMsg, wantLastCount: 1,
		},
		{
			name: "api key exhausts five attempts prints last key once and original error", healthFailUntil: 0, keyFailUntil: -1,
			steps:    repeatSteps(enterRetry(1, 0, keyPrompt), 4),
			wantExit: 1, wantHealthHits: 1, wantKeyHits: 5,
			lastMessage: keyLast, wantLastCount: 1, wantStderr: key401,
		},
		{
			name: "api key confirm cancel returns original key error", healthFailUntil: 0, keyFailUntil: -1,
			steps:    []initRetryStep{cancelRetry(1, 1, keyPrompt)},
			wantExit: 1, wantHealthHits: 1, wantKeyHits: 1, lastMessage: keyLast, wantLastCount: 0, wantStderr: key401,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runInitRetryCase(t, pythonBin, binary, initRetryDriver, tc)
		})
	}
}

func runInitRetryCase(t *testing.T, pythonBin, binary, driver string, tc initRetryCase) {
	t.Helper()
	var healthHits, keyHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/__counts":
			body, _ := sonic.Marshal(struct {
				Health int32 `json:"health"`
				Key    int32 `json:"key"`
			}{Health: healthHits.Load(), Key: keyHits.Load()})
			_, _ = w.Write(body)
		case constant.RoutePathHealth:
			n := healthHits.Add(1)
			if tc.healthFailUntil < 0 || n <= tc.healthFailUntil {
				http.Error(w, "upstream down", http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
		case constant.ArisClientCheckPath:
			n := keyHits.Add(1)
			if tc.keyFailUntil < 0 || n <= tc.keyFailUntil {
				http.Error(w, "bad key", http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	wireSteps := make([]retryStepWire, 0, len(tc.steps))
	for _, s := range tc.steps {
		wireSteps = append(wireSteps, retryStepWire{Counter: s.counter, N: s.n, Prompt: s.prompt, HexIn: s.hexIn})
	}
	stepsJSON, err := sonic.Marshal(wireSteps)
	if err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	args := []string{"-c", driver, string(stepsJSON), srv.URL + "/__counts", binary, "init", "--interactive", "--host", srv.URL}
	cmd := exec.CommandContext(ctx, pythonBin, args...) //nolint:gosec // 仅运行固定 PTY 驱动脚本与本次测试构建的 CLI
	cmd.Env = []string{
		"HOME=" + home,
		"PATH=" + os.Getenv("PATH"),
		"NO_PROXY=127.0.0.1,localhost",
		"ARIS_LANG=en",
		"ARIS_API_KEY=test-key-for-init",
		"ARIS_NO_UPDATE_CHECK=1",
		"TERM=xterm-256color",
		"NO_COLOR=1",
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if ctx.Err() != nil {
		t.Fatalf("init subprocess timed out: %v\npty=%s", ctx.Err(), string(out))
	}
	exitCode := 0
	if err != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	if exitCode != tc.wantExit {
		t.Fatalf("exit code = %d (err=%v), want %d\npty=%s\nstderr=%q", exitCode, err, tc.wantExit, string(out), stderr.String())
	}
	if healthHits.Load() != tc.wantHealthHits || keyHits.Load() != tc.wantKeyHits {
		t.Fatalf("request hits health=%d key=%d, want %d/%d", healthHits.Load(), keyHits.Load(), tc.wantHealthHits, tc.wantKeyHits)
	}
	ptyOut := string(out)
	if strings.Contains(ptyOut, tc.wantPrompt) != tc.wantPromptSeen && tc.wantPrompt != "" {
		t.Fatalf("retry prompt %q seen=%v, want %v\npty=%s", tc.wantPrompt, strings.Contains(ptyOut, tc.wantPrompt), tc.wantPromptSeen, ptyOut)
	}
	if got := strings.Count(ptyOut, tc.lastMessage); got != tc.wantLastCount {
		t.Fatalf("message %q count = %d, want %d\npty=%s", tc.lastMessage, got, tc.wantLastCount, ptyOut)
	}
	wantStderr := tc.wantStderr
	if wantStderr != "" {
		wantStderr += "\n"
	}
	if stderr.String() != wantStderr {
		t.Fatalf("stderr = %q, want %q", stderr.String(), wantStderr)
	}
	_, statErr := os.Stat(filepath.Join(home, ".aris", "config.json"))
	if (statErr == nil) != (tc.wantExit == 0) {
		t.Fatalf("config saved = %v (statErr=%v), want saved=%v", statErr == nil, statErr, tc.wantExit == 0)
	}
}
