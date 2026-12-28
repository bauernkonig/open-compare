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
// A table is one report block. Retain each paragraph within its cell
// for structural comparison, review and tracked changes.
func ExtractDocx(path string) (*model.Document, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer zr.Close()
	return ReadDocx(path, &zr.Reader)
}

// ReadDocx reads the supplied package without reopening its path.
func ReadDocx(path string, zr *zip.Reader) (*model.Document, error) {
	var err error
	var docXML []byte
	var rels []relationship
	for _, f := range zr.File {
		if f.Name == "word/_rels/document.xml.rels" {
			rels, err = readRelationships(f)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", f.Name, err)
			}
		}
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

	doc := &model.Document{Path: path, Format: "docx", PendingRevisions: hasRevisions(docRoot.Body.Children, false)}
	doc.WordStoryError = readStories(doc, zr, rels, docRoot.Body.Children)
	links := make(map[string]string)
	for _, item := range rels {
		if strings.HasSuffix(item.Type, "/hyperlink") && item.Mode == "External" {
			links[item.ID] = item.Target
		}
	}
	if len(links) > 0 {
		doc.HyperlinkIDs = make(map[string]string)
		for id, target := range links {
			doc.HyperlinkIDs[target] = id
		}
	}
	bookmarks := make(map[string]string)
	walkBlockContent(docRoot.Body.Children, "", false, func(child rawChild, path string, fixed bool) {
		var blk model.Block
		switch child.XMLName.Local {
		case elP:
			blk = parseParagraph(child, links, bookmarks, false)
		case "bookmarkStart":
			bookmarks[attr(child, "id")] = attr(child, "name")
			return
		case elTbl:
			blk = parseTable(child, links, bookmarks)
			if blk.Table != nil && len(blk.Table.Rows) == 0 {
				doc.DeletedTables = true
				return
			}
		default:
			return
		}
		blk.Container, blk.Protected = path, fixed
		blk.ElemIndex = len(doc.Blocks)
		doc.Blocks = append(doc.Blocks, blk)
	})
	return doc, nil
}

// Inspect even the nodes omitted from the current reading. The original
// package supplies unchanged content to the redline, where Reject All
// would otherwise also undo unrelated revisions. A deleted paragraph
// mark on either side also changes the number of visible paragraphs.
// The renderer takes the current run properties for rPrChange.
func hasRevisions(children []rawChild, includeRunProperties bool) bool {
	for i := range children {
		child := &children[i]
		if isWordNamespace(child.XMLName.Space) {
			switch child.XMLName.Local {
			case "rPrChange":
				if includeRunProperties {
					return true
				}
			case elIns, elDel, "moveFrom", "moveTo", "moveFromRangeStart", "moveFromRangeEnd",
				"moveToRangeStart", "moveToRangeEnd", "cellIns", "cellDel", "cellMerge",
				"pPrChange", "sectPrChange", "tblPrChange", "tblGridChange", "tblPrExChange",
				"trPrChange", "tcPrChange", "numberingChange",
				"customXmlInsRangeStart", "customXmlDelRangeStart", "customXmlMoveFromRangeStart", "customXmlMoveToRangeStart":
				return true
			}
		}
		if len(child.Children) > 0 && hasRevisions(child.Children, includeRunProperties) {
			return true
		}
	}
	return false
}

// rawChild is a loosely-typed XML element used while walking document.xml.
type rawChild struct {
	XMLName  xml.Name
	Children []rawChild  `xml:",any"`
	Attrs    []xml.Attr  `xml:",any,attr"`
	Content  string      `xml:",chardata"`
	Inner    interface{} `xml:",any"`
}

type relationship struct {
	ID     string `xml:"Id,attr"`
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
	Mode   string `xml:"TargetMode,attr"`
}

func readRelationships(f *zip.File) ([]relationship, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var rels struct {
		Items []relationship `xml:"Relationship"`
	}
	if err := xml.NewDecoder(r).Decode(&rels); err != nil {
		return nil, err
	}
	return rels.Items, nil
}

func hyperlink(attrs []xml.Attr, links map[string]string) model.Hyperlink {
	var link model.Hyperlink
	for _, a := range attrs {
		switch a.Name.Local {
		case "anchor":
			link.Anchor = a.Value
		case "id":
			link.Target = links[a.Value]
			if link.Target == "" {
				link.UnresolvedID = a.Value
			}
		}
	}
	return link
}

func attr(c rawChild, name string) string {
	for _, a := range c.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// parseParagraph converts a w:p element into a model block.
func parseParagraph(p rawChild, links, bookmarks map[string]string, inCell bool) model.Block {
	blk := model.Block{Kind: model.BlockParagraph}

	// Paragraph style, if any.
	for _, c := range p.Children {
		if c.XMLName.Local == elPPr {
			if inCell {
				blk.Properties = append(blk.Properties, wordProperty(c))
			}
			for _, pc := range c.Children {
				// Safe direct layout for preview and genuinely new paragraphs.
				// Moved paragraphs reuse their original pPr, including numbering.
				if !inCell {
					switch pc.XMLName.Local {
					case "keepNext", "keepLines", "pageBreakBefore", "widowControl", "pBdr", "shd", "tabs",
						"bidi", "spacing", "ind", "contextualSpacing", "jc", "outlineLvl":
						if prop := wordProperty(pc); prop.Name != "" {
							if len(blk.Properties) == 0 {
								blk.Properties = []model.WordProperty{{Name: elPPr}}
							}
							blk.Properties[0].Children = append(blk.Properties[0].Children, prop)
						}
					}
				}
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

	// Record zero-width controls separately from visible runs. Keep the
	// result of a field in the text model, never the field instruction.
	mark := func(kind, value string, child int) {
		blk.Inline = append(blk.Inline, model.Inline{Kind: kind, Value: value, At: len(blk.Runs), Child: child})
	}
	protect := func(c rawChild) {
		if blk.Unsupported == "" {
			blk.Unsupported = c.XMLName.Local
		}
	}
	var walk func(rawChild, model.Hyperlink, int)
	walk = func(c rawChild, link model.Hyperlink, child int) {
		switch c.XMLName.Local {
		case "bookmarkStart":
			name := attr(c, "name")
			bookmarks[attr(c, "id")] = name
			mark("bookmarkStart", name, child)
		case "bookmarkEnd":
			mark("bookmarkEnd", bookmarks[attr(c, "id")], child)
		case "fldSimple":
			i := len(blk.Inline)
			mark("fldSimple", attr(c, "instr"), child)
			for _, item := range c.Children {
				walk(item, link, -1)
			}
			blk.Inline[i].Count = len(blk.Runs) - blk.Inline[i].At
		case "sdt":
			kind, definition := controlDefinition(c)
			i := len(blk.Inline)
			mark(kind, definition, child)
			contents := 0
			for _, item := range c.Children {
				if item.XMLName.Local == "sdtContent" {
					contents++
					for index, content := range item.Children {
						walk(content, link, index)
					}
				}
			}
			if contents != 1 {
				protect(c)
			}
			blk.Inline[i].Count = len(blk.Runs) - blk.Inline[i].At
			mark("sdtEnd", "", 0)
		case elIns, "moveTo", "hyperlink", "smartTag", "customXml":
			if c.XMLName.Local == "hyperlink" {
				link = hyperlink(c.Attrs, links)
			} else if c.XMLName.Local != elIns && c.XMLName.Local != "moveTo" {
				protect(c)
			}
			for _, item := range c.Children {
				walk(item, link, -1)
			}
		case elR:
			controls := len(blk.Inline)
			for _, item := range c.Children {
				switch item.XMLName.Local {
				case "fldChar":
					mark("fldChar", attr(item, "fldCharType"), child)
				case "instrText":
					mark("instrText", item.Content, child)
				case elRPr, elT, "tab", "cr", "lastRenderedPageBreak":
				case "br":
					if !lineBreak(item) {
						protect(item)
					}
				default:
					protect(item)
					if hasInlineControl(item) {
						mark("nested", item.XMLName.Local, -1)
					}
				}
			}
			run := parseRun(c)
			if len(blk.Inline) > controls {
				// A run mixing visible text and controls cannot be
				// copied as a zero-width XML boundary.
				if len(blk.Inline) > controls+1 || run.Text != "" {
					blk.Inline[controls].Child = -1
				}
				if run.Text == "" {
					return
				}
			}
			run.Link = link
			blk.Runs = append(blk.Runs, run)
		case elDel, "proofErr", "moveFrom", "moveFromRangeStart", "moveFromRangeEnd", "moveToRangeStart", "moveToRangeEnd":
			// Pre-existing deletions and proofing hints have no current text.
		default:
			protect(c)
			// Unsupported containers can also hold live fields or bookmarks.
			// Prevent a paragraph rebuild from silently discarding them.
			if hasInlineControl(c) {
				mark("nested", c.XMLName.Local, -1)
			}
		}
	}
	child := 0
	for _, c := range p.Children {
		if c.XMLName.Local == elPPr {
			continue
		}
		walk(c, model.Hyperlink{}, child)
		child++
	}

	var b strings.Builder
	for _, r := range blk.Runs {
		b.WriteString(r.Text)
	}
	blk.Text = b.String()
	return blk
}

func hasInlineControl(c rawChild) bool {
	switch c.XMLName.Local {
	case "bookmarkStart", "bookmarkEnd", "fldSimple", "fldChar", "instrText", "sdt":
		return true
	}
	for _, item := range c.Children {
		if hasInlineControl(item) {
			return true
		}
	}
	return false
}

func lineBreak(c rawChild) bool {
	kind := attr(c, "type")
	return (kind == "" || kind == "textWrapping") && attr(c, "clear") == ""
}

// parseRun converts a w:r element into a model.Run.
func parseRun(r rawChild) model.Run {
	var run model.Run
	for _, c := range r.Children {
		switch c.XMLName.Local {
		case elT:
			run.Text += c.Content
		case "tab":
			run.Text += "\t"
		case "cr":
			run.Text += "\n"
		case "br":
			if lineBreak(c) {
				run.Text += "\n"
			}
		case elRPr:
			applyRPr(&run, c)
		}
	}
	return run
}

func applyRPr(run *model.Run, rPr rawChild) {
	for _, c := range rPr.Children {
		switch c.XMLName.Local {
		case "rStyle":
			for _, a := range c.Attrs {
				if a.Name.Local == "val" {
					run.Style = a.Value
				}
			}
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
