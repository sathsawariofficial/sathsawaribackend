package pickdrop

import (
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
)

// an already registered driver enables Pick & Drop and becomes the owner of it
func EnableServiceHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in EnableServiceHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request EnableServiceRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Creation_Failed, "Pick & Drop service"),
		})
		return
	}

	logger.LogDebug2("Request received in EnableServiceHandler", sessionId, request)

	if err := ValidateEnableService(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	serviceId, err := EnableService(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "enable service error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from EnableServiceHandler", sessionId)

	ctx.JSON(http.StatusOK, enableServiceResp(serviceId))
}

// the service the calling driver owns, belongs to or is waiting on
func GetMyServiceHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetMyServiceHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	data, err := GetMyService(ctx, sessionId, driverId)
	if err != nil {
		logger.LogError(sessionId, "get service error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetMyServiceHandler", sessionId)

	ctx.JSON(http.StatusOK, myServiceResp(data))
}

// switches the owner's service off once no shift depends on it
func DisableServiceHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DisableServiceHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	if err := DisableService(ctx, sessionId, driverId); err != nil {
		logger.LogError(sessionId, "disable service error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from DisableServiceHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Pick & Drop service disabled")))
}

// the owner renames their Pick & Drop service
func RenameServiceHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RenameServiceHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request RenameServiceRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Update_Failed, "Pick & Drop service"),
		})
		return
	}

	if err := ValidateRenameService(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := RenameService(ctx, sessionId, driverId, request); err != nil {
		logger.LogError(sessionId, "rename service error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RenameServiceHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Pick & Drop service renamed")))
}

// finds services to ask to join, served to drivers and passengers alike
func SearchServicesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in SearchServicesHandler", sessionId)

	userId := ctx.GetString(constants.User_KEY)
	search := ctx.DefaultQuery(constants.Search_Loc_Key, "")

	if len(search) > constants.General_Max_Len {
		err := fmt.Errorf("length of the search should not be more than %v characters", constants.General_Max_Len)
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

	services, totalRows, err := SearchServices(ctx, sessionId, userId, search, page)
	if err != nil {
		logger.LogError(sessionId, "search services error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from SearchServicesHandler", sessionId)

	ctx.JSON(http.StatusOK, serviceSearchResp(services, totalRows))
}

// the owner puts more of their own vehicles into the service
func AddServiceVehiclesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in AddServiceVehiclesHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request VehicleIdsRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "add the vehicles"),
		})
		return
	}

	if err := ValidateVehicleIds(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := AddServiceVehicles(ctx, sessionId, driverId, request); err != nil {
		logger.LogError(sessionId, "add vehicles error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from AddServiceVehiclesHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Added_Successfully, "Vehicles")))
}

// the owner takes a vehicle out of the service
func RemoveServiceVehicleHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RemoveServiceVehicleHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	vehicleId := ctx.Query(constants.Vehicle_KEY)

	if err := ValidateId(vehicleId, "vehicle id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := RemoveServiceVehicle(ctx, sessionId, driverId, vehicleId); err != nil {
		logger.LogError(sessionId, "remove vehicle error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RemoveServiceVehicleHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Vehicle removed")))
}

// a driver asks to join a service, optionally proposing vehicles
func RequestJoinAsDriverHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RequestJoinAsDriverHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request DriverJoinRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "send the request"),
		})
		return
	}

	logger.LogDebug2("Request received in RequestJoinAsDriverHandler", sessionId, request)

	if err := ValidateDriverJoin(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	requestId, err := RequestJoinAsDriver(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "join request error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RequestJoinAsDriverHandler", sessionId)

	ctx.JSON(http.StatusOK, joinRequestResp(requestId))
}

// a member driver offers more vehicles, each waiting for the owner
func OfferVehiclesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in OfferVehiclesHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request VehicleIdsRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "offer the vehicles"),
		})
		return
	}

	if err := ValidateVehicleIds(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := OfferVehicles(ctx, sessionId, driverId, request); err != nil {
		logger.LogError(sessionId, "offer vehicles error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from OfferVehiclesHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(constants.Request_Received_Successfully))
}

// a driver takes back a vehicle offer, or an approved vehicle no shift depends on. The
// last vehicle of a request to join with vehicles only takes the request with it.
func WithdrawVehicleHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in WithdrawVehicleHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	vehicleId := ctx.Query(constants.Vehicle_KEY)

	if err := ValidateId(vehicleId, "vehicle id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	requestWithdrawn, err := WithdrawVehicle(ctx, sessionId, driverId, vehicleId)
	if err != nil {
		logger.LogError(sessionId, "withdraw vehicle error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from WithdrawVehicleHandler", sessionId)

	ctx.JSON(http.StatusOK, vehicleWithdrawnResp(requestWithdrawn))
}

// a driver leaves their service, or withdraws the request still waiting
func LeaveServiceAsDriverHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in LeaveServiceAsDriverHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	if err := LeaveAsDriver(ctx, sessionId, driverId); err != nil {
		logger.LogError(sessionId, "leave service error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from LeaveServiceAsDriverHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Left the Pick & Drop service")))
}

// a passenger asks to join a service
func RequestJoinAsPassengerHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RequestJoinAsPassengerHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	var request PassengerJoinRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "send the request"),
		})
		return
	}

	if err := ValidatePassengerJoin(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	requestId, err := RequestJoinAsPassenger(ctx, sessionId, passengerId, request)
	if err != nil {
		logger.LogError(sessionId, "join request error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RequestJoinAsPassengerHandler", sessionId)

	ctx.JSON(http.StatusOK, joinRequestResp(requestId))
}

// every Pick & Drop service the calling passenger belongs to or is waiting on
func GetPassengerMembershipHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengerMembershipHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)

	data, err := GetPassengerMemberships(ctx, sessionId, passengerId)
	if err != nil {
		logger.LogError(sessionId, "get memberships error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPassengerMembershipHandler", sessionId)

	ctx.JSON(http.StatusOK, passengerMembershipResp(data))
}

// a passenger leaves one service, named by serviceId, or withdraws the request
// still waiting on it
func LeaveServiceAsPassengerHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in LeaveServiceAsPassengerHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)
	serviceId := ctx.Query(constants.Service_Key)

	if err := ValidateId(serviceId, "service id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := LeaveAsPassenger(ctx, sessionId, passengerId, serviceId); err != nil {
		logger.LogError(sessionId, "leave service error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from LeaveServiceAsPassengerHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Left the Pick & Drop service")))
}

// the owner's join requests of one kind, the waiting ones by default
func GetJoinRequestsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetJoinRequestsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	requestType := ctx.Query(constants.Type_Key)
	status := ctx.DefaultQuery(constants.Status_Key, "")

	if err := ValidateRequestType(requestType); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := ValidateRequestStatus(status); err != nil {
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

	resp, err := GetJoinRequests(ctx, sessionId, driverId, requestType, status, page)
	if err != nil {
		logger.LogError(sessionId, "get requests error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetJoinRequestsHandler", sessionId)

	ctx.JSON(http.StatusOK, joinRequestsResp(resp))
}

// one join request with what the owner needs to decide on it
func GetJoinRequestHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetJoinRequestHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	requestType := ctx.Query(constants.Type_Key)
	requestId := ctx.Query(constants.Request_Key)

	if err := ValidateRequestType(requestType); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := ValidateId(requestId, "request id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	resp, err := GetJoinRequest(ctx, sessionId, driverId, requestType, requestId)
	if err != nil {
		logger.LogError(sessionId, "get request error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetJoinRequestHandler", sessionId)

	ctx.JSON(http.StatusOK, joinRequestDetailResp(resp))
}

// the owner approves, rejects or removes in one call
func DecideJoinRequestsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DecideJoinRequestsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request DecideRequestsRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "apply the decisions"),
		})
		return
	}

	logger.LogDebug2("Request received in DecideJoinRequestsHandler", sessionId, request)

	if err := ValidateDecideRequests(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	applied, skipped, err := DecideJoinRequests(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "decide requests error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from DecideJoinRequestsHandler", sessionId)

	ctx.JSON(http.StatusOK, decideRequestsResp(applied, skipped))
}

func readAvailabilityFilter(ctx *gin.Context) (AvailabilityFilter, error) {
	return ParseAvailabilityFilter(
		ctx.DefaultQuery(constants.Days_Of_Week_Key, ""),
		ctx.DefaultQuery(constants.Start_Date_Key, ""),
		ctx.DefaultQuery(constants.End_Date_Key, ""),
		ctx.DefaultQuery(constants.Start_Time_Key, ""),
		ctx.DefaultQuery(constants.End_Time_Key, ""),
		ctx.DefaultQuery(constants.Exclude_Shift_Key, ""),
	)
}

// the drivers the owner can put on a shift, themselves first
func GetAvailableDriversHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetAvailableDriversHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	filter, err := readAvailabilityFilter(ctx)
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

	resp, err := GetAvailableDrivers(ctx, sessionId, driverId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get drivers error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetAvailableDriversHandler", sessionId)

	ctx.JSON(http.StatusOK, availableDriversResp(resp))
}

// the vehicles the owner can put on a shift
func GetAvailableVehiclesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetAvailableVehiclesHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	filter, err := readAvailabilityFilter(ctx)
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

	resp, err := GetAvailableVehicles(ctx, sessionId, driverId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get vehicles error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetAvailableVehiclesHandler", sessionId)

	ctx.JSON(http.StatusOK, availableVehiclesResp(resp))
}

// the approved passengers with their weekly demand
func GetAvailablePassengersHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetAvailablePassengersHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	dayOfWeek := utils.ToInt(ctx.DefaultQuery(constants.Day_Of_Week_Key, ""))

	if dayOfWeek != 0 && (dayOfWeek < constants.Day_Of_Week_Min_Value || dayOfWeek > constants.Day_Of_Week_Max_Value) {
		err := fmt.Errorf(constants.Invalid_Data, "day of week, use 1 for Monday to 7 for Sunday")
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	filter, err := readAvailabilityFilter(ctx)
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

	resp, err := GetAvailablePassengers(ctx, sessionId, driverId, filter, dayOfWeek, page)
	if err != nil {
		logger.LogError(sessionId, "get passengers error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetAvailablePassengersHandler", sessionId)

	ctx.JSON(http.StatusOK, availablePassengersResp(resp))
}

// the owner advertises a route, two per approved vehicle at most
func CreateAdvertisementHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in CreateAdvertisementHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request AdvertisementRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Creation_Failed, "advertisement"),
		})
		return
	}

	logger.LogDebug2("Request received in CreateAdvertisementHandler", sessionId, request)

	if err := ValidateAdvertisement(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	adId, err := CreateAdvertisement(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "create advertisement error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from CreateAdvertisementHandler", sessionId)

	ctx.JSON(http.StatusOK, advertisementResp(adId, utils.GenerateShortCode(adId)))
}

// the owner's advertisements with how many more are allowed
func GetMyAdvertisementsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetMyAdvertisementsHandler", sessionId)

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

	resp, err := GetMyAdvertisements(ctx, sessionId, driverId, page)
	if err != nil {
		logger.LogError(sessionId, "get advertisements error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetMyAdvertisementsHandler", sessionId)

	ctx.JSON(http.StatusOK, myAdvertisementsResp(resp))
}

// the owner deletes an advertisement, it is archived first
func DeleteAdvertisementHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DeleteAdvertisementHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	adId := ctx.Query(constants.Advertisement_Key)

	if err := ValidateId(adId, "advertisement id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := DeleteAdvertisement(ctx, sessionId, driverId, adId); err != nil {
		logger.LogError(sessionId, "delete advertisement error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from DeleteAdvertisementHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Advertisement deleted")))
}

// the public search passengers find Pick & Drop services through
func SearchAdvertisementsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in SearchAdvertisementsHandler", sessionId)

	filter, err := ParseAdvertisementSearch(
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

	ads, locations, totalRows, err := SearchAdvertisements(ctx, sessionId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "search advertisements error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from SearchAdvertisementsHandler", sessionId)

	ctx.JSON(http.StatusOK, advertisementSearchResp(ads, locations, totalRows))
}

// a passenger, or a parent for a sub account, tells the owner they paid toward a month
func RecordFeePaymentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RecordFeePaymentHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)
	recordedBy := passengerId
	if parentId := ctx.GetString(constants.Parent_User_KEY); parentId != "" {
		recordedBy = parentId
	}

	var request FeePaymentRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "record the payment"),
		})
		return
	}

	if err := ValidateFeePayment(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	paymentId, err := RecordFeePayment(ctx, sessionId, passengerId, recordedBy, request)
	if err != nil {
		logger.LogError(sessionId, "record fee payment error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RecordFeePaymentHandler", sessionId)

	ctx.JSON(http.StatusOK, paymentRecordedResp(paymentId))
}

// a passenger takes back a payment they said they made, before the owner answers it
func WithdrawFeePaymentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in WithdrawFeePaymentHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)
	paymentId := ctx.Query(constants.Payment_Key)

	if err := ValidateId(paymentId, "payment id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := WithdrawFeePayment(ctx, sessionId, passengerId, paymentId); err != nil {
		logger.LogError(sessionId, "withdraw fee payment error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from WithdrawFeePaymentHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Payment withdrawn")))
}

// the months a passenger owes or paid one service, newest first
func GetMyFeesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetMyFeesHandler", sessionId)

	passengerId := ctx.GetString(constants.User_KEY)
	serviceId := ctx.Query(constants.Service_Key)

	if err := ValidateId(serviceId, "service id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	resp, err := GetMyFees(ctx, sessionId, passengerId, serviceId, page)
	if err != nil {
		logger.LogError(sessionId, "get fees error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetMyFeesHandler", sessionId)

	ctx.JSON(http.StatusOK, dataResp(resp))
}

// readHistoryServiceId reads the optional service id an owner names to read a service
// they ran before.
func readHistoryServiceId(ctx *gin.Context) (string, error) {
	serviceId := ctx.DefaultQuery(constants.Service_Key, "")
	if serviceId == "" {
		return "", nil
	}

	return serviceId, ValidateId(serviceId, "service id")
}

// the owner sets the monthly fee of several passengers at once
func SetFeesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in SetFeesHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request SetFeesRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "set the fees"),
		})
		return
	}

	if err := ValidateSetFees(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := SetFees(ctx, sessionId, driverId, request); err != nil {
		logger.LogError(sessionId, "set fees error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from SetFeesHandler", sessionId)

	ctx.JSON(http.StatusOK, setFeesResp(request))
}

// the owner's list of a month: who paid, who paid part, who still owes
func GetFeeRosterHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetFeeRosterHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	serviceId, err := readHistoryServiceId(ctx)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	filter, err := ParseFeeRosterFilter(
		ctx.DefaultQuery(constants.Month_Key, ""),
		ctx.DefaultQuery(constants.Status_Key, ""),
		ctx.DefaultQuery(constants.Search_Loc_Key, ""),
	)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	resp, err := GetFeeRoster(ctx, sessionId, driverId, serviceId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get fee roster error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetFeeRosterHandler", sessionId)

	ctx.JSON(http.StatusOK, dataResp(resp))
}

// one passenger's months, as the owner reads them
func GetPassengerFeesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetPassengerFeesHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	passengerId := ctx.Query(constants.Passenger_Key)

	if err := ValidateId(passengerId, "passenger id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	serviceId, err := readHistoryServiceId(ctx)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	resp, err := GetPassengerFees(ctx, sessionId, driverId, serviceId, passengerId, page)
	if err != nil {
		logger.LogError(sessionId, "get passenger fees error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetPassengerFeesHandler", sessionId)

	ctx.JSON(http.StatusOK, dataResp(resp))
}

// the owner writes down a payment a passenger made to them, confirmed from the start
func RecordOwnerFeePaymentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RecordOwnerFeePaymentHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request OwnerFeePaymentRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "record the payment"),
		})
		return
	}

	if err := ValidateOwnerFeePayment(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	paymentId, err := RecordOwnerFeePayment(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "record owner fee payment error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RecordOwnerFeePaymentHandler", sessionId)

	ctx.JSON(http.StatusOK, paymentRecordedResp(paymentId))
}

// the owner confirms or disputes passengers' payments in one call
func DecideFeePaymentsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in DecideFeePaymentsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request DecideFeesRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "apply the decisions"),
		})
		return
	}

	if err := ValidateDecideFees(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	applied, skipped, err := DecideFeePayments(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "decide fee payments error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from DecideFeePaymentsHandler", sessionId)

	ctx.JSON(http.StatusOK, decideFeesResp(applied, skipped))
}

// the owner reminds every passenger still owing for a month
func RemindFeesHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RemindFeesHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request FeeReminderRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "send the reminders"),
		})
		return
	}

	if err := ValidateFeeReminder(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	reminded, err := RemindFees(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "remind fees error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RemindFeesHandler", sessionId)

	ctx.JSON(http.StatusOK, feeReminderResp(request.Month, reminded))
}

// the owner writes down a payment they made to a driver
func RecordDriverPaymentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in RecordDriverPaymentHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request DriverPaymentRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "record the payment"),
		})
		return
	}

	if err := ValidateDriverPayment(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	paymentId, err := RecordDriverPayment(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "record driver payment error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from RecordDriverPaymentHandler", sessionId)

	ctx.JSON(http.StatusOK, paymentRecordedResp(paymentId))
}

// the owner takes back a payment they recorded to a driver, before the driver answers it
func WithdrawDriverPaymentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in WithdrawDriverPaymentHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	paymentId := ctx.Query(constants.Payment_Key)

	if err := ValidateId(paymentId, "payment id"); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := WithdrawDriverPayment(ctx, sessionId, driverId, paymentId); err != nil {
		logger.LogError(sessionId, "withdraw driver payment error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from WithdrawDriverPaymentHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Payment withdrawn")))
}

func readDriverPaymentFilter(ctx *gin.Context, driverId string) (DriverPaymentFilter, error) {
	return ParseDriverPaymentFilter(
		driverId,
		ctx.DefaultQuery(constants.Status_Key, ""),
		ctx.DefaultQuery(constants.Start_Date_Key, ""),
		ctx.DefaultQuery(constants.End_Date_Key, ""),
	)
}

// what the owner paid the drivers of their service, optionally one driver's
func GetServiceDriverPaymentsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetServiceDriverPaymentsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	serviceId, err := readHistoryServiceId(ctx)
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	filter, err := readDriverPaymentFilter(ctx, ctx.DefaultQuery(constants.Driver_Key, ""))
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	resp, err := GetServiceDriverPayments(ctx, sessionId, driverId, serviceId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get service driver payments error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetServiceDriverPaymentsHandler", sessionId)

	ctx.JSON(http.StatusOK, dataResp(resp))
}

// what the calling driver was paid, by every owner they drove for
func GetMyDriverPaymentsHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetMyDriverPaymentsHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	filter, err := readDriverPaymentFilter(ctx, "")
	if err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	page, _ := utils.GetPageNumber(ctx)

	resp, err := GetMyDriverPayments(ctx, sessionId, driverId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "get my driver payments error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetMyDriverPaymentsHandler", sessionId)

	ctx.JSON(http.StatusOK, dataResp(resp))
}

// a driver says whether a payment the owner recorded reached them
func AcknowledgePaymentHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in AcknowledgePaymentHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	var request AcknowledgePaymentRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Failed_To_Do_Job, "acknowledge the payment"),
		})
		return
	}

	if err := ValidateAcknowledgePayment(&request); err != nil {
		logger.LogError(sessionId, "validation error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	if err := AcknowledgePayment(ctx, sessionId, driverId, request); err != nil {
		logger.LogError(sessionId, "acknowledge payment error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from AcknowledgePaymentHandler", sessionId)

	ctx.JSON(http.StatusOK, utils.GeneralSuccessResp(fmt.Sprintf(constants.Success_Info, "Payment acknowledged")))
}

// everything the owner's dashboard tab shows for their active service, in one call
func GetOwnerDashboardHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetOwnerDashboardHandler", sessionId)

	driverId := ctx.GetString(constants.User_KEY)

	resp, err := GetOwnerDashboard(ctx, sessionId, driverId)
	if err != nil {
		logger.LogError(sessionId, "get dashboard error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		})
		return
	}

	logger.LogInfo("Response returned from GetOwnerDashboardHandler", sessionId)

	ctx.JSON(http.StatusOK, resp)
}

// GetOpenAdvertisementHandler is what an advertisement's share link opens, served at
// /ad/:id. It sends the browser on to the app, on the advertisement while it is still
// offered and on the expired page when not.
func GetOpenAdvertisementHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetOpenAdvertisementHandler", sessionId)

	adId, err := OpenAdvertisement(ctx, sessionId, ctx.Param("id"))
	if err != nil {
		logger.LogError(sessionId, err)
		ctx.Redirect(http.StatusFound, constants.APP_BASE_URL+"?page=expired")
		return
	}

	ctx.Redirect(http.StatusFound, fmt.Sprintf("%s?page=advertisement&advertisement_id=%s", constants.APP_BASE_URL, adId))
}

// GetOpenServiceHandler is what a service's share link opens. It sends the browser on
// to the app, on the service when the owner still offers it and on the expired page
// when not, and gives out nothing else.
func GetOpenServiceHandler(ctx *gin.Context) {
	sessionId := xid.New().String()
	logger.LogInfo("Request received in GetOpenServiceHandler", sessionId)

	serviceId, err := OpenService(ctx, sessionId, ctx.Param("id"))
	if err != nil {
		logger.LogError(sessionId, err)
		ctx.Redirect(http.StatusFound, constants.APP_BASE_URL+"?page=expired")
		return
	}

	ctx.Redirect(http.StatusFound, fmt.Sprintf("%s?page=pickdrop&service_id=%s", constants.APP_BASE_URL, serviceId))
}
