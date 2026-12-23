// Package shopkit is what the shop's Go services share: JSON answers, faults
// the demo can switch on, steps of a request as spans, and panics turned into
// errors with a stack.
package shopkit

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"featuretrace.io/sdk"
)

// WriteJSON answers with body as JSON.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Refuse answers with a message, the shape the storefront reads.
func Refuse(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"message": message})
}

// Read decodes a JSON body of at most 64 KiB.
func Read(r *http.Request, into any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10)).Decode(into)
}

// NewID is 16 random hex characters.
func NewID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Env is an environment variable, or fallback when it is empty.
func Env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// Version is the service.version this process reports to FeatureTrace.
func Version() string {
	for _, pair := range strings.Split(os.Getenv("OTEL_RESOURCE_ATTRIBUTES"), ",") {
		if key, value, ok := strings.Cut(pair, "="); ok && strings.TrimSpace(key) == "service.version" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// UserID stands for a person in telemetry: always the same for an email, and
// not the email.
func UserID(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return "u_" + hex.EncodeToString(sum[:6])
}

// ── Spans ───────────────────────────────────────────────────────────

// Step runs one part of a request as a span of its own, so the waterfall
// shows where the time went. An error marks the span failed.
func Step(ctx context.Context, name string, attrs map[string]any, work func(context.Context) error) error {
	ctx, span := sdk.StartSpan(ctx, name)
	defer span.End()
	for key, value := range attrs {
		span.SetAttr(key, value)
	}
	err := work(ctx)
	if err != nil {
		span.SetError(err.Error())
	}
	return err
}

// As names the part of the feature that the work under ctx belongs to:
// checkout.fraud inside checkout. Its spans, its logs and the calls it makes
// carry that name; the request around it keeps its own.
func As(ctx context.Context, feature string) context.Context {
	trace, ok := sdk.FromContext(ctx)
	if !ok {
		return ctx
	}
	part := *trace
	part.Feature = feature
	return sdk.WithTrace(ctx, &part)
}

// ── Panics ──────────────────────────────────────────────────────────

// Recover answers 500 when a handler panics, and logs the panic with
// OpenTelemetry's exception attributes. FeatureTrace groups failures by the
// type, the message and the first line of the stack that is the shop's own.
// Use it inside the logger's Middleware, where the request has its trace.
func Recover(logger *sdk.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			reason := recover()
			if reason == nil {
				return
			}
			logger.Error(r.Context(), fmt.Sprint(reason), map[string]any{
				"exception.type":       fmt.Sprintf("%T", reason),
				"exception.message":    fmt.Sprint(reason),
				"exception.stacktrace": belowPanic(string(debug.Stack())),
				// Spans carry the version by themselves, log lines do not. With
				// it, FeatureTrace knows which release brought the crash.
				"service.version": Version(),
			})
			Refuse(w, http.StatusInternalServerError, "internal error")
		}()
		next.ServeHTTP(w, r)
	})
}

// belowPanic cuts a stack down to the code that panicked: what is above it
// is this package printing the stack.
func belowPanic(stack string) string {
	at := strings.LastIndex(stack, "\npanic(")
	if at < 0 {
		return stack
	}
	lines := strings.SplitN(stack[at+1:], "\n", 3) // panic(...), its file, the rest
	return lines[len(lines)-1]
}

// ── Serving ─────────────────────────────────────────────────────────

// Serve answers on PORT until the process is told to stop, then sends the
// last spans and metrics.
func Serve(logger *sdk.Logger, mux *http.ServeMux) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	server := &http.Server{
		Addr:              ":" + Env("PORT", "3000"),
		Handler:           logger.Middleware(Recover(logger, mux)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	stop, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go func() {
		<-stop.Done()
		ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = server.Shutdown(ctx)
	}()

	logger.Info(context.Background(), "listening", map[string]any{"addr": server.Addr, "service.version": Version()})
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		logger.Error(context.Background(), err.Error(), nil)
		os.Exit(1)
	}
	ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	_ = logger.Shutdown(ctx)
}
