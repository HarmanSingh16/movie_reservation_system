package logger

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/tracelog"
)

func TestFilterPgxLogs(t *testing.T) {
	ctx := context.Background()
	quiet := WithQuietDatabaseLogs(ctx)
	var messages []string
	filter := FilterPgxLogs(tracelog.LoggerFunc(func(_ context.Context, _ tracelog.LogLevel, msg string, _ map[string]any) {
		messages = append(messages, msg)
	}))

	filter.Log(quiet, tracelog.LogLevelDebug, "Acquire", nil)
	filter.Log(quiet, tracelog.LogLevelInfo, "worker query", nil)
	filter.Log(ctx, tracelog.LogLevelDebug, "Release", nil)
	filter.Log(quiet, tracelog.LogLevelError, "worker error", nil)
	filter.Log(ctx, tracelog.LogLevelInfo, "request query", nil)

	want := []string{"worker error", "request query"}
	if !reflect.DeepEqual(messages, want) {
		t.Fatalf("logged messages %v, want %v", messages, want)
	}
}
