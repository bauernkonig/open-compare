"""Check the two saved Word results against clean Word saves of this fixture."""
import argparse
import xml.etree.ElementTree as ET
from pathlib import Path
from zipfile import ZipFile

from verify import HERE, W, check, read_doc


def properties(node):
    """Compare explicit formatting independently of attribute order and edit IDs."""
    attrs = tuple(sorted((k, v) for k, v in node.attrib.items() if not k.startswith(W + "rsid")))
    return node.tag, attrs, tuple(properties(c) for c in node)


def paragraph(p):
    # Word splits runs for proofing and pagination. Compare each character
    # with its own formatting, including text in table cells.
    chars = []
    for run in p.iter(W + "r"):
        pr = run.find(W + "rPr")
        fmt = properties(pr) if pr is not None else None
        for item in run:
            if item.tag in (W + "rPr", W + "lastRenderedPageBreak"):
                continue
            if item.tag == W + "t":
                chars.extend((c, fmt) for c in item.text or "")
            else:
                chars.append((properties(item), fmt))
    return tuple(properties(pr) for pr in p.findall(W + "pPr")), chars


def block(node):
    if node.tag == W + "p":
        return node.tag, paragraph(node)
    if node.tag in (W + "tbl", W + "tr", W + "tc"):
        return node.tag, tuple(block(child) for child in node)
    return properties(node)


def saved(path):
    with ZipFile(path) as package:
        for name in package.namelist():
            if not (name.startswith("word/") and name.endswith(".xml")):
                continue
            for item in ET.fromstring(package.read(name)).iter():
                tag = item.tag.rsplit("}", 1)[-1]
                if (tag in {"ins", "del", "delText", "delInstrText", "cellIns", "cellDel",
                            "cellMerge", "conflictIns", "conflictDel", "tblGridChange", "numberingChange"}
                        or tag.endswith("PrChange") or tag.startswith(("moveFrom", "moveTo",
                            "customXmlInsRange", "customXmlDelRange", "customXmlMove"))):
                    raise SystemExit(f"FAIL: {path.name} still contains {tag} in {name}")
        body = ET.fromstring(package.read("word/document.xml")).find(W + "body")
        sections = [block(n) for n in body]
        for name in ("word/header1.xml", "word/footer1.xml"):
            sections.append("".join(ET.fromstring(package.read(name)).itertext()))
        return sections


def verify(action, source, control, result):
    raw = read_doc(HERE / source, "none")
    baseline = read_doc(control, "none")
    # Word for Mac appends a paragraph after the last table on an ordinary
    # save. Allow it only if the corresponding unedited control also has it.
    check(baseline == raw or baseline == raw + [("", [])], f"{control.name} differs from {source}")
    expected, actual = saved(control), saved(result)
    check(len(expected) == len(actual), f"{action}: different number of document elements")
    for i, (a, b) in enumerate(zip(expected, actual)):
        check(a == b, f"{action}: content or formatting differs at element {i} in {result.name}")
    print(f"PASS {action} matches {source}, {len(raw)} source blocks, no remaining revisions")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ("original_control", "revised_control", "accepted", "rejected"):
        parser.add_argument(arg, type=Path)
    args = parser.parse_args()
    verify("Accept All", "revised.docx", args.revised_control, args.accepted)
    verify("Reject All", "original.docx", args.original_control, args.rejected)
