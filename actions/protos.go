package actions

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// compileProtos compiles each .proto file in paths, and every one under the folders among them, resolving imports
// from those folders and the files' own folders then includes. It returns the services those files declare, skipping
// files that don't compile.
// shortcut: recompiles on every request so proto edits show without a restart; cache by mtime if it gets slow.
func compileProtos(ctx context.Context, paths, includes []string) (map[string]*descriptorpb.FileDescriptorProto, []string, []string, error) {
	roots, names, err := protoFiles(paths)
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

// protoFiles returns the import roots for paths, and their .proto files relative to those roots, as imports name them.
// A folder is a root; a file's root is its own folder.
func protoFiles(paths []string) ([]string, []string, error) {
	var roots, names []string
	add := func(name string) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	for _, root := range paths {
		info, err := os.Stat(root)
		if err != nil {
			return nil, nil, err
		}
		if !info.IsDir() {
			roots = append(roots, filepath.Dir(root))
			add(filepath.Base(root))
			continue
		}

		roots = append(roots, root)
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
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
			add(filepath.ToSlash(rel))

			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	slices.Sort(names)

	return roots, names, nil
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
