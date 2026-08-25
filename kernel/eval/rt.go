// Package eval is the valoric runtime: an immutable snapshot model where every
// step returns a new Rt and the fields are never mutated in place, so an old
// snapshot keeps answering with its own values. This is the "attention
// mechanism" — a pulse re-evaluates derived cells whose sources changed and
// fires each touched edge exactly once, in a fixed order, after all writes have
// landed. No observer ever sees a stale-mixed state.
package eval

import (
	"valoric-go/kernel/ir"
)

// Rt is an opaque, immutable runtime snapshot. Every step returns a new Rt.
type Rt struct {
	App   *ir.App
	CellTy map[ir.CellId]ir.Ty
	Cells  map[ir.CellId]ir.Val
	Slots  map[string]string // "nodeId\tslot" -> rendered string
	Kinds  map[ir.NodeId]ir.NodeKind
	Paths  map[ir.NodeId]string
	ByCell map[ir.CellId][]int // cell -> edge indices that read it
	Order  []int               // fixed edge order

	// Derived-cell dependency graph, computed once at Init.
	DerivedFrom     map[ir.CellId]*ir.Expr
	DerivedSources  map[ir.CellId][]ir.CellId
	DerivedBySrc    map[ir.CellId][]ir.CellId
	DerivedOrder    []ir.CellId // topological
}

// Write is one cell write produced by an action.
type Write struct {
	Cell ir.CellId
	Val  ir.Val
}

// seat is the key for a node's slot value.
func seat(n ir.NodeId, s ir.Slot) string {
	return string(n) + "\t" + s.String()
}
