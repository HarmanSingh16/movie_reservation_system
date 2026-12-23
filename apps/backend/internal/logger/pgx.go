package logger

import (
	"context"

	"github.com/jackc/pgx/v5/tracelog"
)

type quietDatabaseLogsKey struct{}

// WithQuietDatabaseLogs suppresses routine database logs for this context.
func WithQuietDatabaseLogs(ctx context.Context) context.Context {
	return context.WithValue(ctx, quietDatabaseLogsKey{}, true)
}

func FilterPgxLogs(next tracelog.Logger) tracelog.Logger {
	return tracelog.LoggerFunc(func(ctx context.Context, level tracelog.LogLevel, msg string, data map[string]any) {
		// pgx emits Release without the context of the caller that used the connection.
		if msg == "Release" && level == tracelog.LogLevelDebug {
			return
		}
		if ctx.Value(quietDatabaseLogsKey{}) == true && level > tracelog.LogLevelWarn {
			return
		}
		next.Log(ctx, level, msg, data)
	})
}
