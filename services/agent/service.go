package agent

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func GetMe(ctx *gin.Context, sessionId, agentId string) (me AgentMeResponse, err error) {
	logger.LogInfo("Request received in GetMe", sessionId)

	if me, err = getAgentMe(ctx, agentId); err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Unknown_Error)
	}

	return
}

func GetReferrals(ctx *gin.Context, sessionId, agentId, role, status string, page, limit int) (response ReferralsResponse, err error) {
	logger.LogInfo("Request received in GetReferrals", sessionId)

	items, totalRows, err := getReferrals(ctx, agentId, role, status, page, limit)
	if err != nil {
		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	return ReferralsResponse{PageMeta: metaOf(totalRows, page, limit), Referrals: items}, nil
}

func GetEarnings(ctx *gin.Context, sessionId, agentId, kind string, page, limit int) (response EarningsResponse, err error) {
	logger.LogInfo("Request received in GetEarnings", sessionId)

	items, totalRows, earned, err := getEarnings(ctx, agentId, kind, page, limit)
	if err != nil {
		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	if items == nil {
		items = []EarningItem{}
	}

	return EarningsResponse{PageMeta: metaOf(totalRows, page, limit), Earned: earned, Earnings: items}, nil
}

func GetPayments(ctx *gin.Context, sessionId, agentId string, page, limit int) (response PaymentsResponse, err error) {
	logger.LogInfo("Request received in GetPayments", sessionId)

	items, totalRows, err := getPayments(ctx, agentId, page, limit)
	if err != nil {
		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	if items == nil {
		items = []PaymentItem{}
	}

	me, err := getAgentMe(ctx, agentId)
	if err != nil {
		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	return PaymentsResponse{PageMeta: metaOf(totalRows, page, limit), Paid: me.Paid, Due: me.Due, Payments: items}, nil
}

func GetSupport(ctx *gin.Context, sessionId, agentId string, page, limit int) (response SupportResponse, err error) {
	logger.LogInfo("Request received in GetSupport", sessionId)

	items, totalRows, err := getSupport(ctx, agentId, page, limit)
	if err != nil {
		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	return SupportResponse{PageMeta: metaOf(totalRows, page, limit), Messages: items}, nil
}

func SendSupportMessage(ctx *gin.Context, sessionId, agentId string, request SupportMessageRequest) (item SupportMessageItem, err error) {
	logger.LogInfo("Request received in SendSupportMessage", sessionId)

	message, err := createSupportMessage(ctx, agentId, request.Message)
	if err != nil {
		logger.LogError(sessionId, err)
		if errors.Is(err, errSupportRateLimited) {
			return item, err
		}

		return item, fmt.Errorf(constants.Unable_To_Do_Job, "send the message")
	}

	return SupportMessageItem{ID: message.ID, From: message.Sender, Body: message.Body, CreatedAt: message.CreatedAt}, nil
}

func CheckReferral(ctx *gin.Context, sessionId, code string) (response ReferralCheckResponse, err error) {
	logger.LogInfo("Request received in CheckReferral", sessionId)

	name, normalized, err := lookupReferral(ctx, code)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response, errors.New(constants.Agent_Code_Invalid)
		}

		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	return ReferralCheckResponse{Valid: true, Code: normalized, AgentName: name}, nil
}
