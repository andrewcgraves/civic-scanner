package testbin

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	CoverPkgEnv = "TESTBIN_COVERPKG"
	CoverDirEnv = "TESTBIN_COVERDIR"
	RequireEnv  = "TESTBIN_REQUIRE"
)

func Require(t testing.TB, bins ...string) {
	t.Helper()
	for _, bin := range bins {
		if _, err := exec.LookPath(bin); err != nil {
			if os.Getenv(RequireEnv) != "" {
				t.Fatalf("%s is not installed and %s is set", bin, RequireEnv)
			}
			t.Skipf("%s is not installed", bin)
		}
	}
}

var builds struct {
	sync.Mutex
	dir  string
	bins map[string]string
}

func Main(m *testing.M) int {
	dir, err := os.MkdirTemp("", "testbin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	builds.dir = dir
	builds.bins = map[string]string{}
	return m.Run()
}

func Build(t testing.TB) string {
	t.Helper()
	return BuildPackage(t, ".")
}

func BuildPackage(t testing.TB, pkg string) string {
	t.Helper()
	builds.Lock()
	defer builds.Unlock()
	if builds.dir == "" {
		return build(t, pkg, filepath.Join(t.TempDir(), "bin"))
	}
	if bin, ok := builds.bins[pkg]; ok {
		return bin
	}
	bin := build(t, pkg, filepath.Join(builds.dir, strconv.Itoa(len(builds.bins)), "bin"))
	builds.bins[pkg] = bin
	return bin
}

func build(t testing.TB, pkg, bin string) string {
	t.Helper()
	args := []string{"build", "-o", bin}
	pkgs, dir := os.Getenv(CoverPkgEnv), os.Getenv(CoverDirEnv)
	if pkgs != "" && dir != "" {
		args = append(args, "-cover", "-covermode=atomic", "-coverpkg="+pkgs)
	}
	out, err := exec.Command("go", append(args, pkg)...).CombinedOutput() //nolint:gosec
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func CoverEnv() []string {
	if dir := os.Getenv(CoverDirEnv); dir != "" {
		return []string{"GOCOVERDIR=" + dir}
	}
	return nil
}

var canaries = []string{"DATABASE_URL", "STORAGE_SECRET_ACCESS_KEY", "ANTHROPIC_API_KEY", "STRIPE_SECRET_KEY", "WEBHOOK_SECRET_KEY"}

func canary(name string) string {
	return "canary-" + strings.ToLower(name)
}

func SetWorkerSecrets(t testing.TB) {
	t.Helper()
	for _, name := range canaries {
		t.Setenv(name, canary(name))
	}
}

func CheckChildEnv(t testing.TB, dump string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(dump) //nolint:gosec
	if err != nil {
		t.Fatalf("read child environment: %v", err)
	}
	env := map[string]string{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if name, value, ok := strings.Cut(line, "="); ok {
			env[name] = value
		}
	}
	if _, ok := env["PATH"]; !ok {
		t.Errorf("child environment %s has no PATH", dump)
	}
	for _, name := range canaries {
		if strings.Contains(string(raw), canary(name)) {
			t.Errorf("child environment %s holds %s", dump, name)
		}
	}
	return env
}

func Command(t testing.TB, bin string, env []string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, args...) //nolint:gosec
	cmd.Env = append(append(os.Environ(), env...), CoverEnv()...)
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

func ExitCode(t testing.TB, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("run binary: %v", err)
	}
	return exitErr.ExitCode()
}

type outputWatcher struct {
	want []byte
	buf  bytes.Buffer
	once sync.Once
	seen chan struct{}
}

func (w *outputWatcher) Write(p []byte) (int, error) {
	w.buf.Write(p)
	if bytes.Contains(w.buf.Bytes(), w.want) {
		w.once.Do(func() { close(w.seen) })
	}
	return len(p), nil
}

func WatchStdout(cmd *exec.Cmd, want string) <-chan struct{} {
	w := &outputWatcher{want: []byte(want), seen: make(chan struct{})}
	cmd.Stdout = w
	return w.seen
}

func Start(t testing.TB, cmd *exec.Cmd) <-chan error {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	return done
}
