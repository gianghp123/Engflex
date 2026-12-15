package services

import (
	"context"
	"errors"
	"log/slog"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/access/services"
	"engflex-api/internal/modules/conversations/dtos/requests"
)

type ConversationReportService struct {
	reports       repositories.ConversationReportRepository
	conversations repositories.ConversationRepository
	refunds       services.CreditRefunder
	usageEvents   repositories.UsageEventRepository
	tx            repositories.TransactionManager
}

func NewConversationReportService(reports repositories.ConversationReportRepository, conversations repositories.ConversationRepository, refunds services.CreditRefunder, usageEvents repositories.UsageEventRepository, tx repositories.TransactionManager) *ConversationReportService {
	return &ConversationReportService{reports: reports, conversations: conversations, refunds: refunds, usageEvents: usageEvents, tx: tx}
}

func (s *ConversationReportService) Create(ctx context.Context, userID, conversationID string, req requests.CreateConversationReport) (*models.ConversationReport, error) {
	// Replay before ownership lookup: a report must still replay after the
	// conversation row was deleted by Finalize.
	existing, err := s.reports.GetByClientEvent(ctx, userID, req.ClientEventID)
	if err == nil {
		slog.InfoContext(ctx, "conversation report replayed", "reportID", existing.ID, "conversationID", conversationID)
		return existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		appErr := common.FromDBError(err, "conversation report")
		logger.Report(ctx, "report idempotency lookup failed", appErr, "conversationID", conversationID)
		return nil, appErr
	}

	conv, err := s.conversations.GetByID(ctx, conversationID)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			appErr := common.FromDBError(err, "conversation")
			logger.Report(ctx, "report conversation lookup failed", appErr, "conversationID", conversationID)
			return nil, appErr
		}
		// Empty conversations are deleted at Finalize; the usage ledger is
		// the surviving ownership proof for a charged session.
		if s.usageEvents == nil {
			return nil, common.NotFound("conversation not found")
		}
		event, eerr := s.usageEvents.GetByRef(ctx, enums.UsageRefTypeConversation, conversationID)
		if eerr != nil {
			if !errors.Is(eerr, gorm.ErrRecordNotFound) {
				appErr := common.FromDBError(eerr, "usage event")
				logger.Report(ctx, "report usage lookup failed", appErr, "conversationID", conversationID)
				return nil, appErr
			}
			return nil, common.NotFound("conversation not found")
		}
		if event.UserID != userID {
			return nil, common.NotFound("conversation not found")
		}
	} else if conv.UserID != userID {
		return nil, common.NotFound("conversation not found")
	}
	row := &models.ConversationReport{
		UserID: userID, ConversationID: conversationID, ClientEventID: req.ClientEventID,
		Category: req.Category, Message: req.Message, ClientErrorCode: req.ClientErrorCode,
		Status: enums.ConversationReportStatusOpen,
	}
	if err := s.reports.Create(ctx, row); err != nil {
		// A concurrent create may have won the unique (user, client_event)
		// key; re-read and return it, otherwise map the DB error.
		if again, gerr := s.reports.GetByClientEvent(ctx, userID, req.ClientEventID); gerr == nil {
			return again, nil
		}
		appErr := common.FromDBError(err, "conversation report")
		logger.Report(ctx, "report create failed", appErr, "conversationID", conversationID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "conversation report created", "reportID", row.ID, "conversationID", conversationID, "category", string(req.Category))
	return row, nil
}

func (s *ConversationReportService) List(ctx context.Context, status enums.ConversationReportStatus, page, pageSize int) ([]*models.ConversationReport, int64, error) {
	total, err := s.reports.Count(ctx, repositories.ConversationReportFilter{Status: status})
	if err != nil {
		appErr := common.FromDBError(err, "conversation report")
		logger.Report(ctx, "report count failed", appErr)
		return nil, 0, appErr
	}
	rows, err := s.reports.List(ctx, repositories.ConversationReportFilter{
		Status: status, Limit: pageSize, Offset: (page - 1) * pageSize,
	})
	if err != nil {
		appErr := common.FromDBError(err, "conversation report")
		logger.Report(ctx, "report list failed", appErr)
		return nil, 0, appErr
	}
	slog.InfoContext(ctx, "conversation reports listed", "status", string(status), "rows", len(rows), "total", total)
	return rows, total, nil
}

func (s *ConversationReportService) Resolve(ctx context.Context, adminUserID, reportID string, req requests.ResolveConversationReport) (*models.ConversationReport, error) {
	row, err := s.reports.GetByID(ctx, reportID)
	if err != nil {
		appErr := common.FromDBError(err, "conversation report")
		logger.Report(ctx, "report lookup failed", appErr, "reportID", reportID)
		return nil, appErr
	}
	if row.Status != enums.ConversationReportStatusOpen {
		return nil, common.Conflict("report already resolved")
	}
	if s.tx == nil || s.reports == nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "report resolve miswired", appErr, "reportID", reportID)
		return nil, appErr
	}
	var updated *models.ConversationReport
	refunded := 0
	txErr := s.tx.Run(ctx, func(tx *gorm.DB) error {
		if req.Refund {
			if s.refunds == nil {
				return common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
			}
			var rerr error
			refunded, rerr = s.refunds.RefundTx(ctx, tx, services.RefundInput{
				Actor: adminUserID, UserID: row.UserID, Source: enums.CreditRefundSourceReport,
				LedgerRef: reportID, ConversationID: row.ConversationID, Reason: req.AdminNote,
			})
			if rerr != nil {
				return rerr
			}
		}
		var rerr error
		updated, rerr = s.reports.WithTx(tx).Resolve(ctx, reportID, req.Status, req.AdminNote, adminUserID, refunded)
		return rerr
	})
	if errors.Is(txErr, repositories.ErrConversationReportNotOpen) {
		return nil, common.Conflict("report already resolved")
	}
	if txErr != nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "report resolve failed", appErr, "reportID", reportID, "cause", txErr.Error())
		return nil, appErr
	}
	slog.InfoContext(ctx, "conversation report resolved", "reportID", reportID, "status", string(req.Status), "refundedCredits", refunded, "adminID", adminUserID)
	return updated, nil
}

func (s *ConversationReportService) Attention(ctx context.Context, limit int) ([]*models.Conversation, error) {
	rows, err := s.conversations.ListStaleLive(ctx, limit)
	if err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "stale live lookup failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "stale live sessions listed", "rows", len(rows))
	return rows, nil
}

func (s *ConversationReportService) RefundConversation(ctx context.Context, adminUserID, conversationID, reason string) (int, error) {
	if s.refunds == nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "direct refund miswired", appErr, "conversationID", conversationID)
		return 0, appErr
	}
	conv, err := s.conversations.GetByID(ctx, conversationID)
	targetUser := ""
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			appErr := common.FromDBError(err, "conversation")
			logger.Report(ctx, "direct refund conversation lookup failed", appErr, "conversationID", conversationID)
			return 0, appErr
		}
		if s.usageEvents == nil {
			return 0, common.NotFound("conversation not found")
		}
		event, eerr := s.usageEvents.GetByRef(ctx, enums.UsageRefTypeConversation, conversationID)
		if eerr != nil {
			if !errors.Is(eerr, gorm.ErrRecordNotFound) {
				appErr := common.FromDBError(eerr, "usage event")
				logger.Report(ctx, "direct refund usage lookup failed", appErr, "conversationID", conversationID)
				return 0, appErr
			}
			return 0, common.NotFound("conversation not found")
		}
		targetUser = event.UserID
	} else {
		targetUser = conv.UserID
	}
	credits, err := s.refunds.Refund(ctx, services.RefundInput{
		Actor: adminUserID, UserID: targetUser, Source: enums.CreditRefundSourceConversation,
		LedgerRef: conversationID, ConversationID: conversationID, Reason: reason,
	})
	if err != nil {
		logger.Report(ctx, "direct refund failed", err, "conversationID", conversationID, "adminID", adminUserID)
		return 0, err
	}
	slog.InfoContext(ctx, "conversation refunded directly", "conversationID", conversationID, "adminID", adminUserID, "credits", credits, "reason", reason)
	return credits, nil
}
