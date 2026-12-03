package grpccalls

import (
	"encoding/json"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type NewCall struct {
	Target  string            `json:"target"`
	TLS     bool              `json:"tls"`
	Headers map[string]string `json:"headers"`
	Method  string            `json:"method"`
	Request string            `json:"request"`
}

func (f *NewCall) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Target, rule.Required, rule.Max(255)),
		rule.Field(&f.Method, rule.Required, rule.Max(512)),
	)
}

func Store(r *web.Request) *web.Response {
	call, err := r.Validate[NewCall]()
	if err != nil {
		return web.Fail(err)
	}

	response, err := actions.InvokeGRPC(r, actions.GRPCTarget{Address: call.Target, TLS: call.TLS, Headers: call.Headers}, call.Method, json.RawMessage(call.Request))
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusBadGateway)
	}

	return web.JSON(map[string]json.RawMessage{"response": response})
}
