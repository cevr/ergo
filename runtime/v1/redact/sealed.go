package redact

// The marker of the runtime-backed std protocol of this package (as
// runtime/v1's sealed.go): no runtime state or dispatch.
func (*Redacted[T]) runtimeOnly() {}
