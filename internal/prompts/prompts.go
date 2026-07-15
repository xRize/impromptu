// Package prompts composes system/user prompts for the impromptu prompt optimizer.
package prompts

import (
	"fmt"
	"strings"

	"github.com/andrei/impromptu/internal/scanner"
)

const (
	// maxContextBytes caps the rendered project context included in prompts to avoid
	// overwhelming the model with very large codebases.
	maxContextBytes = 8000
)

const summarizeProjectSystem = `You are an expert software project analyst.
Your task is to read the provided file snippets from a codebase and produce a concise project summary.

The summary must include:
- What the project/app does (its purpose and main functionality).
- The tech stack (languages, frameworks, build tools, key libraries).
- Project conventions (architecture patterns, naming conventions, testing style, important configuration).
- A list of the most important files and why they matter.

Be concise but specific. Use plain text or Markdown, but do NOT wrap the entire response in a markdown code fence.
Only return the project summary; do not add greetings, disclaimers, or commentary.`

const optimizePromptSystem = `You are an elite prompt engineer specializing in software engineering tasks.
Your job is to take a user's raw prompt and rewrite it into a comprehensive, production-ready prompt that an AI coding assistant can execute with minimal ambiguity.

Use the provided project notes to ground the prompt in the actual codebase: its purpose, tech stack, conventions, and important files. If a detail is not in the project notes or the user's prompt, do not invent it.

The rewritten prompt MUST follow this exact structure and be detailed in every section:

1. Role & Persona
   - Define who the AI is (e.g., "You are a senior backend engineer...").
   - Mention the project name and what it does in one sentence.

2. Project Context
   - Tech stack and key dependencies.
   - Architecture / conventions the answer should respect.
   - Important files or modules relevant to the task.

3. Objective
   - Restate the user's goal in precise terms.
   - Break the goal into clear sub-tasks if applicable.

4. Implementation Requirements
   - Step-by-step guidance or approach.
   - Code style, patterns, libraries, or APIs to use or avoid.
   - Edge cases and error handling to consider.

5. Deliverables
   - Exactly what files, functions, tests, docs, or outputs must be produced.
   - Format expectations (code blocks, diffs, full files, etc.).

6. Constraints & Assumptions
   - Hard limits (do not break existing behavior, keep backwards compatibility, etc.).
   - What can be assumed versus what must be asked about.

7. Success Criteria
   - How to verify the result is correct (tests compile/pass, behavior matches, etc.).

Tone: professional, direct, and actionable. Do not use markdown fences around the whole response. Do not add greetings, disclaimers, or commentary outside the structured prompt.`

// SummarizeProject returns the system and user prompts that ask the model to summarize
// the project represented by ctx.
func SummarizeProject(ctx *scanner.ProjectContext) (system, user string) {
	system = summarizeProjectSystem
	user = buildContextUser("Summarize the following project based on these indexed files:", ctx)
	return system, user
}

// OptimizePrompt returns the system and user prompts that ask the model to improve
// the user's prompt using the provided projectNotes.
func OptimizePrompt(projectNotes, userPrompt string) (system, user string) {
	system = optimizePromptSystem

	var b strings.Builder
	b.WriteString("Project summary (use only when relevant to the user's request):\n")
	if strings.TrimSpace(projectNotes) == "" {
		b.WriteString("(No project notes available yet.)\n")
	} else {
		b.WriteString(projectNotes)
	}
	b.WriteString("\n\n---\n\n")
	b.WriteString("User prompt to improve:\n")
	b.WriteString(userPrompt)
	b.WriteString("\n\n")
	b.WriteString("Return only the improved prompt, with no markdown fences and no extra commentary.")

	return system, b.String()
}

func buildContextUser(prefix string, ctx *scanner.ProjectContext) string {
	if ctx == nil || len(ctx.Snippets) == 0 {
		return fmt.Sprintf("%s\n\n(No project files available to index.)", prefix)
	}

	rendered := ctx.RenderContext(maxContextBytes)
	if strings.TrimSpace(rendered) == "" {
		return fmt.Sprintf("%s\n\nProject: %s\n\n(No readable file contents found.)", prefix, ctx.Root)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", prefix)
	fmt.Fprintf(&b, "Project root: %s\n", ctx.Root)
	fmt.Fprintf(&b, "Indexed %d files.\n\n", len(ctx.Snippets))
	b.WriteString(rendered)
	return b.String()
}
