package starlarkrt

import (
	"context"

	gwclient "github.com/moby/buildkit/frontend/gateway/client"
	"go.starlark.net/starlark"
)

type gatewayClientContextKey struct{}

const gatewayClientLocalKey = "starlarkrt.gatewayClient"

// ContextWithGatewayClient returns a child context carrying the active BuildKit gateway client.
func ContextWithGatewayClient(ctx context.Context, c gwclient.Client) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if c == nil {
		return ctx
	}
	return context.WithValue(ctx, gatewayClientContextKey{}, c)
}

// GatewayClientFromContext retrieves the BuildKit gateway client stored in ctx, or nil.
func GatewayClientFromContext(ctx context.Context) gwclient.Client {
	if ctx == nil {
		return nil
	}
	c, _ := ctx.Value(gatewayClientContextKey{}).(gwclient.Client)
	return c
}

// ThreadWithGatewayClient attaches the active BuildKit gateway client to thread.
func ThreadWithGatewayClient(thread *starlark.Thread, c gwclient.Client) {
	if thread != nil && c != nil {
		thread.SetLocal(gatewayClientLocalKey, c)
	}
}

// GatewayClientFromThread returns the BuildKit gateway client attached to thread
// or its context.Context, or nil when running outside a BuildKit gateway session.
func GatewayClientFromThread(thread *starlark.Thread) gwclient.Client {
	if thread != nil {
		if c, ok := thread.Local(gatewayClientLocalKey).(gwclient.Client); ok && c != nil {
			return c
		}
		if c := GatewayClientFromContext(ContextFromThread(thread)); c != nil {
			return c
		}
	}
	return nil
}
