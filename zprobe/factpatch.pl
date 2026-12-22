undef $/; $_=<STDIN>;
s/(func controlEnding\(.*?\n\tlet at = try unparen\(pb, fb, x\)\n)/$1\tlet dbgE = (try typedOf(pb, fb)).T.Endings
	let dbgT = (try parsedOf(pb, fb)).Tree
	match syntax.ViewOf(dbgT, at) {
	case syntax.CallExpr as ce:
		match dense.Unpack(ce.Trailing) {
		case option.Some as b:
			match syntax.ViewOf(dbgT, b.Value) {
			case syntax.BlockStmt as bs:
				match syntax.ViewOf(dbgT, syntax.Item(dbgT, bs.List, syntax.Len(bs.List)-1)) {
				case syntax.ExprStmt as es:
					return refuse("FACT with=" + dbgFact(expr.EndingFactAt(dbgE, try pnode(pb, fb, at))) + " blocktail=" + dbgFact(expr.EndingFactAt(dbgE, try pnode(pb, fb, es.X))))
				case _:
				}
			case _:
			}
		case option.None:
		}
	case syntax.CatchExpr as ce:
		match syntax.ViewOf(dbgT, syntax.Item(dbgT, ce.Arms, 0)) {
		case syntax.CatchArm as ca:
			match syntax.ViewOf(dbgT, syntax.Item(dbgT, ca.Body, syntax.Len(ca.Body)-1)) {
			case syntax.ExprStmt as es:
				return refuse("FACT catch=" + dbgFact(expr.EndingFactAt(dbgE, try pnode(pb, fb, at))) + " armtail=" + dbgFact(expr.EndingFactAt(dbgE, try pnode(pb, fb, es.X))))
			case _:
			}
		case _:
		}
	case _:
	}
/s or die "no anchor";
$_ .= "\nfunc dbgFact(f expr.EndingFact) string {\n\tmatch f {\n\tcase expr.EndsFailing:\n\t\t\"EndsFailing\"\n\tcase expr.EndsValued:\n\t\t\"EndsValued\"\n\tcase expr.EndsUnsaid:\n\t\t\"EndsUnsaid\"\n\t}\n}\n";
print;
