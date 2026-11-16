//go:build integration

package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The location browser smoke owner's cancellation proof. Each case runs this
// binary's real smoke owner as a child process, interrupts it with SIGINT at
// one live phase and requires the owner itself to have stopped its work and
// released its processes, listeners and owned rows, restoring the exact
// observed-run pointer. The child runs only the anchored smoke, never this
// test, so the proof cannot recurse.

// smokeHoldUpstream makes the smoke hold its first numeric upstream request
// until that request is cancelled. Only the cancellation proof sets it.
var smokeHoldUpstream = flag.Bool("location-smoke-hold-upstream", false,
	"hold the location smoke's first numeric upstream request until it is cancelled")

// Phase lines the owner prints, so a supervisor can interrupt it at a known point.
const (
	smokeReadinessStarting = "Location smoke readiness starting"
	smokeBrowserStarting   = "Location smoke browser starting"
	smokeUpstreamHeld      = "Location smoke upstream request held"
	smokeUpstreamReleased  = "Location smoke upstream request released"
	smokeListening         = "Location smoke listening:"
)

const (
	// smokeProcessMark is inherited by every process the child owner starts
	// except Caddy, whose environment is fixed and which stays in the child's
	// process group; Chromium leaves that group, so it is found by the mark.
	smokeProcessMark = "SAEFORA_LOCATION_SMOKE_PROCESS"
	// smokeCancellationBound bounds one interrupted child, cleanup included.
	smokeCancellationBound = 3 * time.Minute
	// smokeResidueBound is how long released processes may take to disappear.
	smokeResidueBound = 5 * time.Second
)

// heldUpstream holds the first numeric forecast request until its context
// ends, reporting both moments on stderr. It runs inside the API's own
// upstream client, so only cancellation of the consultation releases it.
type heldUpstream struct {
	base http.RoundTripper
	held atomic.Bool
}

func (h *heldUpstream) RoundTrip(request *http.Request) (*http.Response, error) {
	if !strings.HasSuffix(request.URL.Path, "/getNumericForecastInfo") || !h.held.CompareAndSwap(false, true) {
		return h.base.RoundTrip(request)
	}
	fmt.Fprintln(os.Stderr, smokeUpstreamHeld)
	<-request.Context().Done()
	fmt.Fprintf(os.Stderr, "%s: %v\n", smokeUpstreamReleased, request.Context().Err())
	return nil, request.Context().Err()
}

func TestLocationExperienceBrowserCancellation(t *testing.T) {
	for _, tc := range []struct {
		name, phase string
		hold        bool
		want        []string
	}{
		{name: "readiness", phase: smokeReadinessStarting, want: []string{"owner readiness interrupted"}},
		{name: "browser", phase: smokeBrowserStarting, want: []string{"browser runner interrupted"}},
		{name: "held upstream", phase: smokeUpstreamHeld, hold: true,
			want: []string{smokeUpstreamReleased + ": context canceled", "browser runner interrupted"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := outsidePool(t)
			before := takeSnapshot(t, pool)
			pointer := observedRunPointer(t, pool)
			child := runInterruptedSmoke(t, tc.phase, tc.hold)
			for _, want := range tc.want {
				if !strings.Contains(child.output, want) {
					t.Errorf("interrupted owner output lacks %q", want)
				}
			}
			child.assertNoResidue(t)
			assertReleased(t, pool, before)
			if after := observedRunPointer(t, pool); after != pointer {
				t.Errorf("observed run pointer %q after cancellation, want %q", after, pointer)
			}
		})
	}
}

// observedRunPointer is the WRF 1 km observed run, or "none".
func observedRunPointer(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), smokeDatabaseBound)
	defer cancel()
	var current int64
	err := pool.QueryRow(ctx, `SELECT current_run_id FROM forecast_observed_runs WHERE model = 'WRF' AND grid = '1km'`).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return "none"
	}
	if err != nil {
		t.Fatalf("read observed run: %v", err)
	}
	return strconv.FormatInt(current, 10)
}

// interruptedSmoke is a finished child owner: its combined output, process
// group and environment mark.
type interruptedSmoke struct {
	output string
	group  int
	mark   string
}

// phaseInterrupter sends SIGINT to the child the first time its combined
// output reaches phase. One writer receives both streams through one copier.
type phaseInterrupter struct {
	mu      sync.Mutex
	buffer  bytes.Buffer
	command *exec.Cmd
	phase   string
	sent    bool
	err     error
}

func (p *phaseInterrupter) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n, err := p.buffer.Write(data)
	if !p.sent && strings.Contains(p.buffer.String(), p.phase) {
		p.sent = true
		p.err = p.command.Process.Signal(os.Interrupt)
	}
	return n, err
}

// runInterruptedSmoke runs the smoke owner in its own process group and
// interrupts it at phase. The owner must exit by itself, unsuccessfully,
// within the bound; otherwise its group and marked processes are killed and
// cleanup is reported as unconfirmed.
func runInterruptedSmoke(t *testing.T, phase string, hold bool) interruptedSmoke {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mark := randomMark(t)
	args := []string{"-test.v", "-test.count=1", "-test.timeout=2m", "-test.run=^TestLocationExperienceBrowserSmoke$"}
	if hold {
		args = append(args, "-location-smoke-hold-upstream")
	}
	ctx, cancel := context.WithTimeout(context.Background(), smokeCancellationBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = append(os.Environ(), smokeProcessMark+"="+mark)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	output := &phaseInterrupter{command: cmd, phase: phase}
	cmd.Stdout, cmd.Stderr = output, output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start owner: %v", err)
	}
	child := interruptedSmoke{group: cmd.Process.Pid, mark: mark}
	t.Cleanup(child.kill)
	err = cmd.Wait()
	output.mu.Lock()
	child.output = output.buffer.String()
	sent, signalErr := output.sent, output.err
	output.mu.Unlock()
	t.Logf("interrupted owner output:\n%s", child.output)
	if ctx.Err() != nil || !sent || signalErr != nil {
		t.Fatalf("interrupt owner at %q: exit=%v signal=%v sent=%v deadline=%v; cleanup unconfirmed", phase, err, signalErr, sent, ctx.Err())
	}
	if err == nil || !strings.Contains(child.output, "--- FAIL: TestLocationExperienceBrowserSmoke") {
		t.Fatalf("interrupted owner at %q exited %v without failing its smoke", phase, err)
	}
	return child
}

func randomMark(t *testing.T) string {
	t.Helper()
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(value)
}

// assertNoResidue requires the child's process group and every marked
// process to be gone, and its reported listeners to refuse connections.
func (c interruptedSmoke) assertNoResidue(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(smokeResidueBound)
	for {
		marked, err := c.markedProcesses()
		if err != nil {
			t.Fatalf("list processes: %v", err)
		}
		group := syscall.Kill(-c.group, 0)
		if len(marked) == 0 && errors.Is(group, syscall.ESRCH) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("owner left processes: group %d (%v), marked %v", c.group, group, marked)
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, address := range c.listeners() {
		if conn, err := net.DialTimeout("tcp", address, time.Second); err == nil {
			conn.Close()
			t.Errorf("owner listener %s still accepts connections", address)
		}
	}
}

// markedProcesses lists processes whose environment holds the child's mark.
// ps runs with this process's environment, which lacks the mark.
func (c interruptedSmoke) markedProcesses() ([]int, error) {
	listing, err := exec.Command("ps", "eww", "-ax", "-o", "pid=,command=").Output()
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, line := range strings.Split(string(listing), "\n") {
		if !strings.Contains(line, smokeProcessMark+"="+c.mark) {
			continue
		}
		if pid, err := strconv.Atoi(strings.Fields(line)[0]); err == nil {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

// listeners are the site and API addresses the owner reported.
func (c interruptedSmoke) listeners() []string {
	var addresses []string
	for _, line := range strings.Split(c.output, "\n") {
		_, fields, found := strings.Cut(line, smokeListening)
		if !found {
			continue
		}
		for _, field := range strings.Fields(fields) {
			_, origin, _ := strings.Cut(field, "=")
			if parsed, err := url.Parse(origin); err == nil && parsed.Host != "" {
				addresses = append(addresses, parsed.Host)
			}
		}
	}
	return addresses
}

// kill is the proof's own backstop: it stops whatever the child left.
func (c interruptedSmoke) kill() {
	_ = syscall.Kill(-c.group, syscall.SIGKILL)
	marked, _ := c.markedProcesses()
	for _, pid := range marked {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}
