package index

import (
	"strings"
	"testing"
)

func TestDiagramMarkdownRoundTrip(t *testing.T) {
	for _, source := range []string{"", "flowchart LR\n A --> B", "flowchart LR\n A[~~~] --> B\n", "~~~mermaid\nunfinished", "%% Unicode: á\nflowchart LR\n A --> B", "\n"} {
		got := MermaidSource(MermaidMarkdown(source))
		if got != source {
			t.Fatalf("round trip %q => %q", source, got)
		}
	}
	raw := "Some external content\nnot a fence"
	if MermaidSource(raw) != raw {
		t.Fatal("external source discarded")
	}
	for _, body := range []string{"```mermaid\nflowchart LR\n```\n", "~~~mermaid\nflowchart LR\n~~~\n"} {
		doc, err := Parse("diagram.md", []byte("---\ntitle: Test\ndiagram: flowchart\n---\n"+body))
		if err != nil || doc.Diagram != "flowchart" || MermaidSource(doc.Body) != "flowchart LR" {
			t.Fatal(doc, err)
		}
	}
	doc, err := Parse("ordinary.md", []byte("---\ndiagram: custom-existing-metadata\n---\n# Original note"))
	if err != nil || doc.Diagram != "" || !strings.Contains(doc.Body, "Original") {
		t.Fatal("legacy metadata", doc, err)
	}
}

func TestLegacyDiagramMetadata(t *testing.T) {
	for _, value := range []string{"[a,b]", "{custom: diagram}", "null"} {
		doc, err := Parse("legacy.md", []byte("---\ndiagram: "+value+"\n---\n# Kept"))
		if err != nil || doc.Diagram != "" {
			t.Fatal(doc, err)
		}
	}
}
