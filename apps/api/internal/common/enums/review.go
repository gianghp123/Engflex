package enums

// CardState is the FSRS card lifecycle (user_vocabulary.state). Closed set:
// the column carries a CHECK listing exactly these members, so the database
// rejects an unknown state instead of storing it.
type CardState string

const (
	CardStateNew        CardState = "new"
	CardStateLearning   CardState = "learning"
	CardStateReview     CardState = "review"
	CardStateRelearning CardState = "relearning"
)

// ReviewGrade is the four-button grading answer (vocabulary_review_logs.grade).
// Closed set: the column carries a CHECK listing exactly these members.
type ReviewGrade string

const (
	ReviewGradeAgain ReviewGrade = "again"
	ReviewGradeHard  ReviewGrade = "hard"
	ReviewGradeGood  ReviewGrade = "good"
	ReviewGradeEasy  ReviewGrade = "easy"
)
