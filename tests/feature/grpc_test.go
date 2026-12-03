package feature_test

import (
	"net"
	"net/url"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"app/tests"
)

func TestTheConsoleListsServicesThroughReflection(t *testing.T) {
	client := tests.New(t)
	target := grpcServer(t)

	client.GetJSON("/api/grpc/services?target="+url.QueryEscape(target)).
		AssertOK().
		AssertJSONFragment(map[string]any{"name": "grpc.health.v1.Health"}).
		AssertJSONFragment(map[string]any{"path": "grpc.health.v1.Health/Check", "streaming": false, "template": map[string]any{"service": ""}}).
		AssertJSONFragment(map[string]any{"path": "grpc.health.v1.Health/Watch", "streaming": true})
}

func TestTheConsoleCallsAUnaryMethod(t *testing.T) {
	client := tests.New(t)
	target := grpcServer(t)

	client.PostJSON("/api/grpc/calls", map[string]any{
		"target":  target,
		"method":  "grpc.health.v1.Health/Check",
		"request": `{"service": ""}`,
	}).AssertOK().AssertJSONPath("response.status", "SERVING")
}

func TestTheConsoleReportsCallFailures(t *testing.T) {
	client := tests.New(t)
	target := grpcServer(t)

	client.PostJSON("/api/grpc/calls", map[string]any{"target": target, "method": "grpc.health.v1.Health/Watch"}).
		AssertStatus(502)
	client.PostJSON("/api/grpc/calls", map[string]any{
		"target":  target,
		"method":  "grpc.health.v1.Health/Check",
		"request": `{"nope": 1}`,
	}).AssertStatus(502)
	client.PostJSON("/api/grpc/calls", map[string]any{"target": target}).AssertStatus(422)
}

func grpcServer(t *testing.T) string {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	healthpb.RegisterHealthServer(srv, health.NewServer())
	reflection.Register(srv)
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)

	return lis.Addr().String()
}
