// Command seed-ipa backfills vocabulary_items.details.ipa for curated entries
// from the dictionary provider. Idempotent: rows with an IPA are skipped.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/database/models"
	"engflex-api/internal/dictionary"
	"engflex-api/internal/utils"
)

func main() {
	dry := flag.Bool("dry-run", false, "print terms and IPA without writing")
	limit := flag.Int("limit", 0, "max rows to process (0 = all)")
	flag.Parse()

	if err := utils.LoadDotEnv(); err != nil {
		log.Fatal(err)
	}
	db, err := gorm.Open(postgres.Open(config.LoadDatabaseConfig().DSN()), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}
	client := dictionary.NewFreeClient(config.LoadDictionaryConfig())

	var items []*models.VocabularyItem
	q := db.Where("created_by_user_id IS NULL").
		Where("coalesce(details->>'ipa', '') = ''").
		Order("term")
	if *limit > 0 {
		q = q.Limit(*limit)
	}
	if err := q.Find(&items).Error; err != nil {
		log.Fatal(err)
	}
	log.Printf("seed-ipa: %d curated entries without IPA", len(items))

	ctx := context.Background()
	updated := 0
	for _, item := range items {
		ipa, err := client.IPA(ctx, item.Term)
		if err != nil {
			log.Printf("skip %q: %v", item.Term, err)
			continue
		}
		if ipa == "" {
			log.Printf("no ipa %q", item.Term)
			continue
		}
		if *dry {
			fmt.Printf("%s\t%s\n", item.Term, ipa)
			continue
		}
		// UpdateColumn, not Update: a data backfill should not bump
		// updated_at and reorder admin/learner surfaces.
		if err := db.Model(item).
			UpdateColumn("details", gorm.Expr("details || jsonb_build_object('ipa', ?::text)", ipa)).Error; err != nil {
			log.Printf("update %q: %v", item.Term, err)
			continue
		}
		updated++
	}
	log.Printf("seed-ipa: done, %d/%d updated", updated, len(items))
}
