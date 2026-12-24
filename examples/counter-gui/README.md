# counter-gui

A counter with buttons, a choice of step and keys, written once against
std `ui` and shown by any ui host: `ui.TestHost` here. Half of the desktop
showcase's showcase (X-gui). Its window leg ran on the MyGo host, which left
main at the tag `go-hosts-final`; it is gone until a native host serves it.

- `counter/` is the model: a machine (`Counter`) over a `Count`, with its
  laws. `Dec` stops at zero; a step outside 1 to 100 is ignored.
  - `IncThenDecRestores`, `NeverNegative`, `ResetKeepsTheStep`,
    `BadStepIgnored` (`ergo test counter`).
- `view/` is the screen: the count, `dec`/`inc`/`reset`, a check box per
  step (`ui.Each`, keyed by the step), and keys `+`, `-`, `0` (`ui.OnKey`).
  It reads the count and names signals; it never changes anything itself.
- `script/` reads scene scripts (`tap LABEL`, `key NAME`, `settle`) into
  `ui.Act`s any host plays, and writes seeded ones (`Gen`).
- `cmd/counter-gui` is the headless leg and the only place that chooses:
  the test host and its manual clock.

```sh
ergo build examples/counter-gui/cmd/counter-gui -o /tmp/counter-gui
/tmp/counter-gui gen -seed 7 -n 20 | /tmp/counter-gui -screen
```

It prints `N: count V by B` after each step (`no node L` for a label not on
the screen) and, with `-screen`, the screen as text. The program needs no Go
and stays in the default gate.
