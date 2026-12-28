package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanBudgetNoPartialEntries(t *testing.T) {
	prefix := "object Early extends App {}\n"
	var many strings.Builder
	many.WriteString(prefix)
	for i := 0; i < maxScanEntries; i++ {
		fmt.Fprintf(&many, "object Entry%d extends App {}\n", i)
	}
	cases := []string{
		prefix + strings.Repeat("+ ", maxScanTokens+1),
		prefix + strings.Repeat("{", maxScanDepth+1) + strings.Repeat("}", maxScanDepth+1),
		prefix + strings.Repeat("/*", maxScanDepth+1) + strings.Repeat("*/", maxScanDepth+1),
		prefix + strings.Repeat("a", maxTokenBytes+1),
		many.String(),
		prefix + "val s=s\"" + strings.Repeat("${ {", maxScanDepth+1) + strings.Repeat("} }", maxScanDepth+1) + "\"",
	}
	for i, s := range cases {
		if v, e := discoverChecked(s); !errors.Is(e, errScanBudget) || len(v) != 0 {
			t.Fatalf("case %d produced %d partial entries, err=%v", i, len(v), e)
		}
	}
	// Large comments and blank lines do not require a token/rune or newline
	// table proportional to each character.
	large := prefix + strings.Repeat("\n", maxSource-len(prefix))
	v, e := discoverChecked(large)
	if e != nil || len(v) != 1 || v[0].Class != "Early" {
		t.Fatal(v, e)
	}
}
func TestDocumentCacheScalaOnlyAndRecovery(t *testing.T) {
	root, scala := projectFixture(t)
	h := newHost(io.Discard, "native")
	h.root = root
	large := strings.Repeat(" ", maxSource)
	for i := uint64(1); i < 10; i++ {
		p := filepath.Join(root, fmt.Sprintf("large%d.v", i))
		if e := h.onOpen(openDocument{Document: i, Revision: 1, Path: p, Text: &large}); e != nil {
			t.Fatal(e)
		}
	}
	if len(h.docs) != 0 {
		t.Fatal("non-Scala text retained")
	}
	text := "object Main extends App {}"
	if e := h.onOpen(openDocument{Document: 20, Revision: 1, Path: scala, Text: &text}); e != nil {
		t.Fatal(e)
	}
	d := h.docs[20]
	if d == nil || !d.visible || len(d.entries) != 1 {
		t.Fatal(d)
	}
	old := &d.entries[0]
	if e := h.decorations(20, d); e != nil {
		t.Fatal(e)
	}
	if &d.entries[0] != old {
		t.Fatal("unchanged source was parsed again")
	}
	mark := markerID(20, 1, 0, false, d.routeHash, d.digest)
	// Even a same-revision replacement must invalidate the old marker.
	newText := "object Next extends App {}"
	if e := h.onChange(changedDocument{Document: 20, Revision: 1, Text: &newText}); e != nil {
		t.Fatal(e)
	}
	if _, _, ok := h.lookup(clickParams{Document: 20, Revision: 1, Line: 1, ID: mark}); ok {
		t.Fatal("stale same-revision marker accepted")
	}
	if d.entries[0].Class != "Next" {
		t.Fatal(d.entries)
	}
	delete(h.docs, 20)
	for i := uint64(1); i <= 4; i++ {
		p := filepath.Join(root, fmt.Sprintf("large%d.scala", i))
		if e := h.onOpen(openDocument{Document: i, Revision: 1, Path: p, Text: &large}); e != nil {
			t.Fatal(e)
		}
	}
	if e := h.onOpen(openDocument{Document: 20, Revision: 1, Path: scala, Text: &text}); e != nil {
		t.Fatal(e)
	}
	if h.docs[20].valid || h.docs[20].text != "" {
		t.Fatal("source cache budget not enforced")
	}
	delete(h.docs, 1)
	if e := h.onChange(changedDocument{Document: 20, Revision: 2, Text: &text}); e != nil {
		t.Fatal(e)
	}
	if !h.docs[20].visible {
		t.Fatal("full snapshot did not recover after closing document")
	}
}
func TestEntryCacheBudgetAndChangeWork(t *testing.T) {
	h := newHost(io.Discard, "native")
	for i := uint64(1); i <= 4; i++ {
		h.docs[i] = &docState{entries: make([]Entry, maxScanEntries), parsed: true}
	}
	d := &docState{text: "object New extends App {}", valid: true}
	h.docs[5] = d
	if entries, e := h.parsedEntries(d); e == nil || len(entries) != 0 {
		t.Fatal("entry cache returned partial/unbounded result")
	}
	changes := make([]textChange, maxChangesPerMessage+1)
	if _, ok := applyChanges("small", changes); ok {
		t.Fatal("unbounded change count")
	}
	if sourceHash("\ufeffobject Main\r\n{}\r\n") != sourceHash("object Main\n{}\n") {
		t.Fatal("different normalized source digest")
	}
}
