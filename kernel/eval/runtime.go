package eval

import (
	"fmt"

	"valoric-go/kernel/ir"
)

func (rt *Rt) clone() *Rt {
	return &Rt{
		App:            rt.App,
		CellTy:         rt.CellTy,
		Cells:          copyCells(rt.Cells),
		Slots:          copySlots(rt.Slots),
		Kinds:          rt.Kinds,
		Paths:          rt.Paths,
		ByCell:         rt.ByCell,
		Order:          rt.Order,
		DerivedFrom:    rt.DerivedFrom,
		DerivedSources: rt.DerivedSources,
		DerivedBySrc:   rt.DerivedBySrc,
		DerivedOrder:   rt.DerivedOrder,
	}
}

func copyCells(in map[ir.CellId]ir.Val) map[ir.CellId]ir.Val {
	out := make(map[ir.CellId]ir.Val, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func copySlots(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// seed fills kinds/paths/slots by walking the authored tree.
func seed(n ir.Node, path string, kinds map[ir.NodeId]ir.NodeKind, paths map[ir.NodeId]string, slots map[string]string) {
	kinds[n.Id] = n.K
	paths[n.Id] = path
	switch n.K {
	case ir.NStack:
		for i, k := range n.KData.Stack.Kids {
			seedEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), kinds, paths, slots)
		}
	case ir.NEach:
		for i, k := range n.KData.Each.Kids {
			seedEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), kinds, paths, slots)
		}
	case ir.NGrid:
		for i, k := range n.KData.Grid.Kids {
			seedEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), kinds, paths, slots)
		}
	case ir.NScreen:
		for i, k := range n.KData.Screen.Kids {
			seedEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), kinds, paths, slots)
		}
	case ir.NText:
		slots[seat(n.Id, ir.SText)] = n.KData.Text.Content
	case ir.NButton:
		slots[seat(n.Id, ir.SLabel)] = n.KData.Button.Label
	}
}

func seedEntry(e ir.ChildEntry, path string, kinds map[ir.NodeId]ir.NodeKind, paths map[ir.NodeId]string, slots map[string]string) {
	kinds[e.Id] = e.K
	paths[e.Id] = path
	switch e.K {
	case ir.NStack:
		for i, k := range e.KData.Stack.Kids {
			seedEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), kinds, paths, slots)
		}
	case ir.NEach:
		for i, k := range e.KData.Each.Kids {
			seedEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), kinds, paths, slots)
		}
	case ir.NGrid:
		for i, k := range e.KData.Grid.Kids {
			seedEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), kinds, paths, slots)
		}
	case ir.NScreen:
		for i, k := range e.KData.Screen.Kids {
			seedEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), kinds, paths, slots)
		}
	case ir.NText:
		slots[seat(e.Id, ir.SText)] = e.KData.Text.Content
	case ir.NButton:
		slots[seat(e.Id, ir.SLabel)] = e.KData.Button.Label
	}
}

// run fires each touched edge exactly once, in the fixed order.
func run(rt *Rt, touched map[int]bool) {
	for _, i := range rt.Order {
		if !touched[i] {
			continue
		}
		e := rt.App.Edges[i]
		if e.Src.CellId == nil {
			continue
		}
		rt.Slots[seat(e.Dst, e.Slot)] = Lam(e.Fn, rt.Cells[*e.Src.CellId])
	}
}

// writeAction turns an action into writes, mirroring Eval.hx write().
func writeAction(rt *Rt, act ir.ActionData) []Write {
	if act.Set != nil {
		return []Write{{Cell: act.Set.Cell, Val: act.Set.To}}
	}
	if act.Incr != nil {
		cur := rt.Cells[act.Incr.Cell]
		if cur.IsInt() {
			return []Write{{Cell: act.Incr.Cell, Val: ir.VInt(cur.AsInt() + 1)}}
		}
	}
	if act.Toggle != nil {
		cur := rt.Cells[act.Toggle.Path.Root]
		if cur.IsBool() {
			return []Write{{Cell: act.Toggle.Path.Root, Val: ir.VBool(!cur.AsBool())}}
		}
	}
	return nil
}

// foldKind folds a node kind back into a document node.
func foldKind(rt *Rt, n ir.Node) ir.Node {
	switch n.K {
	case ir.NText:
		return ir.Node{Id: n.Id, K: ir.NText, KData: ir.NodeKindData{Text: &ir.NodeText{Content: rt.Slots[seat(n.Id, ir.SText)]}}}
	case ir.NButton:
		return ir.Node{Id: n.Id, K: ir.NButton, KData: ir.NodeKindData{Button: &ir.NodeButton{
			Label: rt.Slots[seat(n.Id, ir.SLabel)],
			Act:   n.KData.Button.Act,
		}}}
	case ir.NInput:
		return n
	case ir.NStack:
		kids := make([]ir.ChildEntry, 0, len(n.KData.Stack.Kids))
		for _, k := range n.KData.Stack.Kids {
			kids = append(kids, foldEntry(rt, k))
		}
		return ir.Node{Id: n.Id, K: ir.NStack, KData: ir.NodeKindData{Stack: &ir.NodeStack{
			Dir: n.KData.Stack.Dir, Gap: n.KData.Stack.Gap, Kids: kids,
		}}}
	case ir.NGrid:
		kids := make([]ir.ChildEntry, 0, len(n.KData.Grid.Kids))
		for _, k := range n.KData.Grid.Kids {
			kids = append(kids, foldEntry(rt, k))
		}
		return ir.Node{Id: n.Id, K: ir.NGrid, KData: ir.NodeKindData{Grid: &ir.NodeGrid{
			Cols: n.KData.Grid.Cols, Gap: n.KData.Grid.Gap, Kids: kids,
		}}}
	case ir.NScreen:
		kids := make([]ir.ChildEntry, 0, len(n.KData.Screen.Kids))
		for _, k := range n.KData.Screen.Kids {
			kids = append(kids, foldEntry(rt, k))
		}
		return ir.Node{Id: n.Id, K: ir.NScreen, KData: ir.NodeKindData{Screen: &ir.NodeScreen{
			At: n.KData.Screen.At, Kids: kids,
		}}}
	case ir.NEach, ir.NImg:
		return n
	}
	return n
}

func foldEntry(rt *Rt, e ir.ChildEntry) ir.ChildEntry {
	return ir.ChildEntry{Id: e.Id, Pos: e.Pos, K: e.K, KData: foldKind(rt, ir.Node{Id: e.Id, K: e.K, KData: e.KData}).KData}
}

// ---- topological order of derived cells (Kahn's algorithm) ----

func topoOrder(derivedFrom map[ir.CellId]*ir.Expr, derivedSources map[ir.CellId][]ir.CellId) []ir.CellId {
	inDegree := make(map[ir.CellId]int)
	for cid := range derivedFrom {
		inDegree[cid] = 0
		for _, src := range derivedSources[cid] {
			if _, ok := derivedFrom[src]; ok {
				inDegree[cid]++
			}
		}
	}
	queue := make([]ir.CellId, 0)
	for cid, d := range inDegree {
		if d == 0 {
			queue = append(queue, cid)
		}
	}
	order := make([]ir.CellId, 0)
	i := 0
	for i < len(queue) {
		cid := queue[i]
		i++
		order = append(order, cid)
		for other := range derivedFrom {
			for _, src := range derivedSources[other] {
				if src == cid {
					inDegree[other]--
					if inDegree[other] == 0 {
						queue = append(queue, other)
					}
				}
			}
		}
	}
	return order
}

// ---- shared helpers ----

func exprCellIds(x ir.Expr) []ir.CellId {
	switch {
	case x.Cell != nil:
		return []ir.CellId{*x.Cell}
	case x.Bin != nil:
		return append(exprCellIds(*x.Bin.L), exprCellIds(*x.Bin.R)...)
	case x.Fn != nil:
		return exprCellIds(*x.Fn.Of)
	}
	return nil
}

var nilRow = func(ir.CellId, string) *ir.Val { return nil }

func eqTy(a, b ir.Ty) bool { return a == b }

func eqVal(a, b ir.Val) bool {
	switch {
	case a.IsInt() && b.IsInt():
		return a.AsInt() == b.AsInt()
	case a.IsStr() && b.IsStr():
		return a.AsStr() == b.AsStr()
	case a.IsBool() && b.IsBool():
		return a.AsBool() == b.AsBool()
	}
	return false
}

func findNode(n ir.Node, id ir.NodeId) *ir.Node {
	if n.Id == id {
		return &n
	}
	switch n.K {
	case ir.NStack:
		for i := range n.KData.Stack.Kids {
			if k := findEntry(n.KData.Stack.Kids[i], id); k != nil {
				return k
			}
		}
	case ir.NEach:
		for i := range n.KData.Each.Kids {
			if k := findEntry(n.KData.Each.Kids[i], id); k != nil {
				return k
			}
		}
	case ir.NGrid:
		for i := range n.KData.Grid.Kids {
			if k := findEntry(n.KData.Grid.Kids[i], id); k != nil {
				return k
			}
		}
	case ir.NScreen:
		for i := range n.KData.Screen.Kids {
			if k := findEntry(n.KData.Screen.Kids[i], id); k != nil {
				return k
			}
		}
	}
	return nil
}

func findEntry(e ir.ChildEntry, id ir.NodeId) *ir.Node {
	if e.Id == id {
		return &ir.Node{Id: e.Id, K: e.K, KData: e.KData}
	}
	switch e.K {
	case ir.NStack:
		for i := range e.KData.Stack.Kids {
			if k := findEntry(e.KData.Stack.Kids[i], id); k != nil {
				return k
			}
		}
	case ir.NEach:
		for i := range e.KData.Each.Kids {
			if k := findEntry(e.KData.Each.Kids[i], id); k != nil {
				return k
			}
		}
	case ir.NGrid:
		for i := range e.KData.Grid.Kids {
			if k := findEntry(e.KData.Grid.Kids[i], id); k != nil {
				return k
			}
		}
	case ir.NScreen:
		for i := range e.KData.Screen.Kids {
			if k := findEntry(e.KData.Screen.Kids[i], id); k != nil {
				return k
			}
		}
	}
	return nil
}

// rangeCells walks cells in declared order from the app.
func rangeCells(rt *Rt) []ir.Cell {
	return rt.App.Cells
}
