package requests

// ListMistakes filters and paginates the flattened learner mistakes.
type ListMistakes struct {
	Page      int    `form:"page" json:"page"`
	PageSize  int    `form:"pageSize" json:"pageSize"`
	ErrorType string `form:"errorType" json:"errorType"`
	Source    string `form:"source" json:"source" binding:"omitempty,oneof=feedback writing"`
	From      string `form:"from" json:"from"`
	To        string `form:"to" json:"to"`
}
