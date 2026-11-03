package schema

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

type source struct {
	raw map[string]any
	doc string
	at  string
}

func (s source) under(name string) string {
	return s.at + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
}

type builder func(c *compiler, s source, value any) (check, error)

type compiler struct {
	docs     map[string]any
	nodes    map[string]*node
	keywords map[string]builder
	skipped  map[string]bool
}

// Compile builds the schema at ref from the given documents. An empty ref is the root of the first document; a
// document is known by its $id, and a $ref may reach across documents.
func Compile(ref string, docs ...[]byte) (*Schema, error) {
	c := newCompiler()
	first := ""
	for i, doc := range docs {
		id, err := c.addDoc(doc)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			first = id
		}
	}
	root, err := c.resolve(first, ref)
	if err != nil {
		return nil, err
	}
	return &Schema{root: root}, nil
}

func newCompiler() *compiler {
	return &compiler{
		docs:  map[string]any{},
		nodes: map[string]*node{},
		keywords: map[string]builder{
			"$ref": buildRef, "type": buildType, "const": buildConst, "enum": buildEnum,
			"required": buildRequired, "properties": buildProperties, "additionalProperties": buildAdditional,
			"propertyNames": buildPropertyNames, "minProperties": buildMinProperties, "items": buildItems,
			"uniqueItems": buildUniqueItems, "minItems": buildMinItems, "minLength": buildMinLength,
			"maxLength": buildMaxLength, "pattern": buildPattern, "minimum": buildMinimum, "oneOf": buildOneOf,
			"anyOf": buildAnyOf, "allOf": buildAllOf, "if": buildIf,
		},
		skipped: map[string]bool{
			"$schema": true, "$id": true, "$defs": true, "title": true, "description": true, "default": true,
			"examples": true, "format": true, "dataClass": true, "then": true, "else": true,
		},
	}
}

func (c *compiler) addDoc(data []byte) (string, error) {
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return "", fmt.Errorf("the schema is not valid JSON: %w", err)
	}
	id := ""
	if object, ok := decoded.(map[string]any); ok {
		id, _ = object["$id"].(string)
	}
	c.docs[id] = decoded
	return id, nil
}

func (c *compiler) resolve(doc, ref string) (*node, error) {
	base, err := url.Parse(doc)
	if err != nil {
		return nil, fmt.Errorf("the schema id %q is not a URL: %w", doc, err)
	}
	target, err := url.Parse(ref)
	if err != nil {
		return nil, fmt.Errorf("the $ref %q is not a URL: %w", ref, err)
	}
	fragment := target.Fragment
	target.Fragment = ""
	targetDoc := doc
	if target.String() != "" {
		targetDoc = base.ResolveReference(target).String()
	}
	return c.at(targetDoc, fragment)
}

func (c *compiler) at(doc, pointer string) (*node, error) {
	key := doc + "#" + pointer
	if n, ok := c.nodes[key]; ok {
		return n, nil
	}
	root, ok := c.docs[doc]
	if !ok {
		return nil, fmt.Errorf("the schema %q is not loaded, pass it to Compile", doc)
	}
	value, err := lookup(root, pointer)
	if err != nil {
		return nil, fmt.Errorf("in schema %q: %w", doc, err)
	}
	n := &node{}
	c.nodes[key] = n
	checks, err := c.build(value, doc, pointer)
	if err != nil {
		return nil, err
	}
	n.checks = checks
	return n, nil
}

func lookup(root any, pointer string) (any, error) {
	current := root
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		if part == "" {
			continue
		}
		name := strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
		current = step(current, name)
		if current == nil {
			return nil, fmt.Errorf("nothing at %q", pointer)
		}
	}
	return current, nil
}

func step(current any, name string) any {
	if object, ok := current.(map[string]any); ok {
		return object[name]
	}
	if list, ok := current.([]any); ok {
		for i, item := range list {
			if fmt.Sprint(i) == name {
				return item
			}
		}
	}
	return nil
}

func (c *compiler) build(value any, doc, pointer string) ([]check, error) {
	if allowed, ok := value.(bool); ok {
		return []check{boolCheck(allowed)}, nil
	}
	raw, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("the schema at %q must be an object or a boolean", pointer)
	}
	s := source{raw: raw, doc: doc, at: pointer}
	var checks []check
	for name, keyword := range raw {
		if c.skipped[name] {
			continue
		}
		keywordBuilder, known := c.keywords[name]
		if !known {
			return nil, fmt.Errorf("the schema keyword %q at %q is not known to this checker", name, pointer)
		}
		built, err := keywordBuilder(c, s, keyword)
		if err != nil {
			return nil, fmt.Errorf("the schema keyword %q at %q: %w", name, pointer, err)
		}
		checks = append(checks, built)
	}
	return checks, nil
}

func boolCheck(allowed bool) check {
	return func(_ any, at string) []Problem {
		if allowed {
			return nil
		}
		return []Problem{{at, "is not allowed"}}
	}
}
