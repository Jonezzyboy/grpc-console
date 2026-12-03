package console

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
)

func Show(r *web.Request) *web.Response {
	return inertia.Render("Console", inertia.Props{"hosts": services.From(r).Hosts})
}
