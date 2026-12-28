"""Independent presentation checks for each entry in this fixture's edit ledger."""
from collections import defaultdict
from difflib import SequenceMatcher
import re
import xml.etree.ElementTree as ET
from zipfile import ZipFile

W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"
NORMALIZED = {"Case only", "Space only", "Format only"}


def require(ok, edit, reason):
    if not ok:
        raise SystemExit(f"FAIL: {edit} {reason}")


def readings(p, reverse):
    """Return each source reading and one flag per marked character, in ledger order."""
    old, new = [], []
    for node in p:
        if node.tag == W + "pPr":
            continue
        text = "".join((t.text or "") if t.tag in (W + "t", W + "delText")
                       else "\n" if t.tag == W + "br" else "" for t in node.iter())
        added = node.tag in (W + "ins", W + "moveTo")
        removed = node.tag in (W + "del", W + "moveFrom")
        if not added:
            old.extend((c, removed) for c in text)
        if not removed:
            new.extend((c, added) for c in text)
    return (new, old) if reverse else (old, new)


def common_chars(e):
    """Locate expected unchanged text from the short, isolated ledger strings."""
    a, b = e["before"], e["after"]
    if e["operation"] == "Format only":
        return
    if e["operation"] == "Case only":
        yield from ((i, i) for i in range(len(a)) if a[i] == b[i] != " ")
        return
    # Align words and punctuation independently of the Go paragraph alignment.
    # Compare quantities by place, and retain the stem of day/days in E500.
    tokens = [list(re.finditer(r"\d+|[^\W\d_]+|\S", text)) for text in (a, b)]

    def key(m):
        word = m.group()
        return "#" if word.isdigit() else "day" if word == "days" else word

    matcher = SequenceMatcher(None, *([key(m) for m in side] for side in tokens), autojunk=False)
    for i, j, size in matcher.get_matching_blocks():
        for k in range(size):
            x, y = tokens[0][i+k], tokens[1][j+k]
            for pos, (u, v) in enumerate(zip(x.group(), y.group())):
                if u == v:
                    yield x.start()+pos, y.start()+pos


def check_span(e, left, right, x, y):
    """Check exact offsets plus the one interchangeable boundary space on either end."""
    a, b = e["before"], e["after"]
    label = e["id"]
    common = list(common_chars(e))
    for side, (reading, start, value) in enumerate(((left, x, a), (right, y, b))):
        actual = reading[start:start+len(value)]
        require("".join(c for c, _ in actual) == value, label, "ledger offset or reading")
        kept = [i for i, (c, marked) in enumerate(actual) if not marked and c != " "]
        require(kept == [pair[side] for pair in common], label, f"unexpected markup in {value!r}")

    # The same space can come before or after a one-sided word edit. Count
    # preserved spaces between successive anchors without picking one copy.
    prev_x, prev_y = max(0, x-1), max(0, y-1)
    for dx, dy in common + [(len(a)+1, len(b)+1)]:
        parts = left[prev_x:x+dx], right[prev_y:y+dy]
        texts = ["".join(c for c, _ in part) for part in parts]
        # Include only whitespace from the margin outside this edit.
        if prev_x < x and texts[0][:1] != " " and x > 0:
            texts = [s[1:] for s in texts]
        if dx > len(a) and x+len(a) < len(left) and left[x+len(a)][0] != " ":
            texts = [s[:-1] for s in texts]
        while all(s.startswith(" ") for s in texts):
            texts = [s[1:] for s in texts]
        while all(s.endswith(" ") for s in texts):
            texts = [s[:-1] for s in texts]
        for part, text in zip(parts, texts):
            require(sum(c == " " and marked for c, marked in part) == text.count(" "),
                    label, "unnecessary or split space revision")
        prev_x, prev_y = x+dx+1, y+dy+1


def check_paragraph(edits, p, reverse, ignored):
    left, right = readings(p, reverse)
    if ignored:
        require(not any(m for _, m in left+right), edits[0]["id"], "normalized edit marked")
        return
    delta, end = 0, 0
    for e in edits:
        x = int(e["originalOffset"])
        y = x + delta
        require(x >= end, e["id"], "overlapping edits")
        for block, shift in ((left, 0), (right, delta)):
            for i in range(end, x):
                c, marked = block[i+shift]
                require(not marked or (c == " " and i in (end, x-1)), e["id"], "changed context")
        check_span(e, left, right, x, y)
        delta += len(e["after"]) - len(e["before"])
        end = x + len(e["before"])
    for block, start in ((left, end), (right, end+delta)):
        for i, (c, marked) in enumerate(block[start:]):
            require(not marked or (i == 0 and c == " "), edits[-1]["id"], "marked text after final edit")


def check_table(edits, table, reverse):
    cells, removed, added = {}, {}, {}
    for e in edits:
        coords = tuple(map(int, re.findall(r"\d+", e["details"])))
        if e["operation"] == "Edit cell":
            cells[coords] = e
        elif e["operation"] == "Delete row":
            removed[coords[0]] = e
        else:
            added[coords[0]] = e
    old = new = 0
    for tr in table.findall(W + "tr"):
        added_row = tr.find(W + "trPr/" + W + "ins") is not None
        removed_row = tr.find(W + "trPr/" + W + "del") is not None
        if reverse:
            added_row, removed_row = removed_row, added_row
        old += not added_row
        new += not removed_row
        data = [readings(cell.find(W + "p"), reverse) for cell in tr.findall(W + "tc")]
        if added_row or removed_row:
            e = added.pop(new, None) if added_row else removed.pop(old, None)
            require(e, edits[0]["section"], f"unexpected row at {old}/{new}")
            row = [pair[int(added_row)] for pair in data]
            value = " / ".join("".join(c for c, _ in cell) for cell in row)
            require(value == e["after" if added_row else "before"] and all(m for cell in row for _, m in cell),
                    e["id"], "row content or markup")
        else:
            for col, (left, right) in enumerate(data, 1):
                e = cells.pop((old, col), None)
                if e:
                    check_span(e, left, right, 0, 0)
                else:
                    require(not any(m for _, m in left+right), edits[0]["section"],
                            f"unchanged cell {old}/{col} marked")
    require(not (added or removed or cells), edits[0]["section"], "missing row or cell revision")


def audit(redline, report, edits, reverse):
    """Map all ledger entries to the actual Word blocks, including both halves of moves."""
    with ZipFile(redline) as archive:
        body = ET.fromstring(archive.read("word/document.xml")).find(W + "body")
    index = {}
    for i, op in enumerate(report["changes"]):
        pair = op["leftIndex"], op["rightIndex"]
        index[pair[::-1] if reverse else pair] = (i, op["kind"])
    moves = [e for e in edits if e["operation"] == "Move paragraph"]
    require(report["stats"].get("moves") == len(moves) == 6, "ledger", "incorrect move count")
    names = set()
    for e in moves:
        a, b = int(e["leftIndex"]), int(e["rightIndex"])
        endpoints = [(index[a, -1][0], b), (index[-1, b][0], a)]
        if reverse:
            endpoints.reverse()
        pair = []
        for (i, other), tag in zip(endpoints, ("moveFrom", "moveTo")):
            key = "movedFrom" if tag == "moveFrom" else "movedTo"
            spans = report["changes"][i].get(key, [])
            require(len(spans) == 1 and spans[0]["otherBlock"] == other and spans[0]["start"] == 0 and
                    spans[0]["end"] == len(e["before"].encode()), e["id"], "incorrect move range")
            p = body[i]
            start, end = p.find(W + tag + "RangeStart"), p.find(W + tag + "RangeEnd")
            require(start is not None and end is not None and start.get(W+"id") == end.get(W+"id")
                    and start.get(W+"name") and p.find(W + tag) is not None, e["id"], "Word move markup")
            pair.append((spans[0]["id"], start.get(W+"name")))
        require(pair[0] == pair[1] and pair[0][1] not in names, e["id"], "unpaired move")
        names.add(pair[0][1])
    groups = defaultdict(list)
    for e in edits:
        a, b = (int(e[k] or -1) for k in ("leftIndex", "rightIndex"))
        if e["operation"] == "Move paragraph":
            groups[a, -1].append(e)
            groups[-1, b].append(e)
        else:
            groups[a, b].append(e)
    results = defaultdict(list)
    for pair, group in groups.items():
        label = group[0]["id"]
        require(pair in index, label, f"missing alignment {pair}")
        i, kind = index.pop(pair)
        p = body[i]
        ignored = report["engine"] == "text" and group[0]["operation"] in NORMALIZED
        if -1 in pair:
            added = pair[0] == -1
            marker = "ins" if added != reverse else "del"
            require(kind == ("insert" if marker == "ins" else "delete") and
                    p.find(W + "pPr/" + W + "rPr/" + W + marker) is not None, label, "paragraph break")
            text = readings(p, reverse)[int(added)]
            require("".join(c for c, _ in text) == group[0]["after" if added else "before"] and
                    all(m for _, m in text), label, "paragraph content or markup")
        elif p.tag == W + "tbl":
            check_table(group, p, reverse)
        else:
            require(kind == ("keep" if ignored else "modify"), label, "paragraph classification")
            check_paragraph(group, p, reverse, ignored)
        for e in group:
            results[e["id"]].append(str(i))
    require(all(k == "keep" for _, k in index.values()), "ledger", "unexplained change")
    require(len(results) == len(edits) == 500, "ledger", "missing or duplicate IDs")
    return {key: "/".join(value) for key, value in results.items()}
