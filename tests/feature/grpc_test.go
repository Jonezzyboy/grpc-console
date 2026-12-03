package feature_test

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	"app/database/factories"
	"app/tests"
)

var token = map[string]string{"authorization": "Bearer secret"}

func TestTheConsoleListsServicesThroughReflection(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	target := grpcServer(t, true)

	client.ActingAs(&user).PostJSON("/grpc/reflections", map[string]any{"target": target, "headers": token}).
		AssertOK().
		AssertJSONFragment(map[string]any{"name": "grpc.health.v1.Health"}).
		AssertJSONFragment(map[string]any{"path": "grpc.health.v1.Health/Check", "streaming": false, "template": map[string]any{"service": ""}, "example": map[string]any{"status": "UNKNOWN"}}).
		AssertJSONFragment(map[string]any{"path": "grpc.health.v1.Health/Watch", "streaming": true})
}

func TestTheConsoleCallsAUnaryMethod(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	target := grpcServer(t, true)

	client.ActingAs(&user).PostJSON("/grpc/calls", map[string]any{
		"target":  target,
		"headers": token,
		"method":  "grpc.health.v1.Health/Check",
		"request": `{"service": ""}`,
	}).AssertOK().AssertJSONPath("response.status", "SERVING")
}

func TestTheConsoleSendsHeadersToTheServer(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	target := grpcServer(t, true)

	client.ActingAs(&user).PostJSON("/grpc/reflections", map[string]any{"target": target}).
		AssertStatus(502).
		AssertJSONPathWhere("error", func(e string) bool { return e != "" })
	client.ActingAs(&user).PostJSON("/grpc/calls", map[string]any{
		"target":  target,
		"headers": map[string]string{"authorization": "Bearer wrong"},
		"method":  "grpc.health.v1.Health/Check",
	}).AssertStatus(502)
}

func TestTheConsoleReportsCallFailures(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	target := grpcServer(t, true)

	client.ActingAs(&user).PostJSON("/grpc/calls", map[string]any{"target": target, "headers": token, "method": "grpc.health.v1.Health/Watch"}).
		AssertStatus(502)
	client.ActingAs(&user).PostJSON("/grpc/calls", map[string]any{
		"target":  target,
		"headers": token,
		"method":  "grpc.health.v1.Health/Check",
		"request": `{"nope": 1}`,
	}).AssertStatus(502)
	client.ActingAs(&user).PostJSON("/grpc/calls", map[string]any{"target": target}).AssertStatus(422)
}

func TestGuestsCannotReachServers(t *testing.T) {
	client := tests.New(t)
	target := grpcServer(t, true)

	client.PostJSON("/grpc/reflections", map[string]any{"target": target, "headers": token}).AssertStatus(401)
	client.PostJSON("/grpc/calls", map[string]any{"target": target, "headers": token, "method": "grpc.health.v1.Health/Check"}).AssertStatus(401)
}

func grpcServer(t *testing.T, withReflection bool, services ...*grpc.ServiceDesc) string {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(
		grpc.UnaryInterceptor(func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
			if err := requireToken(ctx); err != nil {
				return nil, err
			}
			return next(ctx, req)
		}),
		grpc.StreamInterceptor(func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, next grpc.StreamHandler) error {
			if err := requireToken(ss.Context()); err != nil {
				return err
			}
			return next(srv, ss)
		}),
	)
	healthpb.RegisterHealthServer(srv, health.NewServer())
	for _, desc := range services {
		srv.RegisterService(desc, struct{}{})
	}
	if withReflection {
		reflection.Register(srv)
	}
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)

	return lis.Addr().String()
}

func requireToken(ctx context.Context) error {
	md, _ := metadata.FromIncomingContext(ctx)
	if v := md.Get("authorization"); len(v) != 1 || v[0] != token["authorization"] {
		return status.Error(codes.Unauthenticated, "missing token")
	}

	return nil
}
