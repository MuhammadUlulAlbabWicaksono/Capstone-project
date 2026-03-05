package requestctx

import "context"

type traceIDKey struct{}

func WithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDKey{}, traceID)
}

func TraceID(ctx context.Context) string {
	v := ctx.Value(traceIDKey{})
	s, _ := v.(string)
	return s
}
