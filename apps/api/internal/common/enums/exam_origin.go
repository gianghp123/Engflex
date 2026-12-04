package enums

// ExamOrigin records how an exam test got into the table. It is not
// cosmetic: admin-authored rows carry an "admin:<uuid>" source_key, which
// a database CHECK enforces, so a later re-import of the same Study4
// source cannot collide with a hand-authored test.
type ExamOrigin string

const (
	ExamOriginImport ExamOrigin = "import"
	ExamOriginAdmin  ExamOrigin = "admin"
)

// AdminSourceKeyPrefix is the namespace reserved for admin-authored
// tests. Kept beside the enum because the CHECK constraint in
// 20261129120000_add_exam_test_authoring.sql hardcodes the same string.
const AdminSourceKeyPrefix = "admin:"
