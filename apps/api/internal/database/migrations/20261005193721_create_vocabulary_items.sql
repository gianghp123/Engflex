-- +goose Up
CREATE TABLE vocabulary_items (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    term               text NOT NULL,
    -- term_key is the word's identity: trimmed, inner whitespace collapsed,
    -- case-folded. Generated, so no writer can forge it and no row can carry a
    -- NULL key (a NULL would escape the unique indexes below).
    term_key           text GENERATED ALWAYS AS
        (lower(regexp_replace(btrim(term), '\s+', ' ', 'g'))) STORED,
    definition         text NOT NULL DEFAULT '',
    definition_vi      text NOT NULL DEFAULT '',
    cefr               text CONSTRAINT chk_vocabulary_items_cefr
        CHECK (cefr IN ('A1', 'A2', 'B1', 'B2', 'C1', 'C2')),
    part_of_speech     text CONSTRAINT chk_vocabulary_items_part_of_speech
        CHECK (part_of_speech IS NULL OR part_of_speech IN
            ('noun', 'verb', 'adjective', 'adverb', 'pronoun', 'preposition',
             'conjunction', 'interjection', 'determiner', 'phrase', 'idiom',
             'phrasal_verb')),
    created_by_user_id text,
    details            jsonb NOT NULL DEFAULT '{}',
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    -- Soft delete: a curated word a learner saved must not disappear out from
    -- under their save (see user_vocabulary's RESTRICT below) just because an
    -- admin removed it. Deleting sets this instead of removing the row; GORM
    -- auto-filters it from every normal query.
    deleted_at         timestamptz
);
CREATE UNIQUE INDEX uq_vocabulary_items_global_term
    ON vocabulary_items (term_key) WHERE created_by_user_id IS NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX uq_vocabulary_items_user_term
    ON vocabulary_items (created_by_user_id, term_key) WHERE created_by_user_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_vocabulary_items_cefr ON vocabulary_items (cefr);
CREATE INDEX idx_vocabulary_items_deleted_at ON vocabulary_items (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS vocabulary_items;
