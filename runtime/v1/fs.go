package v1

// The clone primitive of std fs's CloneFile (fs/hostwrites.ergo,
// cloneVia): a copy-on-write copy of a file, which shares the source's
// blocks until either is written. The per-host call is cloneFile
// (fs_clone_linux.go, fs_clone_darwin.go, fs_clone_other.go); the typed
// failures (fs.Unsupported is an Ergo type: only the body makes one), the
// mode and the removal of a half-made destination are the Ergo body's, so
// both routes give one outcome.

// The stage of FSHostCloneFile's failure: which step the errno is of.
const (
	cloneAtSource          = 0 // opening from
	cloneAtDestination     = 1 // making to: nothing was made
	cloneFailedMade        = 2 // the clone failed; to was made empty
	cloneUnsupportedMade   = 3 // no clone here; to was made empty
	cloneUnsupportedNoMade = 4 // no clone here; nothing was made
)

// FSHostCloneFile clones the file at from to a new file at to, which it
// makes (never replaces), and answers the errno, 0 on success, and its
// stage: 0 opening from, 1 making to, 2 the clone with to made, 3 no
// clone on this file system with to made, 4 no clone on this host with
// nothing made. A made to has mode 0600 less the umask until the body
// gives it from's mode; the body removes a made to on failure.
//
//ergo:host
//ergo:wait none
func FSHostCloneFile(from string, to string) (int, int) { return cloneFile(from, to) }
