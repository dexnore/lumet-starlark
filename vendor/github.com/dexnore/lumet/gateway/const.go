package gateway

const (
	// KeySyntaxArg is the default build-arg opt key for specifying an external frontend syntax image.
	KeySyntaxArg = "build-arg:BUILDKIT_SYNTAX"
	// KeyRequestID is the default opt key used by BuildKit to select a subrequest.
	KeyRequestID = "requestid"
	// KeyCmdline is the opt key carrying the resolved frontend command line / reference.
	KeyCmdline = "cmdline"
	// KeyFrontendCaps is the opt key listing requested frontend capabilities.
	KeyFrontendCaps = "frontend.caps"
)
