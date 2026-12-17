package pickdrop

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"

	"github.com/gin-gonic/gin"
)

// EnableService lets an already registered driver start Pick & Drop. The driver
// becomes the one owner of the new service. A driver who owns a service or belongs
// to one, or is still waiting on a request, cannot start another.
func EnableService(ctx *gin.Context, sessionId, driverId string, request EnableServiceRequest) (serviceId string, err error) {
	logger.LogInfo("Request received in EnableService", sessionId)

	serviceId, err = createService(ctx, sessionId, driverId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "Pick & Drop service"))
		return
	}

	logger.LogInfo("Response returned from EnableService", sessionId)
	logger.LogDebug2("Response returned from EnableService", sessionId, serviceId)

	return
}

// RenameService lets the owner change their Pick & Drop service's name.
func RenameService(ctx *gin.Context, sessionId, driverId string, request RenameServiceRequest) (err error) {
	logger.LogInfo("Request received in RenameService", sessionId)

	if err = renameService(ctx, sessionId, driverId, request.Name); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "Pick & Drop service"))
		return
	}

	logger.LogInfo("Response returned from RenameService", sessionId)

	return
}

func GetMyService(ctx *gin.Context, sessionId, driverId string) (data myServiceData, err error) {
	logger.LogInfo("Request received in GetMyService", sessionId)

	data, err = getMyService(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, "failed to get the service error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the Pick & Drop service")
		return
	}

	logger.LogInfo("Response returned from GetMyService", sessionId)

	return
}

// DisableService switches the owner's service off once no shift depends on it.
func DisableService(ctx *gin.Context, sessionId, driverId string) (err error) {
	logger.LogInfo("Request received in DisableService", sessionId)

	service, notices, err := disableService(ctx, sessionId, driverId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "Pick & Drop service"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from DisableService", sessionId)

	return
}

func SearchServices(ctx *gin.Context, sessionId, userId, search string, page int) (services []postgress.PickDropServiceDetails, totalRows int64, err error) {
	logger.LogInfo("Request received in SearchServices", sessionId)

	services, totalRows, err = searchServices(ctx, userId, search, page)
	if err != nil {
		logger.LogError(sessionId, "failed to search the services error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "search the Pick & Drop services")
		return
	}

	logger.LogInfo("Response returned from SearchServices", sessionId)

	return
}

// AddServiceVehicles puts more of the owner's own vehicles into their service.
func AddServiceVehicles(ctx *gin.Context, sessionId, driverId string, request VehicleIdsRequest) (err error) {
	logger.LogInfo("Request received in AddServiceVehicles", sessionId)

	if err = addOwnerVehicles(ctx, sessionId, driverId, request.VehicleIds); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "add the vehicles"))
		return
	}

	logger.LogInfo("Response returned from AddServiceVehicles", sessionId)

	return
}

func RemoveServiceVehicle(ctx *gin.Context, sessionId, driverId, vehicleId string) (err error) {
	logger.LogInfo("Request received in RemoveServiceVehicle", sessionId)

	service, notices, err := removeServiceVehicle(ctx, sessionId, driverId, vehicleId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "remove the vehicle"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from RemoveServiceVehicle", sessionId)

	return
}

// RequestJoinAsDriver puts a driver in the queue of a service with the vehicles they
// propose. The owner decides on the driver and on each vehicle.
func RequestJoinAsDriver(ctx *gin.Context, sessionId, driverId string, request DriverJoinRequest) (requestId string, err error) {
	logger.LogInfo("Request received in RequestJoinAsDriver", sessionId)

	service, requestId, notices, err := requestJoinAsDriver(ctx, sessionId, driverId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "send the request"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from RequestJoinAsDriver", sessionId)

	return
}

func OfferVehicles(ctx *gin.Context, sessionId, driverId string, request VehicleIdsRequest) (err error) {
	logger.LogInfo("Request received in OfferVehicles", sessionId)

	service, notices, err := offerVehicles(ctx, sessionId, driverId, request.VehicleIds)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "offer the vehicles"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from OfferVehicles", sessionId)

	return
}

// WithdrawVehicle takes a vehicle back, and with it a request to join with vehicles
// only that is still waiting when it was the last vehicle on offer. requestWithdrawn
// says the request went too.
func WithdrawVehicle(ctx *gin.Context, sessionId, driverId, vehicleId string) (requestWithdrawn bool, err error) {
	logger.LogInfo("Request received in WithdrawVehicle", sessionId)

	service, requestWithdrawn, notices, err := withdrawVehicle(ctx, sessionId, driverId, vehicleId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "withdraw the vehicle"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from WithdrawVehicle", sessionId)

	return
}

func LeaveAsDriver(ctx *gin.Context, sessionId, driverId string) (err error) {
	logger.LogInfo("Request received in LeaveAsDriver", sessionId)

	service, notices, err := leaveAsDriver(ctx, sessionId, driverId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "leave the Pick & Drop service"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from LeaveAsDriver", sessionId)

	return
}

func RequestJoinAsPassenger(ctx *gin.Context, sessionId, passengerId string, request PassengerJoinRequest) (requestId string, err error) {
	logger.LogInfo("Request received in RequestJoinAsPassenger", sessionId)

	service, requestId, notices, err := requestJoinAsPassenger(ctx, sessionId, passengerId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "send the request"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from RequestJoinAsPassenger", sessionId)

	return
}

// GetPassengerMemberships reads every Pick & Drop service the caller currently
// belongs to or is waiting on, now that a passenger may join more than one.
func GetPassengerMemberships(ctx *gin.Context, sessionId, passengerId string) (data []passengerMembershipData, err error) {
	logger.LogInfo("Request received in GetPassengerMemberships", sessionId)

	data, err = getPassengerMemberships(ctx, passengerId)
	if err != nil {
		logger.LogError(sessionId, "failed to get the memberships error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the memberships")
		return
	}

	logger.LogInfo("Response returned from GetPassengerMemberships", sessionId)

	return
}

func LeaveAsPassenger(ctx *gin.Context, sessionId, passengerId, serviceId string) (err error) {
	logger.LogInfo("Request received in LeaveAsPassenger", sessionId)

	service, notices, err := leaveAsPassenger(ctx, sessionId, passengerId, serviceId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "leave the Pick & Drop service"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from LeaveAsPassenger", sessionId)

	return
}

// GetJoinRequests lists one kind of request of the owner's service, the waiting ones
// unless another status is asked for.
func GetJoinRequests(ctx *gin.Context, sessionId, driverId, requestType, status string, page int) (resp JoinRequestsResponse, err error) {
	logger.LogInfo("Request received in GetJoinRequests", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	switch requestType {
	case constants.Request_Type_Driver:
		rows, vehicles, totalRows, e := getDriverRequests(ctx, service.ID, status, page)
		err = e
		resp = driverRequestsPage(rows, vehicles, totalRows)
	case constants.Request_Type_Vehicle:
		rows, totalRows, e := getVehicleRequests(ctx, service.ID, status, page)
		err = e
		resp = vehicleRequestsPage(rows, totalRows)
	default:
		rows, totalRows, e := getPassengerRequests(ctx, service.ID, status, page)
		err = e
		resp = passengerRequestsPage(rows, totalRows)
	}

	if err != nil {
		logger.LogError(sessionId, "failed to get the requests error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the requests")
		return
	}

	logger.LogInfo("Response returned from GetJoinRequests", sessionId)

	return
}

func GetJoinRequest(ctx *gin.Context, sessionId, driverId, requestType, requestId string) (resp JoinRequestDetailResponse, err error) {
	logger.LogInfo("Request received in GetJoinRequest", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	resp.Type = requestType

	switch requestType {
	case constants.Request_Type_Driver:
		row, vehicles, e := getDriverRequest(ctx, service.ID, requestId)
		err = e
		resp.Request = mapDriverRequest(row, vehicles)
	case constants.Request_Type_Vehicle:
		row, e := getVehicleRequest(ctx, service.ID, requestId)
		err = e
		resp.Request = mapVehicleRequest(row)
	default:
		row, days, locations, e := getPassengerRequest(ctx, service.ID, requestId)
		err = e
		resp.Request = mapPassengerRequest(row, weeklyDemand(days, locations)[row.PassengerID])
	}

	if err != nil {
		if isNotFound(err) {
			err = errors.New(constants.Request_Not_Found)
		} else {
			logger.LogError(sessionId, "failed to get the request error: "+err.Error())
			err = fmt.Errorf(constants.Failed_To_Do_Job, "get the request")
		}
		logger.LogError(sessionId, err)
		return
	}

	logger.LogInfo("Response returned from GetJoinRequest", sessionId)

	return
}

// DecideJoinRequests settles a batch of requests. Drivers are decided before vehicles
// so a driver and their vehicle can be approved in one call, and every line runs in
// its own transaction, so one refusal never undoes the rest of the batch.
func DecideJoinRequests(ctx *gin.Context, sessionId, driverId string, request DecideRequestsRequest) (applied, skipped []DecisionResult, err error) {
	logger.LogInfo("Request received in DecideJoinRequests", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	order := map[string]int{
		constants.Request_Type_Driver:    0,
		constants.Request_Type_Vehicle:   1,
		constants.Request_Type_Passenger: 2,
	}

	ordered := make([]RequestDecision, 0, len(request.Decisions))
	for rank := 0; rank < 3; rank++ {
		for _, decision := range request.Decisions {
			if order[decision.Type] == rank {
				ordered = append(ordered, decision)
			}
		}
	}

	var notices []notice

	for _, decision := range ordered {
		result := DecisionResult{
			Type:      decision.Type,
			RequestId: decision.RequestId,
			Action:    decision.Action,
		}

		var decisionNotices []notice
		var e error

		switch decision.Type {
		case constants.Request_Type_Driver:
			decisionNotices, e = decideDriverRequest(ctx, service, driverId, decision.RequestId, decision.Action)
		case constants.Request_Type_Vehicle:
			decisionNotices, e = decideVehicleRequest(ctx, service, driverId, decision.RequestId, decision.Action)
		default:
			decisionNotices, e = decidePassengerRequest(ctx, service, driverId, decision.RequestId, decision.Action)
		}

		if e != nil {
			result.Reason = utils.ClientError(sessionId, e, constants.General_Error).Error()
			skipped = append(skipped, result)
			continue
		}

		result.Applied = true
		applied = append(applied, result)
		notices = append(notices, decisionNotices...)
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from DecideJoinRequests", sessionId)
	logger.LogDebug2("Response returned from DecideJoinRequests", sessionId, fmt.Sprintf("applied: %d, skipped: %d", len(applied), len(skipped)))

	return
}

// GetAvailableDrivers lists who the owner can put behind the wheel, themselves first.
// With a schedule each driver also says whether they are free for it.
func GetAvailableDrivers(ctx *gin.Context, sessionId, driverId string, filter AvailabilityFilter, page int) (resp AvailableDriversResponse, err error) {
	logger.LogInfo("Request received in GetAvailableDrivers", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	rows, totalRows, err := getAvailableDrivers(ctx, service, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the drivers error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the available drivers")
		return
	}

	driverIds := make([]string, 0, len(rows))
	for _, row := range rows {
		driverIds = append(driverIds, row.DriverID)
	}

	conflicts, err := findConflicts(ctx, filter, driverIds, nil, nil)
	if err != nil {
		logger.LogError(sessionId, "failed to check the drivers error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "check the available drivers")
		return
	}

	resp = availableDriversPage(rows, conflicts, filter.Enabled(), totalRows)

	logger.LogInfo("Response returned from GetAvailableDrivers", sessionId)

	return
}

// GetAvailableVehicles lists the vehicles the owner can use. A vehicle without a
// valid seat count is listed but never available, it cannot be put on a shift.
func GetAvailableVehicles(ctx *gin.Context, sessionId, driverId string, filter AvailabilityFilter, page int) (resp AvailableVehiclesResponse, err error) {
	logger.LogInfo("Request received in GetAvailableVehicles", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	rows, totalRows, err := getAvailableVehicles(ctx, service.ID, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the vehicles error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the available vehicles")
		return
	}

	vehicleIds := make([]string, 0, len(rows))
	for _, row := range rows {
		vehicleIds = append(vehicleIds, row.VehicleID)
	}

	conflicts, err := findConflicts(ctx, filter, nil, vehicleIds, nil)
	if err != nil {
		logger.LogError(sessionId, "failed to check the vehicles error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "check the available vehicles")
		return
	}

	resp = availableVehiclesPage(rows, conflicts, filter.Enabled(), totalRows)

	logger.LogInfo("Response returned from GetAvailableVehicles", sessionId)

	return
}

// GetAvailablePassengers lists the approved passengers with their weekly demand, the
// sheet an owner builds shifts from.
func GetAvailablePassengers(ctx *gin.Context, sessionId, driverId string, filter AvailabilityFilter, dayOfWeek, page int) (resp AvailablePassengersResponse, err error) {
	logger.LogInfo("Request received in GetAvailablePassengers", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	rows, days, locations, totalRows, err := getAvailablePassengers(ctx, service.ID, dayOfWeek, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the passengers error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the available passengers")
		return
	}

	passengerIds := make([]string, 0, len(rows))
	for _, row := range rows {
		passengerIds = append(passengerIds, row.PassengerID)
	}

	conflicts, err := findConflicts(ctx, filter, nil, nil, passengerIds)
	if err != nil {
		logger.LogError(sessionId, "failed to check the passengers error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "check the available passengers")
		return
	}

	resp = availablePassengersPage(rows, weeklyDemand(days, locations), conflicts, filter.Enabled(), totalRows)

	logger.LogInfo("Response returned from GetAvailablePassengers", sessionId)

	return
}

func CreateAdvertisement(ctx *gin.Context, sessionId, driverId string, request AdvertisementRequest) (adId string, err error) {
	logger.LogInfo("Request received in CreateAdvertisement", sessionId)

	adId, err = createAdvertisement(ctx, sessionId, driverId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "advertisement"))
		return
	}

	logger.LogInfo("Response returned from CreateAdvertisement", sessionId)
	logger.LogDebug2("Response returned from CreateAdvertisement", sessionId, adId)

	return
}

func GetMyAdvertisements(ctx *gin.Context, sessionId, driverId string, page int) (resp MyAdvertisementsResponse, err error) {
	logger.LogInfo("Request received in GetMyAdvertisements", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	ads, locations, totalRows, err := queryAdvertisements(ctx, service.ID, AdvertisementSearch{}, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the advertisements error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the advertisements")
		return
	}

	ctxDb, cancel := withTimeout(ctx)
	defer cancel()

	approvedVehicles, err := countApprovedVehicles(database.DatabaseConn.Postgres.WithContext(ctxDb), service.ID)
	if err != nil {
		logger.LogError(sessionId, "failed to count the vehicles error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the advertisements")
		return
	}

	resp = MyAdvertisementsResponse{
		TotalPages:         utils.CalculatePagesize(totalRows),
		AdvertisementCount: totalRows,
		AdvertisementLimit: approvedVehicles * int64(constants.Advertisements_Per_Vehicle),
		Advertisements:     mapAdvertisements(ads, locations),
	}

	logger.LogInfo("Response returned from GetMyAdvertisements", sessionId)

	return
}

func DeleteAdvertisement(ctx *gin.Context, sessionId, driverId, adId string) (err error) {
	logger.LogInfo("Request received in DeleteAdvertisement", sessionId)

	if err = deleteAdvertisement(ctx, sessionId, driverId, adId); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "advertisement"))
		return
	}

	logger.LogInfo("Response returned from DeleteAdvertisement", sessionId)

	return
}

// SearchAdvertisements is the public search passengers find a service through, it
// matches places along the whole advertised route the way the ride search does.
func SearchAdvertisements(ctx *gin.Context, sessionId string, filter AdvertisementSearch, page int) (ads []postgress.AdvertisementDetails, locations []postgress.PickDropAdvertisementLocation, totalRows int64, err error) {
	logger.LogInfo("Request received in SearchAdvertisements", sessionId)

	ads, locations, totalRows, err = queryAdvertisements(ctx, "", filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to search the advertisements error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "search the advertisements")
		return
	}

	logger.LogInfo("Response returned from SearchAdvertisements", sessionId)

	return
}

// RecordFeePayment is a passenger, or a parent for one of their sub accounts, telling
// the owner they paid toward a month's fee outside the app.
func RecordFeePayment(ctx *gin.Context, sessionId, passengerId, recordedBy string, request FeePaymentRequest) (paymentId string, err error) {
	logger.LogInfo("Request received in RecordFeePayment", sessionId)

	service, paymentId, notices, err := recordFeePayment(ctx, sessionId, passengerId, recordedBy, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "record the payment"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from RecordFeePayment", sessionId)

	return
}

// WithdrawFeePayment is a passenger, or a parent for one of their sub accounts, taking
// back a payment they said they made while the owner has not answered it.
func WithdrawFeePayment(ctx *gin.Context, sessionId, passengerId, paymentId string) (err error) {
	logger.LogInfo("Request received in WithdrawFeePayment", sessionId)

	service, notices, err := withdrawFeePayment(ctx, sessionId, passengerId, paymentId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "withdraw the payment"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from WithdrawFeePayment", sessionId)

	return
}

// GetMyFees lists the months a passenger owes or paid a service, newest first.
func GetMyFees(ctx *gin.Context, sessionId, passengerId, serviceId string, page int) (resp PassengerFeesResponse, err error) {
	logger.LogInfo("Request received in GetMyFees", sessionId)

	service, err := getPassengerService(ctx, serviceId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the fees"))
		return
	}

	data, err := getPassengerFees(ctx, service, passengerId, constants.Fee_Never_Member, page)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the fees"))
		return
	}

	resp = passengerFeesPage(data)

	logger.LogInfo("Response returned from GetMyFees", sessionId)

	return
}

// SetFees sets the monthly fee of several passengers of the owner's service at once.
func SetFees(ctx *gin.Context, sessionId, driverId string, request SetFeesRequest) (err error) {
	logger.LogInfo("Request received in SetFees", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	if err = setFees(ctx, sessionId, service, driverId, request); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "set the fees"))
		return
	}

	logger.LogInfo("Response returned from SetFees", sessionId)

	return
}

// GetFeeRoster lists who has paid a month and who still owes, with the totals of the
// month. It reads a service the owner ran before too, so disabling one never hides
// what was paid to it.
func GetFeeRoster(ctx *gin.Context, sessionId, driverId, serviceId string, filter FeeRosterFilter, page int) (resp FeeRosterResponse, err error) {
	logger.LogInfo("Request received in GetFeeRoster", sessionId)

	service, err := requireHistoryService(ctx, sessionId, driverId, serviceId)
	if err != nil {
		return
	}

	rows, payments, totals, err := getFeeRoster(ctx, service.ID, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the fees error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the fees")
		return
	}

	resp = feeRosterPage(service.ID, filter.Month, rows, payments, totals)

	logger.LogInfo("Response returned from GetFeeRoster", sessionId)

	return
}

// GetPassengerFees lists one passenger's months for the owner, what the passenger
// sees about themselves.
func GetPassengerFees(ctx *gin.Context, sessionId, driverId, serviceId, passengerId string, page int) (resp PassengerFeesResponse, err error) {
	logger.LogInfo("Request received in GetPassengerFees", sessionId)

	service, err := requireHistoryService(ctx, sessionId, driverId, serviceId)
	if err != nil {
		return
	}

	data, err := getPassengerFees(ctx, service, passengerId, fmt.Sprintf(constants.Fee_Passenger_Never_Member, "This passenger"), page)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the fees"))
		return
	}

	resp = passengerFeesPage(data)

	logger.LogInfo("Response returned from GetPassengerFees", sessionId)

	return
}

// RecordOwnerFeePayment is the owner writing down a payment a passenger made to them.
func RecordOwnerFeePayment(ctx *gin.Context, sessionId, driverId string, request OwnerFeePaymentRequest) (paymentId string, err error) {
	logger.LogInfo("Request received in RecordOwnerFeePayment", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	paymentId, notices, err := recordOwnerFeePayment(ctx, sessionId, service, driverId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "record the payment"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from RecordOwnerFeePayment", sessionId)

	return
}

// DecideFeePayments confirms or disputes a batch of payments. Every line runs in its
// own transaction, so one refusal never undoes the rest of the batch.
func DecideFeePayments(ctx *gin.Context, sessionId, driverId string, request DecideFeesRequest) (applied, skipped []FeeDecisionResult, err error) {
	logger.LogInfo("Request received in DecideFeePayments", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	var notices []notice

	for _, decision := range request.Decisions {
		result := FeeDecisionResult{PaymentId: decision.PaymentId, Action: decision.Action}

		decisionNotices, e := decideFeePayment(ctx, service, driverId, decision)
		if e != nil {
			result.Reason = utils.ClientError(sessionId, e, constants.General_Error).Error()
			skipped = append(skipped, result)
			continue
		}

		result.Applied = true
		applied = append(applied, result)
		notices = append(notices, decisionNotices...)
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from DecideFeePayments", sessionId)
	logger.LogDebug2("Response returned from DecideFeePayments", sessionId, fmt.Sprintf("applied: %d, skipped: %d", len(applied), len(skipped)))

	return
}

// RemindFees pushes every passenger still owing for a month.
func RemindFees(ctx *gin.Context, sessionId, driverId string, request FeeReminderRequest) (reminded int, err error) {
	logger.LogInfo("Request received in RemindFees", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	notices, err := remindFees(ctx, sessionId, service, request.Month)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "send the reminders"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)
	reminded = len(notices)

	logger.LogInfo("Response returned from RemindFees", sessionId)

	return
}

// RecordDriverPayment is the owner writing down a payment they made to a driver.
func RecordDriverPayment(ctx *gin.Context, sessionId, driverId string, request DriverPaymentRequest) (paymentId string, err error) {
	logger.LogInfo("Request received in RecordDriverPayment", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	paymentId, notices, err := recordDriverPayment(ctx, sessionId, service, driverId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "record the payment"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from RecordDriverPayment", sessionId)

	return
}

// WithdrawDriverPayment is the owner taking back a payment they recorded to a driver,
// while the driver has not answered it.
func WithdrawDriverPayment(ctx *gin.Context, sessionId, driverId, paymentId string) (err error) {
	logger.LogInfo("Request received in WithdrawDriverPayment", sessionId)

	service, notices, err := withdrawDriverPayment(ctx, sessionId, driverId, paymentId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "withdraw the payment"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from WithdrawDriverPayment", sessionId)

	return
}

// GetServiceDriverPayments lists what the owner paid the drivers of their service.
func GetServiceDriverPayments(ctx *gin.Context, sessionId, driverId, serviceId string, filter DriverPaymentFilter, page int) (resp DriverPaymentsResponse, err error) {
	logger.LogInfo("Request received in GetServiceDriverPayments", sessionId)

	service, err := requireHistoryService(ctx, sessionId, driverId, serviceId)
	if err != nil {
		return
	}

	rows, totals, err := getDriverPayments(ctx, service.ID, filter.DriverId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the driver payments error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the payments")
		return
	}

	resp = driverPaymentsPage(rows, totals)

	logger.LogInfo("Response returned from GetServiceDriverPayments", sessionId)

	return
}

// GetMyDriverPayments lists what every owner the driver drove for paid them.
func GetMyDriverPayments(ctx *gin.Context, sessionId, driverId string, filter DriverPaymentFilter, page int) (resp DriverPaymentsResponse, err error) {
	logger.LogInfo("Request received in GetMyDriverPayments", sessionId)

	rows, totals, err := getDriverPayments(ctx, "", driverId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the driver payments error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the payments")
		return
	}

	resp = driverPaymentsPage(rows, totals)

	logger.LogInfo("Response returned from GetMyDriverPayments", sessionId)

	return
}

// AcknowledgePayment is a driver saying whether a payment reached them.
func AcknowledgePayment(ctx *gin.Context, sessionId, driverId string, request AcknowledgePaymentRequest) (err error) {
	logger.LogInfo("Request received in AcknowledgePayment", sessionId)

	service, notices, err := acknowledgePayment(ctx, sessionId, driverId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "acknowledge the payment"))
		return
	}

	sendNotices(ctx, sessionId, service.ID, notices)

	logger.LogInfo("Response returned from AcknowledgePayment", sessionId)

	return
}

// GetOwnerDashboard is the owner's dashboard tab for their active service.
func GetOwnerDashboard(ctx *gin.Context, sessionId, driverId string) (resp utils.APIResponse, err error) {
	logger.LogInfo("Request received in GetOwnerDashboard", sessionId)

	service, err := requireOwnedService(ctx, sessionId, driverId)
	if err != nil {
		return
	}

	data, err := getOwnerDashboard(ctx, service)
	if err != nil {
		logger.LogError(sessionId, "failed to read the dashboard error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the dashboard")
		return
	}

	resp = ownerDashboardResp(data)

	logger.LogInfo("Response returned from GetOwnerDashboard", sessionId)

	return
}

// OpenAdvertisement resolves an advertisement's share link to the advertisement, found
// for as long as it exists and its service is offered. Only the id leaves here.
func OpenAdvertisement(ctx *gin.Context, sessionId, shareCode string) (adId string, err error) {
	logger.LogInfo("Request received in OpenAdvertisement", sessionId)

	if utils.IsStringEmpty(shareCode) {
		return "", fmt.Errorf(constants.Not_Found, "advertisement")
	}

	if adId, err = findOfferedAdvertisementByCode(ctx, shareCode); err != nil {
		logger.LogError(sessionId, "failed to open the advertisement link error: "+err.Error())
		return "", fmt.Errorf(constants.Failed_To_Do_Job, "open the advertisement")
	}

	if adId == "" {
		return "", fmt.Errorf(constants.Not_Found, "advertisement")
	}

	logger.LogInfo("Response returned from OpenAdvertisement", sessionId)

	return
}

// OpenService resolves a service's share link to the service, which is found for as
// long as its owner offers it. Nothing but the id leaves here, what the service shows
// is read, with the reader's own standing, by the calls the app makes once it opens.
func OpenService(ctx *gin.Context, sessionId, shareCode string) (serviceId string, err error) {
	logger.LogInfo("Request received in OpenService", sessionId)

	if utils.IsStringEmpty(shareCode) {
		return "", fmt.Errorf(constants.Not_Found, "service")
	}

	if serviceId, err = findOfferedServiceByCode(ctx, shareCode); err != nil {
		logger.LogError(sessionId, "failed to open the service link error: "+err.Error())
		return "", fmt.Errorf(constants.Failed_To_Do_Job, "open the service")
	}

	if serviceId == "" {
		return "", fmt.Errorf(constants.Not_Found, "service")
	}

	logger.LogInfo("Response returned from OpenService", sessionId)

	return
}
