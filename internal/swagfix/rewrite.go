package swagfix

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func rewriteFile(path string, enums []enumDef) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(raw)
	var next string
	if strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml") {
		next, err = rewriteYAML(text, enums)
	} else {
		next, err = rewriteJSON(text, enums)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if next == text {
		return nil
	}
	return os.WriteFile(path, []byte(next), 0o644)
}

func rewriteYAML(text string, enums []enumDef) (string, error) {
	lines := strings.Split(text, "\n")
	for _, item := range enums {
		key := "  " + item.schema + ":"
		inDefinitions := false
		for i := 0; i < len(lines); i++ {
			if lines[i] == "definitions:" {
				inDefinitions = true
				continue
			}
			if inDefinitions && lines[i] != "" && !strings.HasPrefix(lines[i], " ") {
				inDefinitions = false
			}
			if !inDefinitions || lines[i] != key {
				continue
			}
			end := i + 1
			for end < len(lines) {
				line := lines[end]
				if strings.TrimSpace(line) != "" && leadingSpaces(line) <= 2 {
					break
				}
				end++
			}
			if end == len(lines) && end > i+1 && lines[end-1] == "" {
				end--
			}
			block := strings.Split(strings.TrimRight(renderYAML(item), "\n"), "\n")
			next := make([]string, 0, len(lines)-(end-i)+len(block))
			next = append(next, lines[:i]...)
			next = append(next, block...)
			next = append(next, lines[end:]...)
			lines = next
			break
		}
	}
	return strings.Join(lines, "\n"), nil
}

func renderYAML(item enumDef) string {
	var b strings.Builder
	b.WriteString("  ")
	b.WriteString(item.schema)
	b.WriteString(":\n")
	b.WriteString("    type: string\n")
	b.WriteString("    enum:\n")
	for _, value := range item.values {
		b.WriteString("    - ")
		b.WriteString(value.value)
		b.WriteByte('\n')
	}
	if !hasComment(item.values) {
		return b.String()
	}
	b.WriteString("    x-enum-comments:\n")
	for _, value := range item.values {
		if value.comment == "" {
			continue
		}
		b.WriteString("      ")
		b.WriteString(value.name)
		b.WriteString(": ")
		b.WriteString(strconv.Quote(value.comment))
		b.WriteByte('\n')
	}
	b.WriteString("    x-enum-descriptions:\n")
	for _, value := range item.values {
		b.WriteString("    - ")
		b.WriteString(strconv.Quote(value.comment))
		b.WriteByte('\n')
	}
	b.WriteString("    x-enum-varnames:\n")
	for _, value := range item.values {
		b.WriteString("    - ")
		b.WriteString(value.name)
		b.WriteByte('\n')
	}
	return b.String()
}

func rewriteJSON(text string, enums []enumDef) (string, error) {
	for _, item := range enums {
		marker := strconv.Quote(item.schema) + ":"
		key := strings.Index(text, marker)
		if key < 0 {
			continue
		}
		objectStart := strings.Index(text[key+len(marker):], "{")
		if objectStart < 0 {
			return "", fmt.Errorf("definition %s not found", item.schema)
		}
		objectStart += key + len(marker)
		objectEnd, err := matchingBracket(text, objectStart, '{', '}')
		if err != nil {
			return "", err
		}
		lineStart := strings.LastIndex(text[:key], "\n") + 1
		indent := text[lineStart:key]
		text = text[:objectStart] + renderJSON(indent, item) + text[objectEnd+1:]
	}
	return text, nil
}

func renderJSON(indent string, item enumDef) string {
	in := indent + "    "
	in2 := in + "    "
	var b strings.Builder
	b.WriteString("{\n")
	b.WriteString(in)
	b.WriteString(`"type": "string",` + "\n")
	b.WriteString(in)
	b.WriteString(`"enum": [` + "\n")
	for i, value := range item.values {
		b.WriteString(in2)
		b.WriteString(strconv.Quote(value.value))
		if i < len(item.values)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	if hasComment(item.values) {
		b.WriteString(in)
		b.WriteString("],\n")
		writeJSONComments(&b, in, in2, item.values)
		b.WriteString(in)
		b.WriteString(`"x-enum-descriptions": [` + "\n")
		for i, value := range item.values {
			b.WriteString(in2)
			b.WriteString(strconv.Quote(value.comment))
			if i < len(item.values)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(in)
		b.WriteString("],\n")
		b.WriteString(in)
		b.WriteString(`"x-enum-varnames": [` + "\n")
		for i, value := range item.values {
			b.WriteString(in2)
			b.WriteString(strconv.Quote(value.name))
			if i < len(item.values)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(in)
		b.WriteString("]\n")
	} else {
		b.WriteString(in)
		b.WriteString("]\n")
	}
	b.WriteString(indent)
	b.WriteString("}")
	return b.String()
}

func writeJSONComments(b *strings.Builder, in, in2 string, values []enumValue) {
	comments := commented(values)
	b.WriteString(in)
	b.WriteString(`"x-enum-comments": {` + "\n")
	for i, value := range comments {
		b.WriteString(in2)
		b.WriteString(strconv.Quote(value.name))
		b.WriteString(": ")
		b.WriteString(strconv.Quote(value.comment))
		if i < len(comments)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(in)
	b.WriteString("},\n")
}

func hasComment(values []enumValue) bool {
	for _, value := range values {
		if value.comment != "" {
			return true
		}
	}
	return false
}

func commented(values []enumValue) []enumValue {
	var out []enumValue
	for _, value := range values {
		if value.comment != "" {
			out = append(out, value)
		}
	}
	return out
}

func leadingSpaces(line string) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

func matchingBracket(text string, start int, open byte, close byte) (int, error) {
	if start >= len(text) || text[start] != open {
		return 0, fmt.Errorf("expected %q at offset %d", open, start)
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(text); i++ {
		ch := text[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch ch {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i, nil
			}
		}
	}
	return 0, fmt.Errorf("unclosed %q at offset %d", open, start)
}
