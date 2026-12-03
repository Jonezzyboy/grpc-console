package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheConsolePageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertInertia("Console")
}
