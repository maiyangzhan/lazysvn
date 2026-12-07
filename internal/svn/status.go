package svn

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
)

type Status int

const (
	Unknown Status = iota
	Modified
	Added
	Deleted
	Untracked
	Conflicted
	PropertyModified
	Missing
	Replaced
	TreeConflicted
)

type FileEntry struct {
	Path       string
	Status     Status
	Changelist string
}

type xmlStatusEntry struct {
	Path     string `xml:"path,attr"`
	WCStatus struct {
		Item           string `xml:"item,attr"`
		Props          string `xml:"props,attr"`
		TreeConflicted bool   `xml:"tree-conflicted,attr"`
	} `xml:"wc-status"`
}

type xmlStatus struct {
	Targets []struct {
		Entries []xmlStatusEntry `xml:"entry"`
	} `xml:"target"`
	Changelists []struct {
		Name    string           `xml:"name,attr"`
		Entries []xmlStatusEntry `xml:"entry"`
	} `xml:"changelist"`
}

func parseStatus(data []byte) ([]FileEntry, error) {
	var root xmlStatus
	if err := xml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("parse status xml: %w", err)
	}
	var out []FileEntry
	for _, target := range root.Targets {
		for _, e := range target.Entries {
			s := e.WCStatus
			out = append(out, FileEntry{Path: e.Path, Status: mapStatus(s.Item, s.Props, s.TreeConflicted)})
		}
	}
	for _, cl := range root.Changelists {
		for _, e := range cl.Entries {
			s := e.WCStatus
			out = append(out, FileEntry{
				Path:       e.Path,
				Status:     mapStatus(s.Item, s.Props, s.TreeConflicted),
				Changelist: cl.Name,
			})
		}
	}
	return out, nil
}

func mapStatus(item, props string, treeConflicted bool) Status {
	switch {
	case treeConflicted:
		return TreeConflicted
	case item == "conflicted" || props == "conflicted":
		return Conflicted
	case item == "normal" && props == "modified":
		return PropertyModified
	}
	switch item {
	case "modified":
		return Modified
	case "added":
		return Added
	case "deleted":
		return Deleted
	case "unversioned":
		return Untracked
	case "missing":
		return Missing
	case "replaced":
		return Replaced
	}
	return Unknown
}

func (c *Client) Status(ctx context.Context) ([]FileEntry, error) {
	out, stderr, err := c.runOutput(ctx, "status", "--xml")
	if err != nil {
		return nil, err
	}
	// SVN can report W155007 and return success, even outside a working
	// copy. A broken external may produce the same warning, so check the
	// current directory rather than treating the warning alone as fatal.
	if bytes.Contains(stderr, []byte("W155007:")) {
		if _, err := c.run(ctx, "info", "--xml", "--", "."); err != nil {
			return nil, fmt.Errorf("check SVN working copy %q: %w", c.cwd, err)
		}
	}
	return parseStatus(out)
}
