//go:build integration

package router_test

import (
	"testing"

	fixture "github.com/harmansingh16/mrs/internal/testing"
)

func TestPostgres(t *testing.T) {
	db, cleanup := fixture.SetupTestDB(t)
	defer cleanup()
	check(t, db, true)
}
