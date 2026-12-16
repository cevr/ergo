package residue

// td is a list of this package's testdata.
func td(name string) string { return Dir + "/testdata/" + name }

// Rules is every rule of the tree, in the order a run reports them, with
// the files each reads (Rule.Inputs). TestMemoKeepsWhatARuleReads holds
// each list to what its rule reads.
var Rules = []Rule{
	{Name: "AnswerStoresHaveARow", Check: AnswerStoresHaveARow, Inputs: []string{td("answer-stores.txt"), "*.go"}},
	{Name: "CheckerNamesNoStdPackage", Check: CheckerNamesNoStdPackage, Inputs: []string{"internal/stage0/check/*.go", "!*_test.go", td("std-names-allow.txt")}},
	{Name: "CompilerReadsNoStdMembership", Check: CompilerReadsNoStdMembership, Inputs: stdInputs(), Named: stdOutside, NamedReads: []string{"*.go"}},
	{Name: "ErgoBuildsReadOneSetting", Check: ErgoBuildsReadOneSetting, Inputs: []string{"*.go"}},
	{Name: "ExecEnvIsAValue", Check: ExecEnvIsAValue, Inputs: []string{"runtime/v1/"}},
	{Name: "GitCallsTakeNoOptionalLocks", Check: GitCallsTakeNoOptionalLocks, Inputs: []string{"*.go"}},
	{Name: "GoFilesAreFormatted", Check: GoFilesAreFormatted, Inputs: []string{"*.go", "!internal/linked/"}},
	{Name: "GoModulesAgreeOnTheToolchain", Check: GoModulesAgreeOnTheToolchain, Inputs: []string{"go.mod", "*/go.mod"}},
	{Name: "GobindStdBuildIsFullTier", Check: GobindStdBuildIsFullTier, Inputs: []string{"internal/gobind/"}},
	{Name: "LedgerEditsApplyOnce", Check: LedgerEditsApplyOnce, Inputs: []string{"*testdata/mutants.json", "*_test.go", "*.ergo", "*ergo.mod", "*Makefile", td("ledger-drift.txt"), "scripts/mutants/commands.json"}, Named: ledgerNamed},
	{Name: "LintRulesReadNoSpelling", Check: LintRulesReadNoSpelling, Inputs: []string{"internal/stage0/lint/"}},
	{Name: "LoweringKeysOnNoStdName", Check: LoweringKeysOnNoStdName, Inputs: []string{"internal/stage0/lower/*.go", "!*_test.go", td("std-names.txt"), td("prelude-unions.txt")}},
	{Name: "LoweringNamesNoPreludeUnion", Check: LoweringNamesNoPreludeUnion, Inputs: []string{"internal/stage0/lower/*.go", "internal/stage0/check/*.go", "internal/stage0/eval/*.go", "toolchain/ir/*.go", "!*_test.go", td("prelude-unions.txt")}},
	{Name: "PatchHooksBudgeted", Check: PatchHooksBudgeted, Inputs: []string{"toolchain/ir/"}},
	{Name: "RuntimeWaitsPark", Check: RuntimeWaitsPark, Inputs: []string{"runtime/v1/*.go", td("runtime-waits-allow.txt")}},
	{Name: "ShortcutsAreRegistered", Check: ShortcutsAreRegistered, Inputs: []string{"internal/stage0/lower/", td("unsafe.txt")}},
	{Name: "SketchBuildsSayWhy", Check: SketchBuildsSayWhy, Inputs: []string{"*_test.go", td("builds-go-allow.txt")}},
	{Name: "SplitsPinNoDomain", Check: SplitsPinNoDomain, Inputs: []string{"*_test.go", td("split-pin-allow.txt")}},
	{Name: "StorePlatformsAreGobinds", Check: StorePlatformsAreGobinds, Inputs: []string{"internal/closure/stdcache_test.go", "internal/gobind/load.go"}},
	{Name: "TestCommentsNameLedgerRows", Check: TestCommentsNameLedgerRows, Inputs: []string{"*testdata/mutants.json", "*_test.go", td("mutant-names-allow.txt")}},
	{Name: "TestsCompareNoWallClock", Check: TestsCompareNoWallClock, Inputs: []string{"*_test.go", td("wallclock-allow.txt")}},
	{Name: "TestsRemoveTheirTemporaryFiles", Check: TestsRemoveTheirTemporaryFiles, Inputs: []string{"*.go", td("tempdir-allow.txt")}},
	{Name: "TestsWaitNoFixedTime", Check: TestsWaitNoFixedTime, Inputs: []string{"*.go", td("fixedwait-allow.txt")}},
	{Name: "UnsafeBodiesListed", Check: UnsafeBodiesListed, Inputs: []string{"*.go", td("unsafe.txt")}},
	{Name: "ValueRuleReadsNoOperation", Check: ValueRuleReadsNoOperation, Inputs: []string{"internal/stage0/lower/", "runtime/v1/"}},
}
