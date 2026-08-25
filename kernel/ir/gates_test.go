package ir

import "testing"

func TestCheckApp_ValidCounter(t *testing.T) {
	app, ref := ParseApp([]byte(counter))
	if ref != nil {
		t.Fatalf("G1 refused counter: %s", ref.Error())
	}
	if ref := CheckApp(app); ref != nil {
		t.Fatalf("G2 refused valid counter: %s", ref.Error())
	}
}

func TestCheckApp_RefusesCycle(t *testing.T) {
	// a = b+1, b = a+1 → cycle
	cyclic := `{
	  "v": 0,
	  "cells":[
	    {"id":"a","ty":"int","from":{"op":"+","l":{"cell":"b"},"r":{"lit":1}}},
	    {"id":"b","ty":"int","from":{"op":"+","l":{"cell":"a"},"r":{"lit":1}}}
	  ],
	  "edges":[],
	  "root":{"id":"r","k":"text","content":"x"}
	}`
	app, ref := ParseApp([]byte(cyclic))
	if ref != nil {
		t.Fatalf("G1 refused: %s", ref.Error())
	}
	ref = CheckApp(app)
	if ref == nil {
		t.Fatalf("G2 should refuse cycle, got nil")
	}
	if ref.Gate != G2Graph {
		t.Fatalf("gate = %s, want G2:graph", ref.Gate)
	}
}

func TestCheckApp_RefusesEdgeTypeMismatch(t *testing.T) {
	// edge: show-int on a str cell → slot wants str but that's fine; use a bad fn instead
	bad := `{
	  "v":0,
	  "cells":[{"id":"c","ty":"str","init":"hi"}],
	  "edges":[{"src":"c","fn":"show-int","dst":"x","slot":"text"}],
	  "root":{"id":"r","k":"text","content":"x","kids":[{"id":"x","k":"text","content":"0","pos":"a0"}]}
	}`
	app, ref := ParseApp([]byte(bad))
	if ref != nil {
		t.Fatalf("G1 refused: %s", ref.Error())
	}
	ref = CheckApp(app)
	if ref == nil {
		t.Fatalf("G2 should refuse show-int on str cell, got nil")
	}
}

func TestCheckApp_RefusesActionMismatch(t *testing.T) {
	// incr on a str cell
	bad := `{
	  "v":0,
	  "cells":[{"id":"c","ty":"str","init":"hi"}],
	  "edges":[],
	  "root":{"id":"r","k":"button","label":"x","act":{"a":"incr","cell":"c"}}
	}`
	app, ref := ParseApp([]byte(bad))
	if ref != nil {
		t.Fatalf("G1 refused: %s", ref.Error())
	}
	ref = CheckApp(app)
	if ref == nil {
		t.Fatalf("G2 should refuse incr on str cell, got nil")
	}
}

func TestCheckApp_RefusesBadInputCell(t *testing.T) {
	// input binds an int cell
	bad := `{
	  "v":0,
	  "cells":[{"id":"c","ty":"int","init":0}],
	  "edges":[],
	  "root":{"id":"r","k":"input","cell":"c","placeholder":"x"}
	}`
	app, ref := ParseApp([]byte(bad))
	if ref != nil {
		t.Fatalf("G1 refused: %s", ref.Error())
	}
	ref = CheckApp(app)
	if ref == nil {
		t.Fatalf("G2 should refuse input on int cell, got nil")
	}
}

func TestCheckApp_RefusesImageNoAlt(t *testing.T) {
	bad := `{
	  "v":0,
	  "cells":[],
	  "edges":[],
	  "root":{"id":"r","k":"img","src":"/x.png","alt":""}
	}`
	app, ref := ParseApp([]byte(bad))
	if ref != nil {
		t.Fatalf("G1 refused: %s", ref.Error())
	}
	ref = CheckApp(app)
	if ref == nil {
		t.Fatalf("G2 should refuse image with no alt, got nil")
	}
}

func TestCheckApp_RefusesDuplicateNode(t *testing.T) {
	bad := `{
	  "v":0,
	  "cells":[],
	  "edges":[],
	  "root":{"id":"r","k":"stack","dir":"v","gap":"within-group","kids":[
	    {"id":"dup","k":"text","content":"a","pos":"a0"},
	    {"id":"dup","k":"text","content":"b","pos":"aG"}
	  ]}
	}`
	app, ref := ParseApp([]byte(bad))
	if ref != nil {
		t.Fatalf("G1 refused: %s", ref.Error())
	}
	ref = CheckApp(app)
	if ref == nil {
		t.Fatalf("G2 should refuse duplicate node id, got nil")
	}
}
