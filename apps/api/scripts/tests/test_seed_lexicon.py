import gzip
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import seed_lexicon


class ArpabetTests(unittest.TestCase):
    def test_arpabet_to_ipa_basics(self):
        self.assertEqual(seed_lexicon.arpabet_to_ipa(["M", "AO1", "R", "N", "IH0", "NG"]), "mɔɹnɪŋ")
        self.assertEqual(seed_lexicon.arpabet_to_ipa(["T", "AH0", "M", "AA1", "T", "OW0"]), "təmɑtoʊ")
        self.assertEqual(seed_lexicon.arpabet_to_ipa(["AH0"]), "ə")
        self.assertEqual(seed_lexicon.arpabet_to_ipa(["AH1"]), "ʌ")
        self.assertEqual(seed_lexicon.arpabet_to_ipa(["ER0"]), "ɚ")
        self.assertEqual(seed_lexicon.arpabet_to_ipa(["IY1"]), "iː")

    def test_arpabet_table_is_total(self):
        expected = {
            "AA", "AE", "AH", "AO", "AW", "AY", "B", "CH", "D", "DH", "EH",
            "ER", "EY", "F", "G", "HH", "IH", "IY", "JH", "K", "L", "M", "N",
            "NG", "OW", "OY", "P", "R", "S", "SH", "T", "TH", "UH", "UW", "V",
            "W", "Y", "Z", "ZH",
        }
        self.assertEqual(set(seed_lexicon.ARPABET_TO_IPA), expected | {"AH0"})
        for phone, ipa in seed_lexicon.ARPABET_TO_IPA.items():
            self.assertTrue(ipa, phone)

    def test_unknown_phone_is_skipped_not_guessed(self):
        self.assertEqual(seed_lexicon.arpabet_to_ipa(["R", "XX", "N"]), "ɹn")


class PosTests(unittest.TestCase):
    def test_pos_map_and_skip(self):
        self.assertEqual(seed_lexicon.WORDNET_MAP["s"], "adjective")
        self.assertIsNone(seed_lexicon.WORDNET_MAP.get("x"))


class BuildRowTests(unittest.TestCase):
    def test_build_row_multi_sense_flattening(self):
        entry = {"pos": "v", "senses": [
            {"definition": "move fast on foot", "examples": ["She runs daily."], "synonyms": ["sprint"], "antonyms": []},
            {"definition": "operate a machine", "examples": [], "synonyms": [], "antonyms": []},
        ]}
        row = seed_lexicon.build_row("run", entry, [["R", "AH1", "N"]], "B1")
        self.assertEqual(row["definition"], "move fast on foot")
        self.assertIn("2. operate a machine", row["details"]["longDefinition"])
        self.assertEqual(row["details"]["contexts"], [{"label": "WordNet", "quote": "She runs daily."}])
        self.assertEqual(row["details"]["pronunciations"], ["ɹʌn"])
        self.assertEqual(row["details"]["ipa"], "ɹʌn")
        self.assertEqual(row["details"]["synonyms"], ["sprint"])
        self.assertEqual(row["status"], "published")
        self.assertEqual(row["part_of_speech"], "verb")

    def test_build_row_caps_and_dedupes(self):
        entry = {"pos": "n", "senses": [
            {"definition": "first", "examples": [f"example {i}" for i in range(8)],
             "synonyms": ["a", "a", "b", "c", "d", "e", "f", "g", "h"], "antonyms": []},
            {"definition": "second", "examples": [], "synonyms": [], "antonyms": []},
        ]}
        row = seed_lexicon.build_row("word", entry, [], "A2")
        self.assertEqual(len(row["details"]["contexts"]), 4)
        self.assertEqual(row["details"]["synonyms"], ["a", "b", "c", "d", "e", "f", "g", "h"])
        self.assertNotIn("ipa", row["details"])

    def test_build_row_without_pronunciation_keeps_empty_details(self):
        row = seed_lexicon.build_row("word", {"pos": "n", "senses": [{"definition": "x"}]}, [], "B2")
        self.assertEqual(row["details"].get("pronunciations", []), [])
        self.assertNotIn("ipa", row["details"])


LMF = """<?xml version="1.0" encoding="UTF-8"?>
<LexicalResource>
  <Lexicon id="oewn" language="en">
    <LexicalEntry id="run-n">
      <Lemma writtenForm="run" partOfSpeech="n"/>
      <Sense id="run-n-1" synset="syn-run-n"/>
    </LexicalEntry>
    <LexicalEntry id="run-v">
      <Lemma writtenForm="run" partOfSpeech="v"/>
      <Sense id="run-v-1" synset="syn-run-v">
        <SenseRelation relType="antonym" target="walk-v-1"/>
      </Sense>
      <Sense id="run-v-2" synset="syn-run-v2"/>
    </LexicalEntry>
    <LexicalEntry id="walk-v">
      <Lemma writtenForm="walk" partOfSpeech="v"/>
      <Sense id="walk-v-1" synset="syn-walk-v"/>
    </LexicalEntry>
    <LexicalEntry id="sprint-v">
      <Lemma writtenForm="sprint" partOfSpeech="v"/>
      <Sense id="sprint-v-1" synset="syn-run-v"/>
    </LexicalEntry>
    <Synset id="syn-run-n">
      <Definition>a score in baseball</Definition>
      <Example>he scored a run</Example>
      <SynsetRelation relType="antonym" target="syn-walk-n"/>
    </Synset>
    <Synset id="syn-run-v">
      <Definition>move fast on foot</Definition>
      <Example>She runs daily.</Example>
    </Synset>
    <Synset id="syn-run-v2">
      <Definition>operate a machine</Definition>
    </Synset>
    <Synset id="syn-walk-v">
      <Definition>move on foot</Definition>
    </Synset>
    <Synset id="syn-walk-n">
      <Definition>a walk</Definition>
    </Synset>
  </Lexicon>
</LexicalResource>
"""


class ParseWordNetTests(unittest.TestCase):
    def _write(self, text, suffix=".xml"):
        fd, path = tempfile.mkstemp(suffix=suffix)
        with open(fd, "w", encoding="utf-8") as fh:
            fh.write(text)
        self.addCleanup(lambda: Path(path).unlink(missing_ok=True))
        return path

    def test_primary_is_pos_with_most_senses(self):
        parsed = seed_lexicon.parse_wordnet(self._write(LMF))
        entry = parsed["run"]
        self.assertEqual(entry["pos"], "v", "the verb entry has more senses")
        self.assertEqual([s["definition"] for s in entry["senses"]],
                         ["move fast on foot", "operate a machine", "a score in baseball"])

    def test_synset_members_become_synonyms_and_sense_relations_antonyms(self):
        parsed = seed_lexicon.parse_wordnet(self._write(LMF))
        verb_sense = parsed["run"]["senses"][0]
        self.assertEqual(verb_sense["synonyms"], ["sprint"])
        self.assertEqual(verb_sense["antonyms"], ["walk"])

    def test_gzipped_input_is_supported(self):
        with tempfile.NamedTemporaryFile(suffix=".xml.gz", delete=False) as fh:
            with gzip.open(fh, "wt", encoding="utf-8") as gz:
                gz.write(LMF)
            path = fh.name
        self.addCleanup(lambda: Path(path).unlink(missing_ok=True))
        parsed = seed_lexicon.parse_wordnet(path)
        self.assertIn("run", parsed)


class OrderingAndHeteronymTests(unittest.TestCase):
    def test_candidate_order_prefers_e_restored_base(self):
        self.assertEqual(seed_lexicon.base_form_candidates("notes")[0], "note")
        self.assertEqual(seed_lexicon.base_form_candidates("using")[0], "use")
        self.assertEqual(seed_lexicon.base_form_candidates("hoping")[0], "hope")

    def test_heteronym_override_matches_primary_sense(self):
        row = seed_lexicon.build_row("read", {"pos": "v", "senses": [{"definition": "interpret written text"}]}, [["R", "EH1", "D"]], "A2")
        self.assertEqual(row["details"]["ipa"], "ɹiːd")
        row = seed_lexicon.build_row("wind", {"pos": "n", "senses": [{"definition": "moving air"}]}, [["W", "AY1", "N", "D"]], "A2")
        self.assertEqual(row["details"]["ipa"], "wɪnd")
        row = seed_lexicon.build_row("use", {"pos": "n", "senses": [{"definition": "the act of using"}]}, [["Y", "UW1", "Z"]], "A1")
        self.assertEqual(row["details"]["ipa"], "juːs")
        row = seed_lexicon.build_row("live", {"pos": "a", "senses": [{"definition": "not dead"}]}, [["L", "IH1", "V"]], "A1")
        self.assertEqual(row["details"]["ipa"], "laɪv")


class UpsertSqlTests(unittest.TestCase):
    def test_normal_upsert_preserves_existing_seed_fields(self):
        sql = seed_lexicon.UPSERT_SQL
        self.assertIn("COALESCE(NULLIF(vocabulary_items.definition, ''), EXCLUDED.definition)", sql)
        self.assertIn("EXCLUDED.details || vocabulary_items.details", sql)
        self.assertIn("updated_at     = vocabulary_items.updated_at", sql)

    def test_refresh_upsert_replaces_seed_owned_fields(self):
        sql = seed_lexicon.REFRESH_SQL
        self.assertIn("definition     = EXCLUDED.definition", sql)
        self.assertIn("cefr           = COALESCE(EXCLUDED.cefr, vocabulary_items.cefr)", sql)
        self.assertIn("vocabulary_items.details || EXCLUDED.details", sql)

    def test_upserts_match_live_curated_partial_index(self):
        predicate = "WHERE created_by_user_id IS NULL AND deleted_at IS NULL DO UPDATE"
        for sql in (seed_lexicon.UPSERT_SQL, seed_lexicon.REFRESH_SQL):
            with self.subTest(sql=sql[:20]):
                self.assertIn(f"ON CONFLICT (term_key) {predicate}", sql)


class ParseCmudictTests(unittest.TestCase):
    def test_variants_comments_and_case(self):
        with tempfile.NamedTemporaryFile("w", suffix=".dict", delete=False) as fh:
            fh.write(";;; comment\nrun R AH1 N\nrun(2) R AH2 N # variant\nRUN R AH0 N\n")
            path = fh.name
        self.addCleanup(lambda: Path(path).unlink(missing_ok=True))
        got = seed_lexicon.parse_cmudict(path)
        self.assertEqual(got["run"], [["R", "AH1", "N"], ["R", "AH2", "N"], ["R", "AH0", "N"]])

    def test_keeps_at_most_three_variants(self):
        with tempfile.NamedTemporaryFile("w", suffix=".dict", delete=False) as fh:
            fh.write("w R AH1 N\nw(2) R AH2 N\nw(3) R AH3 N\nw(4) R A E\n")
            path = fh.name
        self.addCleanup(lambda: Path(path).unlink(missing_ok=True))
        self.assertEqual(len(seed_lexicon.parse_cmudict(path)["w"]), 3)


class BaseFormTests(unittest.TestCase):
    def test_base_form_candidates(self):
        self.assertEqual(seed_lexicon.base_form_candidates("running"), ["run", "runne", "runn"])
        self.assertIn("run", seed_lexicon.base_form_candidates("runs"))
        self.assertIn("study", seed_lexicon.base_form_candidates("studies"))
        self.assertEqual(seed_lexicon.base_form_candidates("children"), ["child"])
        self.assertEqual(seed_lexicon.base_form_candidates("better"), ["good", "well"])

    def test_expand_terms_inherits_lowest_cefr(self):
        wordnet = {"run": {}, "study": {}, "good": {}}
        terms = {"running": "A2", "studies": "B1", "better": "A2"}
        expanded = seed_lexicon.expand_with_base_forms(terms, wordnet)
        self.assertEqual(expanded["run"], "A2")
        self.assertEqual(expanded["study"], "B1")
        self.assertEqual(expanded["good"], "A2")


class ContentExtractionTests(unittest.TestCase):
    def test_tokenize_strips_inner_apostrophes_and_splits_hyphens(self):
        self.assertEqual(seed_lexicon.tokenize("Don't stop-me."), ["dont", "stop", "me"])
        self.assertEqual(seed_lexicon.tokenize("A well-known word"), ["a", "well", "known", "word"])

    def test_assign_lowest_cefr(self):
        self.assertEqual(seed_lexicon.assign_lowest_cefr("B2", "A2"), "A2")
        self.assertEqual(seed_lexicon.assign_lowest_cefr("A2", "B2"), "A2")
        self.assertEqual(seed_lexicon.assign_lowest_cefr("C1", "B1"), "B1")
        self.assertEqual(seed_lexicon.assign_lowest_cefr(None, "B2"), "B2")

    def test_extract_content_terms_keeps_lowest_level(self):
        rows = [("B2", "She runs daily."), ("A2", "Run!")]
        self.assertEqual(seed_lexicon.extract_content_terms(rows),
                         {"she": "B2", "runs": "B2", "daily": "B2", "run": "A2"})

    def test_prepare_rows_uses_content_cefr_and_skips_stopwords(self):
        wordnet = {
            "run": {"pos": "v", "senses": [{"definition": "move fast", "examples": [], "synonyms": [], "antonyms": []}]},
            "the": {"pos": "n", "senses": [{"definition": "a article", "examples": [], "synonyms": [], "antonyms": []}]},
        }
        rows, skipped = seed_lexicon.prepare_rows(wordnet, {"run": "A2", "zzyzx": "B1", "the": "A1"}, {})
        self.assertEqual([r["term"] for r in rows], ["run"])
        self.assertEqual(rows[0]["cefr"], "A2")
        self.assertEqual(skipped, 1)


if __name__ == "__main__":
    unittest.main()


class FullLexiconTests(unittest.TestCase):
    def _entry(self, definition):
        return {"pos": "n", "senses": [{"definition": definition, "examples": [], "synonyms": [], "antonyms": []}]}

    def test_build_row_allows_unranked_cefr(self):
        row = seed_lexicon.build_row("fire", self._entry("combustion"), [], None)
        self.assertIsNone(row["cefr"])

    def test_build_row_merges_vietnamese_senses(self):
        vi = {"senses": [
            {"pos": "n", "definition": "Lửa, ánh lửa."},
            {"pos": "n", "definition": "Sự cháy."},
        ]}
        row = seed_lexicon.build_row("fire", self._entry("combustion"), [], None, vi)
        self.assertEqual(row["definition_vi"], "Lửa, ánh lửa.")
        self.assertEqual(row["details"]["longDefinitionVi"], "2. Sự cháy.")

    def test_full_seed_includes_words_outside_content(self):
        wordnet = {
            "fire": self._entry("combustion"),
            "burn": self._entry("be on fire"),
            "run": self._entry("move fast"),
            "the": self._entry("article"),
        }
        vi = {"fire": {"senses": [{"pos": "n", "definition": "Lửa, ánh lửa."}]}}
        rows, skipped = seed_lexicon.prepare_rows(wordnet, {"run": "A2"}, {}, vi)
        by_term = {row["term"]: row for row in rows}
        self.assertEqual(set(by_term), {"fire", "burn", "run"})
        self.assertIsNone(by_term["fire"]["cefr"])
        self.assertEqual(by_term["run"]["cefr"], "A2")
        self.assertEqual(by_term["fire"]["definition_vi"], "Lửa, ánh lửa.")
        self.assertEqual(skipped, 1)  # stopword

    def test_vietnamese_sense_matches_primary_wordnet_pos(self):
        vi = {"senses": [
            {"pos": "n", "definition": "noun gloss"},
            {"pos": "v", "definition": "verb gloss"},
        ]}
        row = seed_lexicon.build_row("fire", {"pos": "v", "senses": [{"definition": "ignite"}]}, [], None, vi)
        self.assertEqual(row["definition_vi"], "verb gloss")
        self.assertEqual(row["details"]["longDefinitionVi"], "2. noun gloss")

    def test_parse_en_vi_keeps_first_sense_and_long_definition(self):
        import sqlite3
        with tempfile.NamedTemporaryFile(suffix=".sqlite", delete=False) as fh:
            path = fh.name
        self.addCleanup(lambda: Path(path).unlink(missing_ok=True))
        con = sqlite3.connect(path)
        con.execute("CREATE TABLE entries (word TEXT, content TEXT)")
        con.execute(
            "INSERT INTO entries VALUES (?, ?)",
            ("fire", '[{"pos":"n","definition":"Lửa, ánh lửa."},{"pos":"n","definition":"Sự cháy."}]'),
        )
        con.commit()
        con.close()
        got = seed_lexicon.parse_en_vi(path)
        self.assertEqual(got["fire"]["senses"][0], {"pos": "n", "definition": "Lửa, ánh lửa."})
        self.assertEqual(got["fire"]["senses"][1]["definition"], "Sự cháy.")


class GatherRowsTests(unittest.TestCase):
    def test_gather_rows_wires_parse_content_and_prepare(self):
        wordnet = {
            "run": {"pos": "v", "senses": [
                {"definition": "move fast on foot", "examples": [], "synonyms": [], "antonyms": []},
            ]},
        }
        conn = object()
        with mock.patch.object(seed_lexicon, "fetch_inputs", return_value=("w", "c", "v")) as fetch, \
                mock.patch.object(seed_lexicon, "parse_wordnet", return_value=wordnet) as parse_wn, \
                mock.patch.object(seed_lexicon, "parse_cmudict", return_value={}), \
                mock.patch.object(seed_lexicon, "parse_en_vi", return_value={}), \
                mock.patch.object(seed_lexicon, "content_rows", return_value=iter([("B1", "She runs daily.")])) as content:
            rows, skipped, content_terms = seed_lexicon.gather_rows(conn)
        fetch.assert_called_once_with()
        parse_wn.assert_called_once_with("w")
        content.assert_called_once_with(conn)
        self.assertEqual(1, len(rows))
        self.assertEqual("B1", rows[0]["cefr"])
        self.assertEqual("run", rows[0]["term"])
        self.assertEqual(0, skipped)
        # she + runs + daily + the base form "run" added by expansion
        self.assertEqual(4, content_terms)
