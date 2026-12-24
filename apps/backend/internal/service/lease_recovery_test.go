//go:build integration && recovery

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/harmansingh16/mrs/internal/lib/job"
	fixture "github.com/harmansingh16/mrs/internal/testing"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestPaymentLeaseAfterProcessKill(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	if dsn := os.Getenv("MRS_RECOVERY_CHILD_DSN"); dsn != "" {
		pool, err := pgxpool.New(ctx, dsn)
		require.NoError(t, err)
		defer pool.Close()
		claimed, err := job.Claim(ctx, pool, job.Financial)
		require.NoError(t, err)
		require.Equal(t, "payment_webhook", claimed.Kind)
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = tx.Exec(ctx, "UPDATE webhook_events SET processed_at=clock_timestamp() WHERE id=$1", claimed.Reference)
		require.NoError(t, err)
		// Signal only after an uncommitted inbox mutation exists behind a durable lease.
		require.NoError(t, json.NewEncoder(os.Stdout).Encode(claimed))
		_, err = io.Copy(io.Discard, os.Stdin)
		require.NoError(t, err)
		return
	}

	db, cleanup := fixture.SetupTestDB(t)
	defer cleanup()
	target, err := db.Container.ContainerIP(ctx)
	require.NoError(t, err)
	proxy, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "ghcr.io/shopify/toxiproxy:2.12.0",
			ExposedPorts: []string{"8474/tcp", "15432/tcp"},
			WaitingFor:   wait.ForHTTP("/version").WithPort("8474/tcp"),
		}, Started: true,
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, proxy.Terminate(context.Background())) })
	host, err := proxy.Host(ctx)
	require.NoError(t, err)
	port, err := proxy.MappedPort(ctx, "8474/tcp")
	require.NoError(t, err)
	dbPort, err := proxy.MappedPort(ctx, "15432/tcp")
	require.NoError(t, err)
	api := "http://" + net.JoinHostPort(host, port.Port())
	client := http.Client{Timeout: 3 * time.Second}
	request := func(method, path string, body any, want int) {
		t.Helper()
		payload, err := json.Marshal(body)
		require.NoError(t, err)
		req, err := http.NewRequestWithContext(ctx, method, api+path, bytes.NewReader(payload))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		require.Equal(t, want, res.StatusCode)
	}
	request("POST", "/proxies", map[string]any{"name": "postgres", "listen": "0.0.0.0:15432", "upstream": net.JoinHostPort(target, "5432"), "enabled": true}, 201)
	config := db.Pool.Config().Copy()
	config.ConnConfig.Host = host
	config.ConnConfig.Port = uint16(dbPort.Int())
	config.ConnConfig.ConnectTimeout = time.Second
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))
	request("POST", "/proxies/postgres/toxics", map[string]any{"name": "delay", "type": "latency", "stream": "downstream", "attributes": map[string]int{"latency": 750}}, 200)
	delayed, cancelDelay := context.WithTimeout(ctx, 100*time.Millisecond)
	require.Error(t, pool.Ping(delayed))
	cancelDelay()
	request("DELETE", "/proxies/postgres/toxics/delay", nil, 204)

	payments := NewPayments(pool, nil, "")
	require.NoError(t, payments.Receive(ctx, "event_kill", []byte(`{"event":"order.paid","payload":{"order":{"entity":{"id":"order_kill"}}}}`)))
	exe, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestPaymentLeaseAfterProcessKill$")
	dsn := "postgres://" + config.ConnConfig.User + ":" + config.ConnConfig.Password + "@" + net.JoinHostPort(host, strconv.Itoa(dbPort.Int())) + "/" + config.ConnConfig.Database + "?sslmode=disable"
	cmd.Env = []string{"MRS_RECOVERY_CHILD_DSN=" + dsn}
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	defer func() { _ = stdin.Close() }()
	pipe, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	var old job.Job
	require.NoError(t, json.NewDecoder(pipe).Decode(&old))
	require.NotEmpty(t, old.Token)

	request("POST", "/proxies/postgres", map[string]any{"enabled": false}, 200)
	require.Error(t, payments.Receive(ctx, "event_outage", []byte(`{"event":"order.paid","payload":{"order":{"entity":{"id":"order_outage"}}}}`)))
	require.NoError(t, cmd.Process.Kill())
	require.Error(t, cmd.Wait())
	var processed *time.Time
	require.NoError(t, db.Pool.QueryRow(ctx, "SELECT processed_at FROM webhook_events WHERE id=$1", old.Reference).Scan(&processed))
	require.Nil(t, processed)
	var outageEvents int
	require.NoError(t, db.Pool.QueryRow(ctx, "SELECT count(*) FROM webhook_events WHERE event_id='event_outage'").Scan(&outageEvents))
	require.Zero(t, outageEvents)
	request("POST", "/proxies/postgres", map[string]any{"enabled": true}, 200)
	_, err = db.Pool.Exec(ctx, "UPDATE background_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", old.ID)
	require.NoError(t, err)
	renewed, err := job.Claim(ctx, pool, job.Financial)
	require.NoError(t, err)
	require.Equal(t, old.ID, renewed.ID)
	require.NotEqual(t, old.Token, renewed.Token)
	finish := job.Result{Apply: func(ctx context.Context, tx pgx.Tx) error { return markPaymentEvent(ctx, tx, renewed.Reference) }}
	require.ErrorIs(t, job.Finish(ctx, pool, old, finish), job.ErrStale)
	require.NoError(t, job.Finish(ctx, pool, renewed, finish))
	require.NoError(t, db.Pool.QueryRow(ctx, "SELECT processed_at FROM webhook_events WHERE id=$1", old.Reference).Scan(&processed))
	require.NotNil(t, processed)
}
