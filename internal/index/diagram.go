package index

import "strings"

const MaxDiagramBytes = 32 << 10

func DiagramType(kind string) bool {
	switch kind {
	case "flowchart", "sequence", "class", "state", "er", "c4-context", "c4-container", "c4-component", "c4-dynamic", "c4-deployment":
		return true
	}
	return false
}

// MermaidSource accepts both portable fenced Markdown and externally edited raw
// source. Never discard an unrecognized body while opening an existing draft.
func MermaidSource(body string) string {
	first, rest, ok := strings.Cut(body, "\n")
	if !ok {
		return body
	}
	for _, c := range []string{"`", "~"} {
		fence := strings.TrimRight(strings.TrimSuffix(first, "mermaid"), " \t")
		if len(fence) >= 3 && strings.Trim(fence, c) == "" && strings.HasSuffix(first, "mermaid") {
			if content, found := strings.CutSuffix(strings.TrimSuffix(rest, "\n"), "\n"+fence); found {
				return content
			}
		}
	}
	return body
}

// Choose a fence longer than any run in the source so even unfinished code and
// embedded fence text round-trip without changing the saved diagram.
func MermaidMarkdown(source string) string {
	longest, run := 2, 0
	for _, c := range source {
		if c == '~' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("~", longest+1)
	return fence + "mermaid\n" + source + "\n" + fence + "\n"
}
