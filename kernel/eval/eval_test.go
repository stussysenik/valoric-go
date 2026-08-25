package eval

import (
	"testing"

	"valoric-go/kernel/ir"
)

// counter is the canonical counter fixture (mirrors kernel/ir/parse_test.go).
const counter = `{
  "v": 0,
  "cells": [{"id":"count","ty":"int","init":0}],
  "edges": [{"src":"count","fn":"show-int","dst":"cnt","slot":"text"}],
  "root": {"id":"col","k":"stack","dir":"v","gap":"within-group","kids":[
    {"id":"cnt","k":"text","content":"0","role":"val","pos":"a0"},
    {"id":"inc","k":"button","label":"+1","act":{"a":"incr","cell":"count"},"pos":"aG"}
  ]}
}`

func mustParse(t *testing.T, src string) *ir.App {
	t.Helper()
	app, ref := ir.ParseApp([]byte(src))
	if ref != nil {
		t.Fatalf("parse refused: %s", ref.Error())
	}
	if ref := ir.CheckApp(app); ref != nil {
		t.Fatalf("check refused: %s", ref.Error())
	}
	return app
}

func TestCounter_PressIncrements(t *testing.T) {
	app := mustParse(t, counter)
	rt := Init(app)

	// Initial: count = 0, slot shows "0".
	if got := rt.Cells["count"].AsInt(); got != 0 {
		t.Fatalf("count = %d, want 0", got)
	}
	if got := rt.Slots[seat("cnt", ir.SText)]; got != "0" {
		t.Fatalf("cnt slot = %q, want \"0\"", got)
	}

	// Press +1 → count = 1.
	rt2, ref := Press(rt, "inc")
	if ref != nil {
		t.Fatalf("press refused: %s", ref.Error())
	}
	if got := rt2.Cells["count"].AsInt(); got != 1 {
		t.Fatalf("count = %d, want 1", got)
	}
	if got := rt2.Slots[seat("cnt", ir.SText)]; got != "1" {
		t.Fatalf("cnt slot = %q, want \"1\"", got)
	}

	// Original snapshot is unchanged (immutable).
	if rt.Cells["count"].AsInt() != 0 {
		t.Fatalf("original snapshot mutated")
	}

	// Press again → count = 2.
	rt3, _ := Press(rt2, "inc")
	if got := rt3.Cells["count"].AsInt(); got != 2 {
		t.Fatalf("count = %d, want 2", got)
	}
}

func TestCounter_FoldRoundTrip(t *testing.T) {
	app := mustParse(t, counter)
	rt := Init(app)
	rt, _ = Press(rt, "inc")
	rt, _ = Press(rt, "inc")

	folded := Fold(rt)
	// Folded doc carries cells with current values as init.
	found := false
	for _, c := range folded.Cells {
		if c.Id == "count" {
			found = true
			if c.Init == nil || c.Init.AsInt() != 2 {
				t.Fatalf("folded count init = %v, want 2", c.Init)
			}
			if c.From != nil {
				t.Fatalf("folded cell should have from=nil")
			}
		}
	}
	if !found {
		t.Fatalf("count cell missing from folded doc")
	}
}

func TestPulse_DerivedCellUpdates(t *testing.T) {
	// doubled = count * 2, with an edge showing it.
	src := `{
	  "v":0,
	  "cells":[
	    {"id":"count","ty":"int","init":0},
	    {"id":"doubled","ty":"int","from":{"op":"*","l":{"cell":"count"},"r":{"lit":2}}}
	  ],
	  "edges":[
	    {"src":"doubled","fn":"show-int","dst":"d","slot":"text"}
	  ],
	  "root":{"id":"r","k":"stack","dir":"v","gap":"within-group","kids":[
	    {"id":"d","k":"text","content":"0","pos":"a0"},
	    {"id":"inc","k":"button","label":"+1","act":{"a":"incr","cell":"count"},"pos":"aG"}
	  ]}
	}`
	app := mustParse(t, src)
	rt := Init(app)
	if rt.Cells["doubled"].AsInt() != 0 {
		t.Fatalf("doubled = %d, want 0", rt.Cells["doubled"].AsInt())
	}
	rt, _ = Press(rt, "inc") // count=1, doubled should become 2
	if rt.Cells["doubled"].AsInt() != 2 {
		t.Fatalf("doubled = %d, want 2", rt.Cells["doubled"].AsInt())
	}
	if got := rt.Slots[seat("d", ir.SText)]; got != "2" {
		t.Fatalf("d slot = %q, want \"2\"", got)
	}
}

func TestPulse_RefusesTypeMismatch(t *testing.T) {
	app := mustParse(t, counter)
	rt := Init(app)
	_, ref := Pulse(rt, []Write{{Cell: "count", Val: ir.VStr("not-an-int")}})
	if ref == nil {
		t.Fatalf("expected pulse to refuse writing str to int cell")
	}
}
