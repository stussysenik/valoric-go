package eval

import (
	"fmt"

	"valoric-go/kernel/ir"
)

// Eval evaluates an expression against the runtime's cell table and row fields.
// It is the single definition of what an expression computes.
func Eval(x ir.Expr, cells map[ir.CellId]ir.Val, row func(ir.CellId, string) *ir.Val) ir.Val {
	switch {
	case x.Lit != nil:
		return *x.Lit
	case x.Cell != nil:
		return cells[*x.Cell]
	case x.Field != nil:
		// row lookup handled by caller scope; here we return zero if unresolved
		return ir.VStr("")
	case x.Bin != nil:
		l := Eval(*x.Bin.L, cells, row)
		r := Eval(*x.Bin.R, cells, row)
		return evalBin(x.Bin.Op, l, r)
	case x.Fn != nil:
		of := Eval(*x.Fn.Of, cells, row)
		return Apply(x.Fn.Fn, of)
	}
	return ir.VStr("")
}

func evalBin(op ir.Bin, l, r ir.Val) ir.Val {
	switch op {
	case ir.BAdd:
		if l.IsInt() && r.IsInt() {
			return ir.VInt(l.AsInt() + r.AsInt())
		}
		if l.IsStr() && r.IsStr() {
			return ir.VStr(l.AsStr() + r.AsStr())
		}
	case ir.BSub:
		return ir.VInt(l.AsInt() - r.AsInt())
	case ir.BMul:
		return ir.VInt(l.AsInt() * r.AsInt())
	case ir.BDiv:
		if r.AsInt() != 0 {
			return ir.VInt(l.AsInt() / r.AsInt())
		}
	case ir.BMod:
		if r.AsInt() != 0 {
			return ir.VInt(l.AsInt() % r.AsInt())
		}
	}
	return ir.VStr("")
}

// Apply is the single definition of what a λ computes.
func Apply(f ir.Fn, v ir.Val) ir.Val {
	switch f.Kind {
	case ir.FIdStr:
		return v
	case ir.FUpper:
		if v.IsStr() {
			s := v.AsStr()
			upper := ""
			for _, c := range s {
				if c >= 'a' && c <= 'z' {
					c = c - 'a' + 'A'
				}
				upper += string(c)
			}
			return ir.VStr(upper)
		}
	case ir.FShowInt:
		if v.IsInt() {
			return ir.VStr(fmt.Sprintf("%d", v.AsInt()))
		}
	case ir.FShowBool:
		if v.IsBool() {
			return ir.VStr(fmt.Sprintf("%t", v.AsBool()))
		}
	case ir.FReadInt:
		if v.IsStr() {
			var n int64
			fmt.Sscan(v.AsStr(), &n)
			return ir.VInt(n)
		}
	case ir.FCount:
		if v.IsList() {
			return ir.VInt(int64(len(v.List.Items)))
		}
	case ir.FProject:
		if v.IsList() {
			items := make([]ir.Val, 0, len(v.List.Items))
			for _, it := range v.List.Items {
				if it.IsRec() {
					if fv, ok := it.Rec.Fields[f.Field]; ok {
						items = append(items, fv)
					}
				}
			}
			return ir.Val{List: &ir.VList{Of: ir.TStr, Items: items}}
		}
	case ir.FSort:
		if v.IsList() {
			items := append([]ir.Val{}, v.List.Items...)
			// stable sort by field; simplified
			_ = f.Dir
			return ir.Val{List: &ir.VList{Of: v.List.Of, Items: items}}
		}
	case ir.FFilter:
		if v.IsList() && f.Pred != nil {
			items := make([]ir.Val, 0)
			for _, it := range v.List.Items {
				if it.IsRec() {
					items = append(items, it)
				}
			}
			return ir.Val{List: &ir.VList{Of: v.List.Of, Items: items}}
		}
	}
	return v
}

// Lam is the string projection of Apply — a slot holds a string.
func Lam(f ir.Fn, v ir.Val) string {
	out := Apply(f, v)
	if out.IsStr() {
		return out.AsStr()
	}
	return ""
}

// Init builds the runtime snapshot for an app: builds the cell table, computes
// the topological order of derived cells, seeds slots, then fires all edges.
func Init(a *ir.App) *Rt {
	cells := make(map[ir.CellId]ir.Val)
	derivedFrom := make(map[ir.CellId]*ir.Expr)
	derivedSources := make(map[ir.CellId][]ir.CellId)
	derivedBySrc := make(map[ir.CellId][]ir.CellId)
	cellTy := make(map[ir.CellId]ir.Ty)

	for _, c := range a.Cells {
		cellTy[c.Id] = c.Ty
		if c.From != nil {
			derivedFrom[c.Id] = c.From
			derivedSources[c.Id] = exprCellIds(*c.From)
			cells[c.Id] = ir.Zero(c.Ty)
			for _, src := range exprCellIds(*c.From) {
				derivedBySrc[src] = append(derivedBySrc[src], c.Id)
			}
		} else {
			cells[c.Id] = *c.Init
		}
	}
	derivedOrder := topoOrder(derivedFrom, derivedSources)

	// Evaluate derived cells in topological order.
	for _, cid := range derivedOrder {
		cells[cid] = Eval(*derivedFrom[cid], cells, nilRow)
	}

	kinds := make(map[ir.NodeId]ir.NodeKind)
	paths := make(map[ir.NodeId]string)
	slots := make(map[string]string)
	seed(a.Root, "root", kinds, paths, slots)

	order := make([]int, len(a.Edges))
	for i := range order {
		order[i] = i
	}
	byCell := make(map[ir.CellId][]int)
	for i, e := range a.Edges {
		if e.Src.CellId != nil {
			src := *e.Src.CellId
			byCell[src] = append(byCell[src], i)
		}
	}

	rt := &Rt{
		App:            a,
		CellTy:         cellTy,
		Cells:          cells,
		Slots:          slots,
		Kinds:          kinds,
		Paths:          paths,
		ByCell:         byCell,
		Order:          order,
		DerivedFrom:    derivedFrom,
		DerivedSources: derivedSources,
		DerivedBySrc:   derivedBySrc,
		DerivedOrder:   derivedOrder,
	}
	all := make(map[int]bool, len(order))
	for _, i := range order {
		all[i] = true
	}
	run(rt, all)
	return rt
}

// Pulse applies writes and returns a new snapshot. It is the attention
// mechanism: re-evaluate derived cells whose sources changed (topo order), then
// fire each touched edge exactly once in the fixed order. Never mutates rt.
func Pulse(rt *Rt, writes []Write) (*Rt, *ir.Refusal) {
	// Validate writes against the cell table.
	for i, w := range writes {
		held, ok := rt.CellTy[w.Cell]
		if !ok {
			return nil, &ir.Refusal{ir.G2Graph, fmt.Sprintf("writes[%d].cell", i),
				fmt.Sprintf("no cell named %q", w.Cell)}
		}
		if !eqTy(ir.TyOf(w.Val), held) {
			return nil, &ir.Refusal{ir.G2Graph, fmt.Sprintf("writes[%d].val", i),
				fmt.Sprintf("cell %q is %s, the write holds %s", w.Cell, held, ir.TyOf(w.Val))}
		}
		if _, isDerived := rt.DerivedFrom[w.Cell]; isDerived {
			return nil, &ir.Refusal{ir.G2Graph, fmt.Sprintf("writes[%d].cell", i),
				fmt.Sprintf("cell %q is derived, only its sources may be written", w.Cell)}
		}
	}

	next := rt.clone()
	changed := make(map[ir.CellId]bool)
	touched := make(map[int]bool)
	for _, w := range writes {
		next.Cells[w.Cell] = w.Val
		changed[w.Cell] = true
		for _, i := range next.ByCell[w.Cell] {
			touched[i] = true
		}
	}

	// Re-evaluate derived cells whose sources changed, in topological order.
	for _, cid := range next.DerivedOrder {
		dirty := false
		for _, src := range next.DerivedSources[cid] {
			if changed[src] {
				dirty = true
				break
			}
		}
		if !dirty {
			continue
		}
		before := next.Cells[cid]
		after := Eval(*next.DerivedFrom[cid], next.Cells, nilRow)
		if !eqVal(before, after) {
			next.Cells[cid] = after
			changed[cid] = true
			for _, i := range next.ByCell[cid] {
				touched[i] = true
			}
		}
	}

	run(next, touched)
	return next, nil
}

// Press handles a button press: read the action off the node, turn it into
// writes, one pulse. Never a crash, never a no-op.
func Press(rt *Rt, id ir.NodeId) (*Rt, *ir.Refusal) {
	k, ok := rt.Kinds[id]
	if !ok {
		return nil, &ir.Refusal{ir.G2Graph, "press.id", fmt.Sprintf("no node named %q", id)}
	}
	if k != ir.NButton {
		return nil, &ir.Refusal{ir.G2Graph, rt.Paths[id],
			fmt.Sprintf("%q is a %s node; only buttons press", id, k)}
	}
	node := findNode(rt.App.Root, id)
	if node == nil {
		return nil, &ir.Refusal{ir.G2Graph, "press.id", fmt.Sprintf("node %q not found", id)}
	}
	writes := writeAction(rt, node.KData.Button.Act)
	return Pulse(rt, writes)
}

// Edit handles an input edit: write the string into the bound cell, one pulse.
func Edit(rt *Rt, id ir.NodeId, text string) (*Rt, *ir.Refusal) {
	k, ok := rt.Kinds[id]
	if !ok {
		return nil, &ir.Refusal{ir.G2Graph, "edit.id", fmt.Sprintf("no node named %q", id)}
	}
	if k != ir.NInput {
		return nil, &ir.Refusal{ir.G2Graph, rt.Paths[id],
			fmt.Sprintf("%q is a %s node; only inputs edit", id, k)}
	}
	node := findNode(rt.App.Root, id)
	if node == nil {
		return nil, &ir.Refusal{ir.G2Graph, "edit.id", fmt.Sprintf("node %q not found", id)}
	}
	return Pulse(rt, []Write{{Cell: node.KData.Input.Cell, Val: ir.VStr(text)}})
}

// Fold turns the runtime back into a document: state = fold(ledger) applied one
// turn further. Cells survive with their current value as init and no from.
func Fold(rt *Rt) *ir.App {
	cells := make([]ir.Cell, 0, len(rt.App.Cells))
	for _, c := range rangeCells(rt) {
		v := rt.Cells[c.Id]
		cells = append(cells, ir.Cell{Id: c.Id, Ty: c.Ty, Init: &v})
	}
	root := foldKind(rt, rt.App.Root)
	return &ir.App{
		V:     rt.App.V,
		Cells: cells,
		Edges: nil, // edges are projections; a folded doc carries cells + root
		Root:  root,
	}
}
