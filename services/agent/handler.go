package agent

import (
	"errors"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
)

var errBadBody = errors.New(constants.General_Error)

func reject(ctx *gin.Context, sessionId string, status int, err error) {
	logger.LogError(sessionId, err)
	ctx.JSON(status, utils.APIResponse{Code: status, Message: err.Error()})
}

func failure(ctx *gin.Context, sessionId string, err error) {
	status := http.StatusInternalServerError
	if err.Error() != constants.Unknown_Error {
		status = http.StatusBadRequest
	}
	if err == errSupportRateLimited {
		status = http.StatusTooManyRequests
	}

	reject(ctx, sessionId, status, err)
}

// GetMeHandler is the agent's home screen
func GetMeHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	me, err := GetMe(ctx, sessionId, ctx.GetString(constants.User_KEY))
	if err != nil {
		failure(ctx, sessionId, err)
		return
	}

	ctx.JSON(http.StatusOK, okResp(me))
}

// GetReferralsHandler lists the people the agent brought
func GetReferralsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	page, limit, err := pageOf(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	role, status := ctx.Query("role"), ctx.Query("status")
	if err = ValidateReferralFilters(role, status); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	response, err := GetReferrals(ctx, sessionId, ctx.GetString(constants.User_KEY), role, status, page, limit)
	if err != nil {
		failure(ctx, sessionId, err)
		return
	}

	ctx.JSON(http.StatusOK, okResp(response))
}

// GetEarningsHandler lists what the agent earned, entry by entry
func GetEarningsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	page, limit, err := pageOf(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	kind := ctx.Query("kind")
	if err = ValidateEarningKind(kind); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	response, err := GetEarnings(ctx, sessionId, ctx.GetString(constants.User_KEY), kind, page, limit)
	if err != nil {
		failure(ctx, sessionId, err)
		return
	}

	ctx.JSON(http.StatusOK, okResp(response))
}

// GetPaymentsHandler lists what the agent was paid, with what is still due
func GetPaymentsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	page, limit, err := pageOf(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	response, err := GetPayments(ctx, sessionId, ctx.GetString(constants.User_KEY), page, limit)
	if err != nil {
		failure(ctx, sessionId, err)
		return
	}

	ctx.JSON(http.StatusOK, okResp(response))
}

// GetSupportHandler is the agent's conversation with support
func GetSupportHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	page, limit, err := pageOf(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	response, err := GetSupport(ctx, sessionId, ctx.GetString(constants.User_KEY), page, limit)
	if err != nil {
		failure(ctx, sessionId, err)
		return
	}

	ctx.JSON(http.StatusOK, okResp(response))
}

// SendSupportMessageHandler writes to support
func SendSupportMessageHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request SupportMessageRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, errBadBody)
		return
	}

	if err := ValidateSupportMessage(&request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	item, err := SendSupportMessage(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		failure(ctx, sessionId, err)
		return
	}

	ctx.JSON(http.StatusOK, okResp(item))
}

// CheckReferralHandler tells the sign up screen whether a code is real and whose it is.
// It is open, a code is meant to be handed out.
func CheckReferralHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	code := database.NormalizeAgentCode(ctx.Query("code"))
	if err := ValidateReferralCode(code); err != nil {
		reject(ctx, sessionId, http.StatusNotFound, err)
		return
	}

	response, err := CheckReferral(ctx, sessionId, code)
	if err != nil {
		status := http.StatusNotFound
		if err.Error() == constants.Unknown_Error {
			status = http.StatusInternalServerError
		}
		reject(ctx, sessionId, status, err)
		return
	}

	ctx.JSON(http.StatusOK, okResp(response))
}

// OpenReferralHandler is what an agent's link opens. It sends the browser on to the
// app's sign up with the code in the address, and to the expired page for a code that
// belongs to nobody, and gives out nothing else.
func OpenReferralHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	code := database.NormalizeAgentCode(ctx.Param("code"))
	if ValidateReferralCode(code) != nil {
		ctx.Redirect(http.StatusFound, constants.APP_BASE_URL+"?page=expired")
		return
	}

	if _, normalized, err := lookupReferral(ctx, code); err == nil {
		ctx.Redirect(http.StatusFound, constants.APP_BASE_URL+"?page=signup&referral="+normalized)
		return
	} else {
		logger.LogError(sessionId, err)
	}

	ctx.Redirect(http.StatusFound, constants.APP_BASE_URL+"?page=expired")
}
