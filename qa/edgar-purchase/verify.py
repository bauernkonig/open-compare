"""Run the EDGAR fixture against a built Open Compare CLI. Python 3.9+."""
import csv
import json
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET
import zipfile
from pathlib import Path

from presentation import NORMALIZED, audit, readings

HERE = Path(__file__).resolve().parent
INPUTS = [HERE / name for name in ("original.docx", "revised.docx")]
W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"
MC = "{http://schemas.openxmlformats.org/markup-compatibility/2006}"


def check(ok, message):
    if not ok:
        raise SystemExit(f"FAIL: {message}")


def compatibility(path):
    """Word resolves mc:Ignorable even when a prefix has no elements."""
    bindings = {}
    with zipfile.ZipFile(path) as package, package.open("word/document.xml") as document:
        for event, value in ET.iterparse(document, events=("start-ns", "start")):
            if event == "start-ns":
                prefix, uri = value
                bindings[prefix] = uri
            else:
                names = value.get(MC + "Ignorable", "").split()
                for name in names:
                    check(name in bindings, f"{path.name} undeclared mc:Ignorable prefix {name}")
                return {name: bindings[name] for name in names}


def read_doc(path, skip):
    """Read this fixture's paragraphs and simple grids, projecting one revision view."""
    with zipfile.ZipFile(path) as archive:
        body = ET.fromstring(archive.read("word/document.xml")).find(W + "body")

    def paragraph(p):
        text, emphasis = [], []
        for node in p:
            if (node.tag == W + skip or skip == "ins" and node.tag == W + "moveTo"
                    or skip == "del" and node.tag == W + "moveFrom"):
                continue
            for run in node.iter(W + "r"):
                attrs = tuple(k for k in ("b", "i", "u")
                              if run.find(W + "rPr/" + W + k) is not None)
                for part in run:
                    if part.tag in (W + "t", W + "delText"):
                        value = part.text or ""
                    elif part.tag == W + "br":
                        value = "\n"
                    else:
                        continue
                    text.append(value)
                    emphasis.extend([attrs] * len(value))
        return "".join(text), emphasis

    blocks = []
    for node in body:
        if node.tag == W + "p":
            if node.find(W + "pPr/" + W + "rPr/" + W + skip) is None:
                blocks.append(paragraph(node))
        elif node.tag == W + "tbl":
            rows = []
            for row in node.findall(W + "tr"):
                if row.find(W + "trPr/" + W + skip) is not None:
                    continue
                cells = []
                for cell in row.findall(W + "tc"):
                    cells.append("\n".join(paragraph(p)[0] for p in cell.findall(W + "p")))
                rows.append("\t".join(cells))
            blocks.append(("\n".join(rows), None))
    return blocks


def layout(path, skip):
    """Direct clause indents and schedule banding in this fixture."""
    with zipfile.ZipFile(path) as archive:
        body = ET.fromstring(archive.read("word/document.xml")).find(W + "body")
    indents, shading = [], []
    for p in body.findall(W + "p"):
        if p.find(f"{W}pPr/{W}rPr/{W}{skip}") is None:
            ind = p.find(f"{W}pPr/{W}ind")
            indents.append(ind.attrib if ind is not None else {})
    for row in body.iter(W + "tr"):
        if row.find(f"{W}trPr/{W}{skip}") is not None:
            continue
        for cell in row.findall(W + "tc"):
            props = cell.find(W + "tcPr")
            old = props.find(f"{W}tcPrChange/{W}tcPr")
            if skip == "ins" and old is not None:
                props = old
            shading.append(props.find(W + "shd").attrib)
    return indents, shading


def check_replacements(body, reverse):
    # A shared interword space must not split a replacement (E003).
    for i, p in enumerate(body.iter(W + "p")):
        after_insert = False
        for node in p:
            if node.tag == W + "r":
                text = "".join(node.itertext())
                if text and not text.strip(" \u00a0"):
                    continue
            check(not (after_insert and node.tag == W + "del"),
                  f"insertion before end of deleted phrase in paragraph {i}")
            after_insert = node.tag == W + "ins"

    def replacement(before, after):
        if reverse:
            before, after = after, before
        return f"[-{before}][+{after}]"

    wrappers = {W + "del": "[-{}]", W + "ins": "[+{}]"}

    def markup(p):
        return "".join(wrappers.get(n.tag, "{}").format("".join(n.itertext())) for n in p)

    # All six occurrences, including two in the same paragraph.
    phrase = replacement("pursuant to", "in accordance with")
    check(sum(markup(p).count(phrase) for p in body.iter(W + "p")) == 6,
          "incorrect multiword replacement or surrounding spaces")

    # E009 and E010 share the Additional Investment Right definition.
    marked = markup(body[7])
    check("$1,0" + replacement("00", "25") in marked, "price changed an unchanged digit")
    ordinal = replacement("thirtieth", "forty-fifth") + " (" + replacement("30", "45") + "th)"
    check(ordinal in marked, "ordinal split the written number or changed the suffix")


def run(cli, folder, engine, inputs, original, revised, edits, reverse=False):
    redline = folder / (engine + ".docx")
    result = subprocess.run([cli, "--format=json", "--engine=" + engine,
                             "--out", redline, *inputs], capture_output=True, timeout=60)
    check(result.returncode == 1, f"{engine} exit {result.returncode} {result.stderr!r}")
    report = json.loads(result.stdout)
    check(report["engine"] == engine and report["differ"], "incorrect engine or equality")
    check(compatibility(redline) == compatibility(inputs[0]), "changed Word compatibility bindings")
    with zipfile.ZipFile(redline) as archive:
        body = ET.fromstring(archive.read("word/document.xml")).find(W + "body")
    check_replacements(body, reverse)
    reviewed = audit(redline, report, edits, reverse)
    ops = report["changes"]
    for side, expected in [("left", original), ("right", revised)]:
        indexed = [(op[side+"Index"], op[side+"Text"]) for op in ops if op[side+"Index"] >= 0]
        check(indexed == [(i, b[0]) for i, b in enumerate(expected)], side+" report order/text")

    ignored = [(int(e["leftIndex"]), int(e["rightIndex"])) for e in edits if e["operation"] in NORMALIZED]
    check(len(ignored) == 22, "normalized controls")
    if reverse:
        ignored = [(r, l) for l, r in ignored]
    kept = {op["leftIndex"] for op in ops if op["kind"] == "keep"}
    if engine == "text":
        revised = revised.copy()
        for left, right in ignored:
            check(left in kept, f"normalized block {left} was flagged")
            revised[right] = original[left]
    else:
        check(kept.isdisjoint(left for left, _ in ignored), "missed structural edit")
        for skip, source in zip(("ins", "del"), inputs):
            check(layout(redline, skip) == layout(source, "none"),
                  f"indentation or row shading mismatch removing {skip}")

    for skip, expected in [("ins", original), ("del", revised)]:
        actual = read_doc(redline, skip)
        check(len(actual) == len(expected), f"{engine} block count after removing {skip}")
        for i, ((text, style), (want, emphasis)) in enumerate(zip(actual, expected)):
            check(text == want, f"{engine} removing {skip}, text/grid mismatch in block {i}")
            if engine == "structural":
                check(style == emphasis, f"emphasis mismatch removing {skip}, block {i}")

    stats = report["stats"]
    counts = tuple(stats[k] for k in ("kept", "modified", "inserted", "deleted"))
    baseline = (75, 192, 27, 14) if engine == "structural" else (97, 170, 27, 14)
    direction = "reverse" if reverse else "forward"
    if reverse:
        baseline = (baseline[0], baseline[1], baseline[3], baseline[2])
    check(counts == baseline, f"{engine} {direction} alignment change {counts} vs {baseline}")
    print(f"PASS {engine} {direction}  {len(reviewed)} edits  kept/modified/inserted/deleted {counts}")
    # Compare exact marked positions, including spaces. Two scripts can
    # reconstruct the same words but mark different copies of a repeated word.
    pairs = {}
    for i, op in enumerate(ops):
        if op["kind"] in ("keep", "modify"):
            pair = (op["leftIndex"], op["rightIndex"])
            pairs[pair[::-1] if reverse else pair] = (
                [readings(p, reverse) for p in body[i].iter(W + "p")]
                if op["kind"] == "modify" else None
            )
    return pairs


def main():
    if len(sys.argv) != 2:
        raise SystemExit("Usage: python3 verify.py /path/to/opencompare")
    cli = Path(sys.argv[1]).resolve(strict=True)
    with (HERE / "edits.csv").open(encoding="utf-8-sig", newline="") as f:
        edits = list(csv.DictReader(f))
    a, b = [read_doc(path, "none") for path in INPUTS]
    with tempfile.TemporaryDirectory() as temp:
        for engine in ("structural", "text"):
            for path in INPUTS:
                same = subprocess.run([cli, "--quiet", "--engine=" + engine, path, path],
                                      timeout=60)
                check(same.returncode == 0, f"{engine} self-comparison {path.name}")
            forward = run(cli, Path(temp), engine, INPUTS, a, b, edits)
            reverse = run(cli, Path(temp), engine, INPUTS[::-1], b, a, edits, reverse=True)
            check(forward.keys() == reverse.keys(),
                  f"{engine} paired different blocks when inputs were reversed")
            for pair in forward:
                check(forward[pair] == reverse[pair],
                      f"{engine} marked different characters when reversing block pair {pair}")


if __name__ == "__main__":
    main()
