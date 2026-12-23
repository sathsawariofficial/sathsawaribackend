package admin

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strconv"
	"strings"
	"time"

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

	filter, err := ParseDriverFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	drivers, totalRows, err := GetDrivers(ctx, sessionId, filter, page)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "list drivers"))
		return
	}

	logger.LogInfo("Response returned from GetDriverDetailsHandler", sessionId)

	ctx.JSON(http.StatusOK, driverDetailsResp(drivers, listMeta(ctx, totalRows)))
}

// one driver with everything the console shows about them
func GetDriverHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	driverId := ctx.Query(constants.Driver_Key)
	if err := utils.ValidateId(driverId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "driver id"))
		return
	}

	detail, err := GetDriver(ctx, sessionId, driverId)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Not_Found, "Driver"))
		return
	}

	ctx.JSON(http.StatusOK, okResp(detail))
}

// changes a driver's name, number, or one of their vehicles' number and details
func UpdateDriverHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	driverId := ctx.Query(constants.Driver_Key)
	var request UpdateDriverRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateUpdateDriver(driverId, &request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	changes, err := UpdateDriver(ctx, sessionId, driverId, request)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "driver"))
		return
	}

	auditAdmin(ctx, "driver.update", "driver", driverId, strings.Join(changes, ", "))
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Driver")))
}

func GetVehiclesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetVehiclesHandler", sessionId)

	filter, err := ParseVehicleFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	vehicles, totalRows, err := GetVehicles(ctx, sessionId, filter, page)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "list vehicles"))
		return
	}

	logger.LogInfo("Response returned from GetVehiclesHandler", sessionId)

	ctx.JSON(http.StatusOK, vechileDetailsResp(vehicles, listMeta(ctx, totalRows)))
}

// blocks, restricts or restores a vehicle
func UpdateVehicleStatusHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	vehicleId := ctx.Query(constants.Vehicle_Key)
	var request UpdateVehicleStatusRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateVehicleStatus(vehicleId, &request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := UpdateVehicleStatus(ctx, sessionId, vehicleId, request); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "vehicle"))
		return
	}

	auditAdmin(ctx, "vehicle.status", "vehicle", vehicleId, strings.TrimSpace(request.Status+" "+request.Note))
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Vehicle")))
}

func GetRidesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetRidesHandler", sessionId)

	filter, err := ParseRideFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	rides, totalRows, err := GetRides(ctx, sessionId, filter, page)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "list rides"))
		return
	}

	logger.LogInfo("Response returned from GetRidesHandler", sessionId)

	ctx.JSON(http.StatusOK, rideDetailsResp(rides, listMeta(ctx, totalRows)))
}

// one ride with the seats booked on it
func GetRideHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	rideId := ctx.Query(constants.Ride_Key)
	if err := utils.ValidateId(rideId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "ride id"))
		return
	}

	ride, bookings, err := GetRide(ctx, sessionId, rideId)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Not_Found, "Ride"))
		return
	}

	ctx.JSON(http.StatusOK, okResp(RideDetailResponse{Ride: mapRide(ride), Bookings: bookings}))
}

// takes a ride off the platform and tells the riders why
func CancelRideHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	rideId := ctx.Query(constants.Ride_Key)
	var request CancelRideRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateCancelRide(rideId, &request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	riders, err := CancelRide(ctx, sessionId, rideId, request)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "ride"))
		return
	}

	auditAdmin(ctx, "ride.cancel", "ride", rideId, fmt.Sprintf("%d riders told: %s", riders, request.Reason))
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Ride")))
}

func DeleteDriverHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DeleteDriverHandler", sessionId)

	// the same id every other driver route takes, user_id still works
	driverId := ctx.Query(constants.Driver_Key)
	if driverId == "" {
		driverId = ctx.Query(constants.User_KEY)
	}

	if err := utils.ValidateId(driverId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "driver id"))
		return
	}

	if err := DeleteDriver(ctx, sessionId, driverId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "driver.delete", "driver", driverId, "")
	logger.LogInfo("Response returned from DeleteDriverHandler", sessionId)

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
		var coded adminError
		if errors.As(err, &coded) {
			fail(ctx, sessionId, err, "")
			return
		}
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

// the get-in-touch messages, contact and complaint type, with whether they were dealt with
func GetApprochRequestsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetApprochRequestsHandler", sessionId)

	filter, err := ParseApprochFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	approches, totalRows, err := GetApprochRequest(ctx, sessionId, filter, page)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "list messages"))
		return
	}

	logger.LogInfo("Response returned from GetApprochRequestsHandler", sessionId)

	ctx.JSON(http.StatusOK, createApprochInfoResp(approches, listMeta(ctx, totalRows)))
}

func HandleApprochHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	approchId := ctx.Query(constants.Approch_Key)
	var request HandleApprochRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateHandleApproch(approchId, &request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := HandleApproch(ctx, sessionId, approchId, request); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "message"))
		return
	}

	auditAdmin(ctx, "approach.handle", "approach", approchId, fmt.Sprintf("handled=%t %s", request.Handled, request.Note))
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Message")))
}

func ConvertApprochHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	approchId := ctx.Query(constants.Approch_Key)
	if err := utils.ValidateId(approchId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "message id"))
		return
	}

	complaintId, err := ConvertApproch(ctx, sessionId, approchId)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "message"))
		return
	}

	auditAdmin(ctx, "approach.convert", "approach", approchId, "complaint "+complaintId)
	ctx.JSON(http.StatusOK, okResp(gin.H{"complaintId": complaintId}))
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

	passengersResp := passengersResp(passengers, listMeta(ctx, totalRows))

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

	detail := AdminPassengerProfileResponse{Passenger: mapPassengerDetail(passenger)}
	if err := getPassengerExtras(ctx, passenger, &detail); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "read the passenger"))
		return
	}

	logger.LogInfo("Response returned from GetPassengerProfileHandler", sessionId)

	ctx.JSON(http.StatusOK, okResp(detail))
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

	ctx.JSON(http.StatusOK, servicesResp(services, listMeta(ctx, totalRows)))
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

	ctx.JSON(http.StatusOK, shiftsResp(shifts, listMeta(ctx, totalRows)))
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

	ctx.JSON(http.StatusOK, shiftRequestsResp(requests, listMeta(ctx, totalRows)))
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

	ctx.JSON(http.StatusOK, advertisementsResp(ads, listMeta(ctx, totalRows)))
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

	ctx.JSON(http.StatusOK, okResp(AdminMeResponse{Admin: me}))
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

	ctx.JSON(http.StatusOK, adminsResp(admins, listMeta(ctx, totalRows)))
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
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Creation_Failed, "admin"))
		return
	}

	auditAdmin(ctx, "admin.create", "admin", adminId, request.Username+" as "+request.Role)
	ctx.JSON(http.StatusOK, okResp(AdminLogin{ID: adminId, Username: request.Username, Name: request.Name, Mobile: request.Mobile, Role: request.Role, Status: constants.Status_Active, Permissions: constants.AdminPermissions(request.Role)}))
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
		var coded adminError
		if errors.As(err, &coded) {
			fail(ctx, sessionId, err, "")
			return
		}
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	detail := []string{}
	if request.Name != nil {
		detail = append(detail, "name="+*request.Name)
	}
	if request.Mobile != nil {
		detail = append(detail, "mobile="+*request.Mobile)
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

	// no password sent means one is made and handed back once, for the admin to be told
	generated := request.NewPassword == ""
	if generated {
		request.NewPassword = generateTemporaryPassword()
	} else if err := validateAdminPassword(request.NewPassword); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := ResetAdminPassword(ctx, sessionId, targetId, request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "admin.password.reset", "admin", targetId, "")

	if generated {
		ctx.JSON(http.StatusOK, okResp(gin.H{"temporaryPassword": request.NewPassword}))
		return
	}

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

	ctx.JSON(http.StatusOK, auditResp(entries, listMeta(ctx, totalRows)))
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

	ctx.JSON(http.StatusOK, complaintsResp(complaints, listMeta(ctx, totalRows)))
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
	if kind == "notification" {
		kind = "broadcast"
	}
	if kind != "" && kind != "broadcast" && kind != "announcement" {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "kind"))
		return
	}

	items, totalRows, err := GetBroadcastHistory(ctx, sessionId, kind, page)
	if err != nil {
		reject(ctx, sessionId, http.StatusInternalServerError, fmt.Errorf(constants.Unable_To_Do_Job, "read the history"))
		return
	}

	ctx.JSON(http.StatusOK, broadcastHistoryResp(items, listMeta(ctx, totalRows)))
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

////////////////////////////// SESSION AND ROLES //////////////////////////////

// ends the session on the server, so the token stops working at once
func LogoutAdminHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	adminId := ctx.GetString(constants.User_KEY)
	auditAdmin(ctx, "admin.logout", "admin", adminId, "")
	endAdminSession(sessionId, adminId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(constants.Success))
}

// every role with what it may do, and every permission there is
func GetAdminRolesHandler(ctx *gin.Context) {
	roles := []AdminRoleItem{}
	for _, role := range constants.AdminRoleNames {
		roles = append(roles, AdminRoleItem{Role: role, Permissions: constants.AdminPermissions(role)})
	}

	ctx.JSON(http.StatusOK, okResp(gin.H{"roles": roles, "permissions": constants.AdminPermissions(constants.Admin_Role_Super)}))
}

////////////////////////////// ONE SHIFT, FINANCE, REPORTS, REVIEWS, USERS //////////////////////////////

// one shift with its route, passengers, announcements, trips and attendance
func GetShiftHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	shiftId := ctx.Query(constants.Shift_Key)
	if err := utils.ValidateId(shiftId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "shift id"))
		return
	}

	detail, err := GetShiftDetail(ctx, sessionId, shiftId)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Not_Found, "Shift"))
		return
	}

	ctx.JSON(http.StatusOK, okResp(detail))
}

// the fee payments passengers made to services, read only
func GetFeesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	filter, err := ParseFinanceFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	payments, totals, totalRows, err := GetFeePayments(ctx, sessionId, filter, page)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "list the fees"))
		return
	}

	if payments == nil {
		payments = []AdminFeePayment{}
	}

	ctx.JSON(http.StatusOK, okResp(AdminFeesResponse{PageMeta: listMeta(ctx, totalRows), Payments: payments, Totals: totals}))
}

// what service owners paid their drivers, read only
func GetDriverPaymentsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	filter, err := ParseFinanceFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	payments, totals, totalRows, err := GetDriverPayments(ctx, sessionId, filter, page)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "list the payments"))
		return
	}

	if payments == nil {
		payments = []AdminDriverPayment{}
	}

	ctx.JSON(http.StatusOK, okResp(AdminDriverPaymentsResponse{PageMeta: listMeta(ctx, totalRows), Payments: payments, Totals: totals}))
}

// csvSafe keeps a spreadsheet from running a name that starts like a formula
func csvSafe(cell string) string {
	if cell == "" {
		return cell
	}

	switch cell[0] {
	case '=', '@', '\t', '\r':
		return "'" + cell
	case '+', '-':
		if _, err := strconv.ParseFloat(cell, 64); err != nil && !strings.HasPrefix(cell, "+92") {
			return "'" + cell
		}
	}

	return cell
}

// the platform over a range of days, as json or a csv to download
func GetReportsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	filter, err := ParseReportFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	report, err := GetReport(ctx, sessionId, filter)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "build the report"))
		return
	}

	if !filter.CSV {
		ctx.JSON(http.StatusOK, okResp(report))
		return
	}

	auditAdmin(ctx, "report.export", "report", "", fmt.Sprintf("%s to %s by %s", filter.From, filter.To, filter.GroupBy))

	rows := reportCSV(report)
	for _, row := range rows {
		for i, cell := range row {
			row[i] = csvSafe(cell)
		}
	}

	ctx.Header("Content-Type", "text/csv; charset=utf-8")
	ctx.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="sathsawari-report-%s-to-%s.csv"`, filter.From, filter.To))
	ctx.Status(http.StatusOK)

	writer := csv.NewWriter(ctx.Writer)
	_ = writer.WriteAll(rows)
}

func GetReviewsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	filter, err := ParseReviewFilter(ctx)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	reviews, totalRows, err := GetReviews(ctx, sessionId, filter, page)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "list the reviews"))
		return
	}

	if reviews == nil {
		reviews = []AdminReviewItem{}
	}

	ctx.JSON(http.StatusOK, okResp(AdminReviewsResponse{PageMeta: listMeta(ctx, totalRows), Reviews: reviews}))
}

// takes a review off a driver's profile, or puts it back
func HideReviewHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	reviewId := ctx.Query("review_id")
	var request HideReviewRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := utils.ValidateId(reviewId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "review id"))
		return
	}

	if err := HideReview(ctx, sessionId, reviewId, request.Hidden); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "review"))
		return
	}

	auditAdmin(ctx, "review.hide", "review", reviewId, fmt.Sprintf("hidden=%t", request.Hidden))
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Review")))
}

// what passengers asked for that no driver has offered yet
func GetRideRequestsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	active := ctx.Query("active")
	if !oneOf(active, "true", "false") {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "active"))
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	requests, totalRows, err := GetRideRequests(ctx, sessionId, searchOf(ctx), active, page)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "list the requests"))
		return
	}

	if requests == nil {
		requests = []AdminRideRequestItem{}
	}

	ctx.JSON(http.StatusOK, okResp(AdminRideRequestsResponse{PageMeta: listMeta(ctx, totalRows), Requests: requests}))
}

// every seat booked on any ride
func GetBookingsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	rideId := ctx.Query(constants.Ride_Key)
	if err := optionalId("ride id", rideId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	bookings, totalRows, err := GetBookings(ctx, sessionId, searchOf(ctx), rideId, page)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "list the bookings"))
		return
	}

	if bookings == nil {
		bookings = []AdminBookingItem{}
	}

	ctx.JSON(http.StatusOK, okResp(AdminBookingsResponse{PageMeta: listMeta(ctx, totalRows), Bookings: bookings}))
}

// one person with everything they are, whichever roles they hold
func GetUserViewHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	userId := ctx.Query("user_id")
	if err := utils.ValidateId(userId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "user id"))
		return
	}

	view, err := GetUserView(ctx, sessionId, userId)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Not_Found, "User"))
		return
	}

	ctx.JSON(http.StatusOK, okResp(gin.H{"user": view}))
}

////////////////////////////// VERIFICATION DOCUMENTS //////////////////////////////

// a link to one document that opens for five minutes, and the audit trail says who asked
func GetVerificationDocumentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	documentId := ctx.Query("id")
	if err := utils.ValidateId(documentId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "document id"))
		return
	}

	document, requestId, err := database.FindVerificationDocument(ctx, documentId)
	if err != nil {
		fail(ctx, sessionId, notFoundError("Document"), "")
		return
	}

	link, expires := utils.SignDocumentLink(document.ID, 5*time.Minute)

	auditAdmin(ctx, "verification.document", "verification", requestId, document.Label)
	ctx.JSON(http.StatusOK, okResp(gin.H{"id": document.ID, "label": document.Label, "url": link, "expiresAt": expires.UTC()}))
}

// opens a document for whoever holds a link that is signed and has not run out
func ServeDocumentHandler(ctx *gin.Context) {
	documentId := ctx.Query("doc")

	if !utils.DocumentLinkValid(documentId, ctx.Query("exp"), ctx.Query("sig")) {
		ctx.JSON(http.StatusForbidden, utils.APIResponse{Code: http.StatusForbidden, Message: "This link has expired"})
		return
	}

	// an ID card side is addressed by its owner and side, anything else is a
	// verification document
	var (
		file string
		err  error
	)
	if rest, isCard := strings.CutPrefix(documentId, idCardDocumentPrefix); isCard {
		owner, side, _ := strings.Cut(rest, ":")
		file, err = database.FindIDCardFile(ctx, owner, side)
	} else {
		var document database.VerificationDocument
		document, _, err = database.FindVerificationDocument(ctx, documentId)
		file = document.File
	}

	target := utils.PrivateFilePath(file)
	if err != nil || target == "" {
		ctx.JSON(http.StatusNotFound, utils.APIResponse{Code: http.StatusNotFound, Message: fmt.Sprintf(constants.Not_Found, "Document")})
		return
	}

	ctx.Header("Cache-Control", "private, no-store")
	ctx.Header("X-Content-Type-Options", "nosniff")
	ctx.File(target)
}

////////////////////////////// AGENTS //////////////////////////////

// agentIdOf reads the agent a request is about, refusing one that is not an id
func agentIdOf(ctx *gin.Context, sessionId string) (string, bool) {
	agentId := ctx.Query("agent_id")
	if err := utils.ValidateId(agentId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "agent id"))
		return "", false
	}

	return agentId, true
}

// CreateAgentHandler takes a multipart form: name, mobile, address, optionally gender
// and password, and the files idFront and idBack
func CreateAgentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request CreateAgentRequest
	if err := ctx.ShouldBind(&request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, errors.New(constants.General_Error))
		return
	}

	if err := ValidateCreateAgent(&request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	front, _ := ctx.FormFile("idFront")
	back, _ := ctx.FormFile("idBack")
	if front == nil || back == nil {
		reject(ctx, sessionId, http.StatusBadRequest, errors.New(constants.IDCard_Both_Sides))
		return
	}

	response, err := CreateAgent(ctx, sessionId, request, front, back)
	if err != nil {
		var coded adminError
		if errors.As(err, &coded) {
			fail(ctx, sessionId, err, "")
			return
		}

		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "agent.create", "agent", response.ID, response.Code+" "+response.Name)
	ctx.JSON(http.StatusOK, okResp(response))
}

func GetAgentsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	status := ctx.Query(constants.Status_Key)
	if status != "" && status != constants.Status_Active && status != constants.Status_InActive {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "status"))
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	response, err := GetAgents(ctx, sessionId, searchOf(ctx), status, page)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	ctx.JSON(http.StatusOK, okResp(response))
}

func GetAgentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId, ok := agentIdOf(ctx, sessionId)
	if !ok {
		return
	}

	detail, err := GetAgent(ctx, sessionId, agentId)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	ctx.JSON(http.StatusOK, okResp(detail))
}

func UpdateAgentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId := ctx.Query("agent_id")
	var request UpdateAgentRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateUpdateAgent(agentId, &request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := updateAgentProfile(ctx, agentId, request); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "agent"))
		return
	}

	auditAdmin(ctx, "agent.update", "agent", agentId, "")
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Agent")))
}

// UpdateAgentStatusHandler blocks or restores an agent
func UpdateAgentStatusHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId := ctx.Query("agent_id")
	var request AgentStatusRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateAgentStatus(agentId, &request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := SetAgentStatus(ctx, sessionId, agentId, request.Status); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "agent"))
		return
	}

	auditAdmin(ctx, "agent.status", "agent", agentId, request.Status)
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Agent")))
}

// GetAgentIDCardHandler gives a link to one side of the card that opens for five
// minutes, and the audit trail says who asked
func GetAgentIDCardHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId, ok := agentIdOf(ctx, sessionId)
	if !ok {
		return
	}

	side := ctx.Query("side")
	if err := ValidateAgentIDCardSide(side); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if _, err := database.FindIDCardFile(ctx, agentId, side); err != nil {
		fail(ctx, sessionId, notFoundError("ID card"), "")
		return
	}

	link, expires := utils.SignDocumentLink(fmt.Sprintf("%s%s:%s", idCardDocumentPrefix, agentId, side), 5*time.Minute)

	auditAdmin(ctx, "agent.idcard", "agent", agentId, side)
	ctx.JSON(http.StatusOK, okResp(AgentDocumentLink{Side: side, URL: link, ExpiresAt: expires.UTC()}))
}

// ReplaceAgentIDCardHandler takes a multipart form with idFront and/or idBack
func ReplaceAgentIDCardHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId, ok := agentIdOf(ctx, sessionId)
	if !ok {
		return
	}

	front, _ := ctx.FormFile("idFront")
	back, _ := ctx.FormFile("idBack")
	if front == nil && back == nil {
		reject(ctx, sessionId, http.StatusBadRequest, errors.New(constants.Image_Required))
		return
	}

	if err := replaceAgentIDCard(ctx, sessionId, agentId, front, back); err != nil {
		var coded adminError
		if errors.As(err, &coded) {
			fail(ctx, sessionId, err, "")
			return
		}

		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	auditAdmin(ctx, "agent.idcard.replace", "agent", agentId, "")
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "ID card")))
}

// GetAgentRatesHandler reads the rates everybody gets, or with agent_id what that agent gets
func GetAgentRatesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId := ctx.Query("agent_id")
	if agentId != "" {
		if err := utils.ValidateId(agentId); err != nil {
			reject(ctx, sessionId, http.StatusBadRequest, err)
			return
		}
	}

	response, err := GetAgentRates(ctx, sessionId, agentId)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	ctx.JSON(http.StatusOK, okResp(response))
}

func SetAgentRateHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request SetAgentRateRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateSetAgentRate(&request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := saveAgentRate(ctx, ctx.GetString(constants.User_KEY), request); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "rate"))
		return
	}

	target := request.AgentId
	if target == "" {
		target = "everyone"
	}

	auditAdmin(ctx, "agent.rate", "agent", request.AgentId, fmt.Sprintf("%s for %s: registration %d, activity %d, %d days, cap %d",
		request.Role, target, request.RegistrationBonus, request.ActivityBonus, request.PeriodDays, request.ActivityCap))

	response, err := GetAgentRates(ctx, sessionId, request.AgentId)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	ctx.JSON(http.StatusOK, okResp(response))
}

// DeleteAgentRateHandler takes an agent's own rate away so they get the default again
func DeleteAgentRateHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId, role := ctx.Query("agent_id"), ctx.Query("role")
	if err := ValidateAgentRateTarget(agentId, role); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := removeAgentRate(ctx, agentId, role); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "rate"))
		return
	}

	auditAdmin(ctx, "agent.rate.remove", "agent", agentId, role)
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Deleted_Successfully, "Rate")))
}

// GetAgentReferralsHandler lists who each agent brought, or one agent's when asked
func GetAgentReferralsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId := ctx.Query("agent_id")
	if agentId != "" {
		if err := utils.ValidateId(agentId); err != nil {
			reject(ctx, sessionId, http.StatusBadRequest, err)
			return
		}
	}

	role, status := ctx.Query("role"), ctx.Query(constants.Status_Key)
	if role != "" && !constants.NewAgentBonusRole(role) {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "role"))
		return
	}
	if status != "" && status != constants.Agent_Referral_Pending && status != constants.Agent_Referral_Registered {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "status"))
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	items, totalRows, err := getAgentReferrals(ctx, agentId, role, status, searchOf(ctx), page)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	if items == nil {
		items = []AgentReferralItem{}
	}

	ctx.JSON(http.StatusOK, okResp(AgentReferralsResponse{PageMeta: listMeta(ctx, totalRows), Referrals: items}))
}

func GetAgentEarningsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId, ok := agentIdOf(ctx, sessionId)
	if !ok {
		return
	}

	kind := ctx.Query("kind")
	switch kind {
	case "", constants.Agent_Earning_Registration, constants.Agent_Earning_Activity, constants.Agent_Earning_Manual:
	default:
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "kind"))
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	items, totalRows, err := getAgentEarnings(ctx, agentId, kind, page)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	totals, err := database.GetAgentTotals(ctx, agentId)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	if items == nil {
		items = []AgentEarningItem{}
	}

	ctx.JSON(http.StatusOK, okResp(AgentEarningsResponse{PageMeta: listMeta(ctx, totalRows),
		Earned: totals.Earned, Paid: totals.Paid, Due: totals.Due, Earnings: items}))
}

func GetAgentPaymentsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId, ok := agentIdOf(ctx, sessionId)
	if !ok {
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	items, totalRows, err := getAgentPayments(ctx, agentId, page)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	totals, err := database.GetAgentTotals(ctx, agentId)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	if items == nil {
		items = []AgentPaymentItem{}
	}

	ctx.JSON(http.StatusOK, okResp(AgentPaymentsResponse{PageMeta: listMeta(ctx, totalRows),
		Earned: totals.Earned, Paid: totals.Paid, Due: totals.Due, Payments: items}))
}

// RecordAgentPaymentHandler marks money as paid to an agent, never more than is due
func RecordAgentPaymentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request AgentPaymentRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	paidOn, err := ValidateAgentPayment(&request)
	if err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	paymentId, due, err := RecordAgentPayment(ctx, sessionId, request, paidOn)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Creation_Failed, "payment"))
		return
	}

	auditAdmin(ctx, "agent.payment", "agent", request.AgentId, fmt.Sprintf("Rs %d, Rs %d still due", request.Amount, due))
	ctx.JSON(http.StatusOK, okResp(gin.H{"paymentId": paymentId, "paid": request.Amount, "due": due}))
}

// VoidAgentPaymentHandler cancels a payment recorded by mistake
func VoidAgentPaymentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	paymentId := ctx.Query("payment_id")
	if err := utils.ValidateId(paymentId); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "payment id"))
		return
	}

	agentId, amount, err := voidAgentPayment(ctx, ctx.GetString(constants.User_KEY), paymentId)
	if err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "payment"))
		return
	}

	auditAdmin(ctx, "agent.payment.void", "agent", agentId, fmt.Sprintf("Rs %d", amount))
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Payment")))
}

// AddAgentBonusHandler adds a bonus of an amount the console chooses to what an agent is owed
func AddAgentBonusHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request AgentBonusRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateAgentBonus(&request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := AddAgentBonus(ctx, sessionId, request); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Creation_Failed, "bonus"))
		return
	}

	auditAdmin(ctx, "agent.bonus", "agent", request.AgentId, fmt.Sprintf("Rs %d: %s", request.Amount, request.Note))
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Created_Successfully, "Bonus")))
}

// GetAgentSupportThreadsHandler is the inbox: status=unread shows only what was not opened
func GetAgentSupportThreadsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	status := ctx.Query(constants.Status_Key)
	if status != "" && status != "unread" && status != "all" {
		reject(ctx, sessionId, http.StatusBadRequest, fmt.Errorf(constants.Invalid_Data, "status"))
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	threads, totalRows, unread, err := getAgentSupportThreads(ctx, searchOf(ctx), status == "unread", page)
	if err != nil {
		fail(ctx, sessionId, err, constants.Unknown_Error)
		return
	}

	if threads == nil {
		threads = []AgentSupportThreadItem{}
	}

	ctx.JSON(http.StatusOK, okResp(AgentSupportThreadsResponse{PageMeta: listMeta(ctx, totalRows), UnreadTotal: unread, Threads: threads}))
}

// GetAgentSupportThreadHandler opens one conversation and marks the agent's messages read,
// unless peek=true
func GetAgentSupportThreadHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	agentId, ok := agentIdOf(ctx, sessionId)
	if !ok {
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	response, err := getAgentSupportThread(ctx, agentId, page, ctx.Query("peek") == "true")
	if err != nil {
		fail(ctx, sessionId, notFoundError("Agent"), "")
		return
	}

	ctx.JSON(http.StatusOK, okResp(response))
}

func ReplyToAgentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request AgentSupportReplyRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateAgentSupportReply(&request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := ReplyToAgent(ctx, sessionId, request); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "send the reply"))
		return
	}

	auditAdmin(ctx, "agent.support.reply", "agent", request.AgentId, "")
	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Created_Successfully, "Reply")))
}

// MarkAgentSupportHandler marks a conversation read, or unread to find it again later
func MarkAgentSupportHandler(ctx *gin.Context) {
	sessionId := xid.New().String()

	var request AgentSupportReadRequest
	if !bindJSON(ctx, sessionId, &request) {
		return
	}

	if err := ValidateAgentSupportRead(&request); err != nil {
		reject(ctx, sessionId, http.StatusBadRequest, err)
		return
	}

	if err := markAgentSupport(ctx, request.AgentId, *request.Read); err != nil {
		fail(ctx, sessionId, err, fmt.Sprintf(constants.Update_Failed, "conversation"))
		return
	}

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Updated_Successfully, "Conversation")))
}
