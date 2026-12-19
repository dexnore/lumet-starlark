package gateway

// Build option keys understood by the gateway. They are part of BuildKit's
// frontend protocol and therefore identical for every frontend
// (Dockerfile, Dexfile, ...).
const (
	// KeySyntaxArg is the build-arg that selects an external frontend image.
	KeySyntaxArg = "build-arg:BUILDKIT_SYNTAX"
	// KeyCmdline is set on a forwarded build. Its presence means "you were
	// already selected by someone else", which prevents forwarding loops.
	KeyCmdline = "cmdline"
	// KeyRequestID selects a subrequest (outline, targets, lint, describe).
	KeyRequestID = "requestid"
	// KeyFrontendCaps lists the capabilities required by the client.
	KeyFrontendCaps = "frontend.caps"
)
