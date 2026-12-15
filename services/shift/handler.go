package shift

import (
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
)

// the owner builds a recurring shift for their service
func CreateShiftHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in CreateShiftHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)

	var request CreateShiftRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Creation_Failed, "shift"),
		})
		return
	}

	logger.LogDebug2("Request received in CreateShiftHandler", sessionId, request)

	if err := ValidateCreateShift(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := CreateShift(ctx, sessionId, ownerId, request)
	if err != nil {
		logger.LogError(sessionId, "create shift error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from CreateShiftHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Created_Successfully, "Shift"), resp))
}

// the owner changes the driver, vehicle, schedule or route of a shift
func UpdateShiftHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in UpdateShiftHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)

	var request UpdateShiftRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "shift"),
		})
		return
	}

	logger.LogDebug2("Request received in UpdateShiftHandler", sessionId, request)

	if err := ValidateUpdateShift(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := UpdateShift(ctx, sessionId, ownerId, request)
	if err != nil {
		logger.LogError(sessionId, "update shift error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from UpdateShiftHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Updated_Successfully, "Shift"), resp))
}

// the owner deletes a shift, it is archived first
func DeleteShiftHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DeleteShiftHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)
	shiftId := ctx.Query(constants.Shift_Key)

	if err := ValidateId(shiftId, "shift id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := DeleteShift(ctx, sessionId, ownerId, shiftId); err != nil {
		logger.LogError(sessionId, "delete shift error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from DeleteShiftHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Shift deleted")))
}

// the owner adds, moves and removes passengers of a shift in one call
func UpdateShiftPassengersHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in UpdateShiftPassengersHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)

	var request UpdateShiftPassengersRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "shift passengers"),
		})
		return
	}

	logger.LogDebug2("Request received in UpdateShiftPassengersHandler", sessionId, request)

	if err := ValidateUpdateShiftPassengers(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := UpdateShiftPassengers(ctx, sessionId, ownerId, request)
	if err != nil {
		logger.LogError(sessionId, "update passengers error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from UpdateShiftPassengersHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Updated_Successfully, "Shift passengers"), resp))
}

// one shift as its owner or its driver sees it
func GetShiftHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetShiftHandler", sessionId)

	userId := ctx.GetString(constants.User_KEY)
	shiftId := ctx.Query(constants.Shift_Key)

	if err := ValidateId(shiftId, "shift id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := GetShift(ctx, sessionId, userId, shiftId)
	if err != nil {
		logger.LogError(sessionId, "get shift error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetShiftHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

func readShiftListFilter(ctx *gin.Context) (shiftListFilter, error) {
	filter, err := ParseShiftListFilter(
		ctx.DefaultQuery(constants.Status_Key, ""),
		ctx.DefaultQuery(constants.Day_Of_Week_Key, ""),
		ctx.DefaultQuery(constants.Search_Loc_Key, ""),
		ctx.DefaultQuery(constants.Start_Time_Key, ""),
		ctx.DefaultQuery(constants.End_Time_Key, ""),
	)
	if err != nil {
		return filter, err
	}

	filter.Term, err = ParseTermFilter(ctx.Query("term"))

	return filter, err
}

// the shifts of the owner's service
func GetServiceShiftsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetServiceShiftsHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)

	filter, err := readShiftListFilter(ctx)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetServiceShifts(ctx, sessionId, ownerId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get shifts error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetServiceShiftsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// the shifts the calling driver is assigned to
func GetDriverShiftsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetDriverShiftsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	filter, err := readShiftListFilter(ctx)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetDriverShifts(ctx, sessionId, driverId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get shifts error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetDriverShiftsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// every shift the owner's service ever ran, deleted ones included
func GetShiftHistoryHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetShiftHistoryHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)
	serviceId := ctx.DefaultQuery(constants.Service_Key, "")

	if !utils.IsStringEmpty(serviceId) {
		if err := ValidateId(serviceId, "service id"); err != nil {
			logger.LogError(sessionId, "validation error: "+err.Error())
			ctx.JSON(http.StatusBadRequest, utils.APIResponse{
				Code:    http.StatusBadRequest,
				Message: err.Error(),
			})
			return
		}
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetShiftHistory(ctx, sessionId, ownerId, serviceId, page)
	if err != nil {
		logger.LogError(sessionId, "get shift history error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetShiftHistoryHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// who travelled on the owner's shifts, optionally one passenger
func GetPassengerHistoryHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengerHistoryHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)
	passengerId := ctx.DefaultQuery(constants.Passenger_Key, "")
	serviceId := ctx.DefaultQuery(constants.Service_Key, "")

	if !utils.IsStringEmpty(serviceId) {
		if err := ValidateId(serviceId, "service id"); err != nil {
			logger.LogError(sessionId, "validation error: "+err.Error())
			ctx.JSON(http.StatusBadRequest, utils.APIResponse{
				Code:    http.StatusBadRequest,
				Message: err.Error(),
			})
			return
		}
	}

	if !utils.IsStringEmpty(passengerId) {
		if err := ValidateId(passengerId, "passenger id"); err != nil {
			logger.LogError(sessionId, "validation error: "+err.Error())
			ctx.JSON(http.StatusBadRequest, utils.APIResponse{
				Code:    http.StatusBadRequest,
				Message: err.Error(),
			})
			return
		}
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetPassengerHistory(ctx, sessionId, ownerId, serviceId, passengerId, page)
	if err != nil {
		logger.LogError(sessionId, "get passenger history error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPassengerHistoryHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

func readTripFilter(ctx *gin.Context) (tripFilter, error) {
	return ParseTripFilter(
		ctx.DefaultQuery(constants.Status_Key, ""),
		ctx.DefaultQuery(constants.Date_Key, ""),
		ctx.DefaultQuery(constants.Shift_Key, ""),
	)
}

// the trips of the owner's service, a day at a time when a date is given
func GetServiceTripsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetServiceTripsHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)
	serviceId := ctx.DefaultQuery(constants.Service_Key, "")

	if !utils.IsStringEmpty(serviceId) {
		if err := ValidateId(serviceId, "service id"); err != nil {
			logger.LogError(sessionId, "validation error: "+err.Error())
			ctx.JSON(http.StatusBadRequest, utils.APIResponse{
				Code:    http.StatusBadRequest,
				Message: err.Error(),
			})
			return
		}
	}

	filter, err := readTripFilter(ctx)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetServiceTrips(ctx, sessionId, ownerId, serviceId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get trips error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetServiceTripsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// the driver starts the shift's trip that is due
func StartTripHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in StartTripHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request StartTripRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "start the trip"),
		})
		return
	}

	if err := ValidateStartTrip(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := StartTrip(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "start trip error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from StartTripHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Success_Info, "Trip started"), resp))
}

// the driver marks a stop of the trip under way reached
func ReachStopHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ReachStopHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request ReachStopRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "mark the stop"),
		})
		return
	}

	if err := ValidateReachStop(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := ReachStop(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "reach stop error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from ReachStopHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Success_Info, "Stop reached"), resp))
}

// one trip stop by stop, for its owner, its driver and the owner of its vehicle
func GetTripHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetTripHandler", sessionId)

	userId := ctx.GetString(constants.User_KEY)
	shiftId := ctx.Query(constants.Shift_Key)
	date := ctx.Query(constants.Date_Key)

	if err := ValidateTripQuery(shiftId, &date); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := GetTrip(ctx, sessionId, userId, shiftId, date)
	if err != nil {
		logger.LogError(sessionId, "get trip error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetTripHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// the trips the calling driver drives, still to come, under way or behind them
func GetDriverTripsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetDriverTripsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	filter, err := readTripFilter(ctx)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetDriverTrips(ctx, sessionId, driverId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get trips error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetDriverTripsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// the owner or the driver of a shift tells everybody on it something
func CreateAnnouncementHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in CreateAnnouncementHandler", sessionId)

	userId := ctx.GetString(constants.User_KEY)

	var request AnnouncementRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "make the announcement"),
		})
		return
	}

	if err := ValidateAnnouncement(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := CreateAnnouncement(ctx, sessionId, userId, request)
	if err != nil {
		logger.LogError(sessionId, "create announcement error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from CreateAnnouncementHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Success_Info, "Announcement sent"), resp))
}

// what was announced on a shift, for its owner, its driver and the owner of its vehicle
func GetAnnouncementsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetAnnouncementsHandler", sessionId)

	userId := ctx.GetString(constants.User_KEY)
	shiftId := ctx.Query(constants.Shift_Key)

	if err := ValidateId(shiftId, "shift id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetAnnouncements(ctx, sessionId, userId, shiftId, page)
	if err != nil {
		logger.LogError(sessionId, "get announcements error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetAnnouncementsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

func SearchShiftRequestsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in SearchShiftRequestsHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)

	filter, err := ParseShiftRequestSearch(
		ctx.DefaultQuery(constants.Search_Loc_Key, ""),
		ctx.DefaultQuery(constants.Day_Of_Week_Key, ""),
		ctx.DefaultQuery(constants.Start_Time_Key, ""),
		ctx.DefaultQuery(constants.End_Time_Key, ""),
	)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := SearchShiftRequests(ctx, sessionId, ownerId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "search shift requests error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from SearchShiftRequestsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// a passenger puts out a recurring requirement for owners to find
func CreateShiftRequestHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in CreateShiftRequestHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	var request ShiftRequestInput
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Creation_Failed, "shift request"),
		})
		return
	}

	logger.LogDebug2("Request received in CreateShiftRequestHandler", sessionId, request)

	if err := ValidateShiftRequest(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	requestId, openURL, err := AddShiftRequest(ctx, sessionId, passengerId, request)
	if err != nil {
		logger.LogError(sessionId, "create shift request error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from CreateShiftRequestHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Created_Successfully, "Shift request"), ShiftRequestResponse{RequestId: requestId, OpenURL: openURL}))
}

// the calling passenger's own shift requests
func GetMyShiftRequestsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetMyShiftRequestsHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	filter, err := ParseShiftRequestSearch(
		ctx.DefaultQuery(constants.Search_Loc_Key, ""),
		ctx.DefaultQuery(constants.Day_Of_Week_Key, ""),
		ctx.DefaultQuery(constants.Start_Time_Key, ""),
		ctx.DefaultQuery(constants.End_Time_Key, ""),
	)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := GetMyShiftRequests(ctx, sessionId, passengerId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get shift requests error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetMyShiftRequestsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// a passenger deletes one of their shift requests, it is archived first
func DeleteShiftRequestHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DeleteShiftRequestHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)
	requestId := ctx.Query(constants.Request_Key)

	if err := ValidateId(requestId, "request id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := DeleteShiftRequest(ctx, sessionId, passengerId, requestId); err != nil {
		logger.LogError(sessionId, "delete shift request error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from DeleteShiftRequestHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Shift request deleted")))
}

// the shifts the calling passenger is on
func GetPassengerShiftsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengerShiftsHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	filter, err := readShiftListFilter(ctx)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetPassengerShifts(ctx, sessionId, passengerId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get shifts error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPassengerShiftsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// one shift as a passenger on it sees it
func GetPassengerShiftHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengerShiftHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)
	shiftId := ctx.Query(constants.Shift_Key)

	if err := ValidateId(shiftId, "shift id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := GetPassengerShift(ctx, sessionId, passengerId, shiftId)
	if err != nil {
		logger.LogError(sessionId, "get shift error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPassengerShiftHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// the driver of a trip marks passengers absent, or travelling again
func DriverMarkAttendanceHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DriverMarkAttendanceHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request DriverAttendanceRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "attendance"),
		})
		return
	}

	if err := ValidateDriverAttendance(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := DriverMarkAttendance(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "driver mark attendance error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from DriverMarkAttendanceHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Updated_Successfully, "Attendance"), resp))
}

// a passenger marks themselves absent, or present again, for one trip
func MarkAttendanceHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in MarkAttendanceHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	var request MarkAttendanceRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "attendance"),
		})
		return
	}

	if err := ValidateMarkAttendance(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := MarkAttendance(ctx, sessionId, passengerId, request)
	if err != nil {
		logger.LogError(sessionId, "mark attendance error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from MarkAttendanceHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Updated_Successfully, "Attendance"), resp))
}

// the trips the calling passenger is on, still to come, under way or behind them
func GetPassengerTripsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengerTripsHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	filter, err := readTripFilter(ctx)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetPassengerTrips(ctx, sessionId, passengerId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get trips error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPassengerTripsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// one trip stop by stop, for a passenger on it
func GetPassengerTripHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengerTripHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)
	shiftId := ctx.Query(constants.Shift_Key)
	date := ctx.Query(constants.Date_Key)

	if err := ValidateTripQuery(shiftId, &date); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := GetPassengerTrip(ctx, sessionId, passengerId, shiftId, date)
	if err != nil {
		logger.LogError(sessionId, "get trip error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPassengerTripHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// what was announced on a shift the calling passenger is on
func GetPassengerAnnouncementsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengerAnnouncementsHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)
	shiftId := ctx.Query(constants.Shift_Key)

	if err := ValidateId(shiftId, "shift id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	resp, err := GetPassengerAnnouncements(ctx, sessionId, passengerId, shiftId, page)
	if err != nil {
		logger.LogError(sessionId, "get announcements error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPassengerAnnouncementsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// a passenger rates the driver of one day of a shift they travelled on
func RateShiftTripHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RateShiftTripHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	var request RateShiftTripRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: constants.General_Error,
		})
		return
	}

	if err := ValidateRateShiftTrip(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := RateShiftTrip(ctx, sessionId, passengerId, request)
	if err != nil {
		logger.LogError(sessionId, "rate shift trip error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RateShiftTripHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Added_Successfully, "Rating"), resp))
}

// GetOpenShiftHandler is what a shift's or a shift request's share link opens, served at
// /s/:id and /sr/:id. It sends the browser on to the app, on the shift or request while
// it is live and on the expired page after, and gives out nothing else.
func GetOpenShiftHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetOpenShiftHandler", sessionId)

	isShift := !strings.HasPrefix(ctx.Request.URL.Path, "/sr/")

	id, err := OpenShift(ctx, sessionId, ctx.Param("id"), isShift)
	if err != nil {
		logger.LogError(sessionId, err)
		ctx.Redirect(http.StatusFound, constants.APP_BASE_URL+"?page=expired")
		return
	}

	if isShift {
		ctx.Redirect(http.StatusFound, fmt.Sprintf("%s?page=shift&shift_id=%s", constants.APP_BASE_URL, id))
		return
	}

	ctx.Redirect(http.StatusFound, fmt.Sprintf("%s?page=shiftrequests&request_id=%s", constants.APP_BASE_URL, id))
}

// refuse answers a request that cannot be served with the reason, which is already fit
// for the caller to read.
func refuse(ctx *gin.Context, sessionId, what string, err error) {
	logger.LogError(sessionId, what+" error: "+err.Error())
	ctx.JSON(http.StatusBadRequest, utils.APIResponse{
		Code:    http.StatusBadRequest,
		Message: err.Error(),
	})
}

// the owner gives a term shift a later end date
func ExtendShiftHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in ExtendShiftHandler", sessionId)

	var request ExtendShiftRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		refuse(ctx, sessionId, "binding", fmt.Errorf(constants.Update_Failed, "shift"))
		return
	}

	if err := ValidateExtendShift(&request); err != nil {
		refuse(ctx, sessionId, "validation", err)
		return
	}

	resp, err := ExtendShift(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		refuse(ctx, sessionId, "extend shift", err)
		return
	}

	logger.LogInfo("Response returned from ExtendShiftHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Updated_Successfully, "Shift"), resp))
}

// the shifts of the services the calling passenger belongs to, theirs or not
func GetServiceShiftsForPassengerHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetServiceShiftsForPassengerHandler", sessionId)

	serviceId := ctx.Query(constants.Service_Key)
	if serviceId != "" {
		if err := ValidateId(serviceId, "service id"); err != nil {
			refuse(ctx, sessionId, "validation", err)
			return
		}
	}

	filter, err := readShiftListFilter(ctx)
	if err != nil {
		refuse(ctx, sessionId, "validation", err)
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		refuse(ctx, sessionId, "page", fmt.Errorf(constants.Invalid_Data, "page"))
		return
	}

	resp, err := GetServiceShiftsForPassenger(ctx, sessionId, ctx.GetString(constants.User_KEY), serviceId, filter, page)
	if err != nil {
		refuse(ctx, sessionId, "get shifts", err)
		return
	}

	logger.LogInfo("Response returned from GetServiceShiftsForPassengerHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// a passenger asks for a seat on a term shift of their service
func RequestShiftSeatHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RequestShiftSeatHandler", sessionId)

	var request ShiftJoinInput
	if err := ctx.ShouldBindJSON(&request); err != nil {
		refuse(ctx, sessionId, "binding", fmt.Errorf(constants.Creation_Failed, "shift join request"))
		return
	}

	if err := ValidateShiftJoin(&request); err != nil {
		refuse(ctx, sessionId, "validation", err)
		return
	}

	resp, err := RequestShiftSeat(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		refuse(ctx, sessionId, "request shift seat", err)
		return
	}

	logger.LogInfo("Response returned from RequestShiftSeatHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Created_Successfully, "Shift join request"), resp))
}

// a passenger takes back a request nobody has decided yet
func WithdrawShiftSeatRequestHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in WithdrawShiftSeatRequestHandler", sessionId)

	requestId := ctx.Query(constants.Request_Key)
	if err := ValidateId(requestId, "request id"); err != nil {
		refuse(ctx, sessionId, "validation", err)
		return
	}

	if err := WithdrawShiftSeatRequest(ctx, sessionId, ctx.GetString(constants.User_KEY), requestId); err != nil {
		refuse(ctx, sessionId, "withdraw shift join request", err)
		return
	}

	logger.LogInfo("Response returned from WithdrawShiftSeatRequestHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Shift join request withdrawn")))
}

// the seats the calling passenger has asked for
func GetMyShiftJoinsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetMyShiftJoinsHandler", sessionId)

	status, err := ParseJoinStatus(ctx.Query(constants.Status_Key), constants.Shift_Status_All)
	if err != nil {
		refuse(ctx, sessionId, "validation", err)
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		refuse(ctx, sessionId, "page", fmt.Errorf(constants.Invalid_Data, "page"))
		return
	}

	resp, err := GetMyShiftJoins(ctx, sessionId, ctx.GetString(constants.User_KEY), status, page)
	if err != nil {
		refuse(ctx, sessionId, "get join requests", err)
		return
	}

	logger.LogInfo("Response returned from GetMyShiftJoinsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// the requests for seats on the owner's shifts, the waiting ones unless asked otherwise
func GetShiftJoinsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetShiftJoinsHandler", sessionId)

	shiftId := ctx.Query(constants.Shift_Key)
	if shiftId != "" {
		if err := ValidateId(shiftId, "shift id"); err != nil {
			refuse(ctx, sessionId, "validation", err)
			return
		}
	}

	status, err := ParseJoinStatus(ctx.Query(constants.Status_Key), constants.Join_Request_Pending)
	if err != nil {
		refuse(ctx, sessionId, "validation", err)
		return
	}

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		refuse(ctx, sessionId, "page", fmt.Errorf(constants.Invalid_Data, "page"))
		return
	}

	resp, err := GetShiftJoins(ctx, sessionId, ctx.GetString(constants.User_KEY), shiftId, status, page)
	if err != nil {
		refuse(ctx, sessionId, "get join requests", err)
		return
	}

	logger.LogInfo("Response returned from GetShiftJoinsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// the owner approves or rejects requests for seats
func DecideShiftJoinsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DecideShiftJoinsHandler", sessionId)

	var request DecideShiftJoinsRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		refuse(ctx, sessionId, "binding", fmt.Errorf(constants.Update_Failed, "shift join requests"))
		return
	}

	if err := ValidateDecideShiftJoins(&request); err != nil {
		refuse(ctx, sessionId, "validation", err)
		return
	}

	resp, err := DecideShiftJoins(ctx, sessionId, ctx.GetString(constants.User_KEY), request)
	if err != nil {
		refuse(ctx, sessionId, "decide shift join requests", err)
		return
	}

	logger.LogInfo("Response returned from DecideShiftJoinsHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Updated_Successfully, "Shift join requests"), resp))
}

// the owner builds a shift from a chat poll, its voters riding from the stops they picked
func CreateShiftFromPollHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in CreateShiftFromPollHandler", sessionId)

	ownerId := ctx.GetString(constants.User_KEY)

	var request CreateShiftFromPollRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Creation_Failed, "shift"),
		})
		return
	}

	logger.LogDebug2("Request received in CreateShiftFromPollHandler", sessionId, request)

	if err := ValidateShiftFromPoll(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := CreateShiftFromPoll(ctx, sessionId, ownerId, request)
	if err != nil {
		logger.LogError(sessionId, "create shift from poll error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from CreateShiftFromPollHandler", sessionId)

	ctx.JSON(http.StatusOK, successResp(fmt.Sprintf(constants.Created_Successfully, "Shift"), resp))
}

// the driver's phone says where it is while their trip is under way. A 409 means there
// is nothing to share it for, and the app should stop sending
func ShareTripLocationHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	driverId := ctx.GetString(constants.User_KEY)

	var request TripLocationRequest
	if err := ctx.ShouldBind(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "share the location"),
		})
		return
	}

	if err := ValidateTripLocation(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := ShareTripLocation(ctx, sessionId, driverId, request)
	if err != nil {
		code := http.StatusBadRequest
		if err.Error() == constants.Location_Not_Shared {
			code = http.StatusConflict
		}
		ctx.JSON(code, utils.APIResponse{Code: code, Message: err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}

// where a trip is, for its owner, its driver and the owner of its vehicle
func GetTripLocationHandler(ctx *gin.Context) {
	tripLocationHandler(ctx, false)
}

// where a trip is, for a passenger on it
func GetPassengerTripLocationHandler(ctx *gin.Context) {
	tripLocationHandler(ctx, true)
}

func tripLocationHandler(ctx *gin.Context, asPassenger bool) {
	sessionId := xid.New().String()

	userId := ctx.GetString(constants.User_KEY)
	shiftId := ctx.Query(constants.Shift_Key)
	date := ctx.Query(constants.Date_Key)

	if err := ValidateTripQuery(shiftId, &date); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := GetTripLocation(ctx, sessionId, userId, shiftId, date, asPassenger)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	ctx.JSON(http.StatusOK, successResp(constants.Success, resp))
}
