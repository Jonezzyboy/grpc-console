package feature_test

import (
	"os"
	"path/filepath"
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestK8sTargetsArePortForwarded(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	fakeKubectl(t, grpcServer(t, true))

	client.ActingAs(&user).PostJSON("/grpc/calls", map[string]any{
		"target":  "k8s://app/charge:50052",
		"headers": token,
		"method":  "grpc.health.v1.Health/Check",
	}).AssertOK().AssertJSONPath("response.status", "SERVING")

	client.ActingAs(&user).PostJSON("/grpc/reflections", map[string]any{"target": "k8s://app/charge:50052", "headers": token}).
		AssertOK().
		AssertJSONPath("source", "reflection")
}

func TestK8sTargetFailuresAreReported(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	fakeKubectl(t, "127.0.0.1:1")

	client.ActingAs(&user).PostJSON("/grpc/reflections", map[string]any{"target": "k8s://app/missing:50052"}).
		AssertStatus(502).
		AssertJSONPath("error", `kubectl port-forward svc/missing: error: services "missing" not found`)
	client.ActingAs(&user).PostJSON("/grpc/reflections", map[string]any{"target": "k8s://app/--kubeconfig=x:1"}).
		AssertStatus(502).
		AssertJSONPath("error", `"k8s://app/--kubeconfig=x:1" must look like k8s://namespace/service:port`)
}

// fakeKubectl puts a kubectl on PATH whose port-forward reports address, or fails for svc/missing.
func fakeKubectl(t *testing.T, address string) {
	t.Helper()

	dir := t.TempDir()
	script := `#!/bin/sh
case "$4" in svc/missing) echo 'error: services "missing" not found' >&2; exit 1;; esac
echo "Forwarding from ` + address + ` -> 50052"
exec sleep 600
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
