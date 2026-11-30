package requests

// UpdateVoiceSettings is the admin PUT body. The ceiling equals
// common.MaxFreeTalkDurationMin (guarded by limits_test.go).
type UpdateVoiceSettings struct {
	FreeTalkMaxDurationMin int `json:"freeTalkMaxDurationMin" binding:"required,min=1,max=15"`
}
