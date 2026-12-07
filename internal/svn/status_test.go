package svn

import "testing"

func TestParseStatus(t *testing.T) {
	xml := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<status>
<target path=".">
<entry path="src/foo.go">
<wc-status item="modified" props="none" revision="42">
<commit revision="42"><author>alice</author><date>2026-05-01T10:15:30.000000Z</date></commit>
</wc-status>
</entry>
<entry path="src/new.go">
<wc-status item="added" props="none"></wc-status>
</entry>
<entry path="src/gone.go">
<wc-status item="deleted" props="none"></wc-status>
</entry>
<entry path="scratch.txt">
<wc-status item="unversioned" props="none"></wc-status>
</entry>
<entry path="src/mine.go">
<wc-status item="conflicted" props="none"></wc-status>
</entry>
<entry path="src/weird.go">
<wc-status item="external" props="none"></wc-status>
</entry>
</target>
</status>`)

	entries, err := parseStatus(xml)
	if err != nil {
		t.Fatalf("parseStatus: %v", err)
	}
	want := []FileEntry{
		{Path: "src/foo.go", Status: Modified},
		{Path: "src/new.go", Status: Added},
		{Path: "src/gone.go", Status: Deleted},
		{Path: "scratch.txt", Status: Untracked},
		{Path: "src/mine.go", Status: Conflicted},
		{Path: "src/weird.go", Status: Unknown},
	}
	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d", len(entries), len(want))
	}
	for i, w := range want {
		if entries[i] != w {
			t.Errorf("entry %d: got %+v, want %+v", i, entries[i], w)
		}
	}
}

func TestParseStatusPropertiesAndTreeConflicts(t *testing.T) {
	data := []byte(`<status><target path=".">
<entry path="props.txt"><wc-status item="normal" props="modified"/></entry>
<entry path="content-and-props.txt"><wc-status item="modified" props="modified"/></entry>
<entry path="property-conflict.txt"><wc-status item="normal" props="conflicted"/></entry>
<entry path="tree-conflict.txt"><wc-status item="deleted" props="none" tree-conflicted="true"/></entry>
<entry path="tree-and-props.txt"><wc-status item="deleted" props="conflicted" tree-conflicted="true"/></entry>
<entry path="missing.txt"><wc-status item="missing" props="none"/></entry>
<entry path="replaced.txt"><wc-status item="replaced" props="none"/></entry>
</target></status>`)

	got, err := parseStatus(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []FileEntry{
		{Path: "props.txt", Status: PropertyModified},
		{Path: "content-and-props.txt", Status: Modified},
		{Path: "property-conflict.txt", Status: Conflicted},
		{Path: "tree-conflict.txt", Status: TreeConflicted},
		{Path: "tree-and-props.txt", Status: TreeConflicted},
		{Path: "missing.txt", Status: Missing},
		{Path: "replaced.txt", Status: Replaced},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for i, entry := range want {
		if got[i] != entry {
			t.Errorf("entry %d: got %+v, want %+v", i, got[i], entry)
		}
	}
}

func TestParseStatusEmpty(t *testing.T) {
	xml := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<status><target path="."></target></status>`)
	entries, err := parseStatus(xml)
	if err != nil {
		t.Fatalf("parseStatus: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("want empty, got %d entries", len(entries))
	}
}

func TestParseStatusMalformed(t *testing.T) {
	if _, err := parseStatus([]byte("not xml")); err == nil {
		t.Error("expected error on malformed xml")
	}
}

func TestParseStatusChangelistsAndMultipleTargets(t *testing.T) {
	data := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<status>
<target path=".">
<entry path="src/main.sv"><wc-status item="modified" props="none"/></entry>
</target>
<target path="ext/ip">
<entry path="ext/ip/sub.sv"><wc-status item="added" props="none"/></entry>
</target>
<changelist name="rtl-fix">
<entry path="src/hna.sv"><wc-status item="modified" props="none"/></entry>
<entry path="src/l2.sv"><wc-status item="normal" props="modified"/></entry>
</changelist>
</status>`)
	got, err := parseStatus(data)
	if err != nil {
		t.Fatalf("parseStatus: %v", err)
	}
	want := []FileEntry{
		{Path: "src/main.sv", Status: Modified},
		{Path: "ext/ip/sub.sv", Status: Added},
		{Path: "src/hna.sv", Status: Modified, Changelist: "rtl-fix"},
		{Path: "src/l2.sv", Status: PropertyModified, Changelist: "rtl-fix"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries (%+v), want %d", len(got), got, len(want))
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], w)
		}
	}
}
