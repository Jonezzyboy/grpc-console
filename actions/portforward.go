package actions

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const forwardTimeout = 15 * time.Second

var (
	k8sTarget  = regexp.MustCompile(`^k8s://([a-z0-9-]+)/([a-z0-9-]+):([0-9]+)$`)
	forwarding = regexp.MustCompile(`Forwarding from (127\.0\.0\.1:[0-9]+)`)

	forwardsMu sync.Mutex
	forwards   = map[string]*forward{}
)

// The shell lives as long as kubectl, and a watchdog kills kubectl once stdin, held open by the console, closes,
// so forwards stop with the console. Background jobs get /dev/null as stdin, hence the copy to fd 3...
const forwardScript = `kubectl -n "$1" port-forward "svc/$2" ":$3" </dev/null & pid=$!
exec 3<&0
(cat <&3 >/dev/null; kill $pid) >/dev/null 2>&1 &
wait $pid`

type forward struct {
	address string
	stdin   io.WriteCloser
	done    chan struct{}
}

// forwarded returns the address to dial for a target. A k8s://namespace/service:port target gets a kubectl
// port-forward, started on first use and reused while it runs.
func forwarded(target string) (string, error) {
	if !strings.HasPrefix(target, "k8s://") {
		return target, nil
	}
	m := k8sTarget.FindStringSubmatch(target)
	if m == nil {
		return "", fmt.Errorf("%q must look like k8s://namespace/service:port", target)
	}

	forwardsMu.Lock()
	defer forwardsMu.Unlock()

	if f, ok := forwards[target]; ok {
		select {
		case <-f.done:
		default:
			return f.address, nil
		}
	}

	f, err := startForward(m[1], m[2], m[3])
	if err != nil {
		return "", err
	}
	forwards[target] = f

	return f.address, nil
}

func startForward(namespace, service, port string) (*forward, error) {
	stdout := &addressWatcher{ready: make(chan string, 1)}
	var stderr bytes.Buffer

	cmd := exec.Command("sh", "-c", forwardScript, "sh", namespace, service, port)
	cmd.Stdout = stdout
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		_ = stdin.Close()
		close(done)
	}()

	select {
	case address := <-stdout.ready:
		return &forward{address: address, stdin: stdin, done: done}, nil
	case <-done:
		return nil, fmt.Errorf("kubectl port-forward svc/%s: %s", service, strings.TrimSpace(stderr.String()))
	case <-time.After(forwardTimeout):
		_ = stdin.Close()
		return nil, fmt.Errorf("kubectl port-forward svc/%s didn't start within %s", service, forwardTimeout)
	}
}

// addressWatcher sends the local address once kubectl prints it.
type addressWatcher struct {
	out   bytes.Buffer
	ready chan string
	sent  bool
}

func (w *addressWatcher) Write(p []byte) (int, error) {
	w.out.Write(p)
	if m := forwarding.FindSubmatch(w.out.Bytes()); m != nil && !w.sent {
		w.sent = true
		w.ready <- string(m[1])
	}

	return len(p), nil
}
