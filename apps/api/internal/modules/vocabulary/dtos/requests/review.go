package requests

import "engflex-api/internal/common/enums"

// SubmitReview records one grade for one card. The review loop's only
// mutation: the server owns the FSRS math and persists the new card state
// plus the review log in one transaction.
type SubmitReview struct {
	ItemID string            `json:"itemId" binding:"required,uuid"`
	Grade  enums.ReviewGrade `json:"grade" binding:"required,oneof=again hard good easy"`
	// TZOffsetMin negates the client's JS getTimezoneOffset() (a UTC+7
	// learner sends 420). Bounds are the extreme real-world offsets.
	TZOffsetMin *int `json:"tzOffsetMin" binding:"omitempty,min=-840,max=840"`
}

// ForgetReview resets one card to a fresh new card (the inspector's
// "re-learn from zero" action).
type ForgetReview struct {
	ItemID string `json:"itemId" binding:"required,uuid"`
}
