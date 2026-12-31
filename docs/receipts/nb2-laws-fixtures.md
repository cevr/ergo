# Every in-memory fixture of compiler/nb2/laws that the checker refused

`LoadPackages` never asks the checker, so a law could lower a program Ergo refuses and pass. `loadFixture` (`compiler/nb2/laws/load.ergo`) asks it first and fails by the fixture's name and first diagnostic. A fixture that is refused on purpose names its code at the call and fails when it is not refused with that code.

Every other fixture was clean and goes through `loadFixture` too. Each fixture below was lowered though the checker refused it. "moved" means its source is repaired and it goes through `loadFixture`. "refused" means the law is about the refused program, so it keeps its source and names the code.

- fixture ALawsProgramHoldsTheAssetsItsEmbedCallsRead (laws.ergo): S108, embed inside an expression; each file is now a package let: moved
- fixture caseEndDemoSrc, of LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence (laws.ergo): S110, task imported and not used in two of its three programs: moved
- fixture AMachinesLawIsNamedByItsType (leftout.ergo): S104, no type Decision without a std; it brings a prelude with the decision types: moved
- fixture releaseModule, of SlotProviderCloserRunsEveryCase (laws.ergo, native_test.ergo): S105, a failure without try: moved
- fixture selflawsCtorSource (selflaws.ergo): S110, sealr imported and used by one kind only: moved
- fixture ReadsAssetsWithoutImportingEmbed (load.ergo): S104, a string has no Len without a std: moved
- fixture LoadedProgramHoldsTargetAndImportedAssets (load_assets_test.ergo): S108, embed inside an expression: moved
- fixture GenericTopLevelLawsLowerAndRun (genericlaws_test.ergo): S104, a slice has no Append without a std; it brings the declaration: moved
- fixture buildNativeStdDriver (fs_durable_bench_test.ergo): S108, no "trust go benchdrv" in its ergo.mod: moved
- fixture domainNestedFuncSource, of AFunctionInsideAContainerIsDrawn (domain.ergo): S104, a slice has no Len without a std; its laws count with a loop: moved
- fixture lawsTypeCacheFixture, of BuildParamRefCallsTypeAtAtMostOncePerPackage (laws.ergo): S108, a union's variants are records of its package; each variant wraps the foreign record: moved
- fixture pkgimageOwing, of PackageImageJudgesWhatACaseStillOwes (pkgimage_test.ergo): S104, it writes a std and was loaded without naming it: moved
- fixture pkgimageRoutesSource, of PackageImageVerdictsEqualTheOneBodyRoute (pkgimage_test.ergo): S104, a slice has no Len or Append without a std; it is loaded over one that declares both: moved
- fixture selflawsReuseFixture, of MemberLawLoweringReusesPbCacheAndTypeAt (selflaws.ergo): S108, its empty records were written with braces: moved
- fixture rowHome, of AnErgoRowsHomePackageIsLoadedWithItsCaller (load.ergo): no diagnostic; the law came with the merge and loaded without the checker: moved
- fixture leftOutUnbound, of EveryDeclaredLawIsRunOrRefusedByName (laws.ergo): refused: S102 (law EveryDeclaredLawIsRunOrRefusedByName)
- fixture ARefinementsLawIsListedAndJudged at an empty range (laws.ergo): refused: S108 (law ARefinementsLawIsListedAndJudged)
- fixture CapabilityMemberLawRunsPerProvider (selflaws.ergo): refused: S102 (nb2-laws-leftout-names-an-ineligible-law)
- fixture CapabilityMemberLawRunsPerProviderNatively (laws_test.ergo): refused: S102 (law CapabilityMemberLawRunsPerProvider, its native companion)
- fixture DurationAndRuneParamWhereLawsHold (paramwhere.ergo), a where over a duration and one with rune literals: refused: S108 (nb2-laws-paramwhere-duration-scale-off)
- fixture AnIncludedBindingGivesTheIncluderItsObligation, two contexts that include each other (selflaws.ergo): refused: S108 (law AnIncludedBindingGivesTheIncluderItsObligation)
