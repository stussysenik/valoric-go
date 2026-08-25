package ir

import (
	"strings"
	"testing"
)

// counter is the canonical counter fixture: one int cell, a text node showing it
// via an edge, and a button that increments it.
const counter = `{
  "v": 0,
  "cells": [{"id":"count","ty":"int","init":0}],
  "edges": [{"src":"count","fn":"show-int","dst":"cnt","slot":"text"}],
  "root": {"id":"col","k":"stack","dir":"v","gap":"within-group","kids":[
    {"id":"cnt","k":"text","content":"0","role":"val","pos":"a0"},
    {"id":"inc","k":"button","label":"+1","act":{"a":"incr","cell":"count"},"pos":"aG"}
  ]}
}`

func TestParseApp_Counter(t *testing.T) {
	app, ref := ParseApp([]byte(counter))
	if ref != nil {
		t.Fatalf("unexpected refusal: %s", ref.Error())
	}
	if app.V != 0 {
		t.Fatalf("v = %d, want 0", app.V)
	}
	if len(app.Cells) != 1 || app.Cells[0].Id != "count" || app.Cells[0].Ty != TInt {
		t.Fatalf("cells parsed wrong: %+v", app.Cells)
	}
	if app.Cells[0].Init == nil || app.Cells[0].Init.AsInt() != 0 {
		t.Fatalf("count init wrong: %+v", app.Cells[0].Init)
	}
	if len(app.Edges) != 1 || app.Edges[0].Dst != "cnt" {
		t.Fatalf("edges parsed wrong: %+v", app.Edges)
	}
	if app.Root.K != NStack || app.Root.KData.Stack.Dir != DV {
		t.Fatalf("root parsed wrong")
	}
	if len(app.Root.KData.Stack.Kids) != 2 {
		t.Fatalf("root kids = %d, want 2", len(app.Root.KData.Stack.Kids))
	}
	btn := app.Root.KData.Stack.Kids[1]
	if btn.K != NButton || btn.KData.Button.Label != "+1" {
		t.Fatalf("button parsed wrong")
	}
	if btn.KData.Button.Act.Incr == nil || btn.KData.Button.Act.Incr.Cell != "count" {
		t.Fatalf("button act parsed wrong")
	}
}

func TestParseApp_RefusesInvalid(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string // substring of refusal msg
	}{
		{"bad json", `{not json`, "invalid JSON"},
		{"missing key", `{"v":0,"cells":[],"edges":[]}`, "missing key"},
		{"unknown top key", `{"v":0,"cells":[],"edges":[],"root":{},"bogus":1}`, "unknown key"},
		{"cell both init+from", `{"v":0,"cells":[{"id":"c","ty":"int","init":0,"from":{"lit":0}}],"edges":[],"root":{"id":"r","k":"text","content":"x"}}`, "never both"},
		{"cell neither", `{"v":0,"cells":[{"id":"c","ty":"int"}],"edges":[],"root":{"id":"r","k":"text","content":"x"}}`, "it states neither"},
		{"bad id", `{"v":0,"cells":[{"id":"Bad","ty":"int","init":0}],"edges":[],"root":{"id":"r","k":"text","content":"x"}}`, "not [a-z]"},
		{"unknown kind", `{"v":0,"cells":[],"edges":[],"root":{"id":"r","k":"widget","content":"x"}}`, "unknown kind"},
		{"rank is number", `{"v":0,"cells":[],"edges":[],"root":{"id":"r","k":"stack","dir":"v","gap":5,"kids":[]}}`, "not a member"},
		{"cols is number", `{"v":0,"cells":[],"edges":[],"root":{"id":"r","k":"grid","cols":3,"gap":"between-groups","kids":[]}}`, "unknown cols"},
		{"unknown slot", `{"v":0,"cells":[{"id":"c","ty":"int","init":0}],"edges":[{"src":"c","fn":"show-int","dst":"x","slot":"value"}],"root":{"id":"r","k":"text","content":"x"}}`, "unknown slot"},
		{"unknown fn", `{"v":0,"cells":[{"id":"c","ty":"int","init":0}],"edges":[{"src":"c","fn":"frobnicate","dst":"x","slot":"text"}],"root":{"id":"r","k":"text","content":"x"}}`, "unknown fn"},
		{"unknown act", `{"v":0,"cells":[{"id":"c","ty":"int","init":0}],"edges":[],"root":{"id":"r","k":"button","label":"x","act":{"a":"frobnicate","cell":"c"}}}`, "unknown act"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ref := ParseApp([]byte(tc.input))
			if ref == nil {
				t.Fatalf("expected refusal for %q, got nil", tc.name)
			}
			if ref.Gate != G1Shape {
				t.Fatalf("gate = %s, want G1:shape", ref.Gate)
			}
			if tc.want != "" && !strings.Contains(ref.Msg, tc.want) {
				t.Fatalf("msg = %q, want substring %q", ref.Msg, tc.want)
			}
		})
	}
}
