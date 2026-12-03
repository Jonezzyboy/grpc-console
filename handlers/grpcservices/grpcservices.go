package grpcservices

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type Target struct {
	Target string `json:"target"`
	TLS    bool   `json:"tls"`
}

func (f *Target) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Target, rule.Required, rule.Max(255)),
	)
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[Target]()
	if err != nil {
		return web.Fail(err)
	}

	services, err := actions.GRPCServices(r, q.Target, q.TLS)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadGateway)
	}

	return web.JSON(map[string]any{"services": services})
}
