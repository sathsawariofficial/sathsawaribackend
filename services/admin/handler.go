package admin

import (
	"errors"
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
)

// create a session for admin
func LoginAdminHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in LoginAdminHandler", sessionId)

	var request AdminLoginRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: constants.General_Error,
		})
		return
	}

	logger.LogDebug2("Request received in LoginAdminHandler", sessionId, request)

	err := ValidateAdminLogin(&request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	adminSessionId, admin, err := LoginAdmin(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "login error: "+err.Error())
		status := utils.ErrorStatus(err, http.StatusBadRequest)
		ctx.JSON(status, utils.APIResponse{
			Code:    status,
			Message: err.Error(),
		})
		return
	}

	database.RecordAudit(ctx, admin.ID, "admin.login", "admin", admin.ID, "", ctx.ClientIP())

	adminLoginResp := loginAdminResp(adminSessionId, admin)

	logger.LogInfo("Response received in LoginAdminHandler", sessionId)
	logger.LogDebug2("Response received in LoginAdminHandler", sessionId, adminLoginResp)

	ctx.JSON(http.StatusOK, adminLoginResp)
}

func GetDriverDetailsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetDriverDetailsHandler", sessionId)

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "page")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: DriverDetailsResponse{
				Details: []DriverWithVehicle{},
			},
		})
		return
	}

	err = ValidatePage(page)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "page")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: DriverDetailsResponse{
				Details: []DriverWithVehicle{},
			},
		})
		return
	}

	driverDetails, totalRows, err := GetDrivers(ctx, sessionId, page)
	if err != nil {
		logger.LogError(sessionId, "get driver details error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: DriverDetailsResponse{
				Details: []DriverWithVehicle{},
			},
		})
		return
	}

	if totalRows == 0 {
		logger.LogError(sessionId, "no drivers found error")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusNoContent,
			Message: fmt.Sprintf(constants.Not_Found, "Driver"),
			Data: DriverDetailsResponse{
				Details: []DriverWithVehicle{},
			},
		})
		return
	}

	driverDetailsResp := driverDetailsResp(driverDetails, totalRows)

	logger.LogInfo("Response returned from GetDriverDetailsHandler", sessionId)
	logger.LogDebug2("Response returned from GetDriverDetailsHandler", sessionId, driverDetailsResp)

	ctx.JSON(http.StatusOK, driverDetailsResp)
}

func GetVehiclesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetVehiclesHandler", sessionId)

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "page")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: VehicleDetailsResponse{
				Vehicles: []Vehicle{},
			},
		})
		return
	}

	err = ValidatePage(page)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "page")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: VehicleDetailsResponse{
				Vehicles: []Vehicle{},
			},
		})
		return
	}

	vehicles, totalRows, err := GetVehicles(ctx, sessionId, page)
	if err != nil {
		logger.LogError(sessionId, "get vechile details error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: VehicleDetailsResponse{
				Vehicles: []Vehicle{},
			},
		})
		return
	}

	if totalRows == 0 {
		logger.LogError(sessionId, "no vehicles found error")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusNoContent,
			Message: fmt.Sprintf(constants.Not_Found, "Vehicles"),
			Data: VehicleDetailsResponse{
				Vehicles: []Vehicle{},
			},
		})
		return
	}

	vehicleDetailsResp := vechileDetailsResp(vehicles, totalRows)

	logger.LogInfo("Response returned from GetVehiclesHandler", sessionId)
	logger.LogDebug2("Response returned from GetVehiclesHandler", sessionId, vehicleDetailsResp)

	ctx.JSON(http.StatusOK, vehicleDetailsResp)
}

func GetRidesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetRidesHandler", sessionId)

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "page")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: RideDetailsResponse{
				Rides: []RideDetail{},
			},
		})
		return
	}

	err = ValidatePage(page)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "page")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: RideDetailsResponse{
				Rides: []RideDetail{},
			},
		})
		return
	}

	rides, totalRows, err := GetRides(ctx, sessionId, page)
	if err != nil {
		logger.LogError(sessionId, "get ride details error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: RideDetailsResponse{
				Rides: []RideDetail{},
			},
		})
		return
	}

	if totalRows == 0 {
		logger.LogError(sessionId, "no rides found error")
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusNoContent,
			Message: fmt.Sprintf(constants.Not_Found, "Rides"),
			Data: RideDetailsResponse{
				Rides: []RideDetail{},
			},
		})
		return
	}

	rideDetailsResp := rideDetailsResp(rides, totalRows)

	logger.LogInfo("Response returned from GetRidesHandler", sessionId)
	logger.LogDebug2("Response returned from GetRidesHandler", sessionId, rideDetailsResp)

	ctx.JSON(http.StatusOK, rideDetailsResp)
}

func DeleteDriverHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DeleteDriverHandler", sessionId)

	err := DeleteDriver(ctx, sessionId)
	if err != nil {
		logger.LogError(sessionId, err)
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: DriverDetailsResponse{
				Details: []DriverWithVehicle{},
			},
		})
		return
	}

	auditAdmin(ctx, "driver.delete", "driver", ctx.Query(constants.User_KEY), "")
	logger.LogInfo("Response returned from DeleteDriverHandler", sessionId)
	logger.LogDebug2("Response returned from DeleteDriverHandler", sessionId, driverDetailsResp)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(constants.Success))
}

func AdminBroadcastHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in AdminBroadcastHandler", sessionId)

	var request AdminBroadcastRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: constants.General_Error,
		})
		return
	}

	logger.LogDebug2("Request received in AdminBroadcastHandler", sessionId, request)

	err := ValidateBoardcastRequest(&request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	err = CreateAdminBroadcastRequest(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "broadcast error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	auditAdmin(ctx, "broadcast.send", "broadcast", "", request.Title+" -> "+request.UserType)
	logger.LogInfo("Response returned from AdminBroadcastHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(constants.Success))
}

func AnnouncementHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in AnnouncementHandler", sessionId)

	var request AnnouncementRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: constants.General_Error,
		})
		return
	}

	logger.LogDebug2("Request received in AnnouncementHandler", sessionId, request)

	err := ValidateAnnouncementRequest(&request)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	err = CreateAnnouncement(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, "announcement creation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	auditAdmin(ctx, "announcement.create", "announcement", "", request.Title)
	logger.LogInfo("Response returned from AnnouncementHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(constants.Success))
}

func GetApprochRequestsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetApprochRequestsHandler", sessionId)

	approchType := ctx.Query(constants.Type_Key)
	page := ctx.Query(constants.Page_Key)

	err := ValidateApprochInfoReq(approchType, page)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	approches, totalRows, err := GetApprochRequest(ctx, sessionId, approchType, utils.ToInt(page))
	if err != nil {
		logger.LogError(sessionId, err)
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
			Data: DriverDetailsResponse{
				Details: []DriverWithVehicle{},
			},
		})
		return
	}

	resp := createApprochInfoResp(approches, totalRows)

	logger.LogInfo("Response returned from GetApprochRequestsHandler", sessionId)
	logger.LogDebug2("Response returned from GetApprochRequestsHandler", sessionId, resp)

	ctx.JSON(http.StatusOK, resp)
}

// the whole platform counted in one call, the admin's first screen
func GetOverviewHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetOverviewHandler", sessionId)

	overview, err := GetPlatformOverview(ctx, sessionId)
	if err != nil {
		logger.LogError(sessionId, "get overview error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	overviewResp := platformOverviewResp(overview)

	logger.LogInfo("Response returned from GetOverviewHandler", sessionId)

	ctx.JSON(http.StatusOK, overviewResp)
}

// lists passenger accounts, searchable by name or number
func GetPassengersHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengersHandler", sessionId)

	search := ctx.DefaultQuery(constants.Search_Loc_Key, "")
	status := ctx.DefaultQuery(constants.Status_Key, "")

	if err := ValidateSearchFilters(status); err != nil {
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

	passengers, totalRows, err := GetPassengers(ctx, sessionId, search, status, page)
	if err != nil {
		logger.LogError(sessionId, "get passengers error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	passengersResp := passengersResp(passengers, totalRows)

	logger.LogInfo("Response returned from GetPassengersHandler", sessionId)

	ctx.JSON(http.StatusOK, passengersResp)
}

// one passenger account
func GetPassengerProfileHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengerProfileHandler", sessionId)

	passengerId := ctx.Query(constants.Passenger_Key)

	if err := utils.ValidateId(passengerId); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "passenger id"),
		})
		return
	}

	passenger, err := GetPassengerProfile(ctx, sessionId, passengerId)
	if err != nil {
		logger.LogError(sessionId, "get passenger error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	profileResp := passengerProfileResp(passenger)

	logger.LogInfo("Response returned from GetPassengerProfileHandler", sessionId)

	ctx.JSON(http.StatusOK, profileResp)
}

// switches a passenger account on or off without destroying anything
func UpdatePassengerStatusHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in UpdatePassengerStatusHandler", sessionId)

	adminId := ctx.GetString(constants.User_KEY)
	passengerId := ctx.Query(constants.Passenger_Key)

	var request AdminStatusRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "passenger"),
		})
		return
	}

	if err := ValidateAccountStatus(passengerId, &request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := UpdatePassengerStatus(ctx, sessionId, adminId, passengerId, request.Status); err != nil {
		logger.LogError(sessionId, "update passenger status error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	auditAdmin(ctx, "passenger.status", "passenger", passengerId, request.Status)
	logger.LogInfo("Response returned from UpdatePassengerStatusHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Passenger")))
}

// removes a passenger account and everything still pointing at it
func DeletePassengerHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DeletePassengerHandler", sessionId)

	adminId := ctx.GetString(constants.User_KEY)
	passengerId := ctx.Query(constants.Passenger_Key)

	if err := utils.ValidateId(passengerId); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "passenger id"),
		})
		return
	}

	if err := DeletePassenger(ctx, sessionId, adminId, passengerId); err != nil {
		logger.LogError(sessionId, "delete passenger error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	auditAdmin(ctx, "passenger.delete", "passenger", passengerId, "")
	logger.LogInfo("Response returned from DeletePassengerHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Deleted_Successfully, "Passenger")))
}

// switches a driver account on or off, the softer alternative to deleting them
func UpdateDriverStatusHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in UpdateDriverStatusHandler", sessionId)

	adminId := ctx.GetString(constants.User_KEY)
	driverId := ctx.Query(constants.Driver_Key)

	var request AdminStatusRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "driver"),
		})
		return
	}

	if err := ValidateAccountStatus(driverId, &request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := UpdateDriverStatus(ctx, sessionId, adminId, driverId, request.Status); err != nil {
		logger.LogError(sessionId, "update driver status error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	auditAdmin(ctx, "driver.status", "driver", driverId, request.Status)
	logger.LogInfo("Response returned from UpdateDriverStatusHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Driver")))
}

////////////////////////////// PICK & DROP OVERSIGHT //////////////////////////////
// Read only: Pick & Drop and its shifts stay run by each service's own owner, the
// admin console only ever looks.

// every Pick & Drop service on the platform, active or disabled, with its roster
func GetPickDropServicesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPickDropServicesHandler", sessionId)

	search := ctx.DefaultQuery(constants.Search_Loc_Key, "")
	status := ctx.DefaultQuery(constants.Status_Key, "")

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	services, totalRows, err := GetPickDropServices(ctx, sessionId, search, status, page)
	if err != nil {
		logger.LogError(sessionId, "get services error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPickDropServicesHandler", sessionId)

	ctx.JSON(http.StatusOK, servicesResp(services, totalRows))
}

// one service, its roster counts and every active shift it has
func GetPickDropServiceDetailHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPickDropServiceDetailHandler", sessionId)

	serviceId := ctx.Query(constants.Service_Key)
	if err := utils.ValidateId(serviceId); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	service, counts, shifts, err := GetPickDropServiceDetail(ctx, sessionId, serviceId)
	if err != nil {
		logger.LogError(sessionId, "get service error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPickDropServiceDetailHandler", sessionId)

	ctx.JSON(http.StatusOK, serviceDetailResp(service, counts, shifts))
}

// every shift on the platform, in any service, searched the same way an owner
// searches their own
func GetShiftsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetShiftsHandler", sessionId)

	filter, err := ParseAdminShiftFilter(
		ctx.DefaultQuery(constants.Status_Key, ""),
		ctx.DefaultQuery(constants.Day_Of_Week_Key, ""),
		ctx.DefaultQuery(constants.Search_Loc_Key, ""),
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

	shifts, totalRows, err := GetShifts(ctx, sessionId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get shifts error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetShiftsHandler", sessionId)

	ctx.JSON(http.StatusOK, shiftsResp(shifts, totalRows))
}

// every open shift request on the platform, addressed to a service or still open to
// any of them
func GetShiftRequestsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetShiftRequestsHandler", sessionId)

	filter, err := ParseAdminShiftFilter(
		constants.Shift_Status_All,
		ctx.DefaultQuery(constants.Day_Of_Week_Key, ""),
		ctx.DefaultQuery(constants.Search_Loc_Key, ""),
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

	requests, totalRows, err := GetShiftRequests(ctx, sessionId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get shift requests error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetShiftRequestsHandler", sessionId)

	ctx.JSON(http.StatusOK, shiftRequestsResp(requests, totalRows))
}

// every advertisement on the platform, whatever the status of the service that
// posted it
func GetAdvertisementsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetAdvertisementsHandler", sessionId)

	search := ctx.DefaultQuery(constants.Search_Loc_Key, "")

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "page"),
		})
		return
	}

	ads, totalRows, err := GetAdvertisements(ctx, sessionId, search, page)
	if err != nil {
		logger.LogError(sessionId, "get advertisements error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetAdvertisementsHandler", sessionId)

	ctx.JSON(http.StatusOK, advertisementsResp(ads, totalRows))
}

////////////////////////////// VERIFICATION //////////////////////////////

// the verification requests of drivers, the ones waiting unless another status is asked for
func GetVerificationsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetVerificationsHandler", sessionId)

	status, err := ValidateVerificationFilters(ctx.Query(constants.Status_Key), ctx.Query(constants.Kind_Key))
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

	resp, err := GetVerifications(ctx, sessionId, status, ctx.Query(constants.Kind_Key), page)
	if err != nil {
		logger.LogError(sessionId, "get verifications error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetVerificationsHandler", sessionId)

	ctx.JSON(http.StatusOK, resp)
}

// approves or rejects a waiting verification request, or revokes an approved one
func DecideVerificationHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DecideVerificationHandler", sessionId)

	adminId := ctx.GetString(constants.User_KEY)
	requestId := ctx.Query(constants.Request_Key)

	var request VerificationDecisionRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "verification"),
		})
		return
	}

	if err := ValidateVerificationDecision(requestId, &request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := DecideVerification(ctx, sessionId, adminId, requestId, request); err != nil {
		logger.LogError(sessionId, "decide verification error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	auditAdmin(ctx, "verification."+request.Action, "verification", requestId, request.Note)
	logger.LogInfo("Response returned from DecideVerificationHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Verification")))
}

////////////////////////////// ADMIN ACCOUNTS, AUDIT, COMPLAINTS, SETTINGS //////////////////////////////

// reject answers a failed console request with the message the console shows
func reject(ctx *gin.Context, sessionId string, status int, err error) {
	logger.LogError(sessionId, err)
	ctx.JSON(status, utils.APIResponse{Code: status, Message: err.Error()})
}

// bindJSON reads the body, answering 400 itself when it cannot
func bindJSON(ctx *gin.Context, sessionId string, request any) bool {
	if err := ctx.ShouldBindJSON(request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, errors.New(constants.General_Error))
		return false
	}

	return true
}

func GetAdminMeHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	me, err := GetAdminMe(ctx, sessionId, ctx.GetString(constants.User_KEY))
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	ctx.JSON(http.StatusOK, okResp(AdminMeResponse{AdminLogin: me}))
}

func ChangeOwnPasswordHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request ChangeOwnPasswordRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := validateAdminPassword(request.NewPassword); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	adminId := ctx.GetString(constants.User_KEY)
	if err := ChangeOwnPassword(ctx, sessionId, adminId, request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "admin.password.change", "admin", adminId, "")
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Password")))
}

func GetAdminsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	page, _ := utils.GetPageNumber(ctx)
	role, status := ctx.Query(constants.Role_Key), ctx.Query(constants.Status_Key)
	if (role != "" && !constants.NewAdminRole(role)) || (status != "" && status != constants.Status_Active && status != constants.Status_InActive) {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "filter"))
		return
	}

	admins, totalRows, err := GetAdmins(ctx, sessionId, ctx.Query(constants.Search_Loc_Key), role, status, page)
	if err != nil {
		reject(ctx, sessionId, http.StatusInternalServerError, fmt.Errorf(constants.Unable_To_Do_Job, "list admins"))
		return
	}

	ctx.JSON(http.StatusOK, adminsResp(admins, totalRows))
}

func CreateAdminHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request CreateAdminRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateCreateAdmin(&request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	adminId, err := CreateAdmin(ctx, sessionId, request)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "admin.create", "admin", adminId, request.Username+" as "+request.Role)
	ctx.JSON(http.StatusOK, okResp(AdminLogin{ID: adminId, Username: request.Username, Name: request.Name, Role: request.Role, Permissions: constants.AdminPermissions(request.Role)}))
}

func UpdateAdminHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	targetId := ctx.Query(constants.Admin_Key)
	var request UpdateAdminRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateUpdateAdmin(targetId, &request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := UpdateAdmin(ctx, sessionId, ctx.GetString(constants.User_KEY), targetId, request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	detail := []string{}
	if request.Name != nil {
		detail = append(detail, "name="+*request.Name)
	}
	if request.Role != nil {
		detail = append(detail, "role="+*request.Role)
	}
	if request.Status != nil {
		detail = append(detail, "status="+*request.Status)
	}
	auditAdmin(ctx, "admin.update", "admin", targetId, strings.Join(detail, ", "))
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Admin")))
}

func ResetAdminPasswordHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	targetId := ctx.Query(constants.Admin_Key)
	var request ResetAdminPasswordRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := utils.ValidateId(targetId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}
	if err := validateAdminPassword(request.NewPassword); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := ResetAdminPassword(ctx, sessionId, targetId, request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "admin.password.reset", "admin", targetId, "")
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Password")))
}

func DeleteAdminHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	targetId := ctx.Query(constants.Admin_Key)
	if err := utils.ValidateId(targetId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := DeleteAdmin(ctx, sessionId, ctx.GetString(constants.User_KEY), targetId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "admin.delete", "admin", targetId, "")
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Deleted_Successfully, "Admin")))
}

func GetAuditLogHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	page, _ := utils.GetPageNumber(ctx)
	filter, err := ParseAuditFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	entries, totalRows, err := GetAuditLog(ctx, sessionId, filter, page)
	if err != nil {
		reject(ctx, sessionId, http.StatusInternalServerError, fmt.Errorf(constants.Unable_To_Do_Job, "read the audit log"))
		return
	}

	ctx.JSON(http.StatusOK, auditResp(entries, totalRows))
}

func GetComplaintsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	page, _ := utils.GetPageNumber(ctx)
	filter, err := ParseComplaintFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	complaints, totalRows, err := GetComplaints(ctx, sessionId, ctx.GetString(constants.User_KEY), filter, page)
	if err != nil {
		reject(ctx, sessionId, http.StatusInternalServerError, fmt.Errorf(constants.Unable_To_Do_Job, "list complaints"))
		return
	}

	ctx.JSON(http.StatusOK, complaintsResp(complaints, totalRows))
}

func GetComplaintDetailHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	complaintId := ctx.Query(constants.Complaint_Key)
	if err := utils.ValidateId(complaintId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	complaint, thread, err := GetComplaintDetail(ctx, sessionId, complaintId)
	if err != nil {
		reject(ctx, sessionId, http.StatusNotFound, err)
		return
	}

	ctx.JSON(http.StatusOK, complaintDetailResp(complaint, thread))
}

func UpdateComplaintHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	complaintId := ctx.Query(constants.Complaint_Key)
	var request UpdateComplaintRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateUpdateComplaint(complaintId, &request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := UpdateComplaint(ctx, sessionId, complaintId, request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	detail := []string{}
	if request.Status != nil {
		detail = append(detail, "status="+*request.Status)
	}
	if request.AssignedTo != nil {
		detail = append(detail, "assignedTo="+*request.AssignedTo)
	}
	auditAdmin(ctx, "complaint.update", "complaint", complaintId, strings.Join(detail, ", "))
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Complaint")))
}

// complaintMessageHandler is the note and the reply, which differ only in who sees them
func complaintMessageHandler(kind string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		sessionId := xid.New().String()

		complaintId := ctx.Query(constants.Complaint_Key)
		var request ComplaintBodyRequest
		if !bindJSON(ctx, sessionId, &request) {
			return
		}

		if err := ValidateComplaintBody(complaintId, &request); err != nil {
			reject(ctx, sessionId, http.StatusBadRequest, err)
			return
		}

		if err := AddComplaintMessage(ctx, sessionId, complaintId, kind, request); err != nil {
			reject(ctx, sessionId, http.StatusBadRequest, err)
			return
		}

		auditAdmin(ctx, "complaint."+kind, "complaint", complaintId, "")
		ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Created_Successfully, "Message")))
	}
}

var (
	ComplaintNoteHandler  = complaintMessageHandler(constants.Complaint_Msg_Note)
	ComplaintReplyHandler = complaintMessageHandler(constants.Complaint_Msg_Reply)
)

func GetSettingsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	values, err := GetSettings(ctx, sessionId)
	if err != nil {
		reject(ctx, sessionId, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, settingsResp(values))
}

func UpdateSettingsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request UpdateSettingsRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	clean, err := ValidateSettings(request)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	changes, err := UpdateSettings(ctx, sessionId, clean)
	if err != nil {
		reject(ctx, sessionId, http.StatusInternalServerError, err)
		return
	}

	auditAdmin(ctx, "settings.update", "settings", "", changes)

	values, err := GetSettings(ctx, sessionId)
	if err != nil {
		reject(ctx, sessionId, http.StatusInternalServerError, err)
		return
	}

	ctx.JSON(http.StatusOK, settingsResp(values))
}

func GetBroadcastHistoryHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	page, _ := utils.GetPageNumber(ctx)
	kind := ctx.Query(constants.Kind_Key)
	if kind != "" && kind != "notification" && kind != "announcement" {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "kind"))
		return
	}

	items, totalRows, err := GetBroadcastHistory(ctx, sessionId, kind, page)
	if err != nil {
		reject(ctx, sessionId, http.StatusInternalServerError, fmt.Errorf(constants.Unable_To_Do_Job, "read the history"))
		return
	}

	ctx.JSON(http.StatusOK, broadcastHistoryResp(items, totalRows))
}

func UpdateAnnouncementHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	announcementId := ctx.Query(constants.Announcement_Key)
	var request UpdateAnnouncementRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateUpdateAnnouncement(announcementId, &request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := UpdateAnnouncement(ctx, sessionId, announcementId, request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "announcement.update", "announcement", announcementId, "")
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Announcement")))
}

func DeleteAnnouncementHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	announcementId := ctx.Query(constants.Announcement_Key)
	if err := utils.ValidateId(announcementId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := DeleteAnnouncement(ctx, sessionId, announcementId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "announcement.delete", "announcement", announcementId, "")
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Deleted_Successfully, "Announcement")))
}

func DeleteBroadcastHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	broadcastId := ctx.Query(constants.Broadcast_Key)
	if err := utils.ValidateId(broadcastId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := DeleteBroadcast(ctx, sessionId, broadcastId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "broadcast.cancel", "broadcast", broadcastId, "")
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Deleted_Successfully, "Broadcast")))
}
