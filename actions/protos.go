package actions

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// compileProtos compiles every .proto file under roots, resolving imports from roots then includes, and returns
// the services those files declare. Files that don't compile are skipped.
// shortcut: recompiles on every request so proto edits show without a restart; cache by mtime if it gets slow.
func compileProtos(ctx context.Context, roots, includes []string) (map[string]*descriptorpb.FileDescriptorProto, []string, []string, error) {
	names, err := protoFiles(roots)
	if err != nil {
		return nil, nil, nil, err
	}

	compiler := protocompile.Compiler{
		Resolver: protocompile.WithStandardImports(&protocompile.SourceResolver{ImportPaths: slices.Concat(roots, includes)}),
	}
	protos := map[string]*descriptorpb.FileDescriptorProto{}
	var services, skipped []string
	for _, name := range names {
		// One file per compile, so a file with a missing import doesn't fail the rest...
		files, err := compiler.Compile(ctx, name)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, nil, ctx.Err()
			}
			skipped = append(skipped, err.Error())
			continue
		}

		collect(files[0], protos)
		for i := range files[0].Services().Len() {
			services = append(services, string(files[0].Services().Get(i).FullName()))
		}
	}

	return protos, services, skipped, nil
}

// protoFiles lists the .proto files under each root, relative to it, as imports name them.
func protoFiles(roots []string) ([]string, error) {
	var names []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "vendor" || strings.HasPrefix(d.Name(), ".")) && path != root {
				return filepath.SkipDir
			}
			if d.IsDir() || filepath.Ext(path) != ".proto" {
				return nil
			}

			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if name := filepath.ToSlash(rel); !slices.Contains(names, name) {
				names = append(names, name)
			}

			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(names)

	return names, nil
}

func collect(fd protoreflect.FileDescriptor, protos map[string]*descriptorpb.FileDescriptorProto) {
	if _, ok := protos[fd.Path()]; ok {
		return
	}
	protos[fd.Path()] = protodesc.ToFileDescriptorProto(fd)

	imports := fd.Imports()
	for i := range imports.Len() {
		collect(imports.Get(i).FileDescriptor, protos)
	}
}
