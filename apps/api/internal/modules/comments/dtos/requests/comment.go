package requests

import "engflex-api/internal/common/enums"

type ListComments struct {
	ContentType enums.ContentType `form:"contentType" binding:"required,oneof=lesson video story exam"`
	ContentID   string            `form:"contentId" binding:"required,uuid"`
}

type CreateComment struct {
	ContentType enums.ContentType `json:"contentType" binding:"required,oneof=lesson video story exam"`
	ContentID   string            `json:"contentId" binding:"required,uuid"`
	// ParentID makes this a reply. It must name a root comment; replying to
	// a reply is rejected by the service, which is where the one-level rule
	// lives (see CommentService.Create).
	ParentID *string `json:"parentId" binding:"omitempty,uuid"`
	Body     string  `json:"body" binding:"required,min=1,max=2000"`
}

type UpdateComment struct {
	Body string `json:"body" binding:"required,min=1,max=2000"`
}
