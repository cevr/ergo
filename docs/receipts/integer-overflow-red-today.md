# Receipt: what the integer overflow programs print before a signed overflow stops

2026-12-28 to 2026-12-30. Each law program of [types.md, Integer overflow](../spec/types.md#integer-overflow) is listed in `compiler/nb2/testdata/overflow-programs.txt` with its specified answer in `NAME.want`. This receipt holds what each route printed beside that answer. No compiler change is in the tree yet, so these are the reds the building changes turn green.

Of the 15 programs, ten wrap where they must stop, one calls operations std does not have yet, one is refused in full by the Go checker and in part by the Ergo checker, and three already answer as specified.

## Routes

| route | command |
| --- | --- |
| Go route | `bin/ergo run FILE` and `bin/ergo-self run FILE` |
| interpreter, native, counted native | `compiler/nb2/nb2agree.sh` with `NB2AGREE_LIST` naming the programs, `NB2AGREE_ONLY_LIST=1`, `NB2AGREE_NO_GO=1`; amd64 |
| evaluator | `bin/ergo-self test --fresh --eval-kinds`, on a scratch copy of each program whose `main` is a function `line` and a law that compares it with the specified answer |
| native on arm64 | not run: these runs were on amd64 only |

On every program that runs, the first two rows of routes printed the same bytes with status 0. The evaluator gave the same values, with two differences that are not about overflow:

- `ovfduration`: it writes a duration as a count (`1500000000ns`), where the other routes write `1.5s`.
- `ovfconv`: its line numbers are one less, because the copy has one import fewer.

The evaluator did not run `ovfconst` and `ovfwrapping`: neither passes the checker.

The runs were at 59c0da3913 with this specification's files added. `ovfunsigned`, `ovflet` and `ovfconst` changed after that and were run again at 5ee866f7e2, as was the evaluator.

## Red: the value wraps where the program must stop

Each cell lists the parts of the program's one line in order.

| program | rule | prints today | specified |
| --- | --- | --- | --- |
| `ovfint` | 1 | `9223372036854775807 -9223372036854775808 -9223372036854775808`<br>`-9223372036854775808`<br>`9223372036854775807`<br>`-2`<br>`9223372036854775807`<br>`-9223372036854775808`<br>`-9223372036854775808` | `9223372036854775807 -9223372036854775808 -9223372036854775808`<br>`integer overflow at ovfint.ergo:26:32`<br>`integer overflow at ovfint.ergo:28:32`<br>`integer overflow at ovfint.ergo:30:32`<br>`integer overflow at ovfint.ergo:34:6`<br>`integer overflow at ovfint.ergo:40:8`<br>`integer overflow at ovfint.ergo:45:5` |
| `ovfint8` | 1 | `127 -128 -128`<br>`-128`<br>`127`<br>`-2`<br>`127`<br>`-128`<br>`-128` | `127 -128 -128`<br>`integer overflow at ovfint8.ergo:23:35`<br>`integer overflow at ovfint8.ergo:25:35`<br>`integer overflow at ovfint8.ergo:27:35`<br>`integer overflow at ovfint8.ergo:31:4`<br>`integer overflow at ovfint8.ergo:37:4`<br>`integer overflow at ovfint8.ergo:43:4` |
| `ovfint16` | 1 | `32767 -32768 -32768`<br>`-32768`<br>`32767`<br>`-2`<br>`32767`<br>`-32768`<br>`-32768` | `32767 -32768 -32768`<br>`integer overflow at ovfint16.ergo:26:38`<br>`integer overflow at ovfint16.ergo:28:38`<br>`integer overflow at ovfint16.ergo:30:38`<br>`integer overflow at ovfint16.ergo:34:4`<br>`integer overflow at ovfint16.ergo:40:4`<br>`integer overflow at ovfint16.ergo:46:4` |
| `ovfint32` | 1 | `2147483647 -2147483648 -2147483648`<br>`-2147483648`<br>`2147483647`<br>`-2`<br>`2147483647`<br>`-2147483648`<br>`-2147483648` | `2147483647 -2147483648 -2147483648`<br>`integer overflow at ovfint32.ergo:23:38`<br>`integer overflow at ovfint32.ergo:25:38`<br>`integer overflow at ovfint32.ergo:27:38`<br>`integer overflow at ovfint32.ergo:31:4`<br>`integer overflow at ovfint32.ergo:37:4`<br>`integer overflow at ovfint32.ergo:43:4` |
| `ovfint64` | 1 | `9223372036854775807 -9223372036854775808 -9223372036854775808`<br>`-9223372036854775808`<br>`9223372036854775807`<br>`-2`<br>`9223372036854775807`<br>`-9223372036854775808`<br>`-9223372036854775808` | `9223372036854775807 -9223372036854775808 -9223372036854775808`<br>`integer overflow at ovfint64.ergo:23:38`<br>`integer overflow at ovfint64.ergo:25:38`<br>`integer overflow at ovfint64.ergo:27:38`<br>`integer overflow at ovfint64.ergo:31:4`<br>`integer overflow at ovfint64.ergo:37:4`<br>`integer overflow at ovfint64.ergo:43:4` |
| `ovfneg` | 2 | `127 -9223372036854775807`<br>`-128`<br>`-32768`<br>`-2147483648`<br>`-9223372036854775808`<br>`-9223372036854775808` | `127 -9223372036854775807`<br>`integer overflow at ovfneg.ergo:22:26`<br>`integer overflow at ovfneg.ergo:24:29`<br>`integer overflow at ovfneg.ergo:26:29`<br>`integer overflow at ovfneg.ergo:28:29`<br>`integer overflow at ovfneg.ergo:30:23` |
| `ovfdiv` | 2 | `0 0 0 0 0`<br>`-128`<br>`-32768`<br>`-2147483648`<br>`-9223372036854775808`<br>`-9223372036854775808`<br>`-9223372036854775808` | `0 0 0 0 0`<br>`integer overflow at ovfdiv.ergo:22:36`<br>`integer overflow at ovfdiv.ergo:26:40`<br>`integer overflow at ovfdiv.ergo:30:40`<br>`integer overflow at ovfdiv.ergo:34:40`<br>`integer overflow at ovfdiv.ergo:38:32`<br>`integer overflow at ovfdiv.ergo:44:4` |
| `ovfduration` | 1, 2 | `1.5s`<br>`-2562047h47m16.854775808s`<br>`2562047h47m16.854775807s`<br>`-2562047h47m16.854775808s` | `1.5s`<br>`integer overflow at ovfduration.ergo:21:47`<br>`integer overflow at ovfduration.ergo:23:47`<br>`integer overflow at ovfduration.ergo:25:33` |
| `ovflet` | 4 | `126`<br>`-128`<br>`1`<br>`-128`<br>`-56` | `126`<br>`integer overflow at ovflet.ergo:33:45`<br>`integer overflow at ovflet.ergo:34:45`<br>`integer overflow at ovflet.ergo:35:39`<br>`integer overflow at ovflet.ergo:28:4` |
| `ovfstops` | 8, 9 | `before` then `after -4611686018427387904` | `panic: integer overflow at ovfstops.ergo:14:5` on standard error, status 2, after `before` |

## Red: the operations are not in std

`ovfwrapping` (rule 7) is refused by both checkers with 15 S104, one for each call, such as `bits.WrappingAdd8 is not an exported declaration of package bits`. Specified: `-128 127 1`<br>`-32768 32767 1`<br>`-2147483648 2147483647 1`<br>`-9223372036854775808 9223372036854775807 1`<br>`-9223372036854775808 9223372036854775807 1`.

## Red in the Ergo checker only: constants

`ovfconst` (rule 4) has ten constant expressions past their type. The Go checker (`bin/ergo`) gives the ten specified S108. The Ergo checker (`bin/ergo-self`) gives eight, one of them with the wrong text:

| position | Ergo checker today | specified |
| --- | --- | --- |
| 14:11 | nothing | `the constant 9223372036854775808 overflows int` |
| 17:18 | `the constant constant overflows uint64` | `the constant 18446744073709551616 overflows uint64` |
| 18:11 | nothing | `the constant -9223372036854775809 overflows int` |

## Green today, and to stay so

| program | rule | prints today, as specified |
| --- | --- | --- |
| `ovfunsigned` | 3 | `0 2 1 255`<br>`0 2 1 65535`<br>`0 2 1 4294967295`<br>`0 2 1 18446744073709551615`<br>`0 2 1 18446744073709551615`<br>`0 2 1 18446744073709551615` |
| `ovfshift` | 5 | `-2 -128 0 -2 0 -1 0` |
| `ovfconv` | 6 | `-128 -56`<br>`conversion at ovfconv.ergo:23:27: 128 does not fit int8`<br>`conversion at ovfconv.ergo:25:27: -1 does not fit uint` |
