package logger

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/tracelog"
)

type quietDatabaseLogsKey struct{}
type privateDatabaseLogsKey struct{}

func WithPrivateDatabaseLogs(ctx context.Context) context.Context {
	return context.WithValue(ctx, privateDatabaseLogsKey{}, true)
}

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
		if ctx.Value(privateDatabaseLogsKey{}) == true {
			delete(data, "args")
			if data["err"] != nil {
				data["err"] = errors.New("database operation failed")
			}
		}
		next.Log(ctx, level, msg, data)
	})
}
