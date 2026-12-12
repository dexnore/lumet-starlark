package sample

import "context"

const DefaultPort = 8080

var DefaultConfig = ServerConfig{HostName: "localhost", MaxConns: 10}

type PortNumber int

type ServerConfig struct {
	HostName string
	MaxConns int
	WithTLS  bool
}

func (c *ServerConfig) With(name string) *ServerConfig {
	cp := *c
	cp.HostName = name
	return &cp
}

func (c ServerConfig) Async(ctx context.Context) (string, error) {
	return c.HostName, nil
}

func With(name string) string {
	return "with:" + name
}

func NewServer(cfg ServerConfig, opts ...string) (string, int) {
	return cfg.HostName, len(opts)
}

type Handler interface {
	Handle(ctx context.Context, path string) (string, error)
}
