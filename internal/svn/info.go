package svn

import (
	"context"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

type WCInfo struct {
	RelativeURL string
	URL         string
	Revision    int64
}

type xmlInfo struct {
	Entry struct {
		Revision    string `xml:"revision,attr"`
		URL         string `xml:"url"`
		RelativeURL string `xml:"relative-url"`
		Repository  struct {
			Root string `xml:"root"`
		} `xml:"repository"`
	} `xml:"entry"`
}

func parseInfo(data []byte) (WCInfo, error) {
	var root xmlInfo
	if err := xml.Unmarshal(data, &root); err != nil {
		return WCInfo{}, fmt.Errorf("parse info xml: %w", err)
	}
	info := WCInfo{
		URL:         strings.TrimSpace(root.Entry.URL),
		RelativeURL: strings.TrimSpace(root.Entry.RelativeURL),
	}
	if root.Entry.Revision != "" {
		rev, err := strconv.ParseInt(root.Entry.Revision, 10, 64)
		if err != nil {
			return WCInfo{}, fmt.Errorf("parse info revision %q: %w", root.Entry.Revision, err)
		}
		info.Revision = rev
	}
	if info.RelativeURL == "" && info.URL != "" {
		repoRoot := strings.TrimRight(strings.TrimSpace(root.Entry.Repository.Root), "/")
		if repoRoot != "" && strings.HasPrefix(info.URL, repoRoot) {
			suffix := strings.TrimPrefix(info.URL, repoRoot)
			if suffix == "" {
				suffix = "/"
			}
			info.RelativeURL = "^" + suffix
		}
	}
	return info, nil
}

// Info returns working-copy URL and base revision metadata for the configured CWD.
func (c *Client) Info(ctx context.Context) (WCInfo, error) {
	out, err := c.run(ctx, "info", "--xml", "--", ".")
	if err != nil {
		return WCInfo{}, err
	}
	return parseInfo(out)
}
