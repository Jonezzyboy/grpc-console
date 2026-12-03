# gRPC console

Postman for gRPC. Point it at a server, browse its services, and call any method from an editable JSON request. It needs no generated client code: messages are built at runtime with `dynamicpb`.

- **Service discovery** through gRPC server reflection, or from local `.proto` files for servers without reflection.
- **Request templates** with every field filled in, nested messages included, plus an example response for each method.
- **Headers** sent as gRPC metadata, for `authorization` and the like.
- **Kubernetes services** reached through a `kubectl port-forward` the console starts and stops itself.
- A login, so the console can run somewhere shared.

Built with [Laravel for Go](https://laravel.com/go/docs), Inertia, React, Tailwind and CodeMirror.

## Setup

Needs Go 1.27+ and Node 22+.

```shell
npm install
cp .env.example .env
go run . key:generate
go run . migrate
go run . user:create
npm run dev
```

Open http://localhost:8000 and log in as the user you created.

## Configuration

Set these in `.env`:

| Variable | Purpose |
| --- | --- |
| `GRPC_HOSTS` | Comma-separated servers offered in the server picker, as `host:port` or `k8s://namespace/service:port`. You can still type any address. |
| `GRPC_PROTO_PATHS` | Colon-separated folders or single `.proto` files whose services are listed when a server has no reflection. `~/` is expanded. |
| `GRPC_PROTO_INCLUDES` | Colon-separated import roots used only to resolve imports, such as `googleapis`. |

```dotenv
GRPC_HOSTS=localhost:50051,k8s://default/payments:50052
GRPC_PROTO_PATHS=~/code/payments/proto
GRPC_PROTO_INCLUDES=~/go/pkg/mod/github.com/grpc-ecosystem/grpc-gateway@v1.16.0/third_party/googleapis
```

Without reflection, the console lists only the proto services the server actually serves.

A `k8s://` target uses your current `kubectl` context.

## Usage

1. Pick or type a server, tick **TLS** if it needs it, and add any headers.
2. Click **Connect**, then pick a method from the sidebar.
3. Edit the request and press **Send** or ⌘↵.

## Development

```shell
go test ./...
npm run types:check
npm run check
```

## License

MIT
