"""Convert a validated Study4 IELTS archive to the nested Go IELTS document."""

import hashlib
import re
from pathlib import Path

from study4_content import collapsed, has_class, nodes, one, question_number, text, transcript_lines, walk
from study4_ielts_source import source_skill, validate_ielts_export

SAFE_TAGS = set("div p span b strong i em u br ul ol li table thead tbody tfoot tr td th img h1 h2 h3 h4 h5 h6 sup sub".split())


def context_block(node, asset_ids):
    if "text" in node:
        return {"tag": "text", "text": node["text"]}
    tag = node.get("tag")
    if tag == "table" and any(child.get("tag") == "caption" for child in node.get("children", [])):
        captions = [
            context_block(grandchild, asset_ids)
            for child in node["children"]
            if child.get("tag") == "caption"
            for grandchild in child.get("children", [])
        ]
        rest = [context_block(child, asset_ids) for child in node["children"] if child.get("tag") != "caption"]
        table_block = {"tag": "table"}
        if rest:
            table_block["children"] = rest
        return {"tag": "div", "children": [*captions, table_block]}
    if tag == "caption":
        tag = "p"
    if tag not in SAFE_TAGS:
        raise ValueError(f"Unsupported source context tag: {tag}")
    block = {"tag": tag}
    if tag == "img":
        block["assetId"] = asset_ids[node["asset"]]
        if node.get("alt"):
            block["alt"] = node["alt"]
    for source, target in (("colspan", "colSpan"), ("rowspan", "rowSpan")):
        if source in node:
            span = int(node[source])
            if span < 1:
                raise ValueError("Invalid table cell span")
            block[target] = span
    if node.get("children"):
        block["children"] = [context_block(child, asset_ids) for child in node["children"]]
    return block


def answer_variants(source):
    """Expand only explicit optional fragments and source alternative notation."""
    alternatives = re.split(r"\s*\[OR\]\s*", source, flags=re.I)
    values = []
    for alternative in alternatives:
        alternative = re.sub(r"/{2,}", "/", alternative)
        # Handle Study4 shorthand where '/' separates whole-phrase reductions
        # (e.g. "more disposable incomes/disposable incomes/incomes").
        slash_parts = [part.strip() for part in alternative.split("/")]
        if len(slash_parts) > 1 and " " in slash_parts[0] and all(part and part in slash_parts[0] for part in slash_parts[1:]):
            pending = list(slash_parts)
        else:
            # Keep whitespace inside (...) attached to its token so forms like
            # "25 per( )cent/%" split slashes before expanding optional spaces.
            tokens = re.findall(r"(?:\([^)]*\)|\S)+", alternative)
            slash_tokens = [tok for tok in tokens if "/" in tok]
            allow_multi = len(slash_tokens) > 1 and any(
                any(re.fullmatch(r"\d+(?:\.\d+)?", part) for part in tok.split("/"))
                for tok in slash_tokens
            )
            if len(slash_tokens) > 1 and not allow_multi:
                raise ValueError(f"Ambiguous answer alternative: {source}")
            pending = [""]
            for token in tokens:
                choices = token.split("/") if "/" in token else [token]
                if any(not c for c in choices):
                    raise ValueError(f"Ambiguous answer alternative: {source}")
                pending = [f"{prev} {c}".strip() for prev in pending for c in choices]
        while pending:
            candidate = pending.pop(0)
            optional = re.search(r"\(([^()]*)\)", candidate)
            if optional:
                # Empty "()" in Study4 means optional space (e.g. "per()cent").
                expansions = ("", " ") if optional[1] == "" else ("", optional[1])
                # Prepend expansions in order so left-hand slash alternatives keep source order.
                pending = [candidate[:optional.start()] + suffix + candidate[optional.end():] for suffix in expansions] + pending
                continue
            value = " ".join(candidate.split())
            if not value or any(c in value for c in "()[]/"):
                raise ValueError(f"Unresolved source answer notation: {source}")
            if value not in values:
                values.append(value)
    return values


def group_type(instruction):
    value = instruction.lower()
    if "yes" in value and "no" in value and "not given" in value:
        return "yes_no_not_given"
    if "true" in value and "not given" in value:
        return "true_false_not_given"
    if "label the diagram" in value:
        if any(w in value for w in ("one word", "no more than", "from the text", "from the passage")):
            return "diagram_completion"
        return "diagram_labeling"
    for phrase, kind in (("complete the diagram", "diagram_completion"),
                         ("correct heading", "matching_headings"),
                         ("complete the table", "table_completion"), ("complete the notes", "note_completion"),
                         ("complete the sentences", "sentence_completion"),
                         ("complete the flow chart", "flow_chart_completion"),
                         ("complete the flow-chart", "flow_chart_completion"),
                         ("complete the flowchart", "flow_chart_completion"),
                         ("complete the summary", "summary_completion"), ("answer the questions", "short_answer"),
                         ("choose the correct letter", "multiple_choice"), ("choose the appropriate letter", "multiple_choice"),
                         ("write the correct letter, a, b, c", "multiple_choice"),
                         ("which paragraph", "matching_information"),
                         ("which section", "matching_information"), ("which advertisement", "matching_information"),
                         ("which places", "matching_information"), ("in the following situations", "matching_information"),
                         ("mentions each", "matching_information"), ("for which ", "matching_information"),
                         ("belong to", "matching_information"), ("look at the ", "matching_information")):
        if phrase in value:
            return kind
    if any(phrase in value for phrase in (
        "match each", "matches each", "match the statements", "choose four answers", "choose six answers",
        "choose two correct letters", "choose three correct letters", "choose two letters",
        "which two of the following", "which three of the following",
        "complete each sentence with the correct ending", "classify the following",
        "most suitable", "who will be responsible",
    )):
        return "matching"
    if any(phrase in value for phrase in ("choose one word", "choose only one word", "choose no more than", "write no more than")):
        return "note_completion"
    raise ValueError(f"Unrecognized IELTS question group: {instruction[:100]}")


ROMAN_UPPER = ["I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"]
ROMAN_LOWER = [r.lower() for r in ROMAN_UPPER]


def shared_options(contexts, kind):
    options = []
    for ctx in contexts:
        for node in walk(ctx):
            if node.get("tag") in {"p", "li"}:
                match = re.fullmatch(r"([A-Z]|[ivx]+|[IVX]+)\.\s+(.+)", text(node), re.S)
                if match:
                    options.append({"key": match[1], "text": match[2].strip()})
            elif node.get("tag") == "tr":
                cells = [c for c in node.get("children", []) if c.get("tag") in {"td", "th"}]
                if len(cells) == 2:
                    key_match = re.fullmatch(r"([A-Z]|[ivx]+|[IVX]+)\.?", text(cells[0]).strip())
                    label = text(cells[1]).strip()
                    if key_match and label:
                        options.append({"key": key_match[1], "text": label})
    if not options and kind in {"diagram_labeling", "matching_information", "matching", "matching_headings"}:
        joined = "\n".join(text(c) for c in contexts)
        match = re.search(r"\b([A-Z])\s*[-–]\s*([A-Z])\b", joined)
        roman_upper = re.search(r"\b([IVX]+)\s*[-–]\s*([IVX]+)\b", joined)
        roman_lower = re.search(r"\b([ivx]+)\s*[-–]\s*([ivx]+)\b", joined)
        letter_list = re.search(r"\b([A-Z](?:\s*,\s*[A-Z])*\s*(?:,?\s*(?:and|or)\s*[A-Z]))\b", joined)
        if match and ord(match[1]) < ord(match[2]):
            options = [{"key": chr(code), "text": chr(code)} for code in range(ord(match[1]), ord(match[2]) + 1)]
        elif roman_upper and roman_upper[1] in ROMAN_UPPER and roman_upper[2] in ROMAN_UPPER:
            start, end = ROMAN_UPPER.index(roman_upper[1]), ROMAN_UPPER.index(roman_upper[2])
            options = [{"key": r, "text": r} for r in ROMAN_UPPER[start:end + 1]]
        elif roman_lower and roman_lower[1] in ROMAN_LOWER and roman_lower[2] in ROMAN_LOWER:
            start, end = ROMAN_LOWER.index(roman_lower[1]), ROMAN_LOWER.index(roman_lower[2])
            options = [{"key": r, "text": r} for r in ROMAN_LOWER[start:end + 1]]
        elif letter_list:
            letters = re.findall(r"[A-Z]", letter_list[1])
            options = [{"key": ch, "text": ch} for ch in letters]
        else:
            raise ValueError("Missing explicit letter range in source instructions")
    if kind in {"yes_no_not_given", "true_false_not_given"}:
        values = ["YES", "NO", "NOT GIVEN"] if kind.startswith("yes") else ["TRUE", "FALSE", "NOT GIVEN"]
        options = [{"key": value, "text": value} for value in values]
    if len({option["key"] for option in options}) != len(options):
        raise ValueError("Duplicate shared option key")
    return options


def make_question(wrapper, prefix, kind, options):
    source = one(nodes(wrapper, "question-wrapper"), "IELTS question")
    number = question_number(source)
    answer = one([text(n).split(":", 1)[1].strip() for n in walk(source)
                  if has_class(n, "text-success") and text(n).startswith("Đáp án đúng:")], "explicit IELTS answer")
    choices = []
    form_checks = nodes(source, "form-check")
    for choice in form_checks:
        control = one([n for n in walk(choice) if n.get("tag") == "input"], "option input")
        label = text(one([n for n in walk(choice) if n.get("tag") == "label"], "option label"))
        key = control["value"]
        if label == key and kind in {"yes_no_not_given", "true_false_not_given"}:
            choices.append({"key": key, "text": label})
            continue
        if not label.startswith(key + "."):
            raise ValueError("Source option label/key mismatch")
        choices.append({"key": key, "text": label[len(key) + 1:].strip()})
    choices = choices or options
    question = {"id": f"{prefix}_q{number}", "questionNumber": number, "sourceAnswer": answer}
    stems = nodes(source, "question-text")
    if stems:
        question["stem"] = text(one(stems, "question stem"))
    if kind in {"short_answer", "note_completion", "table_completion", "summary_completion", "sentence_completion", "flow_chart_completion", "diagram_completion"}:
        question["correctAnswers"] = answer_variants(answer)
    elif not form_checks and ("/" in answer or "+" in answer):
        if "+" in answer and "/" not in answer:
            parts = [part.strip() for part in answer.split("+") if part.strip()]
            if not parts:
                raise ValueError(f"Unresolved source answer notation: {answer}")
            question["correctAnswers"] = parts
        else:
            question["correctAnswers"] = answer_variants(answer)
    else:
        if answer not in {option["key"] for option in choices}:
            raise ValueError(f"Question {number}: correct key missing from options")
        question.update({"options": choices, "correctKey": answer})
    explanations = nodes(wrapper, "question-explanation-wrapper")
    if explanations:
        question["explanation"] = text(collapsed(one(explanations, "question explanation")))
    return question


def outer_contexts(part):
    if has_class(part, "question-group-wrapper"):
        return []
    if has_class(part, "context-content"):
        return [part]
    return [ctx for child in part.get("children", []) for ctx in outer_contexts(child)]


def build_content(data, test_root, *, category_slug, test_slug, sub_type):
    validate_ielts_export(data)
    if sub_type not in {"academic", "general_training"}:
        raise ValueError("IELTS subtype must be explicitly selected")
    for slug in (category_slug, test_slug):
        if not re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", slug):
            raise ValueError("Expected lowercase hyphenated category/test slugs")
    test_root = Path(test_root).resolve()
    prefix = f"{category_slug}/{test_slug}"
    parts = [part for root in data["content"] for part in nodes(root, "test-questions-wrapper")]
    labels = {}
    for index, part in enumerate(parts, 1):
        for node in walk(part):
            if node.get("asset"):
                labels.setdefault(node["asset"], f"section-{index}")
    assets, prepared, asset_ids = [], [], {}
    for index, asset in enumerate(data["assets"], 1):
        if asset.get("status") != "downloaded" or not asset.get("localPath"):
            raise ValueError("IELTS publisher requires retained, downloaded local media")
        path = (test_root / asset["localPath"]).resolve()
        if not path.is_relative_to(test_root) or not path.is_file():
            raise ValueError("Media path is outside the source archive or missing")
        with path.open("rb") as stream:
            if hashlib.file_digest(stream, "sha256").hexdigest() != asset["sha256"]:
                raise ValueError("Source media SHA-256 mismatch")
        folder = "audio" if asset["kind"] == "audio" else "images"
        name = f"{test_slug}-{labels[asset['id']]}"
        if asset["kind"] == "image":
            name += f"-image-{index:02d}"
        key = f"{prefix}/{folder}/{name}{path.suffix.lower()}"
        identity = f"ielts/{key}"
        asset_ids[asset["id"]] = identity
        assets.append({"sourceId": identity, "type": asset["kind"], "sha256": asset["sha256"]})
        prepared.append({"path": path, "key": key, "sha256": asset["sha256"], "contentType": asset["contentType"]})
    content = {"schemaVersion": "1.0.0", "testId": test_slug,
               "title": data["source"]["title"].removeprefix("Đáp án chi tiết: ").removesuffix(" - STUDY4"),
               "skill": source_skill(data), "subType": sub_type, "sections": [], "assets": assets}
    for index, part in enumerate(parts, 1):
        section = {"sectionNumber": index, "title": f"Section {index}", "passages": [], "questionGroups": []}
        outer = outer_contexts(part)
        for ctx in outer:
            if has_class(ctx, "context-audio"):
                ids = {asset_ids[n["asset"]] for n in walk(ctx) if n.get("asset")}
                section["audioAssetId"] = one(list(ids), "section audio")
            elif not has_class(ctx, "context-transcript"):
                paragraphs = [n for n in walk(ctx) if n.get("tag") in {"p", "li"}]
                pid = f"{test_slug}_s{index}_passage"
                if section["passages"]:
                    pid = f"{pid}_{len(section['passages']) + 1}"
                section["passages"].append({"id": pid,
                    "content": [{"id": f"s{index}_p{j}", "text": text(n)} for j, n in enumerate(paragraphs, 1)]})
        if content["skill"] == "listening":
            english, vietnamese = transcript_lines(part)
            if not english or vietnamese:
                raise ValueError("Missing or unsupported bilingual transcript; preserve source for review")
            section["transcript"] = [{"id": f"s{index}_t{j}", "text": line} for j, line in enumerate(english, 1)]
        for group_index, source in enumerate(nodes(part, "question-group-wrapper"), 1):
            contexts = nodes(source, "context-content")
            instruction = "\n".join(text(ctx) for ctx in contexts)
            kind = group_type(instruction)
            options = shared_options(contexts, kind)
            wrappers = nodes(source, "question-item-wrapper")
            if not wrappers:
                raise ValueError("Missing question item/explanation boundaries")
            group = {"id": f"{test_slug}_s{index}_g{group_index}", "type": kind,
                     "instructions": instruction.split("\n", 1)[0],
                     "context": [context_block(ctx, asset_ids) for ctx in contexts],
                     "questions": [make_question(w, test_slug, kind, options) for w in wrappers]}
            section["questionGroups"].append(group)
        content["sections"].append(section)
    questions = [q for s in content["sections"] for g in s["questionGroups"] for q in g["questions"]]
    if [q["questionNumber"] for q in questions] != list(range(1, 41)):
        raise ValueError("Conversion changed source question coverage")
    return content, prepared
