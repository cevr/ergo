# nativeonly

A planted module of TestNativeOnlyPackageEmbedsItsFiles. Its package db declares extern c and embeds a file and a folder; its package use imports db and an asset that an ergo.mod map line selects with a companion. The Go route leaves both out, and the layout still admits those files; the stray files beside them it does not.
