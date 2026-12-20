# package-let

A package-level let's initializer runs once, at start, in a closed
context: its target is "the initializer of NAME", with an empty error row
and an empty capability row (internal/stage0/check checkPkgVar). Stage 0
refuses a failure nothing handles there with S105, one a try lets escape
with S101, and a capability no with provides with S102. A let inside a
function, an initializer that handles the failure with a catch, a pure
call, a function literal whose own row lists the capability, and a with
of a package context (which provides the capability) are admitted.

A package `let X = context { … }` is a context declaration, not a let, in
both checkers, so no let walk sees it.
