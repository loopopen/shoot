package xwag

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type specVersion uint8

const (
	specUnknown specVersion = iota
	specSwagger2
	specOpenAPI3
)

func rewriteFile(path string, enums []enumDef) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(raw)
	var next string
	if strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml") {
		version, detectErr := detectYAMLSpecVersion(text)
		if detectErr != nil {
			return fmt.Errorf("%s: %w", path, detectErr)
		}
		next, err = rewriteYAML(text, enums, version)
	} else {
		version, detectErr := detectJSONSpecVersion(text)
		if detectErr != nil {
			return fmt.Errorf("%s: %w", path, detectErr)
		}
		next, err = rewriteJSON(text, enums, version)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if next == text {
		return nil
	}
	return os.WriteFile(path, []byte(next), 0o644)
}

func detectYAMLSpecVersion(text string) (specVersion, error) {
	var swaggerValue, openAPIValue string
	for _, line := range strings.Split(text, "\n") {
		if leadingSpaces(line) != 0 {
			continue
		}
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "swagger:"):
			swaggerValue = yamlScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "swagger:")))
		case strings.HasPrefix(trimmed, "openapi:"):
			openAPIValue = yamlScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "openapi:")))
		}
	}
	return classifySpecVersion(swaggerValue, openAPIValue)
}

func detectJSONSpecVersion(text string) (specVersion, error) {
	rootStart, rootEnd, err := jsonDocumentObject(text)
	if err != nil {
		return specUnknown, err
	}
	swaggerValue, swaggerFound, err := directJSONString(text, rootStart, rootEnd, "swagger")
	if err != nil {
		return specUnknown, err
	}
	openAPIValue, openAPIFound, err := directJSONString(text, rootStart, rootEnd, "openapi")
	if err != nil {
		return specUnknown, err
	}
	if !swaggerFound {
		swaggerValue = ""
	}
	if !openAPIFound {
		openAPIValue = ""
	}
	return classifySpecVersion(swaggerValue, openAPIValue)
}

func jsonDocumentObject(text string) (int, int, error) {
	start := skipJSONSpace(text, 0)
	if start < len(text) && text[start] == '{' {
		end, err := matchingBracket(text, start, '{', '}')
		return start, end, err
	}
	for offset := 0; offset < len(text); {
		backtick := strings.IndexByte(text[offset:], '`')
		if backtick < 0 {
			break
		}
		backtick += offset
		start = skipJSONSpace(text, backtick+1)
		if start < len(text) && text[start] == '{' {
			end, err := matchingBracket(text, start, '{', '}')
			return start, end, err
		}
		offset = backtick + 1
	}
	return 0, 0, fmt.Errorf("missing JSON document object")
}

func classifySpecVersion(swaggerValue, openAPIValue string) (specVersion, error) {
	if swaggerValue != "" && openAPIValue != "" {
		return specUnknown, fmt.Errorf("document contains both swagger and openapi version fields")
	}
	if swaggerValue != "" {
		if !strings.HasPrefix(swaggerValue, "2.") {
			return specUnknown, fmt.Errorf("unsupported Swagger version %q", swaggerValue)
		}
		return specSwagger2, nil
	}
	if openAPIValue != "" {
		if !strings.HasPrefix(openAPIValue, "3.") {
			return specUnknown, fmt.Errorf("unsupported OpenAPI version %q", openAPIValue)
		}
		return specOpenAPI3, nil
	}
	return specUnknown, fmt.Errorf("missing swagger or openapi version field")
}

func yamlScalar(value string) string {
	value = strings.TrimSpace(strings.SplitN(value, " #", 2)[0])
	return strings.Trim(value, "'\"")
}

func rewriteYAML(text string, enums []enumDef, version specVersion) (string, error) {
	lines := strings.Split(text, "\n")
	for _, item := range enums {
		schemaIndent := -1
		inComponents := false
		for i := 0; i < len(lines); i++ {
			line := lines[i]
			trimmed := strings.TrimSpace(line)
			indent := leadingSpaces(line)
			if indent == 0 && trimmed != "" {
				inComponents = version == specOpenAPI3 && trimmed == "components:"
				if version == specSwagger2 && trimmed == "definitions:" {
					schemaIndent = 2
				} else {
					schemaIndent = -1
				}
				continue
			}
			if version == specOpenAPI3 && inComponents && indent == 2 && trimmed != "" {
				if trimmed == "schemas:" {
					schemaIndent = 4
				} else {
					schemaIndent = -1
				}
				continue
			}
			if schemaIndent < 0 || indent != schemaIndent || trimmed != item.schema+":" {
				continue
			}
			end := i + 1
			for end < len(lines) {
				next := lines[end]
				if strings.TrimSpace(next) != "" && leadingSpaces(next) <= schemaIndent {
					break
				}
				end++
			}
			if end == len(lines) && end > i+1 && lines[end-1] == "" {
				end--
			}
			block := strings.Split(strings.TrimRight(renderYAML(item, schemaIndent), "\n"), "\n")
			next := make([]string, 0, len(lines)-(end-i)+len(block))
			next = append(next, lines[:i]...)
			next = append(next, block...)
			next = append(next, lines[end:]...)
			lines = next
			break
		}
		for _, binding := range item.bindings {
			if version == specSwagger2 {
				if binding.in == "body" {
					lines = rewriteYAMLParameterSchema(lines, binding, item)
				} else {
					lines = rewriteYAMLSwagger2Parameter(lines, binding, item)
				}
			} else {
				switch binding.in {
				case "body", "formdata":
					lines = rewriteYAMLOpenAPI3RequestBody(lines, binding, item)
				default:
					lines = rewriteYAMLParameterSchema(lines, binding, item)
				}
			}
		}
	}
	return strings.Join(lines, "\n"), nil
}

func rewriteYAMLParameterSchema(lines []string, binding paramBinding, item enumDef) []string {
	start, end := yamlParameterRange(lines, binding)
	if start < 0 {
		return lines
	}
	for schema := start; schema < end; schema++ {
		if leadingSpaces(lines[schema]) != 8 || strings.TrimSpace(lines[schema]) != "schema:" {
			continue
		}
		schemaEnd := schema + 1
		for schemaEnd < end {
			trimmed := strings.TrimSpace(lines[schemaEnd])
			if trimmed != "" && leadingSpaces(lines[schemaEnd]) <= 8 {
				break
			}
			schemaEnd++
		}
		block := []string{lines[schema]}
		block = append(block, strings.Split(strings.TrimRight(renderYAMLFields(item, 10), "\n"), "\n")...)
		next := make([]string, 0, len(lines)-(schemaEnd-schema)+len(block))
		next = append(next, lines[:schema]...)
		next = append(next, block...)
		next = append(next, lines[schemaEnd:]...)
		return next
	}
	return lines
}

func rewriteYAMLOpenAPI3RequestBody(lines []string, binding paramBinding, item enumDef) []string {
	methodStart, methodEnd := yamlOperationRange(lines, binding)
	if methodStart < 0 {
		return lines
	}
	requestBodyStart, requestBodyEnd := yamlSectionRange(lines, methodStart+1, methodEnd, 6, "requestBody:")
	if requestBodyStart < 0 {
		return lines
	}
	if binding.in == "body" {
		for i := requestBodyEnd - 1; i > requestBodyStart; i-- {
			if leadingSpaces(lines[i]) != 12 || strings.TrimSpace(lines[i]) != "schema:" {
				continue
			}
			schemaEnd := yamlBlockEnd(lines, i, requestBodyEnd, 12)
			block := []string{lines[i]}
			block = append(block, strings.Split(strings.TrimRight(renderYAMLFields(item, 14), "\n"), "\n")...)
			lines = replaceYAMLLines(lines, i, schemaEnd, block)
			requestBodyEnd += len(block) - (schemaEnd - i)
		}
		return lines
	}

	propertyKey := binding.name + ":"
	for i := requestBodyEnd - 1; i > requestBodyStart; i-- {
		if leadingSpaces(lines[i]) != 16 || strings.TrimSpace(lines[i]) != propertyKey {
			continue
		}
		propertyEnd := yamlBlockEnd(lines, i, requestBodyEnd, 16)
		block := []string{lines[i]}
		for j := i + 1; j < propertyEnd; j++ {
			if leadingSpaces(lines[j]) == 18 && strings.HasPrefix(strings.TrimSpace(lines[j]), "description:") {
				block = append(block, lines[j])
			}
		}
		block = append(block, strings.Split(strings.TrimRight(renderYAMLFields(item, 18), "\n"), "\n")...)
		lines = replaceYAMLLines(lines, i, propertyEnd, block)
		requestBodyEnd += len(block) - (propertyEnd - i)
	}
	return lines
}

func yamlBlockEnd(lines []string, start, limit, indent int) int {
	end := start + 1
	for end < limit {
		if strings.TrimSpace(lines[end]) != "" && leadingSpaces(lines[end]) <= indent {
			break
		}
		end++
	}
	return end
}

func replaceYAMLLines(lines []string, start, end int, block []string) []string {
	next := make([]string, 0, len(lines)-(end-start)+len(block))
	next = append(next, lines[:start]...)
	next = append(next, block...)
	next = append(next, lines[end:]...)
	return next
}

func rewriteYAMLSwagger2Parameter(lines []string, binding paramBinding, item enumDef) []string {
	start, end := yamlParameterRange(lines, binding)
	if start < 0 {
		return lines
	}
	block := make([]string, 0, end-start+len(item.values))
	block = append(block, lines[start])
	block = append(block, strings.Split(strings.TrimRight(renderYAMLFields(item, 8), "\n"), "\n")...)
	for i := start + 1; i < end; {
		if leadingSpaces(lines[i]) == 8 && swaggerEnumYAMLField(strings.TrimSpace(lines[i])) {
			i = skipYAMLField(lines, i, end)
			continue
		}
		block = append(block, lines[i])
		i++
	}
	next := make([]string, 0, len(lines)-(end-start)+len(block))
	next = append(next, lines[:start]...)
	next = append(next, block...)
	next = append(next, lines[end:]...)
	return next
}

func swaggerEnumYAMLField(trimmed string) bool {
	key := strings.TrimSpace(strings.SplitN(trimmed, ":", 2)[0])
	switch key {
	case "type", "format", "enum", "x-enum-comments", "x-enum-descriptions", "x-enum-varnames":
		return true
	default:
		return false
	}
}

func skipYAMLField(lines []string, start, end int) int {
	key := strings.TrimSpace(strings.SplitN(strings.TrimSpace(lines[start]), ":", 2)[0])
	if key == "type" || key == "format" {
		return start + 1
	}
	for i := start + 1; i < end; i++ {
		trimmed := strings.TrimSpace(lines[i])
		indent := leadingSpaces(lines[i])
		if trimmed == "" {
			continue
		}
		if indent < 8 || (indent == 8 && !strings.HasPrefix(trimmed, "- ")) {
			return i
		}
	}
	return end
}

func yamlParameterRange(lines []string, binding paramBinding) (int, int) {
	methodStart, methodEnd := yamlOperationRange(lines, binding)
	if methodStart < 0 {
		return -1, -1
	}
	parametersStart := -1
	for i := methodStart + 1; i < methodEnd; i++ {
		if leadingSpaces(lines[i]) == 6 && strings.TrimSpace(lines[i]) == "parameters:" {
			parametersStart = i
			break
		}
	}
	if parametersStart < 0 {
		return -1, -1
	}
	parametersEnd := methodEnd

	for start := parametersStart + 1; start < parametersEnd; {
		if leadingSpaces(lines[start]) != 6 || !strings.HasPrefix(strings.TrimSpace(lines[start]), "-") {
			start++
			continue
		}
		end := start + 1
		for end < parametersEnd {
			trimmed := strings.TrimSpace(lines[end])
			if trimmed != "" && leadingSpaces(lines[end]) <= 6 {
				break
			}
			end++
		}
		if yamlParameterMatches(lines[start:end], binding) {
			return start, end
		}
		start = end
	}
	return -1, -1
}

func yamlOperationRange(lines []string, binding paramBinding) (int, int) {
	pathStart, pathEnd := yamlSection(lines, 0, "paths:")
	if pathStart < 0 {
		return -1, -1
	}
	operationPathStart, operationPathEnd := yamlSectionRange(lines, pathStart+1, pathEnd, 2, binding.path+":")
	if operationPathStart < 0 {
		return -1, -1
	}
	methodStart, methodEnd := yamlSectionRange(lines, operationPathStart+1, operationPathEnd, 4, binding.method+":")
	if methodStart < 0 {
		return -1, -1
	}
	return methodStart, methodEnd
}

func yamlSection(lines []string, indent int, key string) (int, int) {
	return yamlSectionRange(lines, 0, len(lines), indent, key)
}

func yamlSectionRange(lines []string, from, to, indent int, key string) (int, int) {
	for i := from; i < to; i++ {
		if leadingSpaces(lines[i]) != indent || strings.TrimSpace(lines[i]) != key {
			continue
		}
		end := i + 1
		for end < to {
			trimmed := strings.TrimSpace(lines[end])
			if trimmed != "" && leadingSpaces(lines[end]) <= indent {
				break
			}
			end++
		}
		return i, end
	}
	return -1, -1
}

func yamlParameterMatches(lines []string, binding paramBinding) bool {
	var name, location string
	for _, line := range lines {
		indent := leadingSpaces(line)
		if indent != 8 && indent != 6 {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if indent == 6 {
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		}
		switch {
		case strings.HasPrefix(trimmed, "name:"):
			name = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "name:")), "'\"")
		case strings.HasPrefix(trimmed, "in:"):
			location = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "in:")), "'\"")
		}
	}
	return name == binding.name && strings.EqualFold(location, binding.in)
}

func renderYAML(item enumDef, indent int) string {
	schemaPrefix := strings.Repeat(" ", indent)
	var b strings.Builder
	b.WriteString(schemaPrefix)
	b.WriteString(item.schema)
	b.WriteString(":\n")
	b.WriteString(renderYAMLFields(item, indent+2))
	return b.String()
}

func renderYAMLFields(item enumDef, indent int) string {
	fieldPrefix := strings.Repeat(" ", indent)
	nestedPrefix := strings.Repeat(" ", indent+2)
	var b strings.Builder
	b.WriteString(fieldPrefix)
	b.WriteString("type: string\n")
	b.WriteString(fieldPrefix)
	b.WriteString("enum:\n")
	for _, value := range item.values {
		b.WriteString(fieldPrefix)
		b.WriteString("- ")
		b.WriteString(value.value)
		b.WriteByte('\n')
	}
	if !hasComment(item.values) {
		return b.String()
	}
	b.WriteString(fieldPrefix)
	b.WriteString("x-enum-comments:\n")
	for _, value := range item.values {
		if value.comment == "" {
			continue
		}
		b.WriteString(nestedPrefix)
		b.WriteString(value.name)
		b.WriteString(": ")
		b.WriteString(strconv.Quote(value.comment))
		b.WriteByte('\n')
	}
	b.WriteString(fieldPrefix)
	b.WriteString("x-enum-descriptions:\n")
	for _, value := range item.values {
		b.WriteString(fieldPrefix)
		b.WriteString("- ")
		b.WriteString(strconv.Quote(value.comment))
		b.WriteByte('\n')
	}
	b.WriteString(fieldPrefix)
	b.WriteString("x-enum-varnames:\n")
	for _, value := range item.values {
		b.WriteString(fieldPrefix)
		b.WriteString("- ")
		b.WriteString(value.name)
		b.WriteByte('\n')
	}
	return b.String()
}

func rewriteJSON(text string, enums []enumDef, version specVersion) (string, error) {
	for _, item := range enums {
		var err error
		text, err = rewriteJSONSchema(text, item, version)
		if err != nil {
			return "", fmt.Errorf("rewrite schema %s: %w", item.schema, err)
		}
		for _, binding := range item.bindings {
			if version == specSwagger2 {
				if binding.in == "body" {
					text, err = rewriteJSONParameterSchema(text, binding, item)
				} else {
					text, err = rewriteJSONSwagger2Parameter(text, binding, item)
				}
			} else {
				switch binding.in {
				case "body", "formdata":
					text, err = rewriteJSONOpenAPI3RequestBody(text, binding, item)
				default:
					text, err = rewriteJSONParameterSchema(text, binding, item)
				}
			}
			if err != nil {
				return "", fmt.Errorf("rewrite %s parameter %s for %s %s: %w", binding.in, binding.name, binding.method, binding.path, err)
			}
		}
	}
	return text, nil
}

func rewriteJSONSchema(text string, item enumDef, version specVersion) (string, error) {
	var schemasStart, schemasEnd int
	var ok bool
	var err error
	if version == specSwagger2 {
		schemasStart, schemasEnd, ok, err = jsonPropertyObjectAnywhere(text, "definitions")
	} else {
		var componentsStart, componentsEnd int
		componentsStart, componentsEnd, ok, err = jsonPropertyObjectAnywhere(text, "components")
		if err == nil && ok {
			schemasStart, schemasEnd, ok, err = directJSONPropertyObject(text, componentsStart, componentsEnd, "schemas")
		}
	}
	if err != nil || !ok {
		return text, err
	}
	objectStart, objectEnd, ok, err := directJSONPropertyObject(text, schemasStart, schemasEnd, item.schema)
	if err != nil || !ok {
		return text, err
	}
	lineStart := strings.LastIndex(text[:objectStart], "\n") + 1
	indentEnd := lineStart
	for indentEnd < len(text) && text[indentEnd] == ' ' {
		indentEnd++
	}
	indent := text[lineStart:indentEnd]
	return text[:objectStart] + renderJSON(indent, item) + text[objectEnd+1:], nil
}

func rewriteJSONParameterSchema(text string, binding paramBinding, item enumDef) (string, error) {
	objectStart, objectEnd, ok, err := findJSONParameterObject(text, binding)
	if err != nil || !ok {
		return text, err
	}
	schemaStart, schemaEnd, schemaOK, err := directJSONPropertyObject(text, objectStart, objectEnd, "schema")
	if err != nil || !schemaOK {
		return text, err
	}
	lineStart := strings.LastIndex(text[:schemaStart], "\n") + 1
	indentEnd := lineStart
	for indentEnd < len(text) && text[indentEnd] == ' ' {
		indentEnd++
	}
	indent := text[lineStart:indentEnd]
	return text[:schemaStart] + renderJSON(indent, item) + text[schemaEnd+1:], nil
}

func rewriteJSONOpenAPI3RequestBody(text string, binding paramBinding, item enumDef) (string, error) {
	methodStart, methodEnd, ok, err := findJSONMethodObject(text, binding)
	if err != nil || !ok {
		return text, err
	}
	requestBodyStart, requestBodyEnd, ok, err := directJSONPropertyObject(text, methodStart, methodEnd, "requestBody")
	if err != nil || !ok {
		return text, err
	}
	contentStart, contentEnd, ok, err := directJSONPropertyObject(text, requestBodyStart, requestBodyEnd, "content")
	if err != nil || !ok {
		return text, err
	}
	var content map[string]any
	if err := json.Unmarshal([]byte(text[contentStart:contentEnd+1]), &content); err != nil {
		return "", err
	}
	changed := false
	for _, mediaValue := range content {
		media, ok := mediaValue.(map[string]any)
		if !ok {
			continue
		}
		schema, ok := media["schema"].(map[string]any)
		if !ok {
			continue
		}
		if binding.in == "body" {
			applyJSONEnum(schema, item)
			changed = true
			continue
		}
		properties, ok := schema["properties"].(map[string]any)
		if !ok {
			continue
		}
		property, ok := properties[binding.name].(map[string]any)
		if !ok {
			continue
		}
		applyJSONEnum(property, item)
		changed = true
	}
	if !changed {
		return text, nil
	}
	return replaceJSONMap(text, contentStart, contentEnd, content)
}

func rewriteJSONSwagger2Parameter(text string, binding paramBinding, item enumDef) (string, error) {
	objectStart, objectEnd, ok, err := findJSONParameterObject(text, binding)
	if err != nil || !ok {
		return text, err
	}
	var parameter map[string]any
	if err := json.Unmarshal([]byte(text[objectStart:objectEnd+1]), &parameter); err != nil {
		return "", err
	}
	applyJSONEnum(parameter, item)
	return replaceJSONMap(text, objectStart, objectEnd, parameter)
}

func replaceJSONMap(text string, objectStart, objectEnd int, value map[string]any) (string, error) {
	raw, err := json.MarshalIndent(value, "", "    ")
	if err != nil {
		return "", err
	}
	lineStart := strings.LastIndex(text[:objectStart], "\n") + 1
	indentEnd := lineStart
	for indentEnd < len(text) && text[indentEnd] == ' ' {
		indentEnd++
	}
	indent := text[lineStart:indentEnd]
	replacement := strings.ReplaceAll(string(raw), "\n", "\n"+indent)
	return text[:objectStart] + replacement + text[objectEnd+1:], nil
}

func applyJSONEnum(schema map[string]any, item enumDef) {
	delete(schema, "format")
	schema["type"] = "string"
	values := make([]string, len(item.values))
	varnames := make([]string, len(item.values))
	descriptions := make([]string, len(item.values))
	comments := make(map[string]string)
	for i, value := range item.values {
		values[i] = value.value
		varnames[i] = value.name
		descriptions[i] = value.comment
		if value.comment != "" {
			comments[value.name] = value.comment
		}
	}
	schema["enum"] = values
	if len(comments) == 0 {
		delete(schema, "x-enum-comments")
		delete(schema, "x-enum-descriptions")
		delete(schema, "x-enum-varnames")
		return
	}
	schema["x-enum-comments"] = comments
	schema["x-enum-descriptions"] = descriptions
	schema["x-enum-varnames"] = varnames
}

func findJSONParameterObject(text string, binding paramBinding) (int, int, bool, error) {
	methodStart, methodEnd, ok, err := findJSONMethodObject(text, binding)
	if err != nil || !ok {
		return 0, 0, false, err
	}
	parametersStart, parametersEnd, ok, err := directJSONPropertyArray(text, methodStart, methodEnd, "parameters")
	if err != nil || !ok {
		return 0, 0, false, err
	}
	objects, err := directJSONArrayObjects(text, parametersStart, parametersEnd)
	if err != nil {
		return 0, 0, false, err
	}
	for _, object := range objects {
		name, nameOK, err := directJSONString(text, object[0], object[1], "name")
		if err != nil {
			return 0, 0, false, err
		}
		location, inOK, err := directJSONString(text, object[0], object[1], "in")
		if err != nil {
			return 0, 0, false, err
		}
		if !nameOK || !inOK || name != binding.name || !strings.EqualFold(location, binding.in) {
			continue
		}
		return object[0], object[1], true, nil
	}
	return 0, 0, false, nil
}

func findJSONMethodObject(text string, binding paramBinding) (int, int, bool, error) {
	pathsStart, pathsEnd, ok, err := jsonPropertyObjectAnywhere(text, "paths")
	if err != nil || !ok {
		return 0, 0, false, err
	}
	pathStart, pathEnd, ok, err := directJSONPropertyObject(text, pathsStart, pathsEnd, binding.path)
	if err != nil || !ok {
		return 0, 0, false, err
	}
	methodStart, methodEnd, ok, err := directJSONPropertyObject(text, pathStart, pathEnd, binding.method)
	if err != nil || !ok {
		return 0, 0, false, err
	}
	return methodStart, methodEnd, true, nil
}

func jsonPropertyObjectAnywhere(text, key string) (int, int, bool, error) {
	marker := strconv.Quote(key) + ":"
	for offset := 0; offset < len(text); {
		index := strings.Index(text[offset:], marker)
		if index < 0 {
			return 0, 0, false, nil
		}
		index += offset + len(marker)
		for index < len(text) && (text[index] == ' ' || text[index] == '\t' || text[index] == '\r' || text[index] == '\n') {
			index++
		}
		if index < len(text) && text[index] == '{' {
			end, err := matchingBracket(text, index, '{', '}')
			return index, end, true, err
		}
		offset = index
	}
	return 0, 0, false, nil
}

func directJSONPropertyObject(text string, objectStart, objectEnd int, key string) (int, int, bool, error) {
	start, end, ok, err := directJSONProperty(text, objectStart, objectEnd, key)
	if err != nil || !ok || text[start] != '{' {
		return 0, 0, false, err
	}
	return start, end, true, nil
}

func directJSONPropertyArray(text string, objectStart, objectEnd int, key string) (int, int, bool, error) {
	start, end, ok, err := directJSONProperty(text, objectStart, objectEnd, key)
	if err != nil || !ok || text[start] != '[' {
		return 0, 0, false, err
	}
	return start, end, true, nil
}

func directJSONString(text string, objectStart, objectEnd int, key string) (string, bool, error) {
	start, end, ok, err := directJSONProperty(text, objectStart, objectEnd, key)
	if err != nil || !ok || text[start] != '"' {
		return "", false, err
	}
	value, err := strconv.Unquote(text[start : end+1])
	return value, err == nil, err
}

func directJSONProperty(text string, objectStart, objectEnd int, key string) (int, int, bool, error) {
	depthObject, depthArray := 0, 0
	for i := objectStart + 1; i < objectEnd; i++ {
		switch text[i] {
		case '"':
			end, err := jsonStringEnd(text, i)
			if err != nil {
				return 0, 0, false, err
			}
			if depthObject == 0 && depthArray == 0 {
				name, unquoteErr := strconv.Unquote(text[i : end+1])
				next := skipJSONSpace(text, end+1)
				if unquoteErr == nil && name == key && next < objectEnd && text[next] == ':' {
					start := skipJSONSpace(text, next+1)
					valueEnd, valueErr := jsonValueEnd(text, start)
					return start, valueEnd, valueErr == nil, valueErr
				}
			}
			i = end
		case '{':
			depthObject++
		case '}':
			depthObject--
		case '[':
			depthArray++
		case ']':
			depthArray--
		}
	}
	return 0, 0, false, nil
}

func directJSONArrayObjects(text string, arrayStart, arrayEnd int) ([][2]int, error) {
	var objects [][2]int
	for i := arrayStart + 1; i < arrayEnd; i++ {
		if text[i] == '"' {
			end, err := jsonStringEnd(text, i)
			if err != nil {
				return nil, err
			}
			i = end
			continue
		}
		if text[i] != '{' {
			continue
		}
		end, err := matchingBracket(text, i, '{', '}')
		if err != nil {
			return nil, err
		}
		objects = append(objects, [2]int{i, end})
		i = end
	}
	return objects, nil
}

func jsonValueEnd(text string, start int) (int, error) {
	if start >= len(text) {
		return 0, fmt.Errorf("missing JSON value")
	}
	switch text[start] {
	case '{':
		return matchingBracket(text, start, '{', '}')
	case '[':
		return matchingBracket(text, start, '[', ']')
	case '"':
		return jsonStringEnd(text, start)
	default:
		end := start
		for end < len(text) && !strings.ContainsRune(",}]\r\n", rune(text[end])) {
			end++
		}
		return end - 1, nil
	}
}

func jsonStringEnd(text string, start int) (int, error) {
	escaped := false
	for i := start + 1; i < len(text); i++ {
		if escaped {
			escaped = false
			continue
		}
		switch text[i] {
		case '\\':
			escaped = true
		case '"':
			return i, nil
		}
	}
	return 0, fmt.Errorf("unclosed JSON string at offset %d", start)
}

func skipJSONSpace(text string, start int) int {
	for start < len(text) && strings.ContainsRune(" \t\r\n", rune(text[start])) {
		start++
	}
	return start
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
