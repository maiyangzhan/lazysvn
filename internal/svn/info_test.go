package svn

import "testing"

func TestParseInfo(t *testing.T) {
	data := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<info>
<entry path="." revision="1234">
<url>svn+ssh://repo.example.com/chip/branches/dev-l2</url>
<relative-url>^/branches/dev-l2</relative-url>
<repository><root>svn+ssh://repo.example.com/chip</root></repository>
</entry>
</info>`)
	got, err := parseInfo(data)
	if err != nil {
		t.Fatalf("parseInfo: %v", err)
	}
	if got.RelativeURL != "^/branches/dev-l2" || got.Revision != 1234 {
		t.Fatalf("got %+v, want ^/branches/dev-l2 @ r1234", got)
	}

	// Older SVN XML without <relative-url> falls back to stripping repo root.
	fallback := []byte(`<info><entry path="." revision="7">
<url>https://example.com/svn/trunk/rtl</url>
<repository><root>https://example.com/svn</root></repository>
</entry></info>`)
	got, err = parseInfo(fallback)
	if err != nil {
		t.Fatalf("parseInfo fallback: %v", err)
	}
	if got.RelativeURL != "^/trunk/rtl" || got.Revision != 7 {
		t.Fatalf("fallback got %+v, want ^/trunk/rtl @ r7", got)
	}
}
