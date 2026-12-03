package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	// ProtoPaths are import roots scanned for .proto files that describe servers without reflection.
	ProtoPaths []string
	// ProtoIncludes are import roots only searched for the files ProtoPaths import, such as googleapis.
	ProtoIncludes []string
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		ProtoPaths:    protoPaths(env.String("GRPC_PROTO_PATHS", "")),
		ProtoIncludes: protoPaths(env.String("GRPC_PROTO_INCLUDES", "")),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

func protoPaths(list string) []string {
	home, _ := os.UserHomeDir()

	var paths []string
	for _, p := range filepath.SplitList(list) {
		if rest, ok := strings.CutPrefix(p, "~/"); ok && home != "" {
			p = filepath.Join(home, rest)
		}
		if p != "" {
			paths = append(paths, p)
		}
	}

	return paths
}
