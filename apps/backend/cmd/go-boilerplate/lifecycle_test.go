//go:build integration

package main

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
	fixture "github.com/sriniously/go-boilerplate/internal/testing"
	"github.com/stretchr/testify/require"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestShutdownAndOutage(t *testing.T) {
	db, cleanup := fixture.SetupTestDB(t)
	defer cleanup()
	d := db.Config.Database
	dir := t.TempDir()
	binary := filepath.Join(dir, "backend")
	out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput()
	require.NoError(t, err, string(out))
	env, err := godotenv.Read("../../.env.sample")
	require.NoError(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	env["MRS_SERVER.PORT"] = fmt.Sprint(port)
	env["MRS_DATABASE.HOST"] = d.Host
	env["MRS_DATABASE.PORT"] = fmt.Sprint(d.Port)
	env["MRS_DATABASE.USER"] = d.User
	env["MRS_DATABASE.PASSWORD"] = d.Password
	env["MRS_DATABASE.NAME"] = d.Name
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		return cmd
	}
	out, err = command("migrate", "up").CombinedOutput()
	require.NoError(t, err, string(out))
	cmd := command("serve")
	require.NoError(t, cmd.Start())
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	}()
	client := http.Client{Timeout: 2 * time.Second}
	probe := func(path string) int {
		resp, e := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health/%s", port, path))
		if e != nil {
			return 0
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	ready := func() bool { return probe("ready") == 200 }
	require.Eventually(t, ready, 8*time.Second, 100*time.Millisecond)
	cfg := db.Pool.Config().ConnConfig.Copy()
	cfg.Database = "postgres"
	admin, err := pgx.ConnectConfig(ctx, cfg)
	require.NoError(t, err)
	defer admin.Close(ctx)
	alter := "ALTER DATABASE " + pgx.Identifier{d.Name}.Sanitize() + " ALLOW_CONNECTIONS "
	_, err = admin.Exec(ctx, alter+"false")
	require.NoError(t, err)
	_, err = admin.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname=$1", d.Name)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return probe("ready") == 503 }, 5*time.Second, 100*time.Millisecond)
	require.Equal(t, 200, probe("live"))
	_, err = admin.Exec(ctx, alter+"true")
	require.NoError(t, err)
	require.Eventually(t, ready, 5*time.Second, 100*time.Millisecond)
	require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))
	require.NoError(t, cmd.Wait())
}
