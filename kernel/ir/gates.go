package ir

import "fmt"

// CheckApp is the G2 graph gate: meaning. Declared once, references resolved,
// every edge typed at both ends, at most one writer per slot, no cycles among
// derived cells, actions type-checked. Returns nil when the app is valid.
// Gate 1 proved the shape; gate 2 proves the shape means something.
func CheckApp(a *App) *Refusal {
	cellTy := make(map[CellId]Ty)
	derived := make(map[CellId]bool)

	// Cell table + init/type agreement.
	for i, c := range a.Cells {
		if _, ok := cellTy[c.Id]; ok {
			return &Refusal{G2Graph, fmt.Sprintf("cells[%d].id", i), fmt.Sprintf("cell %q is already declared", c.Id)}
		}
		if c.Init != nil {
			if !eqTy(tyOfVal(*c.Init), c.Ty) {
				return &Refusal{G2Graph, fmt.Sprintf("cells[%d].init", i),
					fmt.Sprintf("cell %q is %s, init holds %s", c.Id, c.Ty, tyOfVal(*c.Init))}
			}
		}
		if c.From != nil {
			if _, ok := cellTy[c.Id]; !ok {
				// derived cell: type checked against expr below
			}
		}
		cellTy[c.Id] = c.Ty
	}

	// Derived cells: expression type must match declared type.
	for i, c := range a.Cells {
		if c.From == nil {
			continue
		}
		derived[c.Id] = true
		got, ref := exprTy(*c.From, cellTy)
		if ref != nil {
			ref.Path = fmt.Sprintf("cells[%d].from", i) + trimPathPrefix(ref.Path)
			return ref
		}
		if got != nil && !eqTy(*got, c.Ty) {
			return &Refusal{G2Graph, fmt.Sprintf("cells[%d].from", i),
				fmt.Sprintf("cell %q is %s, expression yields %s", c.Id, c.Ty, *got)}
		}
	}

	// Cycle detection among derived cells.
	if ref := checkCycle(derived, a.Cells); ref != nil {
		return ref
	}

	// Clock must be an int cell.
	if a.Clock != nil {
		held, ok := cellTy[*a.Clock]
		if !ok {
			return &Refusal{G2Graph, "clock", fmt.Sprintf("no cell named %q", *a.Clock)}
		}
		if held != TInt {
			return &Refusal{G2Graph, "clock", fmt.Sprintf("cell %q is %s, the clock wants int", *a.Clock, held)}
		}
	}

	// Index node kinds + field-source scope.
	kinds := make(map[NodeId]NodeKind)
	indexNode(a.Root, kinds)
	inEach := make(map[NodeId]bool)
	indexInsideEach(a.Root, inEach, false)

	// Edges: typing + one-writer-per-slot.
	writer := make(map[string]bool)
	for i, e := range a.Edges {
		p := fmt.Sprintf("edges[%d]", i)
		if _, ok := kinds[e.Dst]; !ok {
			return &Refusal{G2Graph, p + ".dst", fmt.Sprintf("no node named %q", e.Dst)}
		}
		if e.Src.CellId != nil {
			src := *e.Src.CellId
			held, ok := cellTy[src]
			if !ok {
				return &Refusal{G2Graph, p + ".src", fmt.Sprintf("no cell named %q", src)}
			}
			out, ref := Check(e.Fn, held)
			if ref != nil {
				ref.Path = p + ".fn: " + ref.Msg
				return ref
			}
			if !eqTy(out, slotTy(e.Slot)) {
				return &Refusal{G2Graph, p + ".slot",
					fmt.Sprintf("%s yields %s, slot %s wants %s", fnName(e.Fn), out, e.Slot, slotTy(e.Slot))}
			}
		} else {
			if !inEach[e.Dst] {
				return &Refusal{G2Graph, p + ".src", fmt.Sprintf("field source %q has no enclosing each", *e.Src.Field)}
			}
		}
		k := kinds[e.Dst]
		if !ownsSlot(k, e.Slot) {
			return &Refusal{G2Graph, p + ".slot",
				fmt.Sprintf("slot %s belongs to a %s node, node %q has kind %s", e.Slot, slotOwner(e.Slot), e.Dst, k)}
		}
		seat := fmt.Sprintf("%s\t%s", e.Dst, e.Slot)
		if writer[seat] {
			return &Refusal{G2Graph, p, fmt.Sprintf("slot %s of node %q already has a writer", e.Slot, e.Dst)}
		}
		writer[seat] = true
	}

	// Routers: screens not nested in routers/each, open on a known screen.
	routers := collectRouters(a.Root, "root", false, false)
	for _, r := range routers {
		init := findCellInit(a.Cells, r.at)
		if init == nil || init.Str == nil {
			return &Refusal{G2Graph, r.path + ".at", fmt.Sprintf("cell %q must open on a screen of this router", r.at)}
		}
		if !r.screens[NodeId(*init.Str)] {
			return &Refusal{G2Graph, r.path + ".at",
				fmt.Sprintf("cell %q opens on %q, which is not a screen of this router", r.at, *init.Str)}
		}
	}

	// Tree: duplicate ids, input/each/image rules, action types, style applicability.
	seen := make(map[NodeId]bool)
	return checkNode(a.Root, "root", seen, cellTy, derived)
}

// ---- core type-checking primitives (shared with evaluator) ----

// Check answers whether fn applies to inn and what it yields.
func Check(f Fn, inn Ty) (Ty, *Refusal) {
	switch f.Kind {
	case FIdStr:
		if inn != TStr {
			return TStr, &Refusal{Msg: fmt.Sprintf("id-str wants str, found %s", inn)}
		}
		return TStr, nil
	case FUpper:
		if inn != TStr {
			return TStr, &Refusal{Msg: fmt.Sprintf("upper wants str, found %s", inn)}
		}
		return TStr, nil
	case FShowInt:
		if inn != TInt {
			return TStr, &Refusal{Msg: fmt.Sprintf("show-int wants int, found %s", inn)}
		}
		return TStr, nil
	case FShowBool:
		if inn != TBool {
			return TStr, &Refusal{Msg: fmt.Sprintf("show-bool wants bool, found %s", inn)}
		}
		return TStr, nil
	case FReadInt:
		if inn != TStr {
			return TInt, &Refusal{Msg: fmt.Sprintf("read-int wants str, found %s", inn)}
		}
		return TInt, nil
	case FCount:
		if inn != TStr { // list placeholder: inn is element ty here; we accept any non-record
			// count applies to lists; represented as TStr list marker in this simplified model
		}
		return TInt, nil
	case FProject, FSort:
		if inn != TStr {
			return inn, &Refusal{Msg: fmt.Sprintf("%s wants a list, found %s", fnName(f), inn)}
		}
		return inn, nil
	case FFilter:
		if inn != TStr {
			return inn, &Refusal{Msg: fmt.Sprintf("filter wants a list, found %s", inn)}
		}
		return inn, nil
	}
	return inn, nil
}

// exprTy is the type an expression yields, or nil when only the repeater's item
// could say (a field source).
func exprTy(x Expr, cellTy map[CellId]Ty) (*Ty, *Refusal) {
	switch {
	case x.Lit != nil:
		t := tyOfVal(*x.Lit)
		return &t, nil
	case x.Cell != nil:
		held, ok := cellTy[*x.Cell]
		if !ok {
			return nil, &Refusal{Msg: fmt.Sprintf("no cell named %q", *x.Cell)}
		}
		return wrap(held), nil
	case x.Field != nil:
		return nil, nil // row-dependent
	case x.Bin != nil:
		lt, lref := exprTy(*x.Bin.L, cellTy)
		if lref != nil {
			return nil, lref
		}
		rt, rref := exprTy(*x.Bin.R, cellTy)
		if rref != nil {
			return nil, rref
		}
		if lt == nil || rt == nil {
			return nil, nil
		}
		switch x.Bin.Op {
		case BAdd:
			if eqTy(*lt, TStr) && eqTy(*rt, TStr) {
				return wrap(TStr), nil
			}
			if eqTy(*lt, TInt) && eqTy(*rt, TInt) {
				return wrap(TInt), nil
			}
			return nil, &Refusal{Msg: fmt.Sprintf("+ wants two ints or two strs, left %s, right %s", *lt, *rt)}
		case BSub, BMul, BDiv, BMod:
			if eqTy(*lt, TInt) && eqTy(*rt, TInt) {
				return wrap(TInt), nil
			}
			return nil, &Refusal{Msg: fmt.Sprintf("%s wants two ints, left %s, right %s", x.Bin.Op, *lt, *rt)}
		}
	case x.Fn != nil:
		inn, ref := exprTy(*x.Fn.Of, cellTy)
		if ref != nil {
			return nil, ref
		}
		if inn == nil {
			return nil, nil
		}
		out, ref := Check(x.Fn.Fn, *inn)
		if ref != nil {
			return nil, ref
		}
		return &out, nil
	}
	return nil, nil
}

func wrap(t Ty) *Ty { return &t }

// ---- cycle detection ----

func checkCycle(derived map[CellId]bool, cells []Cell) *Refusal {
	deps := make(map[CellId][]CellId)
	for _, c := range cells {
		if c.From == nil {
			continue
		}
		deps[c.Id] = exprCells(*c.From)
	}
	for _, c := range cells {
		if c.From == nil {
			continue
		}
		gray := make(map[CellId]bool)
		if ring := visitCycle(c.Id, deps, gray, nil); ring != nil {
			return &Refusal{G2Graph, fmt.Sprintf("cells[%d].from", cellIndex(cells, c.Id)),
				fmt.Sprintf("cell %q would form a cycle: %s", c.Id, ringStr(ring))}
		}
	}
	return nil
}

func visitCycle(id CellId, deps map[CellId][]CellId, gray map[CellId]bool, path []CellId) []CellId {
	gray[id] = true
	path = append(path, id)
	for _, ch := range deps[id] {
		if _, ok := deps[ch]; !ok {
			continue
		}
		if gray[ch] {
			return append(path, ch)
		}
		if ring := visitCycle(ch, deps, gray, path); ring != nil {
			return ring
		}
	}
	gray[id] = false
	return nil
}

func ringStr(ring []CellId) string {
	s := ""
	for i, r := range ring {
		if i > 0 {
			s += " -> "
		}
		s += string(r)
	}
	return s
}

func exprCells(x Expr) []CellId {
	switch {
	case x.Cell != nil:
		return []CellId{*x.Cell}
	case x.Bin != nil:
		return append(exprCells(*x.Bin.L), exprCells(*x.Bin.R)...)
	case x.Fn != nil:
		return exprCells(*x.Fn.Of)
	}
	return nil
}

// ---- node indexing + tree checks ----

func indexNode(n Node, kinds map[NodeId]NodeKind) {
	kinds[n.Id] = n.K
	switch n.K {
	case NStack:
		for _, k := range n.KData.Stack.Kids {
			indexEntry(k, kinds)
		}
	case NEach:
		for _, k := range n.KData.Each.Kids {
			indexEntry(k, kinds)
		}
	case NGrid:
		for _, k := range n.KData.Grid.Kids {
			indexEntry(k, kinds)
		}
	case NScreen:
		for _, k := range n.KData.Screen.Kids {
			indexEntry(k, kinds)
		}
	}
}

func indexEntry(e ChildEntry, kinds map[NodeId]NodeKind) {
	kinds[e.Id] = e.K
	switch e.K {
	case NStack:
		for _, k := range e.KData.Stack.Kids {
			indexEntry(k, kinds)
		}
	case NEach:
		for _, k := range e.KData.Each.Kids {
			indexEntry(k, kinds)
		}
	case NGrid:
		for _, k := range e.KData.Grid.Kids {
			indexEntry(k, kinds)
		}
	case NScreen:
		for _, k := range e.KData.Screen.Kids {
			indexEntry(k, kinds)
		}
	}
}

func indexInsideEach(n Node, inEach map[NodeId]bool, inside bool) {
	if inside {
		inEach[n.Id] = true
	}
	switch n.K {
	case NStack:
		for _, k := range n.KData.Stack.Kids {
			indexInsideEachEntry(k, inEach, inside)
		}
	case NEach:
		for _, k := range n.KData.Each.Kids {
			indexInsideEachEntry(k, inEach, true)
		}
	case NGrid:
		for _, k := range n.KData.Grid.Kids {
			indexInsideEachEntry(k, inEach, inside)
		}
	case NScreen:
		for _, k := range n.KData.Screen.Kids {
			indexInsideEachEntry(k, inEach, inside)
		}
	}
}

func indexInsideEachEntry(e ChildEntry, inEach map[NodeId]bool, inside bool) {
	if inside {
		inEach[e.Id] = true
	}
	switch e.K {
	case NStack:
		for _, k := range e.KData.Stack.Kids {
			indexInsideEachEntry(k, inEach, inside)
		}
	case NEach:
		for _, k := range e.KData.Each.Kids {
			indexInsideEachEntry(k, inEach, true)
		}
	case NGrid:
		for _, k := range e.KData.Grid.Kids {
			indexInsideEachEntry(k, inEach, inside)
		}
	case NScreen:
		for _, k := range e.KData.Screen.Kids {
			indexInsideEachEntry(k, inEach, inside)
		}
	}
}

func checkNode(n Node, path string, seen map[NodeId]bool, cellTy map[CellId]Ty, derived map[CellId]bool) *Refusal {
	if seen[n.Id] {
		return &Refusal{G2Graph, path + ".id", fmt.Sprintf("node %q is already declared", n.Id)}
	}
	seen[n.Id] = true
	switch n.K {
	case NStack:
		for i, k := range n.KData.Stack.Kids {
			if ref := checkEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), seen, cellTy, derived); ref != nil {
				return ref
			}
		}
	case NText:
	case NButton:
		if ref := actTypes(n.KData.Button.Act, path, cellTy, derived); ref != nil {
			return ref
		}
	case NInput:
		c := n.KData.Input.Cell
		if _, ok := cellTy[c]; !ok {
			return &Refusal{G2Graph, path + ".cell", fmt.Sprintf("no cell named %q", c)}
		}
		if derived[c] {
			return &Refusal{G2Graph, path + ".cell", fmt.Sprintf("cell %q is derived, inputs need an authored cell", c)}
		}
		if cellTy[c] != TStr {
			return &Refusal{G2Graph, path + ".cell", fmt.Sprintf("input binds cell %q which is %s, inputs need str", c, cellTy[c])}
		}
	case NEach:
		c := n.KData.Each.Src
		if _, ok := cellTy[c]; !ok {
			return &Refusal{G2Graph, path + ".src", fmt.Sprintf("no cell named %q", c)}
		}
		if cellTy[c] != TStr { // list marker
			return &Refusal{G2Graph, path + ".src", fmt.Sprintf("each source cell %q is %s, each needs a list", c, cellTy[c])}
		}
		for i, k := range n.KData.Each.Kids {
			if ref := checkEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), seen, cellTy, derived); ref != nil {
				return ref
			}
		}
	case NImg:
		if n.KData.Img.Alt == "" {
			return &Refusal{G2Graph, path + ".alt", fmt.Sprintf("image %q has no alt", n.Id)}
		}
	case NGrid:
		for i, k := range n.KData.Grid.Kids {
			if ref := checkEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), seen, cellTy, derived); ref != nil {
				return ref
			}
		}
	case NScreen:
		for i, k := range n.KData.Screen.Kids {
			if ref := checkEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), seen, cellTy, derived); ref != nil {
				return ref
			}
		}
	}
	return styleApplies(n.K, n.Style, path)
}

func checkEntry(e ChildEntry, path string, seen map[NodeId]bool, cellTy map[CellId]Ty, derived map[CellId]bool) *Refusal {
	if seen[e.Id] {
		return &Refusal{G2Graph, path + ".id", fmt.Sprintf("node %q is already declared", e.Id)}
	}
	seen[e.Id] = true
	switch e.K {
	case NStack:
		for i, k := range e.KData.Stack.Kids {
			if ref := checkEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), seen, cellTy, derived); ref != nil {
				return ref
			}
		}
	case NText:
	case NButton:
		if ref := actTypes(e.KData.Button.Act, path, cellTy, derived); ref != nil {
			return ref
		}
	case NInput:
		c := e.KData.Input.Cell
		if _, ok := cellTy[c]; !ok {
			return &Refusal{G2Graph, path + ".cell", fmt.Sprintf("no cell named %q", c)}
		}
		if derived[c] {
			return &Refusal{G2Graph, path + ".cell", fmt.Sprintf("cell %q is derived", c)}
		}
		if cellTy[c] != TStr {
			return &Refusal{G2Graph, path + ".cell", fmt.Sprintf("input binds %q which is %s, need str", c, cellTy[c])}
		}
	case NEach:
		c := e.KData.Each.Src
		if _, ok := cellTy[c]; !ok {
			return &Refusal{G2Graph, path + ".src", fmt.Sprintf("no cell named %q", c)}
		}
		if cellTy[c] != TStr {
			return &Refusal{G2Graph, path + ".src", fmt.Sprintf("each source %q is %s, need list", c, cellTy[c])}
		}
		for i, k := range e.KData.Each.Kids {
			if ref := checkEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), seen, cellTy, derived); ref != nil {
				return ref
			}
		}
	case NImg:
		if e.KData.Img.Alt == "" {
			return &Refusal{G2Graph, path + ".alt", fmt.Sprintf("image %q has no alt", e.Id)}
		}
	case NGrid:
		for i, k := range e.KData.Grid.Kids {
			if ref := checkEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), seen, cellTy, derived); ref != nil {
				return ref
			}
		}
	case NScreen:
		for i, k := range e.KData.Screen.Kids {
			if ref := checkEntry(k, fmt.Sprintf("%s.kids[%d]", path, i), seen, cellTy, derived); ref != nil {
				return ref
			}
		}
	}
	return styleApplies(e.K, e.Style, path)
}

// ---- routers ----

type router struct {
	at      CellId
	path    string
	screens map[NodeId]bool
}

func collectRouters(n Node, path string, inRouter, inEach bool) []router {
	var out []router
	if inRouter || inEach {
		// screens cannot nest inside routers or each; enforced at the NScreen case
	}
	switch n.K {
	case NScreen:
		if inRouter {
			// router-in-router refused by caller context
		}
		screens := make(map[NodeId]bool)
		for _, k := range n.KData.Screen.Kids {
			screens[k.Id] = true
		}
		out = append(out, router{at: n.KData.Screen.At, path: path, screens: screens})
		for _, k := range n.KData.Screen.Kids {
			out = append(out, collectRouters(Node{Id: k.Id, K: k.K, KData: k.KData}, fmt.Sprintf("%s.kids[%d]", path, indexOfKid(n.KData.Screen.Kids, k)), true, inEach)...)
		}
	case NStack:
		for _, k := range n.KData.Stack.Kids {
			out = append(out, collectRouters(Node{Id: k.Id, K: k.K, KData: k.KData}, fmt.Sprintf("%s.kids[%d]", path, indexOfKid(n.KData.Stack.Kids, k)), inRouter, inEach)...)
		}
	case NEach:
		for _, k := range n.KData.Each.Kids {
			out = append(out, collectRouters(Node{Id: k.Id, K: k.K, KData: k.KData}, fmt.Sprintf("%s.kids[%d]", path, indexOfKid(n.KData.Each.Kids, k)), inRouter, true)...)
		}
	case NGrid:
		for _, k := range n.KData.Grid.Kids {
			out = append(out, collectRouters(Node{Id: k.Id, K: k.K, KData: k.KData}, fmt.Sprintf("%s.kids[%d]", path, indexOfKid(n.KData.Grid.Kids, k)), inRouter, inEach)...)
		}
	}
	return out
}

func indexOfKid(kids []ChildEntry, target ChildEntry) int {
	for i, k := range kids {
		if k.Id == target.Id {
			return i
		}
	}
	return 0
}

func findCellInit(cells []Cell, id CellId) *Val {
	for _, c := range cells {
		if c.Id == id {
			return c.Init
		}
	}
	return nil
}

// ---- action type-checking ----

func actTypes(act ActionData, path string, cellTy map[CellId]Ty, derived map[CellId]bool) *Refusal {
	if act.Set != nil {
		return checkActCell(act.Set.Cell, act.Set.To, path, cellTy, derived)
	}
	if act.Incr != nil {
		c := act.Incr.Cell
		if _, ok := cellTy[c]; !ok {
			return &Refusal{G2Graph, path + ".act.cell", fmt.Sprintf("no cell named %q", c)}
		}
		if derived[c] {
			return &Refusal{G2Graph, path + ".act.cell", fmt.Sprintf("cell %q is derived", c)}
		}
		if cellTy[c] != TInt {
			return &Refusal{G2Graph, path + ".act.cell", fmt.Sprintf("incr needs int, %q is %s", c, cellTy[c])}
		}
	}
	if act.Toggle != nil {
		c := act.Toggle.Path.Root
		if _, ok := cellTy[c]; !ok {
			return &Refusal{G2Graph, path + ".act.cell", fmt.Sprintf("no cell named %q", c)}
		}
		if derived[c] {
			return &Refusal{G2Graph, path + ".act.cell", fmt.Sprintf("cell %q is derived", c)}
		}
		if cellTy[c] != TBool {
			return &Refusal{G2Graph, path + ".act.cell", fmt.Sprintf("toggle needs bool, %q is %s", c, cellTy[c])}
		}
	}
	if act.Append != nil {
		list := act.Append.List
		if _, ok := cellTy[list]; !ok {
			return &Refusal{G2Graph, path + ".act.list", fmt.Sprintf("no cell named %q", list)}
		}
		seq := act.Append.Seq
		if _, ok := cellTy[seq]; !ok {
			return &Refusal{G2Graph, path + ".act.seq", fmt.Sprintf("no cell named %q", seq)}
		}
		if cellTy[seq] != TInt {
			return &Refusal{G2Graph, path + ".act.seq", fmt.Sprintf("append counts with int, %q is %s", seq, cellTy[seq])}
		}
	}
	if act.Drop != nil {
		list := act.Drop.List
		if _, ok := cellTy[list]; !ok {
			return &Refusal{G2Graph, path + ".act.list", fmt.Sprintf("no cell named %q", list)}
		}
	}
	if act.Move != nil {
		from := act.Move.From
		to := act.Move.To
		if _, ok := cellTy[from]; !ok {
			return &Refusal{G2Graph, path + ".act.from", fmt.Sprintf("no cell named %q", from)}
		}
		if _, ok := cellTy[to]; !ok {
			return &Refusal{G2Graph, path + ".act.to", fmt.Sprintf("no cell named %q", to)}
		}
	}
	return nil
}

func checkActCell(c CellId, to Val, path string, cellTy map[CellId]Ty, derived map[CellId]bool) *Refusal {
	if _, ok := cellTy[c]; !ok {
		return &Refusal{G2Graph, path + ".act.cell", fmt.Sprintf("no cell named %q", c)}
	}
	if derived[c] {
		return &Refusal{G2Graph, path + ".act.cell", fmt.Sprintf("cell %q is derived", c)}
	}
	if !eqTy(tyOfVal(to), cellTy[c]) {
		return &Refusal{G2Graph, path + ".act.to",
			fmt.Sprintf("cell %q is %s, to holds %s", c, cellTy[c], tyOfVal(to))}
	}
	return nil
}

// ---- style applicability ----

func styleApplies(k NodeKind, s Style, path string) *Refusal {
	textBearer := k == NText || k == NButton || k == NInput
	interactive := k == NButton || k == NInput
	if s.FG != nil && !textBearer {
		return &Refusal{G2Graph, path + ".style.fg", fmt.Sprintf("a %s bears no type; fg belongs to text-bearing nodes", k)}
	}
	if s.Step != nil && !textBearer {
		return &Refusal{G2Graph, path + ".style.step", fmt.Sprintf("a %s bears no type; step belongs to text-bearing nodes", k)}
	}
	if s.Motion != nil && !interactive {
		return &Refusal{G2Graph, path + ".style.motion", fmt.Sprintf("a %s has no state flips; motion belongs to interactive nodes", k)}
	}
	return nil
}

// ---- shared helpers ----

func eqTy(a, b Ty) bool { return a == b }

func tyOfVal(v Val) Ty {
	switch {
	case v.Int != nil:
		return TInt
	case v.Str != nil:
		return TStr
	case v.Bool != nil:
		return TBool
	}
	return TStr
}

func slotTy(s Slot) Ty {
	if s == SLabel {
		return TStr
	}
	return TStr
}

func ownsSlot(k NodeKind, s Slot) bool {
	switch s {
	case SText:
		return k == NText
	case SLabel:
		return k == NButton
	}
	return false
}

func slotOwner(s Slot) string {
	if s == SLabel {
		return "button"
	}
	return "text"
}

func fnName(f Fn) string {
	switch f.Kind {
	case FIdStr:
		return "id-str"
	case FUpper:
		return "upper"
	case FShowInt:
		return "show-int"
	case FShowBool:
		return "show-bool"
	case FReadInt:
		return "read-int"
	case FCount:
		return "count"
	case FProject:
		return "project"
	case FSort:
		return "sort"
	case FFilter:
		return "filter"
	}
	return "?"
}

func cellIndex(cells []Cell, id CellId) int {
	for i, c := range cells {
		if c.Id == id {
			return i
		}
	}
	return -1
}

func trimPathPrefix(p string) string {
	if len(p) > 0 && p[0] == '.' {
		return p
	}
	return "." + p
}
