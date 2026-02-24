package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// knownLanguages maps recognized programming language labels (lowercase).
var knownLanguages = map[string]bool{
	"python": true, "javascript": true, "typescript": true, "go": true,
	"java": true, "rust": true, "ruby": true, "c": true, "cpp": true,
	"c++": true, "c#": true, "csharp": true, "shell": true, "bash": true,
	"sh": true, "zsh": true, "sql": true, "html": true, "css": true,
	"php": true, "swift": true, "kotlin": true, "scala": true, "r": true,
	"perl": true, "lua": true, "haskell": true, "elixir": true, "dart": true,
	"yaml": true, "json": true, "xml": true, "toml": true, "ini": true,
	"markdown": true, "makefile": true, "dockerfile": true, "graphql": true,
	"proto": true, "protobuf": true, "zig": true, "nim": true, "ocaml": true,
	"clojure": true, "erlang": true, "assembly": true, "asm": true,
	"powershell": true, "vim": true, "plaintext": true, "text": true,
	"diff": true, "csv": true, "nginx": true, "apache": true, "jsx": true,
	"tsx": true, "scss": true, "sass": true, "less": true, "objective-c": true,
	"groovy": true, "cmake": true, "matlab": true, "latex": true, "tex": true,
}

// codeKeywords are line prefixes that indicate code.
var codeKeywords = []string{
	"function ", "const ", "let ", "var ", "import ", "export ",
	"class ", "return ", "if (", "if(", "for (", "for(", "while (",
	"while(", "switch (", "switch(", "try {", "catch (", "} else",
	"async ", "await ", "new ", "throw ", "yield ", "from ",
	"def ", "print(", "elif ", "except ", "finally:",
	"fmt.", "func ", "package ", "type ", "struct ",
	"pub ", "fn ", "impl ", "use ", "mod ", "crate ",
	"SELECT ", "INSERT ", "UPDATE ", "DELETE ", "CREATE ", "DROP ",
}

var (
	headingOpenRe      = regexp.MustCompile(`<h[1-6][^>]*>`)
	headingCloseRe     = regexp.MustCompile(`</h[1-6]>`)
	listWrapRe         = regexp.MustCompile(`</?[uo]l[^>]*>`)
	excessNewlineRe    = regexp.MustCompile(`\n{3,}`)
	sectionSeparatorRe = regexp.MustCompile(`^──.+──$`) // CC section headers like ── O(1) — 描述 ──
)

// formatTelegramHTML converts filtered CC output to Telegram-compatible HTML.
func formatTelegramHTML(text string) string {
	// Extract box-drawing tables before markdown processing
	text, tablePH := extractBoxTables(text)
	md := preprocessMarkdown(text)
	html := markdownToHTML(md)
	html = toTelegramHTML(html)
	// Restore formatted tables
	for ph, tableHTML := range tablePH {
		html = strings.ReplaceAll(html, ph, tableHTML)
	}
	return html
}

// preprocessMarkdown detects code blocks in filtered CC output and wraps them
// with fenced code block markers. Handles both language-labeled and unlabeled blocks.
func preprocessMarkdown(text string) string {
	lines := strings.Split(text, "\n")
	var result []string
	i := 0

	for i < len(lines) {
		trimmed := strings.TrimSpace(lines[i])

		// Case 1: Standalone language label followed by code
		if isLanguageLabel(trimmed) && i+1 < len(lines) {
			j := skipBlank(lines, i+1)
			if j < len(lines) && !isNaturalText(lines[j]) {
				result = append(result, "```"+strings.ToLower(trimmed))
				result, i = collectCodeLines(lines, j, result)
				result = append(result, "```")
				continue
			}
		}

		// Case 2: Unlabeled code block — non-CJK code-like lines after blank line
		if trimmed == "" && i+1 < len(lines) {
			nextIdx := skipBlank(lines, i+1)
			if nextIdx < len(lines) && isCodeLikeLine(lines[nextIdx]) && !isNaturalText(lines[nextIdx]) {
				// Peek ahead to confirm it's a real code block (>= 2 code-like lines)
				if countCodeLines(lines, nextIdx) >= 2 {
					// Look back: if previous lines were also code-like, pull them into the block
					fenceStart := len(result)
					for fenceStart > 0 {
						prev := strings.TrimSpace(result[fenceStart-1])
						if prev == "" {
							break
						}
						if !isCodeLikeLine(result[fenceStart-1]) || isNaturalText(result[fenceStart-1]) {
							break
						}
						fenceStart--
					}
					// Extract preceding code lines, replace them with the fence
					var priorCode []string
					if fenceStart < len(result) {
						priorCode = result[fenceStart:]
						result = result[:fenceStart]
					}
					result = append(result, "") // preserve blank line
					result = append(result, "```")
					result = append(result, priorCode...)
					// Add blank lines between prior code and the new code
					if len(priorCode) > 0 {
						result = append(result, "")
					}
					result, i = collectCodeLines(lines, nextIdx, result)
					result = append(result, "```")
					continue
				}
			}
		}

		// Case 3: Section separator (── ... ──) followed by code
		if sectionSeparatorRe.MatchString(trimmed) && i+1 < len(lines) {
			j := skipBlank(lines, i+1)
			if j < len(lines) && isCodeLikeLine(lines[j]) && !isNaturalText(lines[j]) {
				result = append(result, lines[i]) // keep the separator as text
				result = append(result, "```")
				result, i = collectCodeLines(lines, j, result)
				result = append(result, "```")
				continue
			}
		}

		result = append(result, lines[i])
		i++
	}

	return strings.Join(result, "\n")
}

// collectCodeLines collects code lines starting at idx until we hit natural text or end.
// Returns updated result slice and the next index to process.
func collectCodeLines(lines []string, idx int, result []string) ([]string, int) {
	for idx < len(lines) {
		lt := strings.TrimSpace(lines[idx])
		if lt == "" {
			// Blank line: peek ahead to see if code continues
			next := skipBlank(lines, idx+1)
			if next >= len(lines) || isNaturalText(lines[next]) || isLanguageLabel(strings.TrimSpace(lines[next])) {
				break
			}
			result = append(result, lines[idx])
			idx++
			continue
		}
		if isNaturalText(lines[idx]) || isLanguageLabel(lt) {
			break
		}
		result = append(result, lines[idx])
		idx++
	}
	return result, idx
}

// countCodeLines counts consecutive code-like lines from idx (including blank gaps within code).
func countCodeLines(lines []string, idx int) int {
	count := 0
	for idx < len(lines) {
		lt := strings.TrimSpace(lines[idx])
		if lt == "" {
			next := skipBlank(lines, idx+1)
			if next >= len(lines) || isNaturalText(lines[next]) || isLanguageLabel(strings.TrimSpace(lines[next])) {
				break
			}
			idx++
			continue
		}
		if isNaturalText(lines[idx]) || isLanguageLabel(lt) {
			break
		}
		if isCodeLikeLine(lines[idx]) {
			count++
		}
		idx++
	}
	return count
}

// markdownToHTML converts markdown text to HTML via Goldmark.
func markdownToHTML(md string) string {
	gm := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
	)
	var buf bytes.Buffer
	if err := gm.Convert([]byte(md), &buf); err != nil {
		return escapeHTML(md)
	}
	return buf.String()
}

// toTelegramHTML converts standard HTML to Telegram-compatible HTML.
func toTelegramHTML(html string) string {
	html = headingOpenRe.ReplaceAllString(html, "<b>")
	html = headingCloseRe.ReplaceAllString(html, "</b>")
	html = strings.ReplaceAll(html, "<strong>", "<b>")
	html = strings.ReplaceAll(html, "</strong>", "</b>")
	html = strings.ReplaceAll(html, "<em>", "<i>")
	html = strings.ReplaceAll(html, "</em>", "</i>")
	html = strings.ReplaceAll(html, "<p>", "")
	html = strings.ReplaceAll(html, "</p>", "\n")
	html = listWrapRe.ReplaceAllString(html, "")
	html = strings.ReplaceAll(html, "<li>", "- ")
	html = strings.ReplaceAll(html, "</li>", "")
	html = strings.ReplaceAll(html, "<hr>", "")
	html = strings.ReplaceAll(html, "<hr />", "")
	html = strings.ReplaceAll(html, "<br>", "\n")
	html = strings.ReplaceAll(html, "<br />", "\n")
	// Ensure spacing after code blocks
	html = strings.ReplaceAll(html, "</pre>\n", "</pre>\n\n")
	html = strings.ReplaceAll(html, "</pre><", "</pre>\n\n<")
	html = excessNewlineRe.ReplaceAllString(html, "\n\n")
	return strings.TrimSpace(html)
}

// splitTelegramMessages splits text into chunks that fit within Telegram's message limit.
// Splits on paragraph boundaries (double newline) to avoid breaking content.
func splitTelegramMessages(text string) []string {
	if len(text) <= maxTGMessageLength {
		return []string{text}
	}

	paragraphs := strings.Split(text, "\n\n")
	var chunks []string
	var current strings.Builder

	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}

		// If single paragraph exceeds limit, split by lines
		if len(para) > maxTGMessageLength-100 {
			if current.Len() > 0 {
				chunks = append(chunks, strings.TrimSpace(current.String()))
				current.Reset()
			}
			chunks = append(chunks, splitLongBlock(para)...)
			continue
		}

		// Check if adding this paragraph would exceed the limit
		needed := len(para)
		if current.Len() > 0 {
			needed += 2 // for "\n\n" separator
		}
		if current.Len()+needed > maxTGMessageLength-100 {
			chunks = append(chunks, strings.TrimSpace(current.String()))
			current.Reset()
		}

		if current.Len() > 0 {
			current.WriteString("\n\n")
		}
		current.WriteString(para)
	}

	if current.Len() > 0 {
		chunks = append(chunks, strings.TrimSpace(current.String()))
	}

	return chunks
}

// splitLongBlock splits a single long block (e.g., a code block) by lines.
func splitLongBlock(text string) []string {
	lines := strings.Split(text, "\n")
	var chunks []string
	var current strings.Builder

	// Track if we're inside a <pre> block to properly close/reopen tags
	inPre := false

	for _, line := range lines {
		if strings.Contains(line, "<pre>") {
			inPre = true
		}
		if strings.Contains(line, "</pre>") {
			inPre = false
		}

		needed := len(line) + 1
		if current.Len()+needed > maxTGMessageLength-200 {
			// Close open pre tag before splitting
			if inPre {
				current.WriteString("\n</code></pre>")
			}
			chunks = append(chunks, strings.TrimSpace(current.String()))
			current.Reset()
			// Reopen pre tag in new chunk
			if inPre {
				current.WriteString("<pre><code>")
			}
		}

		if current.Len() > 0 {
			current.WriteString("\n")
		}
		current.WriteString(line)
	}

	if current.Len() > 0 {
		chunks = append(chunks, strings.TrimSpace(current.String()))
	}

	return chunks
}

// boxDrawingPrefixes are characters that start box-drawing table lines.
var boxDrawingPrefixes = []string{
	"┌", "│", "├", "└", // single-line
	"╔", "║", "╠", "╚", // double-line
	"┏", "┃", "┣", "┗", // heavy-line
}

// isBoxDrawingLine checks if a trimmed line starts with a box-drawing character.
func isBoxDrawingLine(s string) bool {
	trimmed := strings.TrimSpace(s)
	for _, prefix := range boxDrawingPrefixes {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

// isLanguageLabel checks if a trimmed line is exactly a known language name.
func isLanguageLabel(s string) bool {
	return knownLanguages[strings.ToLower(s)]
}

// codeLineAssignRe matches simple assignment lines (e.g., "x = 1", "lo, hi = 0, n-1").
var codeLineAssignRe = regexp.MustCompile(`^\w[\w,\s]*=\s`)

// codeLineFuncCallRe matches function call lines (e.g., "measure(...)", "print(...)").
var codeLineFuncCallRe = regexp.MustCompile(`^\w+\(`)

// isCodeLikeLine checks if a line looks like source code.
func isCodeLikeLine(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return false
	}
	// Comment patterns (may contain CJK in comments — still code)
	if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") ||
		strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "*/") ||
		strings.HasPrefix(trimmed, "#") {
		return true
	}
	if containsCJK(trimmed) {
		return false
	}
	// Code keywords
	for _, kw := range codeKeywords {
		if strings.HasPrefix(trimmed, kw) {
			return true
		}
	}
	// Lines ending with code-typical suffixes
	if strings.HasSuffix(trimmed, "{") || strings.HasSuffix(trimmed, ";") ||
		strings.HasSuffix(trimmed, "}") || strings.HasSuffix(trimmed, "};") ||
		strings.HasSuffix(trimmed, "){") || strings.HasSuffix(trimmed, ") {") ||
		strings.HasSuffix(trimmed, ")") || strings.HasSuffix(trimmed, "):") ||
		strings.HasSuffix(trimmed, "],") || strings.HasSuffix(trimmed, "),") {
		return true
	}
	// Assignment pattern (x = ..., lo, hi = ...)
	if codeLineAssignRe.MatchString(trimmed) {
		return true
	}
	// Function call pattern (func(...))
	if codeLineFuncCallRe.MatchString(trimmed) {
		return true
	}
	// Indented non-CJK lines (continuation of code)
	if len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		return true
	}
	return false
}

// isNaturalText checks if a line is natural language text (not code).
// Code comment lines (// or /* or #) are NOT considered natural text even if they contain CJK.
func isNaturalText(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return false
	}
	// Code comments with CJK are still code, not natural text
	if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") ||
		strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "*/") ||
		strings.HasPrefix(trimmed, "#") {
		return false
	}
	// Section separators are not natural text
	if sectionSeparatorRe.MatchString(trimmed) {
		return false
	}
	if containsCJK(trimmed) {
		// Lines with CJK in inline comments are still code
		// e.g., "target = n - 1  # 最後一個元素"
		if codeLineAssignRe.MatchString(trimmed) || codeLineFuncCallRe.MatchString(trimmed) {
			return false
		}
		for _, kw := range codeKeywords {
			if strings.HasPrefix(trimmed, kw) {
				return false
			}
		}
		return true
	}
	// Markdown list items
	if strings.HasPrefix(trimmed, "- ") {
		return true
	}
	return false
}

// containsCJK checks if a string contains CJK unified ideographs.
func containsCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// skipBlank returns the index of the next non-blank line starting from idx.
func skipBlank(lines []string, idx int) int {
	for idx < len(lines) {
		if strings.TrimSpace(lines[idx]) != "" {
			return idx
		}
		idx++
	}
	return idx
}

// extractBoxTables finds box-drawing tables, replaces them with placeholders,
// and returns the formatted HTML for each table.
func extractBoxTables(text string) (string, map[string]string) {
	lines := strings.Split(text, "\n")
	placeholders := make(map[string]string)
	var result []string
	i := 0
	tableNum := 0

	for i < len(lines) {
		if isBoxDrawingLine(lines[i]) {
			var tableLines []string
			for i < len(lines) && isBoxDrawingLine(lines[i]) {
				tableLines = append(tableLines, lines[i])
				i++
			}
			tableHTML := convertBoxTableToHTML(tableLines)
			if tableHTML != "" {
				ph := fmt.Sprintf("TBLPH%d", tableNum)
				tableNum++
				placeholders[ph] = tableHTML
				result = append(result, ph)
			} else {
				// Couldn't parse, keep original lines
				result = append(result, tableLines...)
			}
			continue
		}
		result = append(result, lines[i])
		i++
	}

	return strings.Join(result, "\n"), placeholders
}

// convertBoxTableToHTML parses a box-drawing table and formats it as
// aligned <code> rows for Telegram display.
func convertBoxTableToHTML(lines []string) string {
	var dataRows [][]string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if isTableBorderRow(trimmed) {
			continue
		}
		cells := splitTableCells(trimmed)
		if len(cells) > 0 {
			dataRows = append(dataRows, cells)
		}
	}

	if len(dataRows) < 2 { // need header + at least 1 data row
		return ""
	}

	headers := dataRows[0]
	rows := dataRows[1:]
	numCols := len(headers)

	// Calculate column display widths
	colWidths := make([]int, numCols)
	for i, h := range headers {
		if w := stringDisplayWidth(h); w > colWidths[i] {
			colWidths[i] = w
		}
	}
	for _, row := range rows {
		for i := 0; i < numCols && i < len(row); i++ {
			if w := stringDisplayWidth(row[i]); w > colWidths[i] {
				colWidths[i] = w
			}
		}
	}

	var sb strings.Builder

	// Header row (bold)
	sb.WriteString("<code><b>")
	for i, h := range headers {
		if i > 0 {
			sb.WriteString("  ")
		}
		sb.WriteString(escapeHTML(h))
		pad := colWidths[i] - stringDisplayWidth(h)
		for j := 0; j < pad; j++ {
			sb.WriteString(" ")
		}
	}
	sb.WriteString("</b></code>")

	// Data rows
	for _, row := range rows {
		sb.WriteString("\n<code>")
		for i := 0; i < numCols; i++ {
			if i > 0 {
				sb.WriteString("  ")
			}
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			sb.WriteString(escapeHTML(cell))
			pad := colWidths[i] - stringDisplayWidth(cell)
			for j := 0; j < pad; j++ {
				sb.WriteString(" ")
			}
		}
		sb.WriteString("</code>")
	}

	return sb.String()
}

// isTableBorderRow checks if a line contains only box-drawing border characters and spaces.
func isTableBorderRow(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch r {
		case '┌', '┐', '└', '┘', '├', '┤', '┬', '┴', '┼', '─',
			'╔', '╗', '╚', '╝', '╠', '╣', '╦', '╩', '╬', '═',
			'┏', '┓', '┗', '┛', '┣', '┫', '┳', '┻', '╋', '━',
			' ':
			continue
		default:
			return false
		}
	}
	return true
}

// splitTableCells splits a box-drawing table data row by its cell delimiter.
func splitTableCells(s string) []string {
	delim := "│"
	if strings.Contains(s, "║") {
		delim = "║"
	} else if strings.Contains(s, "┃") {
		delim = "┃"
	}

	parts := strings.Split(s, delim)
	var cells []string
	for _, p := range parts {
		cell := strings.TrimSpace(p)
		if cell != "" {
			cells = append(cells, cell)
		}
	}
	return cells
}

// stringDisplayWidth calculates the display width of a string,
// accounting for CJK characters being double-width in monospace fonts.
func stringDisplayWidth(s string) int {
	w := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			w += 2
		} else {
			w++
		}
	}
	return w
}

// escapeHTML escapes HTML special characters.
func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
