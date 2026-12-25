# The fixpoint's slowdown at landing 647

Landing 647 (main f99d04b881..fa4c7c4b15, 38 unit heads) made `compiler/nb2/nb2fixpoint.sh` take 4,176 s where landing 646 took 1,891 s (the lander's timing, one run each, on a shared host). Measured alone, it reproduces. One commit is the cause:

commit: e32c8db57d592118544828a4d198114ed3065d12

It is "fix: the self-hosted checker types and compares a function argument as stage 0 does", the first commit of the head folded by merge 343b07666d55f550ab68017a91e87f268388db1c. The unit is CHECK-SELF-HOSTED-ACCEPTS-A-PARENTHESISED-LITERAL-AND-AN-OWN-PARAMETER-FUNCTION-ARGUMENT-AS-STAGE-0. The function is `assignTakesWhy` (`compiler/check/expr/assign.ergo`): it takes the `Typer` by value and runs on every expression check whose types are equal, so the Go-lowered compiler copies the whole Typer each time.

The slow stage is stage 2, and the program that runs it is stage 1, a Go-lowered binary. The native compiler is not slower: stage 3, a native image doing the same build, went from 6.03T to 6.17T instructions.

## How

- Each point is a clean `git archive` of the commit, built as `nb2fixpoint.sh` does: the tree's `bin/ergo` builds stage 1, stage 1 builds stage 2. GOMAXPROCS=4, a fresh cache, ERGO_GO=system (no network).
- The measure is `perf stat -e instructions:u` over stage 2. Wall seconds stand beside it and vary by box: compare instructions, not seconds, across points.
- One full run per point (343b07666d also had a first run, cut at 3,102 s and 22.4T), one run at a time per box, on 8-core boxes of one size. A point was cut at 26T instructions or 3,100 s; a cut point has no end time, only a lower bound.
- Stage 1 is the control: 3.52T to 3.94T instructions at every point below, so stage 0's own build did not slow down.

## The two ends

f99d04b881 stage2 1546 s
f99d04b881 stage2 instructions:u 12,967,991,514,944 (stage 1: 279 s, 3,949,031,933,177)

fa4c7c4b15 stage2 5834 s
fa4c7c4b15 stage2 instructions:u 33,405,983,548,101 (stage 1: 291 s, 3,942,935,994,048)

2.58 times the instructions.

## The first-parent merges

b532d28893 stage2 1150 s
b532d28893 stage2 instructions:u 12,976,462,570,593 (stage 1: 216 s, 3,841,090,226,417)

642371a8b0 stage2 1365 s
642371a8b0 stage2 instructions:u 13,022,617,435,178 (stage 1: 207 s, 3,855,234,870,246)

c7707c9cfe stage2 1104 s
c7707c9cfe stage2 instructions:u 13,023,615,350,290 (stage 1: 194 s, 3,647,857,279,483)

e770ca0038 stage2 1241 s
e770ca0038 stage2 instructions:u 13,152,866,096,888 (stage 1: 216 s, 3,752,247,794,354); the first parent of 343b07666d

343b07666d stage2 4039 s
343b07666d stage2 instructions:u 33,312,262,528,010 (stage 1: 184 s, 3,753,643,850,920); 2.53 times its first parent's

bf5f748caa stage2 cut at 3102 s
bf5f748caa stage2 instructions:u over 24,530,273,222,568 (stage 1: 240 s, 3,865,938,469,046)

f2a654501c stage2 cut at 2530 s
f2a654501c stage2 instructions:u over 26,097,397,516,190 (stage 1: 195 s, 3,720,237,596,792)

## Inside the head

ddf67a25a6 stage2 1317 s
ddf67a25a6 stage2 instructions:u 15,715,866,904,263 (stage 1: 194 s, 3,619,997,305,782); the commit's parent, an older tree than f99d04b881

e32c8db57d stage2 3182 s
e32c8db57d stage2 instructions:u 34,303,245,090,897 (stage 1: 171 s, 3,522,941,347,303)

2.18 times the parent's instructions. The head's later commits were not measured one by one.

## The function, by a scratch edit

`assignTakesWhy` was changed to take `t mut Typer`, with its three callers, and nothing else (a scratch patch, not committed):

| tree | stage 2 as folded | stage 2 with the edit |
|---|---|---|
| 343b07666d | 4,039 s, 33,312,262,528,010 | 1,327 s, 13,399,692,898,861 |
| fa4c7c4b15 | 5,834 s, 33,405,983,548,101 | 1,333 s, 13,602,070,793,790 |

At fa4c7c4b15 the edit takes back 96.9% of the instructions the landing added, so the range holds no second step of this size. The rest, 0.63T (4.9% of f99d04b881), is spread over the landing and was not bisected.

## Native stage 3

| tree | seconds | instructions:u |
|---|---|---|
| e770ca0038 | 706 | 6,030,868,908,455 |
| 343b07666d | 732 | 6,136,719,705,628 |
| fa4c7c4b15 | 740 | 6,169,752,566,092 |
| fa4c7c4b15 with the edit | 734 | 6,157,574,950,983 |

Stage 2 and stage 3 were the same bytes each time.

## Hint (a): the Go-built bin/ergo-self

It is the same cause: `bin/ergo-self check ./...` in `compiler/` shows the step at the same commit, and the same edit removes it.

| tree | seconds | instructions:u |
|---|---|---|
| ddf67a25a6 | 56 | 1,339,871,631,267 |
| e32c8db57d | 512 | 11,382,655,202,696 |
| e770ca0038 (on the shared host) | 133 | 1,452,121,522,902 |
| 343b07666d | 580 | 12,316,505,604,613 |
| 343b07666d with the edit | 68 | 1,632,323,044,979 |

## Where: the profiles of stage 2

`perf record -F 49`, self time, at the merge and its first parent. Stage 1 is stripped, so the symbols come from its `.gopclntab`. The parent's profile was taken on the shared host and the merge's in a box, so only the shares compare. No call graph was recorded: the profile shows the copying, and the edit above names the caller.

| symbol | e770ca0038 | 343b07666d |
|---|---|---|
| runtime.memmove | 9.92% | 16.68% |
| shared.ergo__CloneSlice_67 | 1.95% | 11.20% |
| shared.Xergo__CloneFn | 1.48% | 7.57% |
| runtime.growslice | 1.72% | 3.85% |
| runtime.mallocgcTinySC2 | 1.31% | 2.84% |
| runtime.greyobject | 0.95% | 2.13% |
| shared.ergo__CloneInst | 0.21% | 1.00% |
| runtime.tryDeferToSpanScan | 13.18% | 9.73% |
| runtime.scanObject | 12.24% | 3.77% |
| nb2/mir.Xergo__CloneFunc | 9.24% | 4.87% |
| runtime.typePointers.next | 8.82% | 1.35% |
| runtime.memclrNoHeapPointers | 7.23% | 5.45% |
