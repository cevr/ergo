R=$PWD
rm -rf /tmp/cc && cp -r compiler /tmp/cc
cd /tmp/cc
python3 - <<'PY'
p='/tmp/cc/eval/release.ergo'
s=open(p).read()
old='''	prog.Releases.Walks = prog.Releases.Walks + 1
	prog.Releases.Pkgs = prog.Releases.Pkgs.Append(diag.Releases(d.S, d.K, d.T, prog.Releases.Res))
}'''
new='''	prog.Releases.Walks = prog.Releases.Walks + 1
	prog.Releases.Pkgs = prog.Releases.Pkgs.Append(diag.Releases(d.S, d.K, d.T, prog.Releases.Res))
	if pkgPath == "scr/t" || pkgPath == "main" {
		let mut code = 10000000 + int(pkgIdx) * 1000000 + prog.Releases.Res.Len() * 10000
		for i, pp in prog.PkgPaths {
			if pp == "scr/mm" { code = code + i * 100 }
		}
		for dep in d.K.Deps {
			if dep.Path == "scr/mm" { code = code + 10 }
			if prog.Releases.Res.Get(dep.Path) != option.None { code = code + 1 }
		}
		let dbg = []int{}
		let _ = dbg[code]
	}
}'''
assert old in s
s=s.replace(old,new)
open(p,'w').write(s)
PY
ERGO_STD="$R/std" $R/bin/ergo build -o $R/bin/ergo-dbg ./cmd/ergo || exit 1
cd $R/.scratch/m
ERGO_STD="$R/std" CI=1 $R/bin/ergo-dbg test --fresh -j 1 ./t 2>&1 | grep -v "runs: --fresh" | head -n 3
