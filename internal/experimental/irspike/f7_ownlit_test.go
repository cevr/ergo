package irspike

import "testing"

// TestIROwnedSitesMatchSource is the seeded property over owned Ref sites
// (FLIP F7 FORK-OWNLIT, GenerateOwnLit): a Ref's Update and sync.Modify
// given a literal that takes the held value over call the owned form of
// their runtime body, RefUpdateOwned or RefModifyOwned, with the copy
// function of the held type and the value walk's fresh flag; push and
// bumpn take the in-place form (FORK-INPLACE: RefUpdateInPlace,
// RefModifyInPlace, the held local written through *p). In a program that
// starts no task (two seeds in three, OwnLitStarts), each site runs fused
// instead (FORK-REFFUSE, ref-task-local: RefHold, the literal's body
// inline, RefRelease), against the source path's locked call. Each program
// prints the same under both lowerings, and put, take, alias, grow, push,
// bumpn and poke have IR bodies. Mutants f7i-inplace-refused and
// f7i-body-past-let fail it too. Mutant f7o-copy-none (the copy function
// returns its operand) fails it, and f7r-copy-none and f7r-fresh-always
// (the fused release's flag is always true): a later write in place
// reaches a value Get or an aliasing Modify gave back. The plain owned
// form's flag is IR-OWN's (ir-own-ref-fresh-always).
// Mutant f7r-poison-none (the fused form never poisons) fails it at poke's
// defect, whose exit action then reads the Ref. In a program that starts a
// task, roll and peek run inline under RefEnter and RefLeave (FORK
// REF-SHARED, ref-shared-inline: their bodies cannot raise a defect), and
// the other sites keep the locked call; f7s-enter-skips-poison (RefEnter
// reads no poison) fails it at peek in the exit action. A failing seed prints the
// Ergo source, both outcomes and its replay command.
//
// It builds Go because the copy, the flag and the poison act only inside
// the runtime's cell when the compiled program runs: no in-process check
// sees a write in place reach a value given back earlier.
func TestIROwnedSitesMatchSource(t *testing.T) {
	f7Property(t, "TestIROwnedSitesMatchSource", GenerateOwnLit, "put", "take", "alias", "grow", "push", "bumpn", "poke")
}
