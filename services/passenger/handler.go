package passenger

import (
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
)

// CancelSeatHandler lets a rider cancel their own booking, with its id and number.
func CancelSeatHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in CancelSeatHandler", sessionId)

	var request CancelSeatRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "cancel the seat"),
		})
		return
	}

	if err := ValidateCancelSeat(&request); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	if err := CancelSeat(ctx, sessionId, request); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Cancelled the seat")))
}

func BookSeatHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in BookSeatHandler", sessionId)

	var request BookSeatRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "book ride"),
		})
		return
	}

	logger.LogDebug2("Response received in BookSeatHandler", sessionId, request)

	err := ValidateBookSeat(sessionId, &request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	uuid, err := BookSeat(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "failed to book seat error: "+err.Error())
		status := utils.ErrorStatus(err, http.StatusBadRequest)
		ctx.JSON(status, utils.APIResponse{
			Code:    status,
			Message: err.Error(),
		})
		return
	}

	bookingResp := bookSeatResponse(fmt.Sprintf(constants.Success_Info, "Booked the seat"), uuid)

	logger.LogInfo("Response returned from GetBookSeatsHandler", sessionId)
	logger.LogDebug2("Response returned from GetBookSeatsHandler", sessionId, bookingResp)

	ctx.JSON(http.StatusOK, bookingResp)
}

func RideRequestHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RideRequestHandler", sessionId)

	var request RideRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "broadcasted request"),
		})
		return
	}

	logger.LogDebug2("Response received in RideRequestHandler", sessionId, request)

	err := ValidateRideRequest(sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	requestId, openURL, err := RequestRide(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "failed to save ride request error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	bookingResp := rideRequestResponse(fmt.Sprintf(constants.Success_Info, "Request broadcasted"), requestId, openURL)

	logger.LogInfo("Response returned from RideRequestHandler", sessionId)
	logger.LogDebug2("Response returned from RideRequestHandler", sessionId, bookingResp)

	ctx.JSON(http.StatusOK, bookingResp)
}

func GetRideRequestsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetRideRequestsHandler", sessionId)

	request := getRideRequestFromQuery(ctx, sessionId)

	logger.LogDebug2("Response received in GetRideRequestsHandler", sessionId, request)

	err := ValidateGetRideRequest(sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	rides, totalPages, err := GetRequestedRides(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "failed to save ride request error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if totalPages == 0 {
		logger.LogError(sessionId, "no rides found error")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusNoContent,
			Message: constants.Ride_Not_Found,
		})
		return
	}

	rideRequestDetailsResp := filteredRideRequestsResp(rides, totalPages)

	logger.LogInfo("Response returned from GetRideRequestsHandler", sessionId)
	logger.LogDebug2("Response returned from GetRideRequestsHandler", sessionId, rideRequestDetailsResp)

	ctx.JSON(http.StatusOK, rideRequestDetailsResp)
}

func GetRideRequestHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetRideRequestHandler", sessionId)

	rideRequestId := ctx.Query(constants.Ride_Request_Key)
	if utils.IsStringEmpty(rideRequestId) {
		err := fmt.Errorf(constants.Not_Found, "ride")
		logger.LogError(sessionId, err)
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if !utils.IsUUID(rideRequestId) {
		var err error
		rideRequestId, err = redis.GetRedisValue(database.DatabaseConn.RedisConn, rideRequestId)
		if err != nil {
			logger.LogError(sessionId, "error: "+err.Error())
			ctx.JSON(http.StatusBadRequest, utils.APIResponse{
				Code:    http.StatusBadRequest,
				Message: err.Error(),
			})
			return
		}
	}

	rideRequest, err := GetRequestedRide(ctx, sessionId, rideRequestId)
	if err != nil {
		logger.LogError(sessionId, "error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	rideRequestResp := rideRequestDetailsResp(rideRequest)

	logger.LogInfo("Response received in GetRideRequestHandler", sessionId)
	logger.LogDebug2("Response received in GetRideRequestHandler", sessionId, rideRequestResp)

	ctx.JSON(http.StatusOK, rideRequestResp)
}

// creates a passenger account
func DeletePassengerProfileHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DeletePassengerProfileHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	if err := ValidatePassengerId(passengerId); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := DeletePassengerProfile(ctx, sessionId, passengerId); err != nil {
		logger.LogError(sessionId, "delete profile error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from DeletePassengerProfileHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Deleted_Successfully, "Passenger")))
}

// an approved Pick & Drop passenger sets the days and places they need the service
func SetAvailabilityHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in SetAvailabilityHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	var request AvailabilityRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "availability"),
		})
		return
	}

	logger.LogDebug2("Request received in SetAvailabilityHandler", sessionId, request)

	if err := ValidateAvailability(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := SetAvailability(ctx, sessionId, passengerId, request); err != nil {
		logger.LogError(sessionId, "set availability error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from SetAvailabilityHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Availability")))
}

// the whole week of the passenger's requirement
func GetAvailabilityHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetAvailabilityHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	serviceId, days, locations, err := GetAvailability(ctx, sessionId, passengerId)
	if err != nil {
		logger.LogError(sessionId, "get availability error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetAvailabilityHandler", sessionId)

	ctx.JSON(http.StatusOK, availabilityResp(serviceId, days, locations))
}

// SaveNotificationSettingsHandler saves the places a passenger's device follows. Rides
// taking in one of them are pushed to the device with their link, and are never kept.
func SaveNotificationSettingsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in SaveNotificationSettingsHandler", sessionId)

	var request NotificationSettingsRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "save the notification settings"),
		})
		return
	}

	logger.LogDebug2("Request received in SaveNotificationSettingsHandler", sessionId, request)

	err := ValidateNotificationSettings(&request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	setting, err := SaveNotificationSettings(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "failed to save notification settings error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	settingsResp := notificationSettingsResp(setting)

	logger.LogInfo("Response returned from SaveNotificationSettingsHandler", sessionId)
	logger.LogDebug2("Response returned from SaveNotificationSettingsHandler", sessionId, settingsResp)

	ctx.JSON(http.StatusOK, settingsResp)
}

func GetNotificationSettingsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetNotificationSettingsHandler", sessionId)

	deviceId := ctx.Query(constants.Device_Key)
	err := ValidateDeviceId(deviceId)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	setting, err := GetNotificationSettings(ctx, sessionId, deviceId)
	if err != nil {
		logger.LogError(sessionId, "failed to get notification settings error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	settingsResp := notificationSettingsResp(setting)

	logger.LogInfo("Response returned from GetNotificationSettingsHandler", sessionId)
	logger.LogDebug2("Response returned from GetNotificationSettingsHandler", sessionId, settingsResp)

	ctx.JSON(http.StatusOK, settingsResp)
}

// a passenger rates the driver of a ride they booked
func RateRideHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RateRideHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	var request RateRideRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: constants.General_Error,
		})
		return
	}

	if err := ValidateRateRide(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := RateRide(ctx, sessionId, passengerId, request)
	if err != nil {
		logger.LogError(sessionId, "rate ride error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RateRideHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Added_Successfully, "Rating"),
		Data:    resp,
	})
}

// a passenger turns the parent account type on, or back off
func SetAccountTypeHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in SetAccountTypeHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	var request AccountTypeRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "account type"),
		})
		return
	}

	if err := ValidateAccountType(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := SetAccountType(ctx, sessionId, passengerId, request); err != nil {
		logger.LogError(sessionId, "account type error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from SetAccountTypeHandler", sessionId)

	ctx.JSON(http.StatusOK, accountTypeResp(fmt.Sprintf(constants.Updated_Successfully, "Account type"), request.AccountType))
}

// a parent lists their sub accounts and the limit their account type allows
func GetSubAccountsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetSubAccountsHandler", sessionId)

	accountType, maxSubAccounts, accounts, err := GetSubAccounts(ctx, sessionId, ctx.GetString(constants.User_KEY))
	if err != nil {
		logger.LogError(sessionId, "get sub accounts error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetSubAccountsHandler", sessionId)

	ctx.JSON(http.StatusOK, subAccountsResp(accountType, maxSubAccounts, accounts))
}

// a parent makes a sub account for somebody they travel for
func CreateSubAccountHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in CreateSubAccountHandler", sessionId)

	var request CreateSubAccountRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Creation_Failed, "sub account"),
		})
		return
	}

	if err := ValidateCreateSubAccount(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	account, err := CreateSubAccount(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		logger.LogError(sessionId, "create sub account error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from CreateSubAccountHandler", sessionId)

	ctx.JSON(http.StatusOK, subAccountResp(fmt.Sprintf(constants.Created_Successfully, "Sub account"), account))
}

// a parent renames a sub account or changes its gender
func UpdateSubAccountHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in UpdateSubAccountHandler", sessionId)

	var request UpdateSubAccountRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "sub account"),
		})
		return
	}

	if err := ValidateUpdateSubAccount(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	account, err := UpdateSubAccount(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		logger.LogError(sessionId, "update sub account error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from UpdateSubAccountHandler", sessionId)

	ctx.JSON(http.StatusOK, subAccountResp(fmt.Sprintf(constants.Updated_Successfully, "Sub account"), account))
}

// a parent removes a sub account, which also takes it off its shifts and services
func DeleteSubAccountHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DeleteSubAccountHandler", sessionId)

	subAccountId := ctx.Query("sub_account_id")
	if err := ValidateSubAccountId(subAccountId); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := DeleteSubAccount(ctx, sessionId, ctx.GetString(constants.User_KEY), subAccountId); err != nil {
		logger.LogError(sessionId, "delete sub account error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from DeleteSubAccountHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Deleted_Successfully, "Sub account")))
}
