package ir

import (
	"encoding/json"
	"fmt"
)

// ---- value ----

func parseVal(raw json.RawMessage, path string) (*Val, *parseErr) {
	// Is it a tagged object {t:"list",...} or {t:"rec",...}?
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err == nil {
		if tv, ok := obj["t"]; ok {
			var t string
			json.Unmarshal(tv, &t)
			switch t {
			case "list":
				return parseVList(obj, path)
			case "rec":
				return parseVRec(obj, path)
			default:
				return nil, &parseErr{path, fmt.Sprintf("unknown value tag %q", t)}
			}
		}
	}
	// Scalar: number | string | bool | null
	var num json.Number
	if err := json.Unmarshal(raw, &num); err == nil {
		n, err := num.Int64()
		if err != nil {
			return nil, &parseErr{path, "numbers must be integers"}
		}
		return &Val{Int: &n}, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return &Val{Str: &s}, nil
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return &Val{Bool: &b}, nil
	}
	if string(raw) == "null" {
		return nil, nil
	}
	return nil, &parseErr{path, "unrecognized value"}
}

func parseVList(obj map[string]json.RawMessage, path string) (*Val, *parseErr) {
	of, err := parseTy(obj["of"], path+".of")
	if err != nil {
		return nil, err
	}
	var itemsRaw []json.RawMessage
	if err := json.Unmarshal(obj["items"], &itemsRaw); err != nil {
		return nil, &parseErr{path + ".items", "items must be an array"}
	}
	items := make([]Val, 0, len(itemsRaw))
	for i, ir := range itemsRaw {
		v, err := parseVal(ir, fmt.Sprintf("%s.items[%d]", path, i))
		if err != nil {
			return nil, err
		}
		items = append(items, *v)
	}
	return &Val{List: &VList{Of: of, Items: items}}, nil
}

func parseVRec(obj map[string]json.RawMessage, path string) (*Val, *parseErr) {
	var fieldsRaw []json.RawMessage
	if err := json.Unmarshal(obj["fields"], &fieldsRaw); err != nil {
		return nil, &parseErr{path + ".fields", "fields must be an array of {k,v}"}
	}
	fields := make(map[string]Val)
	for i, fr := range fieldsRaw {
		var fv struct {
			K string          `json:"k"`
			V json.RawMessage `json:"v"`
		}
		if err := json.Unmarshal(fr, &fv); err != nil {
			return nil, &parseErr{fmt.Sprintf("%s.fields[%d]", path, i), "field must be {k,v}"}
		}
		v, err := parseVal(fv.V, fmt.Sprintf("%s.fields[%d].v", path, i))
		if err != nil {
			return nil, err
		}
		fields[fv.K] = *v
	}
	return &Val{Rec: &VRec{Fields: fields}}, nil
}

// ---- type ----

func parseTy(raw json.RawMessage, path string) (Ty, *parseErr) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		switch s {
		case "int":
			return TInt, nil
		case "str":
			return TStr, nil
		case "bool":
			return TBool, nil
		}
	}
	return TStr, &parseErr{path, "ty must be int, str, or bool"}
}

// ---- rank ----

func parseRank(raw json.RawMessage, path string) (SpaceRank, *parseErr) {
	// Must be a string (never a number) — G1 refuses numeric ranks.
	var num json.Number
	if err := json.Unmarshal(raw, &num); err == nil {
		return Micro, &parseErr{path, fmt.Sprintf("rank %v is not a member; ranks are micro inline within-group group-pad between-groups between-sections page", num.String())}
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return Micro, &parseErr{path, "rank must be a string"}}
	r, ok := readRank(s)
	if !ok {
		return Micro, &parseErr{path, fmt.Sprintf("unknown rank %q", s)}
	}
	return r, nil
}

func readRank(s string) (SpaceRank, bool) {
	switch s {
	case "micro":
		return Micro, true
	case "inline":
		return Inline, true
	case "within-group":
		return Within, true
	case "group-pad":
		return GroupPad, true
	case "between-groups":
		return Between, true
	case "between-sections":
		return Sections, true
	case "page":
		return Page, true
	}
	return Micro, false
}

// ---- expression ----

func parseExpr(raw json.RawMessage, path string) (*Expr, *parseErr) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, &parseErr{path, "expression must be an object"}}
	switch {
	case hasKey(obj, "lit"):
		v, err := parseVal(obj["lit"], path+".lit")
		if err != nil { return nil, err }
		return &Expr{Lit: v}, nil
	case hasKey(obj, "cell"):
		var c string
		if err := json.Unmarshal(obj["cell"], &c); err != nil || !idRe.MatchString(c) {
			return nil, &parseErr{path + ".cell", "cell must be a valid id"}
		}
		id := CellId(c)
		return &Expr{Cell: &id}, nil
	case hasKey(obj, "field"):
		var f string
		if err := json.Unmarshal(obj["field"], &f); err != nil {
			return nil, &parseErr{path + ".field", "field must be a string"}}
		return &Expr{Field: &f}, nil
	case hasKey(obj, "op"):
		var opStr string
		json.Unmarshal(obj["op"], &opStr)
		op, ok := readBin(opStr)
		if !ok {
			return nil, &parseErr{path + ".op", fmt.Sprintf("unknown op %q", opStr)}
		}
		l, err := parseExpr(obj["l"], path+".l")
		if err != nil { return nil, err }
		r, err := parseExpr(obj["r"], path+".r")
		if err != nil { return nil, err }
		return &Expr{Bin: &ExprBin{Op: op, L: l, R: r}}, nil
	case hasKey(obj, "fn"):
		var fnName string
		json.Unmarshal(obj["fn"], &fnName)
		fn, err := readFn(fnName, obj["fn"], path)
		if err != nil { return nil, err }
		of, err := parseExpr(obj["of"], path+".of")
		if err != nil { return nil, err }
		return &Expr{Fn: &ExprFn{Fn: *fn, Of: of}}, nil
	}
	return nil, &parseErr{path, "expression must be one of lit/cell/field/op/fn"}
}

func readBin(s string) (Bin, bool) {
	switch s {
	case "+": return BAdd, true
	case "-": return BSub, true
	case "*": return BMul, true
	case "/": return BDiv, true
	case "%": return BMod, true
	}
	return BAdd, false
}

// readFn parses a fn that may be a bare word (id-str, upper, show-int, ...)
// or carry a payload (project/sort/filter) — but on the wire most are bare words.
func readFn(name string, raw json.RawMessage, path string) (*Fn, *parseErr) {
	switch name {
	case "id-str":
		return &Fn{Kind: FIdStr}, nil
	case "upper":
		return &Fn{Kind: FUpper}, nil
	case "show-int":
		return &Fn{Kind: FShowInt}, nil
	case "show-bool":
		return &Fn{Kind: FShowBool}, nil
	case "read-int":
		return &Fn{Kind: FReadInt}, nil
	case "count":
		return &Fn{Kind: FCount}, nil
	case "project", "sort", "filter":
		// payload-carrying: read from object form {fn, field, dir?, pred?}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err == nil {
			return readFnPayload(name, obj, path)
		}
		return nil, &parseErr{path + ".fn", fmt.Sprintf("%q carries a payload", name)}
	}
	return nil, &parseErr{path + ".fn", fmt.Sprintf("unknown fn %q", name)}
}

func readFnPayload(name string, obj map[string]json.RawMessage, path string) (*Fn, *parseErr) {
	field := reqStr(obj, path, "field")
	switch name {
	case "project":
		return &Fn{Kind: FProject, Field: field}, nil
	case "sort":
		var dir Ord
		if d, ok := obj["dir"]; ok {
			var ds string
			json.Unmarshal(d, &ds)
			if ds == "down" { dir = Down }
		}
		return &Fn{Kind: FSort, Field: field, Dir: dir}, nil
	case "filter":
		to, err := parseExpr(obj["to"], path+".pred")
		if err != nil { return nil, err }
		return &Fn{Kind: FFilter, Field: field, Pred: &Pred{Field: field, To: to}}, nil
	}
	return nil, &parseErr{path + ".fn", fmt.Sprintf("unknown fn %q", name)}
}

// ---- action ----

func parseAct(raw json.RawMessage, path string) (*ActionData, *parseErr) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, &parseErr{path, "act must be an object"}}
	var aName string
	json.Unmarshal(obj["a"], &aName)
	switch aName {
	case "set":
		cell := reqStr(obj, path, "cell")
		if !idRe.MatchString(cell) {
			return nil, &parseErr{path + ".cell", fmt.Sprintf("cell id %q invalid", cell)}
		}
		to, err := parseVal(obj["to"], path+".to")
		if err != nil { return nil, err }
		return &ActionData{Set: &ActSet{Cell: CellId(cell), To: *to}}, nil
	case "incr":
		cell := reqStr(obj, path, "cell")
		if !idRe.MatchString(cell) {
			return nil, &parseErr{path + ".cell", fmt.Sprintf("cell id %q invalid", cell)}
		}
		return &ActionData{Incr: &ActIncr{Cell: CellId(cell)}}, nil
	case "toggle":
		// degenerate: a toggle with no steps is just a cell name.
		if _, ok := obj["path"]; !ok {
			cell := reqStr(obj, path, "cell")
			if !idRe.MatchString(cell) {
				return nil, &parseErr{path + ".cell", fmt.Sprintf("cell id %q invalid", cell)}
			}
			return &ActionData{Toggle: &ActToggle{Path: Path{Root: CellId(cell)}}}, nil
		}
		p, err := parsePath(obj["path"], path+".path")
		if err != nil { return nil, err }
		return &ActionData{Toggle: &ActToggle{Path: *p}}, nil
	case "append":
		list := reqStr(obj, path, "list")
		seq := reqStr(obj, path, "seq")
		if !idRe.MatchString(list) || !idRe.MatchString(seq) {
			return nil, &parseErr{path, "list/seq must be valid ids"}
		}
		var fieldsRaw []json.RawMessage
		json.Unmarshal(obj["fields"], &fieldsRaw)
		fields := make([]AField, 0, len(fieldsRaw))
		for i, fr := range fieldsRaw {
			var fv struct {
				Name string          `json:"name"`
				From json.RawMessage `json:"from"`
			}
			json.Unmarshal(fr, &fv)
			from, err := parseExpr(fv.From, fmt.Sprintf("%s.fields[%d].from", path, i))
			if err != nil { return nil, err }
			fields = append(fields, AField{Name: fv.Name, From: from})
		}
		return &ActionData{Append: &ActAppend{List: CellId(list), Seq: CellId(seq), Fields: fields}}, nil
	case "drop":
		list := reqStr(obj, path, "list")
		if !idRe.MatchString(list) {
			return nil, &parseErr{path + ".list", "list id invalid"}
		}
		key, err := parseExpr(obj["key"], path+".key")
		if err != nil { return nil, err }
		return &ActionData{Drop: &ActDrop{List: CellId(list), Key: key}}, nil
	case "patch":
		p, err := parsePath(obj["path"], path+".path")
		if err != nil { return nil, err }
		to, err := parseVal(obj["to"], path+".to")
		if err != nil { return nil, err }
		return &ActionData{Patch: &ActPatch{Path: *p, To: *to}}, nil
	case "move":
		from := reqStr(obj, path, "from")
		to := reqStr(obj, path, "to")
		if !idRe.MatchString(from) || !idRe.MatchString(to) {
			return nil, &parseErr{path, "from/to must be valid ids"}
		}
		key := reqStr(obj, path, "key")
		var before *string
		if b, ok := obj["before"]; ok && string(b) != "null" {
			var bs string
			json.Unmarshal(b, &bs)
			before = &bs
		}
		return &ActionData{Move: &ActMove{From: CellId(from), To: CellId(to), Key: key, Before: before}}, nil
	}
	return nil, &parseErr{path + ".a", fmt.Sprintf("unknown act %q", aName)}
}

func parsePath(raw json.RawMessage, path string) (*Path, *parseErr) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, &parseErr{path, "path must be an object"}}
	root := reqStr(obj, path, "root")
	if !idRe.MatchString(root) {
		return nil, &parseErr{path + ".root", "root must be a valid id"}
	}
	var stepsRaw []json.RawMessage
	json.Unmarshal(obj["steps"], &stepsRaw)
	steps := make([]Step, 0, len(stepsRaw))
	for i, sr := range stepsRaw {
		var sv struct {
			K string `json:"k"`
			V string `json:"v"`
		}
		json.Unmarshal(sr, &sv)
		switch sv.K {
		case "key":
			steps = append(steps, Step{Key: sv.V, Kind: PKey})
		case "field":
			steps = append(steps, Step{Field: sv.V, Kind: PField})
		case "row":
			steps = append(steps, Step{Kind: PRow})
		default:
			return nil, &parseErr{fmt.Sprintf("%s.steps[%d]", path, i), fmt.Sprintf("unknown step %q", sv.K)}
		}
	}
	return &Path{Root: CellId(root), Steps: steps}, nil
}

// ---- style ----

func parseStyle(obj map[string]json.RawMessage, path string) Style {
	raw, ok := obj["style"]
	if !ok || string(raw) == "null" {
		return Style{}
	}
	var sobj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &sobj); err != nil {
		return Style{}
	}
	if len(sobj) == 0 {
		return Style{}
	}
	var s Style
	for k, fv := range sobj {
		switch k {
		case "bg":
			if p, ok := readPaint(reqStr(sobj, path, "bg")); ok { s.BG = &p }
		case "fg":
			if p, ok := readPaint(reqStr(sobj, path, "fg")); ok { s.FG = &p }
		case "pad":
			if r, ok := readRank(reqStr(sobj, path, "pad")); ok { s.Pad = &r }
		case "radius":
			if r, ok := readRadius(reqStr(sobj, path, "radius")); ok { s.Radius = &r }
		case "step":
			if ts, ok := readStep(reqStr(sobj, path, "step")); ok { s.Step = &ts }
		case "motion":
			if m, ok := readMotion(reqStr(sobj, path, "motion")); ok { s.Motion = &m }
		case "shadow":
			if e, ok := readElev(reqStr(sobj, path, "shadow")); ok { s.Shadow = &e }
		case "border":
			if b, ok := parseBorder(fv, path+".border"); ok { s.Border = &b }
		case "align":
			if a, ok := readAlign(reqStr(sobj, path, "align")); ok { s.Align = &a }
		case "family":
			if f, ok := readFamily(reqStr(sobj, path, "family")); ok { s.Family = &f }
		case "weight":
			if w, ok := readWeight(reqStr(sobj, path, "weight")); ok { s.Weight = &w }
		case "track":
			if t, ok := readTrack(reqStr(sobj, path, "track")); ok { s.Track = &t }
		case "measure":
			if m, ok := readMeasure(reqStr(sobj, path, "measure")); ok { s.Measure = &m }
		}
	}
	return s
}

func parseBorder(raw json.RawMessage, path string) (Border, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil { return Border{}, false }
	w, ok := readStroke(reqStr(obj, path, "w"))
	if !ok { return Border{}, false }
	p, ok := readPaint(reqStr(obj, path, "p"))
	if !ok { return Border{}, false }
	return Border{W: w, P: p}, true
}

func parseRole(obj map[string]json.RawMessage, path string) Role {
	raw, ok := obj["role"]
	if !ok || string(raw) == "null" { return RNone }
	var s string
	json.Unmarshal(raw, &s)
	r, _ := readRole(s)
	return r
}

func readPaint(s string) (Paint, bool) {
	// Simplified: accept "<family>:<tone>" or named roles. For G1 we accept any
	// non-empty string; G2/scale validation is a future layer.
	if s == "" { return 0, false }
	return PRole, true
}
func readRadius(s string) (Radius, bool) {
	switch s {
	case "s": return RaS, true
	case "m": return RaM, true
	case "l": return RaL, true
	case "full": return RaFull, true
	}
	return 0, false
}
func readStep(s string) (TypeStep, bool) {
	switch s {
	case "m2": return TsM2, true
	case "m1": return TsM1, true
	case "0": return Ts0, true
	case "1": return Ts1, true
	case "2": return Ts2, true
	case "3": return Ts3, true
	case "4": return Ts4, true
	case "5": return Ts5, true
	case "6": return Ts6, true
	case "7": return Ts7, true
	}
	return 0, false
}
func readMotion(s string) (Motion, bool) {
	switch s {
	case "fast": return MoFast, true
	case "base": return MoBase, true
	case "slow": return MoSlow, true
	}
	return 0, false
}
func readElev(s string) (Elev, bool) {
	switch s {
	case "soft": return ElSoft, true
	case "mid": return ElMid, true
	case "deep": return ElDeep, true
	case "hard": return ElHard, true
	}
	return 0, false
}
func readStroke(s string) (Stroke, bool) {
	switch s {
	case "hair": return SkHair, true
	case "thin": return SkThin, true
	case "thick": return SkThick, true
	}
	return 0, false
}
func readAlign(s string) (Align, bool) {
	switch s {
	case "start": return AlStart, true
	case "center": return AlCenter, true
	case "end": return AlEnd, true
	}
	return 0, false
}
func readFamily(s string) (Family, bool) {
	switch s {
	case "sans": return FaSans, true
	case "serif": return FaSerif, true
	case "mono": return FaMono, true
	}
	return 0, false
}
func readWeight(s string) (Weight, bool) {
	switch s {
	case "light": return WtLight, true
	case "book": return WtBook, true
	case "med": return WtMed, true
	case "bold": return WtBold, true
	case "black": return WtBlack, true
	}
	return 0, false
}
func readTrack(s string) (Track, bool) {
	switch s {
	case "tight": return TkTight, true
	case "flat": return TkFlat, true
	case "wide": return TkWide, true
	}
	return 0, false
}
func readMeasure(s string) (Measure, bool) {
	switch s {
	case "narrow": return MeNarrow, true
	case "text": return MeText, true
	case "wide": return MeWide, true
	case "full": return MeFull, true
	}
	return 0, false
}

func hasKey(obj map[string]json.RawMessage, k string) bool {
	_, ok := obj[k]
	return ok
}
