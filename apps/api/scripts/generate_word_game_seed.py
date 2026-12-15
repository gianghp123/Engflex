#!/usr/bin/env python3
"""Emit the world-1 word-game seed SQL migration from engclaw's content DB.

Source: pikann/engclaw apps/desktop/resources/data/game-content.sqlite
(clone commit 60b0f8a). Personal project: no licence/attribution tracking.

Usage (from apps/api):
    python3 scripts/generate_word_game_seed.py \
        /tmp/opencode/engclaw/apps/desktop/resources/data/game-content.sqlite \
        > internal/database/migrations/20261216100003_seed_word_game_world_one.sql
"""
import sqlite3
import sys


def lit(text: str) -> str:
    return "'" + str(text).replace("'", "''") + "'"


def main(src: str) -> int:
    con = sqlite3.connect(src)
    con.row_factory = sqlite3.Row
    chapters = con.execute(
        "SELECT id, text, type, ipa, meaning, frequency_rank, difficulty, ord, world "
        "FROM chapters WHERE world = 1 ORDER BY ord"
    ).fetchall()
    print("-- +goose Up")
    for r in chapters:
        print(
            "INSERT INTO word_game_chapters "
            "(ord, world, text, type, ipa, meaning, frequency_rank, difficulty) "
            f"VALUES ({r['ord']}, {r['world']}, {lit(r['text'])}, {lit(r['type'])}, {lit(r['ipa'])}, "
            f"{lit(r['meaning'])}, {r['frequency_rank']}, {float(r['difficulty']):.3f}) "
            "ON CONFLICT (ord) DO NOTHING;"
        )
        examples = con.execute(
            "SELECT ordinal, text FROM examples WHERE chapter_id = ? ORDER BY ordinal",
            (r["id"],),
        ).fetchall()
        for e in examples:
            print(
                "INSERT INTO word_game_chapter_examples (chapter_id, ordinal, text) "
                f"SELECT id, {e['ordinal'] + 1}, {lit(e['text'])} FROM word_game_chapters WHERE ord = {r['ord']} "
                "ON CONFLICT (chapter_id, ordinal) DO NOTHING;"
            )
    print()
    print("-- +goose Down")
    print("DELETE FROM word_game_chapters WHERE world = 1;")
    return 0


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("usage: generate_word_game_seed.py <game-content.sqlite>")
    raise SystemExit(main(sys.argv[1]))
