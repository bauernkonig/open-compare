package extract

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/bauernkonig/open-compare/internal/model"
)

const (
	officeRels   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	strictRels   = "http://purl.oclc.org/ooxml/officeDocument/relationships"
	strictWordNS = "http://purl.oclc.org/ooxml/wordprocessingml/main"
)

func isWordNamespace(ns string) bool {
	return ns == wordNS || ns == strictWordNS
}

func storyAttr(node rawChild, name string) string {
	ns := node.XMLName.Space
	if name == "id" && (node.XMLName.Local == "headerReference" || node.XMLName.Local == "footerReference") {
		ns = officeRels
		if node.XMLName.Space == strictWordNS {
			ns = strictRels
		}
	}
	for _, a := range node.Attrs {
		if a.Name.Space == ns && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// Visit the current reading, including nested tables and controls. Old
// section properties and deleted rows may refer to obsolete parts.
func walkCurrent(nodes []rawChild, visit func(rawChild)) {
	for i := range nodes {
		c := &nodes[i]
		if isWordNamespace(c.XMLName.Space) {
			switch c.XMLName.Local {
			case elDel, "moveFrom", "pPrChange", "sectPrChange":
				continue
			case "tr":
				if _, deleted := rowRevisions(*c); deleted {
					continue
				}
			}
			visit(*c)
		}
		if len(c.Children) > 0 {
			walkCurrent(c.Children, visit)
		}
	}
}

// Reports only contain body blocks. Keep the words from other Word
// stories in reference order for preflight. Part names and relationship
// and note IDs have no meaning across packages.
func readStories(doc *model.Document, zr *zip.Reader, rels []relationship, body []rawChild) error {
	var sections []rawChild
	notes := make(map[string][]string)
	walkCurrent(body, func(node rawChild) {
		switch node.XMLName.Local {
		case "sectPr":
			sections = append(sections, node)
		case "footnoteReference", "endnoteReference":
			kind := strings.TrimSuffix(node.XMLName.Local, "Reference")
			notes[kind] = append(notes[kind], storyAttr(node, "id"))
		}
	})

	doc.WordStories = make(map[string][]model.WordStory)
	for _, kind := range []string{"header", "footer"} {
		variants := []string{"default", "first", "even"}
		var current [3]string
		cache := make(map[string]string)
		for index, section := range sections {
			// Omitted variants inherit. Record transitions only, so an
			// extra section with the same wording has no effect.
			previous := current
			var seen [3]bool
			for _, ref := range section.Children {
				if !isWordNamespace(ref.XMLName.Space) || ref.XMLName.Local != kind+"Reference" {
					continue
				}
				id := storyAttr(ref, "id")
				slot := slices.Index(variants, storyAttr(ref, "type"))
				if id == "" || slot < 0 || seen[slot] {
					return fmt.Errorf("invalid Word %s reference", kind)
				}
				seen[slot] = true
				text, ok := cache[id]
				if !ok {
					part, err := readStoryPart(doc, zr, rels, kind, id)
					if err != nil {
						return err
					}
					text = storyText(part)
					cache[id] = text
				}
				current[slot] = text
			}
			for i, text := range current {
				if text != previous[i] {
					doc.WordStories[kind] = append(doc.WordStories[kind], model.WordStory{Section: index, Variant: variants[i], Text: text})
				}
			}
		}
	}

	for _, kind := range []string{"footnote", "endnote"} {
		if len(notes[kind]) == 0 {
			continue
		}
		part, err := readStoryPart(doc, zr, rels, kind+"s", "")
		if err != nil {
			return err
		}
		byID := make(map[string]string)
		for _, note := range part.Children {
			if note.XMLName.Local != kind || !isWordNamespace(note.XMLName.Space) {
				continue
			}
			id := storyAttr(note, "id")
			if _, exists := byID[id]; exists {
				return fmt.Errorf("duplicate Word %s ID", kind)
			}
			byID[id] = storyText(note)
		}
		for _, id := range notes[kind] {
			text, ok := byID[id]
			if !ok || id == "" {
				return fmt.Errorf("missing referenced Word %s", kind)
			}
			doc.WordStories[kind] = append(doc.WordStories[kind], model.WordStory{Text: text})
		}
	}
	return nil
}

// Resolve only package-local relationships relative to word/document.xml.
// Footnotes and endnotes each use a single implicit relationship.
func readStoryPart(doc *model.Document, zr *zip.Reader, rels []relationship, kind, id string) (rawChild, error) {
	var root rawChild
	var target string
	for _, rel := range rels {
		if id != "" && rel.ID != id {
			continue
		}
		if rel.Type != officeRels+"/"+kind && rel.Type != strictRels+"/"+kind {
			continue
		}
		if target != "" || rel.Target == "" || (rel.Mode != "" && rel.Mode != "Internal") {
			return root, fmt.Errorf("invalid Word %s relationship", kind)
		}
		target = rel.Target
	}
	if target == "" {
		return root, fmt.Errorf("missing Word %s relationship", kind)
	}
	base := url.URL{Path: "/word/document.xml"}
	u, err := base.Parse(target)
	if err != nil || u.IsAbs() || u.Host != "" || u.Fragment != "" || u.RawQuery != "" {
		return root, fmt.Errorf("invalid Word %s target", kind)
	}
	f, err := zr.Open(strings.TrimPrefix(u.Path, "/"))
	if err != nil {
		return root, fmt.Errorf("open Word %s: %w", kind, err)
	}
	defer f.Close()
	if err := xml.NewDecoder(f).Decode(&root); err != nil {
		return root, fmt.Errorf("read Word %s: %w", kind, err)
	}
	name := kind
	if kind == "header" {
		name = "hdr"
	} else if kind == "footer" {
		name = "ftr"
	}
	if root.XMLName.Local != name || !isWordNamespace(root.XMLName.Space) {
		return root, fmt.Errorf("invalid Word %s part", kind)
	}
	// These parts are copied verbatim, even rPrChange. Deleted paragraph
	// marks and changed cells also make the current text ambiguous.
	if hasRevisions(root.Children, true) {
		doc.PendingRevisions = true
		if ambiguousStory(root.Children) {
			return root, fmt.Errorf("resolve tracked paragraph or cell changes in Word %s before comparing", kind)
		}
	}
	return root, nil
}

func ambiguousStory(nodes []rawChild) bool {
	ambiguous := false
	walkCurrent(nodes, func(c rawChild) {
		switch c.XMLName.Local {
		case "cellDel", "cellMerge":
			ambiguous = true
		case elRPr:
			for _, mark := range c.Children {
				if mark.XMLName.Local == elDel || mark.XMLName.Local == "moveFrom" {
					ambiguous = true
				}
			}
		}
	})
	return ambiguous
}

// Read current wording, including cached field results. A run boundary
// alone contributes no text.
func storyText(root rawChild) string {
	var b strings.Builder
	walkCurrent(root.Children, func(c rawChild) {
		switch c.XMLName.Local {
		case elP:
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
		case elT:
			b.WriteString(c.Content)
		case "tab", "ptab":
			b.WriteByte('\t')
		case "br", "cr":
			b.WriteByte('\n')
		case "noBreakHyphen":
			b.WriteRune('\u2011')
		case "softHyphen":
			b.WriteRune('\u00ad')
		}
	})
	return b.String()
}
