// Package puremembers is the table of the guarded members of
// v1.PureImports: every exported function with no type parameter of each
// package, minus v1.PureImportsExcept, keyed "path.Name" (members_gen.go,
// generated from the pinned toolchain's source by the hostguard test
// TestMembersCurrent). The determinism guard (hostguard) calls them, and
// the check-time evaluator runs a program's or std's extern of one when
// its package's guard line acts (check.PureActs; eval, nativesgo.go). It
// imports only the packages it lists, so the compiler links it.
package puremembers
