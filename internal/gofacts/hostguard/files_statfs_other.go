//go:build !linux && !darwin

package hostguard

// statfsCalls is empty: hostfs declares Statfs on linux and darwin alone,
// the platforms a binding holds for (gobind.Platforms), so there is no
// declaration to guard here.
func statfsCalls() map[string]func(s ambient) error { return nil }
