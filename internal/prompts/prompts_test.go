package prompts

import (
	"strings"
	"testing"

	"github.com/andrei/impromptu/internal/scanner"
)

func TestSummarizeProject_Markers(t *testing.T) {
	ctx := &scanner.ProjectContext{
		Root: "/tmp/example",
		Snippets: []scanner.FileSnippet{
			{Path: "README.md", Importance: 100, Content: "# Example\nA sample project."},
			{Path: "main.go", Importance: 80, Content: "package main\n"},
		},
	}

	sys, user := SummarizeProject(ctx)
	if sys != summarizeProjectSystem {
		t.Errorf("expected system prompt to be summarizeProjectSystem constant")
	}
	for _, marker := range []string{
		"Project root:",
		"Indexed",
		"README.md",
		"main.go",
		"Summarize",
	} {
		if !strings.Contains(user, marker) {
			t.Errorf("user prompt missing expected marker %q", marker)
		}
	}
	if strings.Contains(sys, "```") {
		t.Errorf("system prompt must not contain markdown fence")
	}
}

func TestOptimizePrompt_Markers(t *testing.T) {
	notes := "Project: a Go CLI using Bubble Tea."
	userPrompt := "make it better"

	sys, user := OptimizePrompt(notes, userPrompt)
	if sys != optimizePromptSystem {
		t.Errorf("expected system prompt to be optimizePromptSystem constant")
	}
	for _, marker := range []string{
		"Project summary",
		"Go CLI",
		"User prompt to improve:",
		"make it better",
		"Return only the improved prompt",
	} {
		if !strings.Contains(user, marker) {
			t.Errorf("user prompt missing expected marker %q", marker)
		}
	}
	for _, marker := range []string{
		"Role & Persona",
		"Project Context",
		"Objective",
		"Implementation Requirements",
		"Deliverables",
		"Constraints & Assumptions",
		"Success Criteria",
	} {
		if !strings.Contains(sys, marker) {
			t.Errorf("system prompt missing expected structure marker %q", marker)
		}
	}
	if strings.Contains(sys, "```") {
		t.Errorf("system prompt must not contain markdown fence")
	}
}

func TestOptimizePrompt_EmptyNotes(t *testing.T) {
	_, user := OptimizePrompt("", "hello")
	if !strings.Contains(user, "(No project notes available yet.)") {
		t.Errorf("expected placeholder for empty project notes")
	}
	if !strings.Contains(user, "hello") {
		t.Errorf("expected original user prompt in user content")
	}
}

func TestSummarizeProject_NilContext(t *testing.T) {
	_, user := SummarizeProject(nil)
	if !strings.Contains(user, "(No project files available to index.)") {
		t.Errorf("expected placeholder for nil context")
	}
}

func TestSummarizeProject_EmptySnippets(t *testing.T) {
	ctx := &scanner.ProjectContext{Root: "/tmp/empty"}
	_, user := SummarizeProject(ctx)
	if !strings.Contains(user, "(No project files available to index.)") {
		t.Errorf("expected placeholder for empty snippets")
	}
}
