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
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	rpb "google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/emptypb"

	"app/services"
)

const grpcTimeout = 10 * time.Second

// GRPCTarget is a server to reach and the metadata sent with every request to it, reflection included.
type GRPCTarget struct {
	Address string
	TLS     bool
	Headers map[string]string
}

// GRPCCatalog is what a target offers. Source is "reflection", or "protos" when it came from local .proto files.
type GRPCCatalog struct {
	Source   string        `json:"source"`
	Services []GRPCService `json:"services"`
	Skipped  []string      `json:"skipped"`
}

type GRPCService struct {
	Name    string       `json:"name"`
	Methods []GRPCMethod `json:"methods"`
}

type GRPCMethod struct {
	Path      string          `json:"path"`
	Streaming bool            `json:"streaming"`
	Template  json.RawMessage `json:"template"`
	Example   json.RawMessage `json:"example"`
}

// GRPCServices lists the target's services, with a JSON request template per method.
func GRPCServices(ctx context.Context, target GRPCTarget) (GRPCCatalog, error) {
	ctx, cancel := context.WithTimeout(metadata.NewOutgoingContext(ctx, metadata.New(target.Headers)), grpcTimeout)
	defer cancel()

	conn, err := dial(target)
	if err != nil {
		return GRPCCatalog{}, err
	}
	defer conn.Close()

	c, err := describe(ctx, conn)
	if err != nil {
		return GRPCCatalog{}, err
	}

	catalog := GRPCCatalog{Source: c.source, Skipped: c.skipped}
	for _, sd := range c.services() {
		name := string(sd.FullName())
		service := GRPCService{Name: name}
		for i := range sd.Methods().Len() {
			md := sd.Methods().Get(i)
			template, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(dynamicpb.NewMessage(md.Input()))
			if err != nil {
				return GRPCCatalog{}, err
			}
			example, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(exampleOf(md.Output(), nil))
			if err != nil {
				return GRPCCatalog{}, err
			}
			service.Methods = append(service.Methods, GRPCMethod{
				Path:      name + "/" + string(md.Name()),
				Streaming: md.IsStreamingClient() || md.IsStreamingServer(),
				Template:  template,
				Example:   example,
			})
		}
		catalog.Services = append(catalog.Services, service)
	}

	return catalog, nil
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

	c, err := describe(ctx, conn)
	if err != nil {
		return nil, err
	}

	d, err := c.files.FindDescriptorByName(protoreflect.FullName(service + "." + method))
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

	types := dynamicpb.NewTypes(c.files)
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

// exampleOf fills nested messages so the JSON shows the whole shape. Recursive types stop at their first repeat,
// and well-known types stay unset since an empty Struct can't be encoded.
func exampleOf(md protoreflect.MessageDescriptor, path []protoreflect.FullName) *dynamicpb.Message {
	m := dynamicpb.NewMessage(md)
	path = append(path, md.FullName())

	fields := md.Fields()
	for i := range fields.Len() {
		f := fields.Get(i)
		if f.Message() == nil || f.IsMap() || slices.Contains(path, f.Message().FullName()) ||
			strings.HasPrefix(string(f.Message().FullName()), "google.protobuf.") {
			continue
		}
		if o := f.ContainingOneof(); o != nil && !o.IsSynthetic() && o.Fields().Get(0) != f {
			continue
		}

		child := protoreflect.ValueOfMessage(exampleOf(f.Message(), path))
		if f.IsList() {
			m.Mutable(f).List().Append(child)
		} else {
			m.Set(f, child)
		}
	}

	return m
}

func dial(target GRPCTarget) (*grpc.ClientConn, error) {
	creds := insecure.NewCredentials()
	if target.TLS {
		creds = credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	}

	address, err := forwarded(target.Address)
	if err != nil {
		return nil, err
	}

	return grpc.NewClient(address, grpc.WithTransportCredentials(creds))
}

type catalog struct {
	source  string
	names   []string
	files   *protoregistry.Files
	skipped []string
}

// services returns the descriptors of the catalog's named services.
func (c catalog) services() []protoreflect.ServiceDescriptor {
	var services []protoreflect.ServiceDescriptor
	c.files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		for i := range fd.Services().Len() {
			sd := fd.Services().Get(i)
			if slices.Contains(c.names, string(sd.FullName())) {
				services = append(services, sd)
			}
		}
		return true
	})
	slices.SortFunc(services, func(a, b protoreflect.ServiceDescriptor) int {
		return strings.Compare(string(a.FullName()), string(b.FullName()))
	})

	return services
}

// describe asks the server for its descriptors, and falls back to GRPC_PROTO_PATHS when it has no reflection.
func describe(ctx context.Context, conn *grpc.ClientConn) (catalog, error) {
	protos, names, err := reflect(ctx, conn)
	if status.Code(err) == codes.Unimplemented {
		settings := services.From(ctx)
		if len(settings.ProtoPaths) == 0 {
			return catalog{}, errors.New("the server has no reflection: set GRPC_PROTO_PATHS to the import roots of its .proto files")
		}

		protos, names, skipped, err := compileProtos(ctx, settings.ProtoPaths, settings.ProtoIncludes)
		if err != nil {
			return catalog{}, err
		}
		files, unregistered := register(protos)

		return catalog{source: "protos", names: served(ctx, conn, names), files: files, skipped: append(skipped, unregistered...)}, nil
	}
	if err != nil {
		return catalog{}, err
	}

	files, skipped := register(protos)

	return catalog{source: "reflection", names: names, files: files, skipped: skipped}, nil
}

// served keeps the services the server has. A method no service declares gets "unknown service" from a server
// without the service and "unknown method" from one with it, so the probe runs nothing...
func served(ctx context.Context, conn *grpc.ClientConn, names []string) []string {
	has := make([]bool, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			err := conn.Invoke(ctx, "/"+name+"/grpc-console-probe", &emptypb.Empty{}, &emptypb.Empty{})
			has[i] = !strings.HasPrefix(status.Convert(err).Message(), "unknown service ")
		})
	}
	wg.Wait()

	var kept []string
	for i, name := range names {
		if has[i] {
			kept = append(kept, name)
		}
	}

	return kept
}

// reflect returns the server's service names and the files describing them and everything they import.
func reflect(ctx context.Context, conn *grpc.ClientConn) (map[string]*descriptorpb.FileDescriptorProto, []string, error) {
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

	return protos, names, nil
}

// register adds each file after its imports, skipping any that don't link, such as duplicate definitions.
func register(protos map[string]*descriptorpb.FileDescriptorProto) (*protoregistry.Files, []string) {
	files := new(protoregistry.Files)
	failed := map[string]bool{}
	var skipped []string

	var add func(name string) bool
	add = func(name string) bool {
		if _, err := files.FindFileByPath(name); err == nil {
			return true
		}
		if failed[name] {
			return false
		}
		failed[name] = true

		fd, ok := protos[name]
		if !ok {
			skipped = append(skipped, name+": not found")
			return false
		}
		for _, dep := range fd.GetDependency() {
			if !add(dep) {
				skipped = append(skipped, name+": needs "+dep)
				return false
			}
		}
		f, err := protodesc.NewFile(fd, files)
		if err == nil {
			err = files.RegisterFile(f)
		}
		if err != nil {
			skipped = append(skipped, name+": "+err.Error())
			return false
		}

		delete(failed, name)
		return true
	}
	for _, name := range slices.Sorted(maps.Keys(protos)) {
		add(name)
	}

	return files, skipped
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
