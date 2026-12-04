package enums

// ContentType identifies the resource kind in polymorphic tables like bookmarks.
type ContentType string

const (
	ContentTypeLesson ContentType = "lesson"
	ContentTypeVideo  ContentType = "video"
	ContentTypeStory  ContentType = "story"
	// ContentTypeExam is commentable but not bookmarkable — the bookmarks
	// table's CHECK constraint deliberately still omits it.
	ContentTypeExam ContentType = "exam"
)
