package user

import (
	"errors"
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

////////////////////////////// COMPLAINTS //////////////////////////////

func complaintReject(ctx *gin.Context, sessionId string, status int, err error) {
	logger.LogError(sessionId, err)
	ctx.JSON(status, utils.APIResponse{Code: status, Message: err.Error()})
}

func CreateComplaintHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request CreateComplaintRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, errors.New(constants.General_Error))
		return
	}

	if err := ValidateComplaint(&request); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	complaintId, err := CreateComplaint(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	ctx.JSON(http.StatusOK, utils.APIResponse{Code: http.StatusOK, Message: fmt.Sprintf(constants.Created_Successfully, "Complaint"),
		Data: map[string]string{"id": complaintId}})
}

func GetMyComplaintsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	page, _ := utils.GetPageNumber(ctx)
	complaints, totalRows, err := GetMyComplaints(ctx, sessionId, ctx.GetString(constants.User_KEY), page)
	if err != nil {
		complaintReject(ctx, sessionId, http.StatusInternalServerError, fmt.Errorf(constants.Unable_To_Do_Job, "list complaints"))
		return
	}

	ctx.JSON(http.StatusOK, complaintsResp(complaints, totalRows))
}

func GetMyComplaintHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	complaintId := ctx.Query(constants.Complaint_Key)
	if err := utils.ValidateId(complaintId); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	complaint, thread, err := GetMyComplaint(ctx, sessionId, ctx.GetString(constants.User_KEY), complaintId)
	if err != nil {
		complaintReject(ctx, sessionId, http.StatusNotFound, err)
		return
	}

	ctx.JSON(http.StatusOK, complaintDetailResp(complaint, thread))
}

func ComplaintFollowUpHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	complaintId := ctx.Query(constants.Complaint_Key)
	var request ComplaintFollowUpRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, errors.New(constants.General_Error))
		return
	}

	if err := ValidateComplaintFollowUp(complaintId, &request); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := AddComplaintFollowUp(ctx, sessionId, ctx.GetString(constants.User_KEY), complaintId, request); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Created_Successfully, "Message")))
}

////////////////////////////// PROFILE EDITS //////////////////////////////

func UpdateProfileHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request UpdateProfileRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, errors.New(constants.General_Error))
		return
	}

	if err := ValidateProfileUpdate(&request); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	info, err := UpdateProfile(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	ctx.JSON(http.StatusOK, profileResponse(fmt.Sprintf(constants.Updated_Successfully, "Profile"), info))
}

func ChangeMobileHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request ChangeMobileRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, errors.New(constants.General_Error))
		return
	}

	if err := ValidateChangeMobile(&request); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	otp, err := ChangeMobile(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		complaintReject(ctx, sessionId, utils.ErrorStatus(err, http.StatusBadRequest), err)
		return
	}

	ctx.JSON(http.StatusOK, otpResponse(constants.SENT_OTP_Successfully, otp))
}

// UploadProfilePictureHandler takes the picture as a multipart form, in the field picture
func UploadProfilePictureHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	header, err := ctx.FormFile("picture")
	if err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, errors.New(constants.Image_Required))
		return
	}

	picture, err := SetProfilePicture(ctx, sessionId, ctx.GetString(constants.User_KEY), header)
	if err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	ctx.JSON(http.StatusOK, utils.APIResponse{Code: http.StatusOK, Message: fmt.Sprintf(constants.Updated_Successfully, "Profile picture"),
		Data: PictureResponse{ProfilePicture: picture}})
}

func RemoveProfilePictureHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	if err := RemoveProfilePicture(ctx, sessionId, ctx.GetString(constants.User_KEY)); err != nil {
		complaintReject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Deleted_Successfully, "Profile picture")))
}

// GetIDCardHandler says whether this account may keep an ID card and whether it does
func GetIDCardHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	response, err := GetIDCard(ctx, sessionId, ctx.GetString(constants.User_KEY))
	if err != nil {
		complaintReject(ctx, sessionId, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, utils.APIResponse{Code: http.StatusOK, Message: constants.Success, Data: response})
}

// SaveIDCardHandler takes the two sides of the card as a multipart form, in the fields
// front and back
func SaveIDCardHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	front, _ := ctx.FormFile("front")
	back, _ := ctx.FormFile("back")

	response, err := SaveIDCard(ctx, sessionId, ctx.GetString(constants.User_KEY), front, back)
	if err != nil {
		status := utils.ErrorStatus(err, http.StatusBadRequest)
		if err.Error() == constants.IDCard_Not_Available {
			status = http.StatusForbidden
		}
		complaintReject(ctx, sessionId, status, err)
		return
	}

	ctx.JSON(http.StatusOK, utils.APIResponse{Code: http.StatusOK, Message: fmt.Sprintf(constants.Updated_Successfully, "ID card"), Data: response})
}
