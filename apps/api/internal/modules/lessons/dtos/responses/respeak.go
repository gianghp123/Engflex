package responses

// RespeakResponse is one targeted re-speak score. Nothing is persisted: the
// panel shows the gated list plus the pre-gate count and the reference IPA so
// the shared word chips stay complete. The transcript is returned for clients
// that want to surface what the recognizer heard; the top error's coaching tip
// travels at the response level.
type RespeakResponse struct {
	Score           float64             `json:"score"`
	Transcription   string              `json:"transcription"`
	Errors          []MispronouncedWord `json:"errors"`
	TotalErrors     int                 `json:"totalErrors"`
	ReferencePhones []ReferencePhone    `json:"referencePhones"`
	Tip             string              `json:"tip"`
}
