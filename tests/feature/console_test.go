package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/tests"
)

func TestTheConsolePageRenders(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/").AssertOK().AssertInertia("Console")
}

func TestTheConsoleOffersTheConfiguredHosts(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"GRPC_HOSTS": "a.test:80, b.test:443,"}))
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/").AssertOK().AssertProp("hosts", []string{"a.test:80", "b.test:443"})
}

func TestGuestsAreSentToLogIn(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirect("/login")
	client.Get("/login").AssertOK().AssertInertia("Login")
}

func TestUsersCanLogInAndOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).
		AssertRedirect("/").
		AssertAuthenticatedAs(&user)
	client.Get("/").AssertOK()

	client.Post("/logout", nil).AssertRedirect("/login").AssertGuest()
}

func TestAWrongPasswordDoesNotLogIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"wrong"}}).AssertGuest()
}

func TestTheCreateUserCommandMakesALoginableUser(t *testing.T) {
	client := tests.New(t)

	client.Command("user:create",
		laraveltest.Answer("What is the user's name?", "Ada"),
		laraveltest.Answer("What is their email address?", "Ada@Example.com"),
		laraveltest.Answer("Choose a password", "correct-horse"),
	).AssertSuccessful()

	client.Post("/login", url.Values{"email": {"ada@example.com"}, "password": {"correct-horse"}}).AssertAuthenticated()
}
