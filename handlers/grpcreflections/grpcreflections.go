package grpcreflections

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type NewReflection struct {
	Target  string            `json:"target"`
	TLS     bool              `json:"tls"`
	Headers map[string]string `json:"headers"`
}

func (f *NewReflection) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Target, rule.Required, rule.Max(255)),
	)
}

// Store lists the target's services; it's a POST so header values such as tokens stay out of URLs and logs.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewReflection]()
	if err != nil {
		return web.Fail(err)
	}

	services, err := actions.GRPCServices(r, actions.GRPCTarget{Address: form.Target, TLS: form.TLS, Headers: form.Headers})
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadGateway)
	}

	return web.JSON(map[string]any{"services": services})
}
