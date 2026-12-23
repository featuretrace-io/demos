package shopkit

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"featuretrace.io/sdk"
	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/maintnotifications"
)

// OpenCache connects to Valkey. Every command made on a request's context is
// a client span on its trace.
func OpenCache() *redis.Client {
	client := redis.NewClient(&redis.Options{
		Addr:         Env("CACHE_ADDR", "cache:6379"),
		DialTimeout:  time.Second,
		ReadTimeout:  time.Second,
		WriteTimeout: time.Second,
		MaxRetries:   1,
		// Redis Cloud's handshake: Valkey answers it with an error, which would
		// be on the trace of whoever opened the connection.
		MaintNotificationsConfig: &maintnotifications.Config{Mode: maintnotifications.ModeDisabled},
	})
	client.AddHook(spans{addr: client.Options().Addr})
	return client
}

// spans is a hook of the client: the SDK measures HTTP by itself, anything
// else takes a few lines.
type spans struct{ addr string }

func (s spans) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) { return next(ctx, network, addr) }
}

func (s spans) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		return s.around(ctx, strings.ToUpper(cmd.Name()), func(ctx context.Context) error { return next(ctx, cmd) })
	}
}

func (s spans) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		return s.around(ctx, "PIPELINE", func(ctx context.Context) error { return next(ctx, cmds) })
	}
}

func (s spans) around(ctx context.Context, operation string, run func(context.Context) error) error {
	ctx, span := sdk.StartSpan(ctx, operation+" valkey")
	defer span.End()
	span.Kind = sdk.SpanKindClient
	span.SetAttr("db.system.name", "valkey")
	span.SetAttr("db.operation.name", operation)
	span.SetAttr("server.address", s.addr)
	err := run(ctx)
	if err != nil && !errors.Is(err, redis.Nil) { // Nil: no such key
		span.SetError(err.Error())
	}
	return err
}
