package user

import (
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
)

// RegisterHandler serves one registration endpoint per role, the role coming from
// the path: /user/register/driver and /user/register/passenger. Registration stays
// split because the two apps ask for it in two places and each knows which it is,
// but the body, the rules and everything behind them are shared.
func RegisterHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RegisterHandler", sessionId)

	var request RegistrationRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "register"),
		})
		return
	}

	request.Role = ctx.Param(constants.Role_Key)

	if err := ValidateRegistration(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	hashed, err := utils.HashPassword(sessionId, request.Password)
	if err != nil {
		logger.LogError(sessionId, "hashing error: "+err.Error())
		ctx.JSON(http.StatusInternalServerError, utils.APIResponse{
			Code:    http.StatusInternalServerError,
			Message: fmt.Sprintf(constants.Registeration_Failed, request.Role),
		})
		return
	}
	request.EXTPassword = hashed

	response, err := Register(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "registration error: "+err.Error())
		status := utils.ErrorStatus(err, http.StatusBadRequest)
		ctx.JSON(status, utils.APIResponse{
			Code:    status,
			Message: err.Error(),
		})
		return
	}

	message := fmt.Sprintf(constants.Registered_Successfully, request.Role)
	if response.AddedToExisting {
		message = fmt.Sprintf(constants.Added_Successfully, "the "+request.Role+" role")
	}

	logger.LogInfo("Response returned from RegisterHandler", sessionId)

	ctx.JSON(http.StatusOK, registrationResponse(message, response))
}

// LoginHandler is the one way in. Whoever they are and however many roles they hold,
// this is where they sign in and what they get back says which roles they have.
func LoginHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in LoginHandler", sessionId)

	var request LoginRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: constants.Login_Failed,
		})
		return
	}

	if err := ValidateLogin(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	response, err := Login(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "login error: "+err.Error())
		status := utils.ErrorStatus(err, http.StatusUnauthorized)
		ctx.JSON(status, utils.APIResponse{
			Code:    status,
			Message: err.Error(),
		})
		return
	}

	// no token and an otp means the account is still waiting to be verified
	if utils.IsStringEmpty(response.Token) {
		ctx.JSON(http.StatusOK, otpResponse(constants.SENT_OTP_Successfully, response.OTP))
		return
	}

	logger.LogInfo("Response returned from LoginHandler", sessionId)

	ctx.JSON(http.StatusOK, loginResponse(fmt.Sprintf(constants.Loggedin_Successfully, "User"), response))
}

func LogoutHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in LogoutHandler", sessionId)

	if err := Logout(ctx, sessionId); err != nil {
		logger.LogError(sessionId, "logout error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from LogoutHandler", sessionId)

	ctx.JSON(http.StatusOK, messageResponse(fmt.Sprintf(constants.Loggedout_Successfully, "User")))
}

func ProfileHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ProfileHandler", sessionId)

	userId := ctx.GetString(constants.User_KEY)
	if err := ValidateUserId(userId); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	info, err := Profile(ctx, sessionId, userId)
	if err != nil {
		logger.LogError(sessionId, "profile error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from ProfileHandler", sessionId)

	ctx.JSON(http.StatusOK, profileResponse(constants.Success, info))
}

func GetRolesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetRolesHandler", sessionId)

	roles, err := Roles(ctx, sessionId, ctx.GetString(constants.User_KEY))
	if err != nil {
		logger.LogError(sessionId, "roles error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetRolesHandler", sessionId)

	ctx.JSON(http.StatusOK, rolesResponse(constants.Success, roles, ""))
}

// AddRoleHandler lets somebody already signed in pick up another role. They keep
// their account, their number and their history, and are handed a new session that
// lists the new role, so the app goes on without signing in again.
func AddRoleHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in AddRoleHandler", sessionId)

	var request AddRoleRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "add the role"),
		})
		return
	}

	if err := ValidateSelfRegistrableRole(request.Role); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	roles, token, err := AddRole(ctx, sessionId, ctx.GetString(constants.User_KEY), request.Role)
	if err != nil {
		logger.LogError(sessionId, "add role error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from AddRoleHandler", sessionId)

	ctx.JSON(http.StatusOK, rolesResponse(fmt.Sprintf(constants.Added_Successfully, "the "+request.Role+" role"), roles, token))
}

func UpdateRoleStatusHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in UpdateRoleStatusHandler", sessionId)

	var request RoleStatusRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "update the role"),
		})
		return
	}

	if err := ValidateRoleStatus(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	roles, token, err := SetRoleStatus(ctx, sessionId, ctx.GetString(constants.User_KEY), request.Role, request.Status)
	if err != nil {
		logger.LogError(sessionId, "role status error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from UpdateRoleStatusHandler", sessionId)

	ctx.JSON(http.StatusOK, rolesResponse(fmt.Sprintf(constants.Updated_Successfully, "the "+request.Role+" role"), roles, token))
}

func ChangePasswordHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ChangePasswordHandler", sessionId)

	var request ChangePasswordRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "change the password"),
		})
		return
	}

	if err := ValidateChangePassword(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	otp, err := ChangePassword(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		logger.LogError(sessionId, "change password error: "+err.Error())
		status := utils.ErrorStatus(err, http.StatusBadRequest)
		ctx.JSON(status, utils.APIResponse{
			Code:    status,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from ChangePasswordHandler", sessionId)

	ctx.JSON(http.StatusOK, otpResponse(constants.SENT_OTP_Successfully, otp))
}

func ForgotPasswordHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ForgotPasswordHandler", sessionId)

	mobileNumber := utils.HandleMobileNumberInQuery(ctx.Query(constants.MOBILE_NUMBER_QUERY))
	if err := utils.IsValidMobileNumber(mobileNumber); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	otp, err := ForgotPassword(ctx, sessionId, mobileNumber)
	if err != nil {
		logger.LogError(sessionId, "forgot password error: "+err.Error())
		status := utils.ErrorStatus(err, http.StatusBadRequest)
		ctx.JSON(status, utils.APIResponse{
			Code:    status,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from ForgotPasswordHandler", sessionId)

	ctx.JSON(http.StatusOK, otpResponse(constants.SENT_OTP_Successfully, otp))
}
