package driver

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
	"strings"
)

// creates a driver account
func SetDriverPinHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in SetDriverPinHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	var request PinRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "read the pin"),
		})
		return
	}
	pin := request.Pin

	err := ValidateDriverProfileInfo(driverId)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	err = ValidatePin(pin)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	err = SetDriverPin(ctx, sessionId, driverId, pin)
	if err != nil {
		logger.LogError(sessionId, "set driver pin error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response received in SetDriverPinHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Driver pin set")))
}

// registers a vehicle in the name of a driver
func RegisterVehicleHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RegisterVehicleHandler", sessionId)

	var request VehicleRegistrationRequest
	if err := ctx.ShouldBind(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Registeration_Failed, "vehicle"),
		})
		return
	}

	logger.LogDebug2("Response received in RegisterVehicleHandler", sessionId, request)

	err := ValidateVehicleRegistration(&request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	// the car's picture, when the app sent one with the registration
	if header, formErr := ctx.FormFile("picture"); formErr == nil {
		path, imageErr := utils.SaveImage(constants.Media_Vehicles, header)
		if imageErr != nil {
			logger.LogError(sessionId, "picture error: "+imageErr.Error())
			ctx.JSON(http.StatusBadRequest, utils.APIResponse{
				Code:    http.StatusBadRequest,
				Message: imageErr.Error(),
			})
			return
		}

		request.Picture = path
	}

	vehicleId, otp, err := RegisterVehicle(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "registration error: "+err.Error())
		// a picture for a car that was not registered is not kept
		utils.DeleteImage(request.Picture)
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	registrationResp := registerVehicleResp(vehicleId, otp, request.Picture)

	logger.LogInfo("Response received in RegisterVehicleHandler", sessionId)
	logger.LogDebug2("Response received in RegisterVehicleHandler", sessionId, registrationResp)

	ctx.JSON(http.StatusOK, registrationResp)
}

// create a session for driver
func RateDriverHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RateDriverHandler", sessionId)

	var request RateDriverRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: constants.General_Error,
		})
		return
	}

	logger.LogDebug2("Response received in RateDriverHandler", sessionId, request)

	err := ValidateRateDriver(&request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	err = RateDriver(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "registration error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	ratingResp := rateDriverResp()

	logger.LogInfo("Response received in RateDriverHandler", sessionId)
	logger.LogDebug2("Response received in RateDriverHandler", sessionId, ratingResp)

	ctx.JSON(http.StatusOK, ratingResp)
}

func DriverProfileInfoHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DriverProfileInfoHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	err := ValidateDriverProfileInfo(driverId)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	driverDetails, err := DriverProfileInfo(ctx, sessionId, driverId)
	if err != nil {
		logger.LogError(sessionId, err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	ratingResp := dirverProfileResp(driverDetails)

	logger.LogInfo("Response received in DriverProfileInfoHandler", sessionId)
	logger.LogDebug2("Response received in DriverProfileInfoHandler", sessionId, ratingResp)

	ctx.JSON(http.StatusOK, ratingResp)
}

func UpdateVehicleHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in UpdateVehicleHandler", sessionId)

	var request VehicleUpdateRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "vehicle"),
		})
		return
	}

	logger.LogDebug2("Response received in UpdateVehicleHandler", sessionId, request)

	err := ValidateVehicleUpdate(&request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	err = UpdateVehicle(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "update error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	registrationResp := updateVehicleResp(request.VehicleId, request.Status)

	logger.LogInfo("Response received in UpdateVehicleHandler", sessionId)
	logger.LogDebug2("Response received in UpdateVehicleHandler", sessionId, registrationResp)

	ctx.JSON(http.StatusOK, registrationResp)
}

func DeleteDriverProfileHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DeleteDriverProfileHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	var request PinRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "read the pin"),
		})
		return
	}
	pin := request.Pin

	err := ValidateDriverProfileInfo(driverId)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	err = ValidatePin(pin)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	err = DeleteProfile(ctx, sessionId, driverId, pin)
	if err != nil {
		logger.LogError(sessionId, err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response received in DeleteDriverProfileHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
	})
}

// reset's drivers password
func ChangePinHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ChangePinHandler", sessionId)

	var request ChangePinRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "change Pin"),
		})
		return
	}

	logger.LogDebug2("Response received in ChangePinHandler", sessionId, request)

	driverId := ctx.GetString(constants.User_KEY)
	err := ValidateChangePin(driverId, &request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	otp, err := ChangePin(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "reset pin error: "+err.Error())
		status := utils.ErrorStatus(err, http.StatusBadRequest)
		ctx.JSON(status, utils.APIResponse{
			Code:    status,
			Message: err.Error(),
		})
		return
	}

	resetResp := changePinResp(otp)

	logger.LogInfo("Response received in ChangePinHandler", sessionId)
	logger.LogDebug2("Response received in ChangePinHandler", sessionId, resetResp)

	ctx.JSON(http.StatusOK, resetResp)
}

// recover driver's Pin
func ForgotPinHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ForgotPinHandler", sessionId)

	mobileNumber := utils.HandleMobileNumberInQuery(ctx.Query(constants.MOBILE_NUMBER_QUERY))

	logger.LogDebug2("Response received in ForgotPinHandler", sessionId, mobileNumber)

	err := ValidateForgotPin(mobileNumber)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	otp, err := ForgotPin(ctx, sessionId, mobileNumber)
	if err != nil {
		logger.LogError(sessionId, "forgot pin error: "+err.Error())
		status := utils.ErrorStatus(err, http.StatusBadRequest)
		ctx.JSON(status, utils.APIResponse{
			Code:    status,
			Message: err.Error(),
		})
		return
	}

	resetResp := forgotPinResp(otp)

	logger.LogInfo("Response received in ChangePinHandler", sessionId)
	logger.LogDebug2("Response received in ChangePinHandler", sessionId, resetResp)

	ctx.JSON(http.StatusOK, resetResp)
}

func GetVehicleHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetVehicleHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	status := ctx.Query(constants.Status_Key)
	err := ValidateDriverProfileInfo(driverId)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	vehicleDetails, err := GetVehicles(ctx, sessionId, driverId, status)
	if err != nil {
		logger.LogError(sessionId, err.Error())
		if err.Error() == constants.Ride_Not_Found {
			ctx.JSON(http.StatusBadRequest, utils.APIResponse{
				Code:    http.StatusBadRequest,
				Message: err.Error(),
				Data: VehiclesResponse{
					Vehicles: []Vehicles{},
				},
			})
		} else {
			ctx.JSON(http.StatusBadRequest, utils.APIResponse{
				Code:    http.StatusBadRequest,
				Message: err.Error(),
				Data: VehiclesResponse{
					Vehicles: []Vehicles{},
				},
			})
		}
		return
	}

	vehicleResp := vehicleInfoResp(vehicleDetails)

	logger.LogInfo("Response received in GetVehicleHandler", sessionId)
	logger.LogDebug2("Response received in GetVehicleHandler", sessionId, vehicleResp)

	ctx.JSON(http.StatusOK, vehicleResp)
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

	driverId := ctx.GetString(constants.User_KEY)

	uuid, err := BookSeat(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "failed to book/unbook seat error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	action := "UnBooked"
	if request.IsBook {
		action = "Booked"
	}
	bookingResp := bookSeatResponse(fmt.Sprintf(constants.Success_Info, fmt.Sprintf("%s the seat", action)), uuid)

	logger.LogInfo("Response returned from GetBookSeatsHandler", sessionId)
	logger.LogDebug2("Response returned from GetBookSeatsHandler", sessionId, bookingResp)

	ctx.JSON(http.StatusOK, bookingResp)
}

func GetBookSeatHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetBookSeatHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	rideId := ctx.Query(constants.Ride_Key)
	err := ValidateGetBookSeat(sessionId, rideId)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	bookings, err := GetBookedSeat(ctx, sessionId, driverId, rideId)
	if err != nil {
		logger.LogError(sessionId, "failed to book/unbook seat error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	bookingResp := getBookedSeatsResp(bookings)

	logger.LogInfo("Response returned from GetBookSeatsHandler", sessionId)
	logger.LogDebug2("Response returned from GetBookSeatsHandler", sessionId, bookingResp)

	ctx.JSON(http.StatusOK, bookingResp)
}

func ReserveSeatHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ReserveSeatHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	bookingId := ctx.Query(constants.Booking_Key)

	err := ValidateReserveSeat(sessionId, bookingId)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	err = ReserveSeat(ctx, sessionId, bookingId, driverId)
	if err != nil {
		logger.LogError(sessionId, "failed to reserve seat error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	reservationResp := utils.GeneralSuccessResp("Seat reserved successfully")

	logger.LogInfo("Response returned from ReserveSeatHandler", sessionId)
	logger.LogDebug2("Response returned from ReserveSeatHandler", sessionId, reservationResp)

	ctx.JSON(http.StatusOK, reservationResp)
}

// CancelSeatHandler cancels a booking on the driver's own ride, by its booking id.
func CancelSeatHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in CancelSeatHandler", sessionId)

	bookingId := ctx.Query(constants.Booking_Key)
	if err := ValidateReserveSeat(sessionId, bookingId); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	if err := CancelSeat(ctx, sessionId, bookingId, ctx.GetString(constants.User_KEY)); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Cancelled the seat")))
}

// SaveNotificationSettingsHandler saves the places a driver follows. Ride requests taking
// in one of them are pushed to the driver with their link, and are never kept.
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

	driverId := ctx.GetString(constants.User_KEY)
	err := ValidateNotificationSettings(driverId, &request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	setting, err := SaveNotificationSettings(ctx, sessionId, driverId, request)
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

	driverId := ctx.GetString(constants.User_KEY)
	err := ValidateDriverProfileInfo(driverId)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	setting, err := GetNotificationSettings(ctx, sessionId, driverId)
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

// SaveWeeklyTipsHandler turns the weekly "post a ride" nudge on or off for the calling
// driver. Ride ending notices are not affected, they belong to the driver's own rides.
func SaveWeeklyTipsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in SaveWeeklyTipsHandler", sessionId)

	var request WeeklyTipsRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "save the weekly tips setting"),
		})
		return
	}

	driverId := ctx.GetString(constants.User_KEY)
	if err := ValidateDriverProfileInfo(driverId); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	if err := SaveWeeklyTips(ctx, sessionId, driverId, request.Enabled); err != nil {
		logger.LogError(sessionId, "failed to save weekly tips error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	logger.LogInfo("Response returned from SaveWeeklyTipsHandler", sessionId)

	ctx.JSON(http.StatusOK, weeklyTipsResp(request.Enabled))
}

func GetWeeklyTipsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetWeeklyTipsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	if err := ValidateDriverProfileInfo(driverId); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	enabled, err := GetWeeklyTips(ctx, sessionId, driverId)
	if err != nil {
		logger.LogError(sessionId, "failed to get weekly tips error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	logger.LogInfo("Response returned from GetWeeklyTipsHandler", sessionId)

	ctx.JSON(http.StatusOK, weeklyTipsResp(enabled))
}

// the reviews the calling driver received from passengers
func GetDriverRatingsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetDriverRatingsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetDriverRatings(ctx, sessionId, driverId, page)
	if err != nil {
		logger.LogError(sessionId, "get ratings error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetDriverRatingsHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data:    resp,
	})
}

// everything a driver's dashboard tab shows, in one call
func GetDashboardHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetDashboardHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	resp, err := GetDashboard(ctx, sessionId, driverId)
	if err != nil {
		logger.LogError(sessionId, "get dashboard error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetDashboardHandler", sessionId)

	ctx.JSON(http.StatusOK, resp)
}

// the bookings on the driver's active rides still waiting to be reserved
func GetPendingBookingsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPendingBookingsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetPendingBookings(ctx, sessionId, driverId, page)
	if err != nil {
		logger.LogError(sessionId, "get pending bookings error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPendingBookingsHandler", sessionId)

	ctx.JSON(http.StatusOK, resp)
}

// the driver reserves several bookings at once, what the dashboard's reserve all sends
func ReserveBookingsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ReserveBookingsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request ReserveBookingsRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "reserve the bookings"),
		})
		return
	}

	if err := ValidateReserveBookings(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := ReserveBookings(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "reserve bookings error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from ReserveBookingsHandler", sessionId)

	ctx.JSON(http.StatusOK, resp)
}

////////////////////////////// VERIFICATION //////////////////////////////

// asks for the verified badge, an admin answers
func ApplyForVerificationHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ApplyForVerificationHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	// the body is optional, a bare POST asks for the identity badge
	var request VerificationApplyRequest
	if err := ctx.ShouldBindJSON(&request); err != nil && !errors.Is(err, io.EOF) {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Unable_To_Do_Job, "read the request"),
		})
		return
	}

	if err := ValidateVerificationApply(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := ApplyForVerification(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "apply for verification error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from ApplyForVerificationHandler", sessionId)

	ctx.JSON(http.StatusOK, resp)
}

// whether the driver is verified, and what became of their latest request
func GetVerificationHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetVerificationHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	resp, err := GetVerification(ctx, sessionId, driverId)
	if err != nil {
		logger.LogError(sessionId, "get verification error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetVerificationHandler", sessionId)

	ctx.JSON(http.StatusOK, resp)
}

// takes back a verification request nobody has answered yet
func WithdrawVerificationHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in WithdrawVerificationHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	requestId := ctx.Query(constants.Request_Key)

	if err := utils.ValidateId(requestId); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := WithdrawVerification(ctx, sessionId, driverId, requestId)
	if err != nil {
		logger.LogError(sessionId, "withdraw verification error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from WithdrawVerificationHandler", sessionId)

	ctx.JSON(http.StatusOK, resp)
}

// UploadVehiclePictureHandler replaces a vehicle's picture. It is a multipart form with
// the picture in the field picture and the driver's pin in the field pin.
func UploadVehiclePictureHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in UploadVehiclePictureHandler", sessionId)

	vehicleId := ctx.Query(constants.Vehicle_Key)
	if err := utils.ValidateId(vehicleId); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: fmt.Sprintf(constants.Invalid_Data, "vehicle id")})
		return
	}

	if err := ValidatePin(ctx.PostForm("pin")); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	header, err := ctx.FormFile("picture")
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: constants.Image_Required})
		return
	}

	picture, err := SetVehiclePicture(ctx, sessionId, vehicleId, ctx.PostForm("pin"), header)
	if err != nil {
		logger.LogError(sessionId, "vehicle picture error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, utils.APIResponse{Code: http.StatusOK, Message: fmt.Sprintf(constants.Updated_Successfully, "Vehicle picture"),
		Data: map[string]string{"vehicleId": vehicleId, "picture": picture}})
}

// sends a picture of a document with the verification request that is waiting
func UploadVerificationDocumentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in UploadVerificationDocumentHandler", sessionId)

	requestId := ctx.Query(constants.Request_Key)
	if err := utils.ValidateId(requestId); err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: fmt.Sprintf(constants.Invalid_Data, "request id")})
		return
	}

	label := strings.TrimSpace(ctx.PostForm("label"))
	if label == "" {
		label = "document"
	}
	if len(label) > 40 || utils.RefuseMarkup("label", label) != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: fmt.Sprintf(constants.Invalid_Data, "label")})
		return
	}

	header, err := ctx.FormFile("document")
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: constants.Image_Required})
		return
	}

	items, err := UploadVerificationDocument(ctx, sessionId, ctx.GetString(constants.User_KEY), requestId, label, header)
	if err != nil {
		logger.LogError(sessionId, "verification document error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{Code: http.StatusBadRequest, Message: err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, utils.APIResponse{Code: http.StatusOK, Message: fmt.Sprintf(constants.Created_Successfully, "Document"),
		Data: map[string]any{"requestId": requestId, "documents": items}})
}
