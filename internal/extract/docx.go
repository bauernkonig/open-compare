package extract

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/bauernkonig/open-compare/internal/model"
)

const wordNS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

// OOXML element names we care about, all in the w: namespace.
const (
	elBody   = "body"
	elP      = "p"
	elTbl    = "tbl"
	elR      = "r"
	elT      = "t"
	elDel    = "del"
	elIns    = "ins"
	elRPr    = "rPr"
	elPPr    = "pPr"
	elPStyle = "pStyle"
	elB      = "b"
	elI      = "i"
	elU      = "u"
	elStrike = "strike"
	elRFonts = "rFonts"
	elSz     = "sz"
	elColor  = "color"
)

// ExtractDocx parses a .docx / .docm file using the standard library
// only: unzip, then walk word/document.xml.
//
// v1 scope: top-level paragraphs and tables. Paragraphs nested inside
// tables are not extracted as separate blocks; a table is one opaque
// block whose text is the concatenation of all of its w:t nodes.
func ExtractDocx(path string) (*model.Document, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer zr.Close()

	var docXML []byte
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("open word/document.xml: %w", err)
			}
			docXML, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return nil, fmt.Errorf("read word/document.xml: %w", err)
			}
			break
		}
	}
	if docXML == nil {
		return nil, fmt.Errorf("%s: word/document.xml not found (not a docx?)", path)
	}

	var docRoot struct {
		XMLName xml.Name `xml:"document"`
		Body    struct {
			Children []rawChild `xml:",any"`
		} `xml:"body"`
	}
	if err := xml.Unmarshal(docXML, &docRoot); err != nil {
		return nil, fmt.Errorf("parse document.xml: %w", err)
	}

	doc := &model.Document{Path: path, Format: "docx"}
	elemIndex := 0
	for _, child := range docRoot.Body.Children {
		switch child.XMLName.Local {
		case elP:
			blk := parseParagraph(child)
			blk.ElemIndex = elemIndex
			doc.Blocks = append(doc.Blocks, blk)
			elemIndex++
		case elTbl:
			blk := model.Block{
				Kind:      model.BlockTable,
				Text:      collectText(child),
				ElemIndex: elemIndex,
			}
			doc.Blocks = append(doc.Blocks, blk)
			elemIndex++
		default:
			// sectPr and anything else: not a comparable block.
		}
	}
	return doc, nil
}

// rawChild is a loosely-typed XML element used while walking document.xml.
type rawChild struct {
	XMLName  xml.Name
	Children []rawChild  `xml:",any"`
	Attrs    []xml.Attr  `xml:",any,attr"`
	Content  string      `xml:",chardata"`
	Inner    interface{} `xml:",any"`
}

// parseParagraph converts a w:p element into a model block.
func parseParagraph(p rawChild) model.Block {
	blk := model.Block{Kind: model.BlockParagraph}

	// Paragraph style, if any.
	for _, c := range p.Children {
		if c.XMLName.Local == elPPr {
			for _, pc := range c.Children {
				if pc.XMLName.Local == elPStyle {
					for _, a := range pc.Attrs {
						if a.Name.Local == "val" {
							blk.Style = a.Value
						}
					}
				}
			}
		}
	}

	// Runs. Runs inside w:del are excluded (already-deleted text);
	// runs inside w:ins are included (they are current content).
	var walk func(node rawChild, inDel bool)
	walk = func(node rawChild, inDel bool) {
		for _, c := range node.Children {
			switch c.XMLName.Local {
			case elDel:
				walk(c, true)
			case elIns:
				walk(c, inDel)
			case elR:
				if !inDel {
					blk.Runs = append(blk.Runs, parseRun(c))
				}
			}
		}
	}
	walk(p, false)

	var b strings.Builder
	for _, r := range blk.Runs {
		b.WriteString(r.Text)
	}
	blk.Text = b.String()
	return blk
}

// parseRun converts a w:r element into a model.Run.
func parseRun(r rawChild) model.Run {
	var run model.Run
	for _, c := range r.Children {
		switch c.XMLName.Local {
		case elT:
			run.Text += c.Content
		case elRPr:
			applyRPr(&run, c)
		}
	}
	return run
}

func applyRPr(run *model.Run, rPr rawChild) {
	for _, c := range rPr.Children {
		switch c.XMLName.Local {
		case elB:
			run.Bold = !isOff(c.Attrs)
		case elI:
			run.Italic = !isOff(c.Attrs)
		case elU:
			run.Underline = !isOff(c.Attrs)
		case elStrike:
			run.Strike = !isOff(c.Attrs)
		case elRFonts:
			for _, a := range c.Attrs {
				if a.Name.Local == "ascii" {
					run.Font = a.Value
				}
			}
		case elSz:
			for _, a := range c.Attrs {
				if a.Name.Local == "val" {
					run.Size = a.Value
				}
			}
		case elColor:
			for _, a := range c.Attrs {
				if a.Name.Local == "val" {
					run.Color = strings.TrimPrefix(a.Value, "#")
				}
			}
		}
	}
}

// isOff reports whether an element like <w:b w:val="0"/> or
// <w:b w:val="false"/> disables the property.
func isOff(attrs []xml.Attr) bool {
	for _, a := range attrs {
		if a.Name.Local == "val" {
			v := strings.ToLower(a.Value)
			return v == "0" || v == "false" || v == "off" || v == "none"
		}
	}
	return false
}

// collectText concatenates all text descendants of an element, used
// for opaque blocks like tables.
func collectText(node rawChild) string {
	var b strings.Builder
	collectTextInto(&b, node)
	return b.String()
}

func collectTextInto(b *strings.Builder, node rawChild) {
	for _, c := range node.Children {
		if c.XMLName.Local == elT {
			b.WriteString(c.Content)
		} else {
			collectTextInto(b, c)
		}
	}
}
