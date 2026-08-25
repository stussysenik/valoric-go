// Package kernel.ir defines the valoric interlingua: a closed typed algebra for
// application construction. An App is data — cells (state), edges (projections),
// and a root node (structure) — and every projection (canvas, text, running app)
// is derived from this one artifact. The enums are closed: the compiler enumerates
// every switch, so an invalid program is unrepresentable, not handled.
package ir

// ---- Identity types ----

// NodeId is a tree node id: [a-z][a-z0-9-]{0,63}, unique per tree.
type NodeId string

// CellId is a cell id in a separate namespace, unique per app.
type CellId string

// ---- Direction / columns / spacing ----

// Dir is the axis a stack runs along.
type Dir int

const (
	DH Dir = iota // horizontal
	DV            // vertical
)

func (d Dir) String() string {
	switch d {
	case DH:
		return "h"
	case DV:
		return "v"
	}
	return "?"
}

// Cols is the closed column count. The grid's only integer comes from the enum,
// never from the document.
type Cols int

const (
	C2 Cols = iota
	C3
	C4
	C6
)

func (c Cols) String() string {
	switch c {
	case C2:
		return "2"
	case C3:
		return "3"
	case C4:
		return "4"
	case C6:
		return "6"
	}
	return "?"
}

func (c Cols) Count() int {
	switch c {
	case C2:
		return 2
	case C3:
		return 3
	case C4:
		return 4
	case C6:
		return 6
	}
	return 0
}

// SpaceRank names ARE the ds tokens.json space ranks.
type SpaceRank int

const (
	Micro SpaceRank = iota
	Inline
	Within
	GroupPad
	Between
	Sections
	Page
)

func (s SpaceRank) String() string {
	switch s {
	case Micro:
		return "micro"
	case Inline:
		return "inline"
	case Within:
		return "within-group"
	case GroupPad:
		return "group-pad"
	case Between:
		return "between-groups"
	case Sections:
		return "between-sections"
	case Page:
		return "page"
	}
	return "?"
}

// ---- Types ----

// Field is one named, typed field of a record.
type Field struct {
	Name string
	Ty   Ty
}

// Ty is the closed type set.
type Ty int

const (
	TInt  Ty = iota // integer
	TStr            // string
	TBool           // boolean
)

func (t Ty) String() string {
	switch t {
	case TInt:
		return "int"
	case TStr:
		return "str"
	case TBool:
		return "bool"
	}
	return "?"
}

// TList is a list of one element type.
type TList struct {
	Of Ty
}

// TRec is a record with ordered fields.
type TRec struct {
	Fields []Field
}

// ---- Values ----

// Val carries its own type: a mismatched Val is unrepresentable.
type Val struct {
	// Exactly one of these is set.
	Int  *int64
	Str  *string
	Bool *bool
	List *VList
	Rec  *VRec
}

type VList struct {
	Of     Ty
	Items  []Val
}

type VRec struct {
	Fields map[string]Val
}

func VInt(i int64) Val  { return Val{Int: &i} }
func VStr(s string) Val { return Val{Str: &s} }
func VBool(b bool) Val  { return Val{Bool: &b} }

func (v Val) IsInt() bool  { return v.Int != nil }
func (v Val) IsStr() bool  { return v.Str != nil }
func (v Val) IsBool() bool { return v.Bool != nil }
func (v Val) IsList() bool { return v.List != nil }
func (v Val) IsRec() bool  { return v.Rec != nil }

func (v Val) AsInt() int64    { return *v.Int }
func (v Val) AsStr() string   { return *v.Str }
func (v Val) AsBool() bool    { return *v.Bool }

// TyOf returns the type a value carries.
func TyOf(v Val) Ty {
	switch {
	case v.IsInt():
		return TInt
	case v.IsStr():
		return TStr
	case v.IsBool():
		return TBool
	case v.IsList():
		return v.List.Of
	case v.IsRec():
		return TStr // records are not a first-class Ty; list-of-rec handled by TList{TRec}
	}
	return TStr
}

// Zero is the type's zero value — the runtime's seed, not the document's to state.
func Zero(t Ty) Val {
	switch t {
	case TInt:
		return VInt(0)
	case TStr:
		return VStr("")
	case TBool:
		return VBool(false)
	}
	return VStr("")
}

// ---- Expressions ----

// Step is one place in a value, addressed by identity. PRow is identity, not
// position: it names the item the press came from, bound before resolution.
type Step struct {
	Key   string // when Kind == PKey
	Field string // when Kind == PField
	Kind  StepKind
}

type StepKind int

const (
	PKey StepKind = iota
	PField
	PRow
)

// Ord is sort direction.
type Ord int

const (
	Up Ord = iota
	Down
)

func (o Ord) String() string {
	if o == Up {
		return "up"
	}
	return "down"
}

// Bin is the closed operator set. Every operator is int,int→int; BAdd is also
// str,str→str.
type Bin int

const (
	BAdd Bin = iota
	BSub
	BMul
	BDiv
	BMod
)

func (b Bin) String() string {
	switch b {
	case BAdd:
		return "+"
	case BSub:
		return "-"
	case BMul:
		return "*"
	case BDiv:
		return "/"
	case BMod:
		return "%"
	}
	return "?"
}

// Expr is closed and recursive.
type Expr struct {
	// Exactly one variant.
	Lit   *Val    // XLit
	Cell  *CellId // XCell
	Field *string // XField
	Bin   *ExprBin // XBin
	Fn    *ExprFn  // XFn
}

type ExprBin struct {
	Op Bin
	L  *Expr
	R  *Expr
}

type ExprFn struct {
	Fn Fn
	Of *Expr
}

// Fn is the closed λ set. The collection λs carry a payload and have no
// single-word wire form yet.
type Fn struct {
	Kind     FnKind
	Field    string // FProject/FSort/FFilter
	Dir      Ord    // FSort
	Pred     *Pred  // FFilter
}

type FnKind int

const (
	FIdStr FnKind = iota // str→str identity
	FUpper               // str→str
	FShowInt             // int→str
	FShowBool            // bool→str
	FReadInt             // str→int
	FCount               // list→int
	FProject             // list→list (project field)
	FSort                // list→list (sort by field)
	FFilter              // list→list (filter by pred)
)

// Pred is one comparator: a filter tests identity of a field against an expr.
type Pred struct {
	Field string
	To    *Expr
}

// Path is one place in a value, addressed from a cell root.
type Path struct {
	Root  CellId
	Steps []Step
}

// ---- Actions ----

// ActionData is what a button does, as data not a closure.
type ActionData struct {
	// Exactly one variant.
	Set    *ActSet
	Toggle *ActToggle
	Incr   *ActIncr
	Append *ActAppend
	Drop   *ActDrop
	Patch  *ActPatch
	Move   *ActMove
}

type ActSet struct {
	Cell CellId
	To   Val
}

type ActToggle struct {
	Path Path
}

type ActIncr struct {
	Cell CellId
}

type ActAppend struct {
	List   CellId
	Seq    CellId
	Fields []AField
}

type ActDrop struct {
	List CellId
	Key  *Expr
}

type ActPatch struct {
	Path Path
	To   Val
}

type ActMove struct {
	From   CellId
	To     CellId
	Key    string
	Before *string
}

// AField is one built field of an appended record.
type AField struct {
	Name string
	From *Expr
}

// ---- Roles ----

// Role is what part a node plays.
type Role int

const (
	RNone Role = iota
	RHead
	RSub
	RBody
	RNote
	RNav
	RItem
	RMedia
	RVal
)

func (r Role) String() string {
	switch r {
	case RNone:
		return "none"
	case RHead:
		return "head"
	case RSub:
		return "sub"
	case RBody:
		return "body"
	case RNote:
		return "note"
	case RNav:
		return "nav"
	case RItem:
		return "item"
	case RMedia:
		return "media"
	case RVal:
		return "val"
	}
	return "?"
}

// ---- Slots ----

// Slot is where a value reaches a node.
type Slot int

const (
	SText  Slot = iota // content of a text node
	SLabel             // label of a button
)

func (s Slot) String() string {
	switch s {
	case SText:
		return "text"
	case SLabel:
		return "label"
	}
	return "?"
}

// Source is where an edge reads from.
type Source struct {
	CellId *CellId // SCell
	Field  *string // SField (the field name, without the leading dot)
}

// ---- Nodes ----

// NodeKind is what a node is, over a closed nine-word domain.
type NodeKind int

const (
	NStack NodeKind = iota
	NText
	NButton
	NInput
	NEach
	NImg
	NGrid
	NScreen
)

func (k NodeKind) String() string {
	switch k {
	case NStack:
		return "stack"
	case NText:
		return "text"
	case NButton:
		return "button"
	case NInput:
		return "input"
	case NEach:
		return "each"
	case NImg:
		return "img"
	case NGrid:
		return "grid"
	case NScreen:
		return "screen"
	}
	return "?"
}

// NodeKindData carries the payload-carrying shape of a node.
type NodeKindData struct {
	Stack  *NodeStack
	Text   *NodeText
	Button *NodeButton
	Input  *NodeInput
	Each   *NodeEach
	Img    *NodeImg
	Grid   *NodeGrid
	Screen *NodeScreen
}

type NodeStack struct {
	Dir   Dir
	Gap   SpaceRank
	Kids  []ChildEntry
}

type NodeText struct {
	Content string
}

type NodeButton struct {
	Label string
	Act   ActionData
}

type NodeInput struct {
	Cell        CellId
	Placeholder string
}

type NodeEach struct {
	Src  CellId
	Kids []ChildEntry
}

type NodeImg struct {
	Src string
	Alt string
}

type NodeGrid struct {
	Cols Cols
	Gap  SpaceRank
	Kids []ChildEntry
}

type NodeScreen struct {
	At   CellId
	Kids []ChildEntry
}

// ChildEntry is a child with stable identity, fractional position, kind, style, role.
type ChildEntry struct {
	Id    NodeId
	Pos   string
	K     NodeKind
	KData NodeKindData
	Style Style
	Role  Role
}

// Node is one authored node.
type Node struct {
	Id    NodeId
	K     NodeKind
	KData NodeKindData
	Style Style
	Role  Role
}

// EdgeData is how a value reaches a node.
type EdgeData struct {
	Src  Source
	Fn   Fn
	Dst  NodeId
	Slot Slot
}

// Cell states exactly one origin: an init value, or a derived expression.
type Cell struct {
	Id   CellId
	Ty   Ty
	Init *Val   // authored init
	From *Expr  // derived expression
}

// App is the document: the interlingua.
type App struct {
	V     int
	Cells []Cell
	Edges []EdgeData
	Root  Node
	Clock *CellId // optional: the elapsed-ms cell
}

// ---- Gates / refusals ----

// Gate is which boundary refused.
type Gate int

const (
	G1Shape Gate = iota // schema / shape
	G2Graph             // graph / meaning
)

func (g Gate) String() string {
	switch g {
	case G1Shape:
		return "G1:shape"
	case G2Graph:
		return "G2:graph"
	}
	return "?"
}

// Refusal is why an invalid document is rejected. It is data, never an exception.
type Refusal struct {
	Gate Gate
	Path string
	Msg  string
}

func (r Refusal) Error() string {
	return r.Gate.String() + " at " + r.Path + ": " + r.Msg
}

// ---- Style (design-system styling, all optional) ----

// Style is the one optional node key. Every field is optional via a pointer;
// an all-nil Style is the default and serializes to nothing (canonical form).
type Style struct {
	BG      *Paint     // background paint
	FG      *Paint     // foreground paint (text-bearing kinds only)
	Border  *Border    // border stroke + paint
	Shadow  *Elev      // elevation / shadow
	Measure *Measure   // width measure
	Align   *Align     // alignment
	Family  *Family    // font family
	Weight  *Weight    // font weight
	Track   *Track     // letter spacing
	Motion  *Motion    // motion (interactive kinds only)
	Pad     *SpaceRank // padding rank
	Radius  *Radius    // border radius
	Step    *TypeStep  // type scale step (text-bearing kinds only)
}

type Border struct {
	W Stroke
	P Paint
}

// Paint is a design-system color (chrome register + editorial + semantic roles).
type Paint int

const (
	PRole Paint = iota + 1 // semantic color role (encoded as "role:<name>")
	PInk
	PPaper
	PBlue
	PAmber
	PGreen
	PRed
)

// TypeStep is the type scale ladder.
type TypeStep int

const (
	TsM2 TypeStep = iota
	TsM1
	Ts0
	Ts1
	Ts2
	Ts3
	Ts4
	Ts5
	Ts6
	Ts7
	TsMonoM2
	TsMonoM1
	TsMono0
)

// Radius is the border-radius ladder.
type Radius int

const (
	RaS Radius = iota
	RaM
	RaL
	RaFull
)

// Motion is the motion-speed ladder.
type Motion int

const (
	MoFast Motion = iota
	MoBase
	MoSlow
)

// Stroke is the border-thickness ladder.
type Stroke int

const (
	SkHair Stroke = iota
	SkThin
	SkThick
)

// Elev is the elevation ladder.
type Elev int

const (
	ElSoft Elev = iota
	ElMid
	ElDeep
	ElHard
)

// Measure is the width-measure ladder.
type Measure int

const (
	MeNarrow Measure = iota
	MeText
	MeWide
	MeFull
)

// Align is the alignment ladder.
type Align int

const (
	AlStart Align = iota
	AlCenter
	AlEnd
)

// Family is the font-family ladder.
type Family int

const (
	FaSans Family = iota
	FaSerif
	FaMono
)

// Weight is the font-weight ladder.
type Weight int

const (
	WtLight Weight = iota
	WtBook
	WtMed
	WtBold
	WtBlack
)

// Track is the letter-spacing ladder.
type Track int

const (
	TkTight Track = iota
	TkFlat
	TkWide
)
