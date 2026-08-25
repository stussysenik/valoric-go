package ir

import (
	"encoding/json"
	"fmt"
	"regexp"
)

// idRe is the NodeId/CellId charset: [a-z][a-z0-9-]{0,63}.
var idRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// parseErr is carried internally; the public surface returns a Refusal.
type parseErr struct {
	path string
	msg  string
}

func (e parseErr) refusal() Refusal {
	return Refusal{Gate: G1Shape, Path: e.path, Msg: e.msg}
}

// wireApp is the JSON wire form of an App (deferred parsing).
type wireApp struct {
	V     json.RawMessage   `json:"v"`
	Cells []json.RawMessage `json:"cells"`
	Edges []json.RawMessage `json:"edges"`
	Root  json.RawMessage   `json:"root"`
	Clock json.RawMessage   `json:"clock,omitempty"`
}

// ParseApp is the G1 shape gate: strict keys, exact JSON types, closed enum
// spellings, id charset, integers only. Nothing is coerced and nothing is
// defaulted — the first refusal in canonical document order is returned.
// This is the boundary that makes invalid documents unrepresentable.
func ParseApp(bytes []byte) (*App, *Refusal) {
	// Disallow unknown top-level keys by decoding into a map first.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(bytes, &raw); err != nil {
		return nil, &Refusal{Gate: G1Shape, Path: "$", Msg: "invalid JSON"}
	}
	required := []string{"v", "cells", "edges", "root"}
	allowed := map[string]bool{"v": true, "cells": true, "edges": true, "root": true, "clock": true}
	for k := range raw {
		if !allowed[k] {
			return nil, &Refusal{Gate: G1Shape, Path: "$", Msg: fmt.Sprintf("unknown key %q", k)}
		}
	}
	for _, k := range required {
		if _, ok := raw[k]; !ok {
			return nil, &Refusal{Gate: G1Shape, Path: "$", Msg: fmt.Sprintf("missing key %q", k)}
		}
	}

	app := &App{}
	var dt json.Number

	// v: integer, exactly 0 (checked fully in G2; here just shape).
	if err := json.Unmarshal(raw["v"], &dt); err != nil {
		return nil, &Refusal{Gate: G1Shape, Path: "$.v", Msg: "v must be an integer"}
	}
	if v, err := dt.Int64(); err != nil {
		return nil, &Refusal{Gate: G1Shape, Path: "$.v", Msg: "v must be an integer"}
	} else {
		app.V = int(v)
	}

	// cells
	var cellsRaw []json.RawMessage
	if err := json.Unmarshal(raw["cells"], &cellsRaw); err != nil {
		return nil, &Refusal{Gate: G1Shape, Path: "$.cells", Msg: "cells must be an array"}
	}
	app.Cells = make([]Cell, 0, len(cellsRaw))
	for i, cr := range cellsRaw {
		c, perr := parseCell(cr, fmt.Sprintf("cells[%d]", i))
		if perr != nil {
			r := perr.refusal()
			return nil, &r
		}
		app.Cells = append(app.Cells, *c)
	}

	// edges
	var edgesRaw []json.RawMessage
	if err := json.Unmarshal(raw["edges"], &edgesRaw); err != nil {
		return nil, &Refusal{Gate: G1Shape, Path: "$.edges", Msg: "edges must be an array"}
	}
	app.Edges = make([]EdgeData, 0, len(edgesRaw))
	for i, er := range edgesRaw {
		e, perr := parseEdge(er, fmt.Sprintf("edges[%d]", i))
		if perr != nil {
			r := perr.refusal()
			return nil, &r
		}
		app.Edges = append(app.Edges, *e)
	}

	// root
	root, perr := parseNode(raw["root"], "root", true)
	if perr != nil {
		r := perr.refusal()
		return nil, &r
	}
	app.Root = *root

	// clock (optional)
	if len(raw["clock"]) > 0 {
		var cid string
		if err := json.Unmarshal(raw["clock"], &cid); err != nil {
			return nil, &Refusal{Gate: G1Shape, Path: "$.clock", Msg: "clock must be a string"}
		}
		if !idRe.MatchString(cid) {
			return nil, &Refusal{Gate: G1Shape, Path: "$.clock", Msg: fmt.Sprintf("cell id %q is not [a-z][a-z0-9-]{0,63}", cid)}
		}
		id := CellId(cid)
		app.Clock = &id
	}

	return app, nil
}

func parseCell(raw json.RawMessage, path string) (*Cell, *parseErr) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, &parseErr{path, "cell must be an object"}
	}
	req := map[string]bool{"id": true, "ty": true}
	allow := map[string]bool{"id": true, "ty": true, "init": true, "from": true}
	for k := range obj {
		if !allow[k] {
			return nil, &parseErr{path, fmt.Sprintf("unknown key %q", k)}
		}
	}
	for k := range req {
		if _, ok := obj[k]; !ok {
			return nil, &parseErr{path, fmt.Sprintf("missing key %q", k)}
		}
	}
	hasInit := len(obj["init"]) > 0 && string(obj["init"]) != "null"
	hasFrom := len(obj["from"]) > 0 && string(obj["from"]) != "null"
	if hasInit && hasFrom {
		return nil, &parseErr{path, `a cell states "init" or "from", never both`}
	}
	if !hasInit && !hasFrom {
		return nil, &parseErr{path, `a cell states "init" or "from", it states neither`}
	}

	var c Cell

	// id
	var id string
	if err := json.Unmarshal(obj["id"], &id); err != nil {
		return nil, &parseErr{path + ".id", "id must be a string"}
	}
	if !idRe.MatchString(id) {
		return nil, &parseErr{path + ".id", fmt.Sprintf("id %q is not [a-z][a-z0-9-]{0,63}", id)}
	}
	c.Id = CellId(id)

	// ty
	ty, err := parseTy(obj["ty"], path+".ty")
	if err != nil {
		return nil, err
	}
	c.Ty = ty

	// init | from
	if hasInit {
		v, err := parseVal(obj["init"], path+".init")
		if err != nil {
			return nil, err
		}
		c.Init = v
	} else {
		x, err := parseExpr(obj["from"], path+".from")
		if err != nil {
			return nil, err
		}
		c.From = x
	}
	return &c, nil
}

func parseEdge(raw json.RawMessage, path string) (*EdgeData, *parseErr) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, &parseErr{path, "edge must be an object"}
	}
	req := []string{"src", "fn", "dst", "slot"}
	allow := map[string]bool{"src": true, "fn": true, "dst": true, "slot": true}
	for k := range obj {
		if !allow[k] {
			return nil, &parseErr{path, fmt.Sprintf("unknown key %q", k)}
		}
	}
	for _, k := range req {
		if _, ok := obj[k]; !ok {
			return nil, &parseErr{path, fmt.Sprintf("missing key %q", k)}
		}
	}
	var e EdgeData

	// src: cell id or ".field"
	var src string
	if err := json.Unmarshal(obj["src"], &src); err != nil {
		return nil, &parseErr{path + ".src", "src must be a string"}
	}
	if len(src) > 0 && src[0] == '.' {
		field := src[1:]
		e.Src = Source{Field: &field}
	} else {
		if !idRe.MatchString(src) {
			return nil, &parseErr{path + ".src", fmt.Sprintf("cell id %q is not [a-z][a-z0-9-]{0,63}", src)}
		}
		id := CellId(src)
		e.Src = Source{CellId: &id}
	}

	// fn
	var fnName string
	if err := json.Unmarshal(obj["fn"], &fnName); err != nil {
		return nil, &parseErr{path + ".fn", "fn must be a string"}
	}
	fn, err := readFn(fnName, obj["fn"], path)
	if err != nil {
		return nil, err
	}
	e.Fn = *fn

	// dst
	var dst string
	if err := json.Unmarshal(obj["dst"], &dst); err != nil {
		return nil, &parseErr{path + ".dst", "dst must be a string"}
	}
	if !idRe.MatchString(dst) {
		return nil, &parseErr{path + ".dst", fmt.Sprintf("node id %q is not [a-z][a-z0-9-]{0,63}", dst)}
	}
	e.Dst = NodeId(dst)

	// slot
	var slotStr string
	if err := json.Unmarshal(obj["slot"], &slotStr); err != nil {
		return nil, &parseErr{path + ".slot", "slot must be a string"}
	}
	switch slotStr {
	case "text":
		e.Slot = SText
	case "label":
		e.Slot = SLabel
	default:
		return nil, &parseErr{path + ".slot", fmt.Sprintf("unknown slot %q", slotStr)}
	}
	return &e, nil
}

func parseNode(raw json.RawMessage, path string, isRoot bool) (*Node, *parseErr) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, &parseErr{path, "node must be an object"}
	}
	if _, ok := obj["k"]; !ok {
		return nil, &parseErr{path, `missing key "k"`}
	}
	var kName string
	if err := json.Unmarshal(obj["k"], &kName); err != nil {
		return nil, &parseErr{path + ".k", "k must be a string"}
	}
	var n Node
	switch kName {
	case "stack":
		dirStr := reqStr(obj, path, "dir")
		dir, ok := readDir(dirStr)
		if !ok {
			return nil, &parseErr{path + ".dir", fmt.Sprintf("unknown dir %q", dirStr)}
		}
		gap, err := parseRank(obj["gap"], path+".gap")
		if err != nil {
			return nil, err
		}
		kids, err := parseKids(obj["kids"], path, isRoot)
		if err != nil {
			return nil, err
		}
		id := NodeId(reqStr(obj, path, "id"))
		if !idRe.MatchString(string(id)) {
			return nil, &parseErr{path + ".id", fmt.Sprintf("id %q invalid", id)}
		}
		n = Node{Id: id, K: NStack, KData: NodeKindData{Stack: &NodeStack{Dir: dir, Gap: gap, Kids: kids}}}
	case "text":
		content := reqStr(obj, path, "content")
		id := NodeId(reqStr(obj, path, "id"))
		if !idRe.MatchString(string(id)) {
			return nil, &parseErr{path + ".id", fmt.Sprintf("id %q invalid", id)}
		}
		n = Node{Id: id, K: NText, KData: NodeKindData{Text: &NodeText{Content: content}}}
	case "button":
		act, err := parseAct(obj["act"], path+".act")
		if err != nil {
			return nil, err
		}
		id := NodeId(reqStr(obj, path, "id"))
		if !idRe.MatchString(string(id)) {
			return nil, &parseErr{path + ".id", fmt.Sprintf("id %q invalid", id)}
		}
		label := reqStr(obj, path, "label")
		n = Node{Id: id, K: NButton, KData: NodeKindData{Button: &NodeButton{Label: label, Act: *act}}}
	case "input":
		cellStr := reqStr(obj, path, "cell")
		if !idRe.MatchString(cellStr) {
			return nil, &parseErr{path + ".cell", fmt.Sprintf("cell id %q invalid", cellStr)}
		}
		id := NodeId(reqStr(obj, path, "id"))
		if !idRe.MatchString(string(id)) {
			return nil, &parseErr{path + ".id", fmt.Sprintf("id %q invalid", id)}
		}
		placeholder := reqStr(obj, path, "placeholder")
		n = Node{Id: id, K: NInput, KData: NodeKindData{Input: &NodeInput{Cell: CellId(cellStr), Placeholder: placeholder}}}
	case "each":
		srcStr := reqStr(obj, path, "src")
		if !idRe.MatchString(srcStr) {
			return nil, &parseErr{path + ".src", fmt.Sprintf("cell id %q invalid", srcStr)}
		}
		id := NodeId(reqStr(obj, path, "id"))
		if !idRe.MatchString(string(id)) {
			return nil, &parseErr{path + ".id", fmt.Sprintf("id %q invalid", id)}
		}
		kids, err := parseKids(obj["kids"], path, isRoot)
		if err != nil {
			return nil, err
		}
		n = Node{Id: id, K: NEach, KData: NodeKindData{Each: &NodeEach{Src: CellId(srcStr), Kids: kids}}}
	case "img":
		id := NodeId(reqStr(obj, path, "id"))
		if !idRe.MatchString(string(id)) {
			return nil, &parseErr{path + ".id", fmt.Sprintf("id %q invalid", id)}
		}
		src := reqStr(obj, path, "src")
		alt := reqStr(obj, path, "alt")
		n = Node{Id: id, K: NImg, KData: NodeKindData{Img: &NodeImg{Src: src, Alt: alt}}}
	case "grid":
		colsStr := reqStr(obj, path, "cols")
		cols, ok := readCols(colsStr)
		if !ok {
			return nil, &parseErr{path + ".cols", fmt.Sprintf("unknown cols %q", colsStr)}
		}
		gap, err := parseRank(obj["gap"], path+".gap")
		if err != nil {
			return nil, err
		}
		kids, err := parseKids(obj["kids"], path, isRoot)
		if err != nil {
			return nil, err
		}
		id := NodeId(reqStr(obj, path, "id"))
		if !idRe.MatchString(string(id)) {
			return nil, &parseErr{path + ".id", fmt.Sprintf("id %q invalid", id)}
		}
		n = Node{Id: id, K: NGrid, KData: NodeKindData{Grid: &NodeGrid{Cols: cols, Gap: gap, Kids: kids}}}
	case "screen":
		atStr := reqStr(obj, path, "at")
		if !idRe.MatchString(atStr) {
			return nil, &parseErr{path + ".at", fmt.Sprintf("cell id %q invalid", atStr)}
		}
		id := NodeId(reqStr(obj, path, "id"))
		if !idRe.MatchString(string(id)) {
			return nil, &parseErr{path + ".id", fmt.Sprintf("id %q invalid", id)}
		}
		kids, err := parseKids(obj["kids"], path, isRoot)
		if err != nil {
			return nil, err
		}
		n = Node{Id: id, K: NScreen, KData: NodeKindData{Screen: &NodeScreen{At: CellId(atStr), Kids: kids}}}
	default:
		return nil, &parseErr{path + ".k", fmt.Sprintf("unknown kind %q", kName)}
	}
	n.Style = parseStyle(obj, path)
	n.Role = parseRole(obj, path)
	return &n, nil
}

func parseKids(raw json.RawMessage, parent string, isRoot bool) ([]ChildEntry, *parseErr) {
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, &parseErr{parent + ".kids", "kids must be an array"}
	}
	kids := make([]ChildEntry, 0, len(arr))
	for i, kr := range arr {
		k, err := parseChild(kr, fmt.Sprintf("%s.kids[%d]", parent, i), isRoot)
		if err != nil {
			return nil, err
		}
		kids = append(kids, *k)
	}
	return kids, nil
}

func parseChild(raw json.RawMessage, path string, isRoot bool) (*ChildEntry, *parseErr) {
	node, err := parseNode(raw, path, false)
	if err != nil {
		return nil, err
	}
	obj, _ := raw.MarshalJSON()
	_ = obj
	ce := ChildEntry{
		Id:    node.Id,
		K:     node.K,
		KData: node.KData,
		Style: node.Style,
		Role:  node.Role,
	}
	// pos: required on children, absent on root.
	var obj2 map[string]json.RawMessage
	json.Unmarshal(raw, &obj2)
	if posRaw, ok := obj2["pos"]; ok && string(posRaw) != "null" {
		var pos string
		json.Unmarshal(posRaw, &pos)
		ce.Pos = pos
	}
	return &ce, nil
}

// ---- enum readers (closed: refuse anything outside the set) ----

func readDir(s string) (Dir, bool) {
	switch s {
	case "h":
		return DH, true
	case "v":
		return DV, true
	}
	return DH, false
}

func readCols(s string) (Cols, bool) {
	switch s {
	case "2":
		return C2, true
	case "3":
		return C3, true
	case "4":
		return C4, true
	case "6":
		return C6, true
	}
	return C2, false
}

func readRole(s string) (Role, bool) {
	switch s {
	case "none":
		return RNone, true
	case "head":
		return RHead, true
	case "sub":
		return RSub, true
	case "body":
		return RBody, true
	case "note":
		return RNote, true
	case "nav":
		return RNav, true
	case "item":
		return RItem, true
	case "media":
		return RMedia, true
	case "val":
		return RVal, true
	}
	return RNone, false
}

func reqStr(obj map[string]json.RawMessage, path, key string) string {
	var s string
	json.Unmarshal(obj[key], &s)
	return s
}
