package actions

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	rpb "google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

const grpcTimeout = 10 * time.Second

// GRPCTarget is a server to reach and the metadata sent with every request to it, reflection included.
type GRPCTarget struct {
	Address string
	TLS     bool
	Headers map[string]string
}

type GRPCService struct {
	Name    string       `json:"name"`
	Methods []GRPCMethod `json:"methods"`
}

type GRPCMethod struct {
	Path      string          `json:"path"`
	Streaming bool            `json:"streaming"`
	Template  json.RawMessage `json:"template"`
}

// GRPCServices lists every service the target exposes through server reflection, with a JSON request template per method.
func GRPCServices(ctx context.Context, target GRPCTarget) ([]GRPCService, error) {
	ctx, cancel := context.WithTimeout(metadata.NewOutgoingContext(ctx, metadata.New(target.Headers)), grpcTimeout)
	defer cancel()

	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	files, names, err := describe(ctx, conn)
	if err != nil {
		return nil, err
	}

	services := make([]GRPCService, 0, len(names))
	for _, name := range names {
		d, err := files.FindDescriptorByName(protoreflect.FullName(name))
		if err != nil {
			return nil, err
		}
		sd, ok := d.(protoreflect.ServiceDescriptor)
		if !ok {
			return nil, fmt.Errorf("%s is not a service", name)
		}

		service := GRPCService{Name: name}
		for i := range sd.Methods().Len() {
			md := sd.Methods().Get(i)
			template, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(dynamicpb.NewMessage(md.Input()))
			if err != nil {
				return nil, err
			}
			service.Methods = append(service.Methods, GRPCMethod{
				Path:      name + "/" + string(md.Name()),
				Streaming: md.IsStreamingClient() || md.IsStreamingServer(),
				Template:  template,
			})
		}
		services = append(services, service)
	}

	return services, nil
}

// InvokeGRPC calls a unary method, given as "pkg.Service/Method", with a JSON request and returns the JSON response.
func InvokeGRPC(ctx context.Context, target GRPCTarget, path string, request json.RawMessage) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(metadata.NewOutgoingContext(ctx, metadata.New(target.Headers)), grpcTimeout)
	defer cancel()

	service, method, ok := strings.Cut(path, "/")
	if !ok {
		return nil, fmt.Errorf("method %q must look like pkg.Service/Method", path)
	}

	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	files, _, err := describe(ctx, conn)
	if err != nil {
		return nil, err
	}

	d, err := files.FindDescriptorByName(protoreflect.FullName(service + "." + method))
	if err != nil {
		return nil, err
	}
	md, ok := d.(protoreflect.MethodDescriptor)
	if !ok {
		return nil, fmt.Errorf("%s is not a method", path)
	}
	// shortcut: unary only; streaming methods need a stream UI before they can be called here.
	if md.IsStreamingClient() || md.IsStreamingServer() {
		return nil, fmt.Errorf("%s is a streaming method, only unary methods can be called", path)
	}

	types := dynamicpb.NewTypes(files)
	in := dynamicpb.NewMessage(md.Input())
	if len(request) > 0 {
		if err := (protojson.UnmarshalOptions{Resolver: types}).Unmarshal(request, in); err != nil {
			return nil, fmt.Errorf("request: %w", err)
		}
	}

	out := dynamicpb.NewMessage(md.Output())
	if err := conn.Invoke(ctx, "/"+path, in, out); err != nil {
		return nil, err
	}

	return protojson.MarshalOptions{Resolver: types, EmitUnpopulated: true}.Marshal(out)
}

func dial(target GRPCTarget) (*grpc.ClientConn, error) {
	creds := insecure.NewCredentials()
	if target.TLS {
		creds = credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	}

	return grpc.NewClient(target.Address, grpc.WithTransportCredentials(creds))
}

// describe returns the target's service names and a registry holding their files and every file they import.
func describe(ctx context.Context, conn *grpc.ClientConn) (*protoregistry.Files, []string, error) {
	// shortcut: reflection v1 only; add a v1alpha fallback if a pre-2023 server rejects it.
	stream, err := rpb.NewServerReflectionClient(conn).ServerReflectionInfo(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer stream.CloseSend()

	res, err := ask(stream, &rpb.ServerReflectionRequest{MessageRequest: &rpb.ServerReflectionRequest_ListServices{}})
	if err != nil {
		return nil, nil, err
	}
	var names []string
	for _, s := range res.GetListServicesResponse().GetService() {
		names = append(names, s.GetName())
	}
	slices.Sort(names)

	protos := map[string]*descriptorpb.FileDescriptorProto{}
	for _, name := range names {
		req := &rpb.ServerReflectionRequest{MessageRequest: &rpb.ServerReflectionRequest_FileContainingSymbol{FileContainingSymbol: name}}
		if err := fetch(stream, req, protos); err != nil {
			return nil, nil, err
		}
	}

	// Servers skip files already sent on the stream, and some skip imports entirely...
	for missing := missingImports(protos); len(missing) > 0; missing = missingImports(protos) {
		before := len(protos)
		for _, file := range missing {
			req := &rpb.ServerReflectionRequest{MessageRequest: &rpb.ServerReflectionRequest_FileByFilename{FileByFilename: file}}
			if err := fetch(stream, req, protos); err != nil {
				return nil, nil, err
			}
		}
		if len(protos) == before {
			return nil, nil, fmt.Errorf("server did not send imports %v", missing)
		}
	}

	files, err := protodesc.NewFiles(&descriptorpb.FileDescriptorSet{File: slices.Collect(maps.Values(protos))})
	if err != nil {
		return nil, nil, err
	}

	return files, names, nil
}

func ask(stream rpb.ServerReflection_ServerReflectionInfoClient, req *rpb.ServerReflectionRequest) (*rpb.ServerReflectionResponse, error) {
	if err := stream.Send(req); err != nil {
		return nil, err
	}
	res, err := stream.Recv()
	if err != nil {
		return nil, err
	}
	if e := res.GetErrorResponse(); e != nil {
		return nil, errors.New(e.GetErrorMessage())
	}

	return res, nil
}

func fetch(stream rpb.ServerReflection_ServerReflectionInfoClient, req *rpb.ServerReflectionRequest, protos map[string]*descriptorpb.FileDescriptorProto) error {
	res, err := ask(stream, req)
	if err != nil {
		return err
	}

	for _, raw := range res.GetFileDescriptorResponse().GetFileDescriptorProto() {
		fd := &descriptorpb.FileDescriptorProto{}
		if err := proto.Unmarshal(raw, fd); err != nil {
			return err
		}
		protos[fd.GetName()] = fd
	}

	return nil
}

func missingImports(protos map[string]*descriptorpb.FileDescriptorProto) []string {
	var missing []string
	for _, fd := range protos {
		for _, dep := range fd.GetDependency() {
			if _, ok := protos[dep]; !ok && !slices.Contains(missing, dep) {
				missing = append(missing, dep)
			}
		}
	}

	return missing
}
