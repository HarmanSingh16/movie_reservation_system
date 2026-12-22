//go:build integration

package router_test

import (
	fixture "github.com/sriniously/go-boilerplate/internal/testing"
	"testing"
)

func TestPostgres(t *testing.T) {
	db, cleanup := fixture.SetupTestDB(t)
	defer cleanup()
	check(t, db, true)
}
