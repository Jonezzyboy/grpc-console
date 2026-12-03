package feature_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"app/database/factories"
	"app/tests"
)

const healthProto = `syntax = "proto3";
package grpc.health.v1;
import "shared/shared.proto";

message HealthCheckRequest { string service = 1; }
message HealthCheckResponse {
  enum ServingStatus { UNKNOWN = 0; SERVING = 1; NOT_SERVING = 2; SERVICE_UNKNOWN = 3; }
  ServingStatus status = 1;
}
service Health { rpc Check(HealthCheckRequest) returns (HealthCheckResponse); }
`

const treeProto = `syntax = "proto3";
package example;
import "google/protobuf/timestamp.proto";

message Leaf { int32 n = 1; }
message Node {
  string name = 1;
  Node child = 2;
  repeated Leaf leaves = 3;
  oneof pick { Leaf first = 4; Leaf second = 5; }
  google.protobuf.Timestamp at = 6;
  map<string, Leaf> by_name = 7;
}
service Tree { rpc Get(Node) returns (Node); }
`

const sharedProto = `syntax = "proto3";
package shared;
message Empty {}
service Unlisted { rpc Ping(Empty) returns (Empty); }
`

func TestServersWithoutReflectionAreDescribedByLocalProtos(t *testing.T) {
	client := protoClient(t)
	user := client.Create(factories.User)
	target := grpcServer(t, false)

	client.ActingAs(&user).PostJSON("/grpc/reflections", map[string]any{"target": target, "headers": token}).
		AssertOK().
		AssertJSONPath("source", "protos").
		AssertJSONCount("services", 1).
		AssertJSONPath("services.0.name", "grpc.health.v1.Health").
		AssertJSONPathWhere("skipped.0", func(e string) bool { return strings.HasPrefix(e, "broken.proto:") })

	client.ActingAs(&user).PostJSON("/grpc/calls", map[string]any{
		"target":  target,
		"headers": token,
		"method":  "grpc.health.v1.Health/Check",
		"request": `{}`,
	}).AssertOK().AssertJSONPath("response.status", "SERVING")
}

func TestRequestTemplatesAndExampleResponsesShowTheWholeShape(t *testing.T) {
	client := protoClient(t)
	user := client.Create(factories.User)
	target := grpcServer(t, false, &grpc.ServiceDesc{
		ServiceName: "example.Tree",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{MethodName: "Get", Handler: func(any, context.Context, func(any) error, grpc.UnaryServerInterceptor) (any, error) {
			return nil, status.Error(codes.Unimplemented, "not in tests")
		}}},
	})

	node := map[string]any{
		"name":   "",
		"child":  nil,
		"leaves": []any{map[string]any{"n": 0}},
		"first":  map[string]any{"n": 0},
		"at":     nil,
		"byName": map[string]any{},
	}

	client.ActingAs(&user).PostJSON("/grpc/reflections", map[string]any{"target": target, "headers": token}).
		AssertOK().
		AssertJSONPath("services.0.methods.0.path", "example.Tree/Get").
		AssertJSONPath("services.0.methods.0.template", node).
		AssertJSONPath("services.0.methods.0.example", node)
}

func TestServersWithoutReflectionNeedProtoPaths(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	target := grpcServer(t, false)

	client.ActingAs(&user).PostJSON("/grpc/reflections", map[string]any{"target": target, "headers": token}).
		AssertStatus(502).
		AssertJSONPath("error", "the server has no reflection: set GRPC_PROTO_PATHS to the import roots of its .proto files")
}

func protoClient(t *testing.T) *laraveltest.Client {
	t.Helper()

	roots, includes := t.TempDir(), t.TempDir()
	write(t, filepath.Join(roots, "grpc/health/v1/health.proto"), healthProto)
	write(t, filepath.Join(roots, "example/tree.proto"), treeProto)
	write(t, filepath.Join(roots, "broken.proto"), `syntax = "proto3"; import "missing/missing.proto";`)
	write(t, filepath.Join(includes, "shared/shared.proto"), sharedProto)

	return tests.New(t, laraveltest.Env(map[string]string{"GRPC_PROTO_PATHS": roots, "GRPC_PROTO_INCLUDES": includes}))
}

func write(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
