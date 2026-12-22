import re
p='compiler/check/lowerfacts/lowerfacts.ergo'
s=open(p).read()
s=s.replace("let (_, _, withs) = rows.RowsAndWiths(s, k, t, uint32(4294967295), 1)\n\t","",1).replace("Withs: withs}","Withs: rows.Withs(s, k, t)}",1)
s=s.replace('''	let mut seen = Map[string, bool]{}
	let mut uniq''','''	for w in f.Withs {
		let line = "acq \\(at(k, lines, w.File, syntax.NodePos(k.Parsed[w.File], w.At))) op \\(w.Operand): "
		match w.Acquired {
		case rows.AcquiredList as l:
			for i, q in l.List {
				out = out.Append("\\(line)\\(i) \\(q.Entry.Context)#\\(q.Entry.Index) \\(q.Caps.Len()) close=\\(q.Close) lent=\\(q.Lent)")
			}
			out = out.Append("\\(line)n=\\(l.List.Len())")
		case rows.AcquiredImport as i:
			out = out.Append("\\(line)import \\(i.Path).\\(i.Name)")
		case rows.AcquiredLocal:
			out = out.Append("\\(line)local")
		case rows.AcquiredValue:
			out = out.Append("\\(line)value")
		case rows.AcquiredRefused:
			out = out.Append("\\(line)refused")
		}
	}
	out = out.Append("cnt withs=\\(rows.TmpWiths(k)) facts=\\(f.Withs.Len()) walk=\\(rows.NeedsWalk(k))")
	let mut seen = Map[string, bool]{}
	let mut uniq''',1)
open(p,'w').write(s)
p='compiler/check/rows/withfacts.ergo'
s=open(p).read()
s+='''
func TmpWiths(k expr.Pkg) int {
	let mut n = 0
	for p in k.Parsed {
		if p.Failed {
			continue
		}
		for i in 0..syntax.NumNodes(p.Tree) {
			let x = syntax.NodeAt(p.Tree, i)
			if syntax.KindOf(p.Tree, x) == syntax.KCallExpr && isWith(p, syntax.CallExprOf(p.Tree, x).Fun) {
				n = n + syntax.Len(syntax.CallExprOf(p.Tree, x).Args)
			}
		}
	}
	n
}
'''
open(p,'w').write(s)
