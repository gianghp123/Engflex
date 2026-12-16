"""Build the preinstalled dictionary from WordNet + CMUdict (Task 5 core).

Offline pipeline: the runtime lookup never calls out. Inputs are fetched once
into scripts/data/lexicon/ (gitignored), verified by SHA-256, and parsed with
the stdlib only. Task 6 adds content extraction + the DB upsert CLI.
"""

from __future__ import annotations

import argparse
import gzip
import hashlib
import json
import os
import re
import sqlite3
import sys
import urllib.request
import xml.etree.ElementTree as ET
from pathlib import Path

WORDNET_URL = "https://en-word.net/static/english-wordnet-2024.xml.gz"  # CC BY 4.0
WORDNET_SHA256 = "e1f633b0a93758cae34ea27c44c4dad310a8af2467b155f99dd6673af697e875"

CMUDICT_COMMIT = "74790861f652b15e4ac49015a90074ad62a27690"
CMUDICT_URL = f"https://raw.githubusercontent.com/cmusphinx/cmudict/{CMUDICT_COMMIT}/cmudict.dict"  # BSD-2-Clause
CMUDICT_SHA256 = "81917843c7f44ce2b094ac63873c2c7a4cf802040792c455ba3ca406891c3d22"

# Engclaw's installed English–Vietnamese pack, built from Wiktionary/kaikki
# (CC BY-SA 4.0). Pinned by repository revision and SHA-256; the seed reads its
# `entries` table directly. The project is private, not published.
EN_VI_URL = "https://huggingface.co/datasets/pikann/engclaw-dictionaries/resolve/3201ac44f957b0c902a6d38f2798d44ed59b90ba/packs/pack-en-vi.dict.sqlite"
EN_VI_SHA256 = "a5c1658a7a55bc92a6ee679069220b8d0ba55be805b972a3f57ca2b68f678bab"

DATA_DIR = Path(__file__).resolve().parent / "data" / "lexicon"
WORDNET_PATH = DATA_DIR / "english-wordnet-2024.xml.gz"
CMUDICT_PATH = DATA_DIR / "cmudict.dict"
EN_VI_PATH = DATA_DIR / "pack-en-vi.dict.sqlite"

# LMF part-of-speech codes we can store. Unknown codes are skipped, never
# guessed (the DB's CHECK would reject a guess anyway).
WORDNET_MAP = {"n": "noun", "v": "verb", "a": "adjective", "r": "adverb", "s": "adjective"}

# ARPABET → IPA. Stress digits are stripped; AH0 is the only symbol whose
# quality depends on stress (schwa vs /ʌ/). Our own table, tested verbatim.
ARPABET_TO_IPA = {
    "AA": "ɑ", "AE": "æ", "AH": "ʌ", "AH0": "ə", "AO": "ɔ", "AW": "aʊ",
    "AY": "aɪ", "B": "b", "CH": "tʃ", "D": "d", "DH": "ð", "EH": "ɛ",
    "ER": "ɚ", "EY": "eɪ", "F": "f", "G": "ɡ", "HH": "h", "IH": "ɪ",
    "IY": "iː", "JH": "dʒ", "K": "k", "L": "l", "M": "m", "N": "n",
    "NG": "ŋ", "OW": "oʊ", "OY": "ɔɪ", "P": "p", "R": "ɹ", "S": "s",
    "SH": "ʃ", "T": "t", "TH": "θ", "UH": "ʊ", "UW": "uː", "V": "v",
    "W": "w", "Y": "j", "Z": "z", "ZH": "ʒ",
}

DETAIL_FIELD_CAP = 400
DEFINITION_CAP = 1000
CONTEXTS_CAP = 4
LIST_CAP = 8
PRONUNCIATIONS_CAP = 3

_STRESS = re.compile(r"\d$")


def arpabet_to_ipa(tokens: list[str]) -> str:
    """ARPABET tokens (stress digits allowed) → an IPA string, no slashes."""
    out = []
    for token in tokens:
        raw = token.strip().upper()
        if not raw:
            continue
        if raw == "AH0":
            out.append("ə")
            continue
        phone = _STRESS.sub("", raw)
        if phone == "AH":
            out.append("ʌ")
            continue
        ipa = ARPABET_TO_IPA.get(phone)
        if ipa:
            out.append(ipa)
    return "".join(out)


def _sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _download(url: str, dest: Path, sha256: str, force: bool = False) -> Path:
    dest.parent.mkdir(parents=True, exist_ok=True)
    if dest.exists() and not force and _sha256(dest) == sha256:
        return dest
    tmp = dest.with_suffix(dest.suffix + ".tmp")
    with urllib.request.urlopen(url) as response, tmp.open("wb") as fh:
        while chunk := response.read(1 << 20):
            fh.write(chunk)
    actual = _sha256(tmp)
    if actual != sha256:
        tmp.unlink(missing_ok=True)
        raise SystemExit(f"sha256 mismatch for {url}: expected {sha256}, got {actual}")
    tmp.replace(dest)
    return dest


def fetch_inputs(force: bool = False) -> tuple[Path, Path, Path]:
    """Download (or reuse) all inputs, verifying the pinned hashes."""
    return (
        _download(WORDNET_URL, WORDNET_PATH, WORDNET_SHA256, force=force),
        _download(CMUDICT_URL, CMUDICT_PATH, CMUDICT_SHA256, force=force),
        _download(EN_VI_URL, EN_VI_PATH, EN_VI_SHA256, force=force),
    )


def _open_xml(path: Path):
    path = Path(path)
    with path.open("rb") as fh:
        magic = fh.read(2)
    if magic == b"\x1f\x8b":
        return gzip.open(path, "rb")
    return path.open("rb")


def _text(elem) -> str:
    return (elem.text or "").strip()


def parse_wordnet(path: Path) -> dict[str, dict]:
    path = Path(path)
    """Parse the LMF file into term → {pos, senses[]}.

    Senses are merged across homographs by sense count (ties: document order);
    the primary POS is the entry with the most senses and the primary gloss is
    its first sense. Synonyms are
    the other lemmas sharing a sense's synset; antonyms resolve both sense-level
    and synset-level relations, never guessed.
    """
    synsets: dict[str, dict] = {}
    for _, elem in ET.iterparse(_open_xml(path), events=("end",)):
        if elem.tag != "Synset":
            continue
        sid = elem.get("id", "")
        definition = ""
        examples = []
        antonyms = []
        for child in elem:
            if child.tag == "Definition" and not definition:
                definition = _text(child)
            elif child.tag == "Example":
                text = _text(child)
                if text:
                    examples.append(text)
            elif child.tag == "SynsetRelation" and child.get("relType") == "antonym":
                target = child.get("target")
                if target:
                    antonyms.append(target)
        synsets[sid] = {"definition": definition, "examples": examples, "antonyms": antonyms}
        elem.clear()

    records: dict[str, list[dict]] = {}
    sense_term: dict[str, str] = {}
    synset_terms: dict[str, list[str]] = {}
    for _, elem in ET.iterparse(_open_xml(path), events=("end",)):
        if elem.tag != "LexicalEntry":
            continue
        lemma = elem.find("Lemma")
        if lemma is None:
            elem.clear()
            continue
        term = (lemma.get("writtenForm") or "").strip()
        pos = lemma.get("partOfSpeech") or ""
        if not term:
            elem.clear()
            continue
        senses = []
        for sense in elem.findall("Sense"):
            sid = sense.get("synset") or ""
            sense_id = sense.get("id") or ""
            if sense_id:
                sense_term[sense_id] = term
            if sid:
                synset_terms.setdefault(sid, []).append(term)
            antonyms = []
            for rel in sense.findall("SenseRelation"):
                if rel.get("relType") == "antonym" and rel.get("target"):
                    antonyms.append(rel.get("target"))
            senses.append({"synset": sid, "antonyms": antonyms})
        records.setdefault(term, []).append({"pos": pos, "senses": senses})
        elem.clear()

    parsed: dict[str, dict] = {}
    for term, entries in records.items():
        # Learner-facing primary sense: prefer the POS with the most senses
        # (run/go are verbs, not baseball nouns); ties keep document order.
        # OEWN has no sense-frequency counts in this distribution.
        ordered = sorted(enumerate(entries), key=lambda item: (-len(item[1]["senses"]), item[0]))
        merged_senses = []
        for _, entry in ordered:
            for sense in entry["senses"]:
                meta = synsets.get(sense["synset"], {})
                synonyms = []
                for other in synset_terms.get(sense["synset"], []):
                    if other != term and other not in synonyms:
                        synonyms.append(other)
                antonyms = []
                for target in list(sense["antonyms"]) + list(meta.get("antonyms", [])):
                    resolved = [sense_term[target]] if target in sense_term else synset_terms.get(target, [])
                    for other in resolved:
                        if other != term and other not in antonyms:
                            antonyms.append(other)
                merged_senses.append({
                    "definition": meta.get("definition", ""),
                    "examples": list(meta.get("examples", [])),
                    "synonyms": synonyms[:LIST_CAP],
                    "antonyms": antonyms[:LIST_CAP],
                })
        parsed[term] = {"pos": ordered[0][1]["pos"], "senses": merged_senses}
    return parsed


def parse_cmudict(path: Path) -> dict[str, list[list[str]]]:
    path = Path(path)
    """word (lowercased) → up to 3 ARPABET pronunciations."""
    pronunciations: dict[str, list[list[str]]] = {}
    with path.open("r", encoding="utf-8", errors="replace") as fh:
        for line in fh:
            line = line.split("#", 1)[0].strip()
            if not line or line.startswith(";;;"):
                continue
            parts = line.split()
            if len(parts) < 2:
                continue
            word = re.sub(r"\(\d+\)$", "", parts[0]).lower()
            variants = pronunciations.setdefault(word, [])
            if len(variants) < 3:
                variants.append(parts[1:])
    return pronunciations


def parse_en_vi(path: Path) -> dict[str, dict]:
    """English headword → Vietnamese senses, each with its part of speech.

    Reads the pinned Wiktionary pack's `entries` table. Only display text is
    kept, never HTML; the caller chooses the sense matching WordNet's primary
    POS before falling back to the first sense.
    """
    out: dict[str, dict] = {}
    con = sqlite3.connect(path)
    try:
        for word, content in con.execute("SELECT word, content FROM entries"):
            term = (word or "").strip().lower()
            if not term or term in out:
                continue
            try:
                senses = json.loads(content)
            except (TypeError, json.JSONDecodeError):
                continue
            kept: list[dict] = []
            for sense in senses if isinstance(senses, list) else []:
                definition = (sense.get("definition") or "").strip()
                pos = (sense.get("pos") or "").strip()
                if not definition:
                    continue
                item = {"pos": pos, "definition": definition[:DEFINITION_CAP]}
                if item not in kept:
                    kept.append(item)
            if kept:
                out[term] = {"senses": kept}
    finally:
        con.close()
    return out


def _cap(text: str) -> str:
    text = (text or "").strip()
    return text[:DETAIL_FIELD_CAP]


def _unique_capped(values, cap: int) -> list[str]:
    out: list[str] = []
    for value in values:
        value = _cap(value)
        if value and value not in out:
            out.append(value)
        if len(out) == cap:
            break
    return out


def build_row(term: str, entry: dict, prons: list[list[str]], cefr: str | None, vi: dict | None = None) -> dict:
    """The exact vocabulary_items payload for one term (Task 6 upserts it)."""
    senses = [s for s in entry.get("senses", []) if _cap(s.get("definition", ""))]
    primary = senses[0] if senses else {"definition": "", "examples": [], "synonyms": [], "antonyms": []}

    long_lines = []
    for index, sense in enumerate(senses[1:], start=2):
        line = f"{index}. {_cap(sense['definition'])}"
        if len("\n".join(long_lines + [line])) > DETAIL_FIELD_CAP:
            break
        long_lines.append(line)

    contexts = []
    for sense in senses:
        for example in sense.get("examples", []):
            quote = _cap(example)
            if quote:
                contexts.append({"label": "WordNet", "quote": quote})
            if len(contexts) == CONTEXTS_CAP:
                break
        if len(contexts) == CONTEXTS_CAP:
            break

    synonyms = _unique_capped([s for sense in senses for s in sense.get("synonyms", [])], LIST_CAP)
    antonyms = _unique_capped([s for sense in senses for s in sense.get("antonyms", [])], LIST_CAP)
    override = PRONUNCIATION_OVERRIDES.get(term, {}).get(entry.get("pos", ""))
    chosen_prons = [override] if override else prons
    pronunciations = [ipa for ipa in (arpabet_to_ipa(p) for p in chosen_prons) if ipa][:PRONUNCIATIONS_CAP]

    details: dict = {}
    if pronunciations:
        details["ipa"] = pronunciations[0]
        details["pronunciations"] = pronunciations
    if long_lines:
        details["longDefinition"] = "\n".join(long_lines)
    if contexts:
        details["contexts"] = contexts
    if synonyms:
        details["synonyms"] = synonyms
    if antonyms:
        details["antonyms"] = antonyms
    entry_pos = entry.get("pos", "")
    vi_senses = (vi or {}).get("senses", [])
    ordered_vi = [s for s in vi_senses if s.get("pos") == entry_pos]
    ordered_vi += [s for s in vi_senses if s.get("pos") != entry_pos]
    vi_definitions: list[str] = []
    for sense in ordered_vi:
        definition = (sense.get("definition") or "").strip()
        if definition and definition not in vi_definitions:
            vi_definitions.append(definition)
    if vi_definitions:
        long_lines_vi = []
        for index, definition in enumerate(vi_definitions[1:], start=2):
            line = f"{index}. {_cap(definition)}"
            if len("\n".join(long_lines_vi + [line])) > DETAIL_FIELD_CAP:
                break
            long_lines_vi.append(line)
        if long_lines_vi:
            details["longDefinitionVi"] = "\n".join(long_lines_vi)

    return {
        "term": term,
        "definition": _cap(primary["definition"]),
        "definition_vi": vi_definitions[0][:DEFINITION_CAP] if vi_definitions else "",
        "cefr": cefr,
        "part_of_speech": WORDNET_MAP.get(entry.get("pos", "")),
        "status": "published",
        "details": details,
    }


CEFR_ORDER = ["A1", "A2", "B1", "B2", "C1", "C2"]

# Suppletive forms the suffix rules cannot derive. Same linguistic facts as the
# Go lookup fallback (internal/utils/wordforms.go); kept in sync by intent, not
# by shared code (the seed is a separate offline script).
IRREGULAR = {
    "am": ['be'],
    "is": ['be'],
    "are": ['be'],
    "was": ['be'],
    "were": ['be'],
    "been": ['be'],
    "has": ['have'],
    "had": ['have'],
    "does": ['do'],
    "did": ['do'],
    "done": ['do'],
    "went": ['go'],
    "gone": ['go'],
    "made": ['make'],
    "said": ['say'],
    "saw": ['see'],
    "seen": ['see'],
    "took": ['take'],
    "taken": ['take'],
    "came": ['come'],
    "got": ['get'],
    "gave": ['give'],
    "given": ['give'],
    "knew": ['know'],
    "known": ['know'],
    "thought": ['think'],
    "found": ['find'],
    "told": ['tell'],
    "felt": ['feel'],
    "left": ['leave'],
    "kept": ['keep'],
    "held": ['hold'],
    "brought": ['bring'],
    "bought": ['buy'],
    "wrote": ['write'],
    "written": ['write'],
    "ran": ['run'],
    "sat": ['sit'],
    "stood": ['stand'],
    "spoke": ['speak'],
    "spoken": ['speak'],
    "ate": ['eat'],
    "eaten": ['eat'],
    "children": ['child'],
    "men": ['man'],
    "women": ['woman'],
    "people": ['person'],
    "feet": ['foot'],
    "teeth": ['tooth'],
    "mice": ['mouse'],
    "better": ['good', 'well'],
    "best": ['good', 'well'],
    "worse": ['bad'],
    "worst": ['bad'],
    "spent": ['spend'],
    "sent": ['send'],
    "paid": ['pay'],
    "met": ['meet'],
    "won": ['win'],
    "sold": ['sell'],
    "lost": ['lose'],
    "built": ['build'],
    "caught": ['catch'],
    "taught": ['teach'],
    "fought": ['fight'],
    "drove": ['drive'],
    "driven": ['drive'],
    "broke": ['break'],
    "broken": ['break'],
    "fell": ['fall'],
    "fallen": ['fall'],
    "grew": ['grow'],
    "grown": ['grow'],
    "began": ['begin'],
    "begun": ['begin'],
    "drank": ['drink'],
    "drunk": ['drink'],
    "sang": ['sing'],
    "sung": ['sing'],
    "rang": ['ring'],
    "rung": ['ring'],
    "swam": ['swim'],
    "swum": ['swim'],
    "threw": ['throw'],
    "thrown": ['throw'],
    "flew": ['fly'],
    "flown": ['fly'],
    "drew": ['draw'],
    "drawn": ['draw'],
    "wore": ['wear'],
    "worn": ['wear'],
    "chose": ['choose'],
    "chosen": ['choose'],
    "forgot": ['forget'],
    "forgotten": ['forget'],
    "hid": ['hide'],
    "hidden": ['hide'],
    "rose": ['rise'],
    "risen": ['rise'],
    "shook": ['shake'],
    "shaken": ['shake'],
    "bit": ['bite'],
    "bitten": ['bite'],
    "bled": ['bleed'],
    "dealt": ['deal'],
    "dug": ['dig'],
    "fed": ['feed'],
    "hung": ['hang'],
    "led": ['lead'],
    "rode": ['ride'],
    "ridden": ['ride'],
    "sought": ['seek'],
    "shot": ['shoot'],
    "slept": ['sleep'],
    "slid": ['slide'],
    "stole": ['steal'],
    "stolen": ['steal'],
    "stuck": ['stick'],
    "struck": ['strike'],
    "swept": ['sweep'],
    "swung": ['swing'],
    "wept": ['weep'],
    "woke": ['wake'],
    "woken": ['wake'],
}

# Function words are learned by usage, not defined in a learner dictionary;
# WordNet's first sense is usually a letter/abbreviation ("a" = first letter).
STOPWORDS = {
    "a", "an", "the", "this", "that", "these", "those",
    "i", "you", "he", "she", "it", "we", "they", "me", "him", "her", "us", "them",
    "my", "your", "his", "its", "our", "their",
    "am", "is", "are", "was", "were", "be", "been", "being",
    "do", "does", "did", "doing", "have", "has", "had", "having",
    "will", "would", "shall", "should", "can", "could", "may", "might", "must",
    "to", "of", "in", "on", "at", "for", "with", "from", "by", "about", "as", "into",
    "and", "or", "but", "so", "if", "than", "because", "not", "no",
}

# CMUdict lists heteronyms in an arbitrary order; these match the primary POS
# our sense-count heuristic picks (read=verb, wind=air noun, lead=advantage).
PRONUNCIATION_OVERRIDES = {
    # term -> primary POS -> ARPABET tokens. CMUdict variant order is arbitrary.
    "read": {"v": ["R", "IY1", "D"]},
    "wind": {"n": ["W", "IH1", "N", "D"]},
    "lead": {"n": ["L", "IY1", "D"], "v": ["L", "IY1", "D"]},
    "present": {"v": ["P", "R", "IY0", "Z", "EH1", "N", "T"]},
    "record": {"n": ["R", "EH1", "K", "ER0", "D"], "v": ["R", "AH0", "K", "AO1", "R", "D"]},
    "tear": {"v": ["T", "IH1", "R"], "n": ["T", "EH1", "R"]},
    "close": {"v": ["K", "L", "OW1", "Z"], "a": ["K", "L", "OW1", "S"], "n": ["K", "L", "OW1", "S"]},
    "use": {"n": ["Y", "UW1", "S"], "v": ["Y", "UW1", "Z"]},
    "live": {"a": ["L", "AY1", "V"], "v": ["L", "IH1", "V"]},
    "object": {"n": ["AA1", "B", "JH", "EH0", "K", "T"], "v": ["AH0", "B", "JH", "EH1", "K", "T"]},
}

_DOUBLED_CONSONANT = re.compile(r"([bcdfghjklmnpqrstvwxyz])\1$")


def base_form_candidates(term: str) -> list[str]:
    """Inflection guesses for a content token, most likely first (lookup aid)."""
    word = (term or "").strip().lower()
    if not word:
        return []
    if word in IRREGULAR:
        return list(IRREGULAR[word])
    out: list[str] = []

    def strip(suffix: str, *endings: str) -> None:
        if not word.endswith(suffix):
            return
        stem = word[: -len(suffix)]
        if len(stem) < 2:
            return
        out.extend(stem + ending for ending in endings)

    def undouble(suffix: str) -> None:
        if not word.endswith(suffix):
            return
        stem = word[: -len(suffix)]
        if len(stem) > 2 and _DOUBLED_CONSONANT.search(stem):
            out.append(stem[:-1])

    strip("'s", "")
    strip("ies", "y", "ie")
    strip("ves", "f", "fe")
    strip("es", "e", "")
    strip("s", "")
    strip("ied", "y")
    undouble("ed")
    strip("ed", "e", "")
    undouble("ing")
    if word.endswith("ying"):
        stem = word[:-4]
        if len(stem) >= 1:
            out.append(stem + "ie")
    strip("ing", "e", "")
    strip("ier", "y")
    strip("iest", "y")
    undouble("er")
    strip("er", "e", "")
    undouble("est")
    strip("est", "e", "")

    seen = set()
    result = []
    for candidate in out:
        if candidate != word and candidate not in seen and len(candidate) >= 2:
            seen.add(candidate)
            result.append(candidate)
    return result


def expand_with_base_forms(terms: dict[str, str], wordnet: dict[str, dict]) -> dict[str, str]:
    """Add base headwords for inflected content tokens (runs → run), inheriting
    the token's CEFR so lookup-by-base-form resolves to a real row."""
    expanded = dict(terms)
    for term, cefr in terms.items():
        for base in base_form_candidates(term):
            if base in wordnet and base not in STOPWORDS:
                expanded[base] = assign_lowest_cefr(expanded.get(base), cefr)
    return expanded


def tokenize(text: str) -> list[str]:
    """Learning-content tokens: lowercase, inner apostrophes removed, hyphens
    split. "Don't stop-me." → ["dont", "stop", "me"]."""
    tokens: list[str] = []
    for raw in re.findall(r"[A-Za-z][A-Za-z'-]*", text or ""):
        for part in raw.replace("'", "").split("-"):
            part = part.strip("'-").lower()
            if part:
                tokens.append(part)
    return tokens


def assign_lowest_cefr(current: str | None, seen: str | None) -> str | None:
    """The lowest CEFR level observed for a term (a term met early stays early)."""
    if seen not in CEFR_ORDER:
        return current
    if current not in CEFR_ORDER:
        return seen
    return seen if CEFR_ORDER.index(seen) < CEFR_ORDER.index(current) else current


def extract_content_terms(rows) -> dict[str, str]:
    """rows of (cefr, text) → term → lowest CEFR observed."""
    terms: dict[str, str] = {}
    for cefr, text in rows:
        for token in tokenize(text):
            terms[token] = assign_lowest_cefr(terms.get(token), cefr)
    return terms


def prepare_rows(wordnet: dict[str, dict], terms_cefr: dict[str, str],
                 pronunciations: dict[str, list[list[str]]],
                 vi: dict[str, dict] | None = None) -> tuple[list[dict], int]:
    """Build every WordNet lemma; content CEFR wins, the rest stay unranked."""
    vi = vi or {}
    rows = []
    skipped = 0
    for term in sorted(wordnet):
        if term in STOPWORDS:
            skipped += 1
            continue
        entry = wordnet[term]
        row = build_row(term, entry, pronunciations.get(term, []), terms_cefr.get(term), vi.get(term))
        if not row["definition"]:
            skipped += 1
            continue
        rows.append(row)
    return rows, skipped


def _load_dotenv() -> None:
    """Read apps/api/.env for DATABASE_URL when the caller did not export it."""
    if os.environ.get("DATABASE_URL"):
        return
    env_path = Path(__file__).resolve().parent.parent / ".env"
    if not env_path.exists():
        return
    for line in env_path.read_text(encoding="utf-8").splitlines():
        if line.startswith("DATABASE_URL="):
            os.environ["DATABASE_URL"] = line.split("=", 1)[1].strip().strip('"')
            return


def _walk_strings(value):
    if isinstance(value, str):
        yield value
    elif isinstance(value, dict):
        for item in value.values():
            yield from _walk_strings(item)
    elif isinstance(value, list):
        for item in value:
            yield from _walk_strings(item)


def content_rows(conn):
    """Yield (cefr, text) from published lessons, stories and videos."""
    with conn.cursor() as cur:
        cur.execute("""
            SELECT l.cefr_level, la.config
            FROM lesson_activities la
            JOIN lessons l ON l.id = la.lesson_id
            WHERE l.status = 'published'
        """)
        for cefr, config in cur.fetchall():
            if isinstance(config, str):
                try:
                    config = json.loads(config)
                except json.JSONDecodeError:
                    pass
            yield cefr, "\n".join(_walk_strings(config))

        cur.execute("""
            SELECT s.cefr_level, ss.english_text
            FROM story_sentences ss
            JOIN stories s ON s.id = ss.story_id
            WHERE s.status = 'published' AND s.cefr_level IS NOT NULL
        """)
        yield from cur.fetchall()

        cur.execute("""
            SELECT v.cefr_level, vt.content
            FROM video_transcripts vt
            JOIN video_exercises v ON v.id = vt.video_exercise_id
            WHERE v.status = 'published' AND v.cefr_level IS NOT NULL
        """)
        yield from cur.fetchall()


def _fingerprint(conn) -> str:
    digest = hashlib.sha256()
    with conn.cursor() as cur:
        cur.execute("""
            SELECT term_key, definition, cefr, coalesce(part_of_speech, ''), details::text
            FROM vocabulary_items
            WHERE created_by_user_id IS NULL
            ORDER BY term_key
        """)
        for row in cur.fetchall():
            digest.update("\x1f".join(str(v) for v in row).encode("utf-8"))
            digest.update(b"\n")
    return digest.hexdigest()


UPSERT_SQL = """
INSERT INTO vocabulary_items
  (term, definition, definition_vi, cefr, part_of_speech, status, details, created_at, updated_at)
VALUES (%s, %s, %s, %s, %s, 'published', %s, now(), now())
ON CONFLICT (term_key) WHERE created_by_user_id IS NULL AND deleted_at IS NULL DO UPDATE SET
  definition     = COALESCE(NULLIF(vocabulary_items.definition, ''), EXCLUDED.definition),
  definition_vi  = COALESCE(NULLIF(vocabulary_items.definition_vi, ''), EXCLUDED.definition_vi),
  cefr           = COALESCE(vocabulary_items.cefr, EXCLUDED.cefr),
  part_of_speech = COALESCE(vocabulary_items.part_of_speech, EXCLUDED.part_of_speech),
  -- Postgres || lets the RIGHT operand win: existing keys are preserved,
  -- the seed only fills gaps.
  details        = EXCLUDED.details || vocabulary_items.details,
  updated_at     = vocabulary_items.updated_at
WHERE vocabulary_items.status = 'published'
"""

# Deliberate one-off data refresh (e.g. after a sense-ordering fix). Normal
# runs never use this: it lets the seed replace its own definition/POS/CEFR
# while still preserving admin-only detail keys.
REFRESH_SQL = """
INSERT INTO vocabulary_items
  (term, definition, definition_vi, cefr, part_of_speech, status, details, created_at, updated_at)
VALUES (%s, %s, %s, %s, %s, 'published', %s, now(), now())
ON CONFLICT (term_key) WHERE created_by_user_id IS NULL AND deleted_at IS NULL DO UPDATE SET
  definition     = EXCLUDED.definition,
  definition_vi  = COALESCE(EXCLUDED.definition_vi, vocabulary_items.definition_vi),
  cefr           = COALESCE(EXCLUDED.cefr, vocabulary_items.cefr),
  part_of_speech = EXCLUDED.part_of_speech,
  details        = vocabulary_items.details || EXCLUDED.details,
  updated_at     = now()
WHERE vocabulary_items.status = 'published'
"""


def apply_rows(conn, rows: list[dict], refresh: bool = False) -> None:
    from psycopg.types.json import Jsonb

    before = _fingerprint(conn)
    sql = REFRESH_SQL if refresh else UPSERT_SQL
    params = [
        (row["term"], row["definition"], row["definition_vi"], row["cefr"],
         row["part_of_speech"], Jsonb(row["details"]))
        for row in rows
    ]
    with conn.cursor() as cur:
        cur.executemany(sql, params)
    conn.commit()
    after = _fingerprint(conn)
    print(f"applied rows: {len(rows)}")
    print(f"fingerprint before: {before}")
    print(f"fingerprint after:  {after}")
    if before == after:
        print("idempotent: second run changed nothing")


def report(rows: list[dict], skipped: int, content_terms: int) -> None:
    by_cefr: dict[str, int] = {}
    for row in rows:
        key = row["cefr"] or "unranked"
        by_cefr[key] = by_cefr.get(key, 0) + 1
    print(f"content tokens: {content_terms}")
    print(f"rows to upsert: {len(rows)}")
    print(f"skipped (stopword / no gloss): {skipped}")
    print("per CEFR: " + ", ".join(f"{level}={by_cefr.get(level, 0)}" for level in CEFR_ORDER + ["unranked"]))
    vi = sum(1 for row in rows if row["definition_vi"])
    print(f"rows with Vietnamese definition: {vi}")
    multi = sum(1 for row in rows if row["details"].get("longDefinition"))
    multi_vi = sum(1 for row in rows if row["details"].get("longDefinitionVi"))
    print(f"multi-sense rows (longDefinition/longDefinitionVi): {multi}/{multi_vi}")
    print("sample rows:")
    highlights = [row for row in rows if row["term"] in {"run", "go", "fire", "burn", "study", "account"}]
    rest = [row for row in rows if row not in highlights][: max(0, 10 - len(highlights))]
    for row in highlights + rest:
        details = row["details"]
        synonyms = ", ".join(details.get("synonyms", [])[:3])
        print(f"  - {row['term']} [{row['cefr'] or 'unranked'}/{row['part_of_speech'] or '-'}] "
              f"{row['definition'][:70]} vi={row['definition_vi'][:40] or '-'} "
              f"ipa={details.get('ipa', '-')} syn={synonyms or '-'}")


def gather_rows(conn) -> tuple[list[dict], int, int]:
    """Fetch, parse, and prepare every lexicon row against one DB connection.

    The single pipeline both the direct CLI and the seed-bundle builder run:
    pinned inputs → parsed WordNet/CMUdict/EN-VI → content CEFR from conn →
    upsert-ready rows. Returns (rows, skipped, content_terms).
    """
    wordnet_path, cmudict_path, en_vi_path = fetch_inputs()
    wordnet = parse_wordnet(wordnet_path)
    pronunciations = parse_cmudict(cmudict_path)
    vi = parse_en_vi(en_vi_path)
    terms = extract_content_terms(content_rows(conn))
    terms = expand_with_base_forms(terms, wordnet)
    rows, skipped = prepare_rows(wordnet, terms, pronunciations, vi)
    return rows, skipped, len(terms)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Seed the preinstalled dictionary from WordNet + CMUdict.")
    parser.add_argument("--apply", action="store_true", help="write to Postgres (default: dry-run)")
    parser.add_argument("--dry-run", action="store_true", help="explicit dry-run (the default)")
    parser.add_argument("--refresh", action="store_true", help="replace seed-owned definition/POS/CEFR (one-off data refresh)")
    parser.add_argument("--limit", type=int, default=0, help="cap rows (debugging)")
    args = parser.parse_args(argv)

    _load_dotenv()
    database_url = os.environ.get("DATABASE_URL")
    if not database_url:
        raise SystemExit("DATABASE_URL is required (apps/api/.env)")

    import psycopg

    with psycopg.connect(database_url) as conn:
        rows, skipped, content_terms = gather_rows(conn)
        if args.limit:
            rows = rows[:args.limit]
        report(rows, skipped, content_terms)
        if args.apply and not args.dry_run:
            apply_rows(conn, rows, refresh=args.refresh)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
