package extract

import (
	"fmt"
	"strings"
)

// A matching inline control can keep its original wrapper, including
// the ID, tag and appearance. Only edit plain and rich text. Bound,
// locked, placeholder and specialized controls may have state outside
// their visible text, so their contents must stay unchanged.
func controlDefinition(control rawChild) (kind, definition string) {
	kind = "sdt"
	var key strings.Builder
	for _, props := range control.Children {
		if props.XMLName.Local != "sdtPr" {
			continue
		}
		for _, prop := range props.Children {
			switch prop.XMLName.Local {
			case "id", "alias", "tag", "text", "richText", "rPr", "placeholder", "appearance", "color":
			default:
				kind = "sdtFixed"
			}
			writeControlKey(&key, prop)
		}
	}
	return kind, key.String()
}

// Include namespace-qualified property names, attributes and nested
// settings, without recording the document's indentation or prefixes.
func writeControlKey(key *strings.Builder, c rawChild) {
	fmt.Fprintf(key, "(%q%q", c.XMLName.Space, c.XMLName.Local)
	for _, a := range c.Attrs {
		if a.Name.Space != "xmlns" {
			fmt.Fprintf(key, " %q%q=%q", a.Name.Space, a.Name.Local, a.Value)
		}
	}
	if strings.TrimSpace(c.Content) != "" {
		fmt.Fprintf(key, " %q", c.Content)
	}
	for _, child := range c.Children {
		writeControlKey(key, child)
	}
	key.WriteByte(')')
}

// Block-level controls wrap complete paragraphs or tables. Retain their
// ancestry so identical text cannot move across a wrapper unnoticed.
func walkBlockContent(children []rawChild, path string, fixed bool, visit func(rawChild, string, bool)) bool {
	valid := true
	ordinal := 0
	for _, c := range children {
		if c.XMLName.Local != "sdt" {
			visit(c, path, fixed)
			continue
		}
		kind, definition := controlDefinition(c)
		ordinal++
		childPath := fmt.Sprintf("%s/%d:%d:%s", path, ordinal, len(definition), definition)
		content := 0
		for _, part := range c.Children {
			switch part.XMLName.Local {
			case "sdtPr", "sdtEndPr":
			case "sdtContent":
				content++
				if !walkBlockContent(part.Children, childPath, fixed || kind == "sdtFixed", visit) {
					valid = false
				}
			default:
				valid = false
			}
		}
		if content != 1 {
			valid = false
		}
	}
	return valid
}
