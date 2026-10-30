package shift

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func ownerError(sessionId string, err error) error {
	if isNotFound(err) {
		err = errors.New(constants.Not_Service_Owner)
	} else {
		logger.LogError(sessionId, "failed to read the service error: "+err.Error())
		err = errors.New(constants.Unknown_Error)
	}
	logger.LogError(sessionId, err)

	return err
}

func shiftReadError(sessionId string, err error) error {
	if isNotFound(err) {
		err = errors.New(constants.Shift_Not_Found)
	} else {
		logger.LogError(sessionId, "failed to read the shift error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shift")
	}
	logger.LogError(sessionId, err)

	return err
}

// CreateShift builds a recurring shift for the owner's service. The driver has to be
// the owner or an approved driver, the vehicle approved with a valid seat count, the
// passengers approved members who fit in the vehicle, and none of them may already be
// on an overlapping shift in any service or, for the driver and vehicle, on a ride.
func CreateShift(ctx *gin.Context, sessionId, ownerId string, request CreateShiftRequest) (resp CreateShiftResponse, err error) {
	logger.LogInfo("Request received in CreateShift", sessionId)

	result, err := createShift(ctx, sessionId, ownerId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "shift"))
		return
	}

	notifyShiftCreated(ctx, sessionId, ownerId, result)

	resp = CreateShiftResponse{
		ShiftId: result.Shift.ID,
		Seats:   seatInfo(result.Shift.SeatCapacity, result.Shift.OccupiedSeats),
		OpenURL: publishShareLink(sessionId, constants.LIKE_TYPE_SHIFT_URL, result.Shift.ID),
	}

	logger.LogInfo("Response returned from CreateShift", sessionId)
	logger.LogDebug2("Response returned from CreateShift", sessionId, resp)

	return
}

// UpdateShift edits a shift and returns it as it now stands.
func UpdateShift(ctx *gin.Context, sessionId, ownerId string, request UpdateShiftRequest) (resp ShiftDetailResponse, err error) {
	logger.LogInfo("Request received in UpdateShift", sessionId)

	before, after, err := updateShift(ctx, sessionId, ownerId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "shift"))
		return
	}

	notifyShiftUpdated(ctx, sessionId, ownerId, before, after)

	resp, err = GetShift(ctx, sessionId, ownerId, after.Shift.ID)

	logger.LogInfo("Response returned from UpdateShift", sessionId)

	return
}

func UpdateShiftPassengers(ctx *gin.Context, sessionId, ownerId string, request UpdateShiftPassengersRequest) (resp UpdateShiftPassengersResponse, err error) {
	logger.LogInfo("Request received in UpdateShiftPassengers", sessionId)

	change, err := updateShiftPassengers(ctx, sessionId, ownerId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "shift passengers"))
		return
	}

	notifyPassengersChanged(ctx, sessionId, ownerId, change)

	resp = passengerChangeResp(change)

	logger.LogInfo("Response returned from UpdateShiftPassengers", sessionId)

	return
}

// DeleteShift archives and deletes a shift and tells its driver and passengers.
func DeleteShift(ctx *gin.Context, sessionId, ownerId, shiftId string) (err error) {
	logger.LogInfo("Request received in DeleteShift", sessionId)

	result, err := deleteShift(ctx, sessionId, ownerId, shiftId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "shift"))
		return
	}

	notifyShiftDeleted(ctx, sessionId, ownerId, result)
	retractShareLink(sessionId, constants.LIKE_TYPE_SHIFT_URL, shiftId)

	logger.LogInfo("Response returned from DeleteShift", sessionId)

	return
}

// GetShift is a shift as its owner, its driver or the owner of its vehicle sees it,
// passengers' numbers included, with its newest announcements.
func GetShift(ctx *gin.Context, sessionId, userId, shiftId string) (resp ShiftDetailResponse, err error) {
	logger.LogInfo("Request received in GetShift", sessionId)

	view, err := loadShiftView(ctx, shiftId, 1)
	if err != nil {
		err = shiftReadError(sessionId, err)
		return
	}

	if !mayReadShift(view.Details, userId) {
		err = errors.New(constants.Operation_Not_Permitted)
		logger.LogError(sessionId, err)
		return
	}

	resp = shiftDetailResp(view, "", database.BusinessNow())

	logger.LogInfo("Response returned from GetShift", sessionId)

	return
}

// GetPassengerShift is a shift as one of its passengers sees it, with its newest
// announcements.
func GetPassengerShift(ctx *gin.Context, sessionId, passengerId, shiftId string) (resp ShiftDetailResponse, err error) {
	logger.LogInfo("Request received in GetPassengerShift", sessionId)

	view, err := loadShiftView(ctx, shiftId, 1)
	if err != nil {
		err = shiftReadError(sessionId, err)
		return
	}

	if !onShift(view.Passengers, passengerId) {
		err = errors.New(constants.Not_Shift_Passenger)
		logger.LogError(sessionId, err)
		return
	}

	resp = shiftDetailResp(view, passengerId, database.BusinessNow())

	logger.LogInfo("Response returned from GetPassengerShift", sessionId)

	return
}

// GetAnnouncements pages through what was announced on a shift, for its owner, its
// driver and the owner of its vehicle.
func GetAnnouncements(ctx *gin.Context, sessionId, userId, shiftId string, page int) (resp AnnouncementsResponse, err error) {
	logger.LogInfo("Request received in GetAnnouncements", sessionId)

	view, err := loadShiftView(ctx, shiftId, page)
	if err != nil {
		err = shiftReadError(sessionId, err)
		return
	}

	if !mayReadShift(view.Details, userId) {
		err = errors.New(constants.Operation_Not_Permitted)
		logger.LogError(sessionId, err)
		return
	}

	resp = announcementsPage(view)

	logger.LogInfo("Response returned from GetAnnouncements", sessionId)

	return
}

// GetPassengerAnnouncements pages through what was announced on a shift the passenger
// is on.
func GetPassengerAnnouncements(ctx *gin.Context, sessionId, passengerId, shiftId string, page int) (resp AnnouncementsResponse, err error) {
	logger.LogInfo("Request received in GetPassengerAnnouncements", sessionId)

	view, err := loadShiftView(ctx, shiftId, page)
	if err != nil {
		err = shiftReadError(sessionId, err)
		return
	}

	if !onShift(view.Passengers, passengerId) {
		err = errors.New(constants.Not_Shift_Passenger)
		logger.LogError(sessionId, err)
		return
	}

	resp = announcementsPage(view)

	logger.LogInfo("Response returned from GetPassengerAnnouncements", sessionId)

	return
}

// CreateAnnouncement keeps what the owner or the driver of a shift tells everybody on
// it and pushes it to them.
func CreateAnnouncement(ctx *gin.Context, sessionId, userId string, request AnnouncementRequest) (resp AnnouncementResponse, err error) {
	logger.LogInfo("Request received in CreateAnnouncement", sessionId)

	result, err := createAnnouncement(ctx, sessionId, userId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "make the announcement"))
		return
	}

	notifyAnnouncement(ctx, sessionId, result)

	resp = AnnouncementResponse{
		AnnouncementId: result.Announcement.ID,
		Recipients:     result.Announcement.Recipients,
	}

	logger.LogInfo("Response returned from CreateAnnouncement", sessionId)

	return
}

func GetServiceShifts(ctx *gin.Context, sessionId, ownerId string, filter shiftListFilter, page int) (resp ShiftsResponse, err error) {
	logger.LogInfo("Request received in GetServiceShifts", sessionId)

	service, err := database.GetActiveServiceByOwner(ctx, ownerId)
	if err != nil {
		err = ownerError(sessionId, err)
		return
	}

	rows, totalRows, err := listShifts(ctx, func(query *gorm.DB) *gorm.DB {
		return query.Where("shifts.service_id = ?", service.ID)
	}, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the shifts error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shifts")
		return
	}

	resp = shiftsPage(rows, totalRows, database.BusinessNow())

	logger.LogInfo("Response returned from GetServiceShifts", sessionId)

	return
}

// GetDriverShifts lists the shifts a driver drives and the shifts their vehicles are
// on, in any service. A member who joined with vehicles only sees their vehicles' shifts.
func GetDriverShifts(ctx *gin.Context, sessionId, driverId string, filter shiftListFilter, page int) (resp ShiftsResponse, err error) {
	logger.LogInfo("Request received in GetDriverShifts", sessionId)

	rows, totalRows, err := listShifts(ctx, func(query *gorm.DB) *gorm.DB {
		return query.Where("(shifts.driver_id = ? OR vehicles.driver_id = ?)", driverId, driverId)
	}, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the shifts error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shifts")
		return
	}

	resp = shiftsPage(rows, totalRows, database.BusinessNow())

	logger.LogInfo("Response returned from GetDriverShifts", sessionId)

	return
}

func GetPassengerShifts(ctx *gin.Context, sessionId, passengerId string, filter shiftListFilter, page int) (resp ShiftsResponse, err error) {
	logger.LogInfo("Request received in GetPassengerShifts", sessionId)

	rows, totalRows, err := listShifts(ctx, func(query *gorm.DB) *gorm.DB {
		return query.Where(`EXISTS (
			SELECT 1 FROM shift_passengers
			WHERE shift_passengers.shift_id = shifts.id
			  AND shift_passengers.passenger_id = ?
			  AND shift_passengers.status = ?
		)`, passengerId, constants.Shift_Passenger_Active)
	}, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the shifts error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shifts")
		return
	}

	resp = shiftsPage(rows, totalRows, database.BusinessNow())

	logger.LogInfo("Response returned from GetPassengerShifts", sessionId)

	return
}

// GetShiftHistory lists every shift the owner's service ever ran, deleted ones included.
func GetShiftHistory(ctx *gin.Context, sessionId, ownerId, serviceId string, page int) (resp ShiftHistoryResponse, err error) {
	logger.LogInfo("Request received in GetShiftHistory", sessionId)

	service, err := database.GetHistoryServiceByOwner(ctx, ownerId, serviceId)
	if err != nil {
		err = ownerError(sessionId, err)
		return
	}

	rows, totalRows, err := getShiftHistory(ctx, service.ID, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the shift history error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shift history")
		return
	}

	resp = shiftHistoryPage(rows, totalRows)

	logger.LogInfo("Response returned from GetShiftHistory", sessionId)

	return
}

// GetPassengerHistory lists who travelled on the owner's shifts, when they joined the
// service, when they were put on and taken off each shift and how often they travelled.
func GetPassengerHistory(ctx *gin.Context, sessionId, ownerId, serviceId, passengerId string, page int) (resp PassengerHistoryResponse, err error) {
	logger.LogInfo("Request received in GetPassengerHistory", sessionId)

	service, err := database.GetHistoryServiceByOwner(ctx, ownerId, serviceId)
	if err != nil {
		err = ownerError(sessionId, err)
		return
	}

	rows, totalRows, err := getPassengerHistory(ctx, service.ID, passengerId, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the passenger history error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the passenger history")
		return
	}

	resp = passengerHistoryPage(rows, totalRows)

	logger.LogInfo("Response returned from GetPassengerHistory", sessionId)

	return
}

// GetServiceTrips lists the trips of the owner's service with their attendance counted,
// a day at a time when the filter names one: which are still to come, which are under
// way, which were completed and which were missed. A service id reads a service the
// owner owns or owned, a disabled one included; without one it is their active service,
// or the last one they ran.
func GetServiceTrips(ctx *gin.Context, sessionId, ownerId, serviceId string, filter tripFilter, page int) (resp TripsResponse, err error) {
	logger.LogInfo("Request received in GetServiceTrips", sessionId)

	service, err := database.GetHistoryServiceByOwner(ctx, ownerId, serviceId)
	if err != nil {
		err = ownerError(sessionId, err)
		return
	}

	rows, totalRows, err := listTrips(ctx, func(query *gorm.DB) *gorm.DB {
		return query.Where("shift_occurrences.service_id = ?", service.ID)
	}, "", filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the trips error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the trips")
		return
	}

	resp = tripsPage(rows, totalRows, false)

	logger.LogInfo("Response returned from GetServiceTrips", sessionId)

	return
}

// MarkAttendance marks the passenger absent, or present again, for one trip and tells
// the driver of that trip and the owner.
func MarkAttendance(ctx *gin.Context, sessionId, passengerId string, request MarkAttendanceRequest) (resp MarkAttendanceResponse, err error) {
	logger.LogInfo("Request received in MarkAttendance", sessionId)

	change, err := markAttendance(ctx, sessionId, passengerId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "attendance"))
		return
	}

	notifyAttendance(ctx, sessionId, change)

	resp = MarkAttendanceResponse{
		ShiftId: request.ShiftId,
		Date:    request.Date,
		Status:  request.Status,
		Changed: change.Changed,
	}

	logger.LogInfo("Response returned from MarkAttendance", sessionId)

	return
}

// RateShiftTrip lets a passenger rate the driver who drove them on one day of a shift.
// The driver is the one frozen on that day's occurrence, so a trip is rated for who
// actually drove it even if the shift has changed hands since.
func RateShiftTrip(ctx *gin.Context, sessionId, passengerId string, request RateShiftTripRequest) (resp RateShiftTripResponse, err error) {
	logger.LogInfo("Request received in RateShiftTrip", sessionId)

	occurrence, err := checkTripRateable(ctx, passengerId, request.ShiftId, request.Date)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "rate the driver"))
		return
	}

	rating := postgress.DriverRating{
		ID:          database.GenerateUUID(),
		DriverID:    occurrence.DriverID,
		PassengerID: passengerId,
		Source:      constants.Rating_Source_Shift,
		TripID:      occurrence.ID,
		ShiftID:     occurrence.ShiftID,
		Rating:      request.Rating,
		Comment:     request.Comment,
	}
	if err = database.SaveDriverRating(ctx, &rating); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "rate the driver"))
		return
	}

	resp = RateShiftTripResponse{ShiftId: request.ShiftId, Date: request.Date, Rating: request.Rating}

	logger.LogInfo("Response returned from RateShiftTrip", sessionId)

	return
}

// StartTrip puts the shift's trip that is due under way, tells everybody travelling on
// it and the owner, and returns the trip as its driver now sees it.
func StartTrip(ctx *gin.Context, sessionId, driverId string, request StartTripRequest) (resp TripDetailResponse, err error) {
	logger.LogInfo("Request received in StartTrip", sessionId)

	change, err := startTrip(ctx, sessionId, driverId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "start the trip"))
		return
	}

	notifyTripStarted(ctx, sessionId, change)

	resp, err = GetTrip(ctx, sessionId, driverId, change.Occurrence.ShiftID, change.Occurrence.OccurrenceDate)

	logger.LogInfo("Response returned from StartTrip", sessionId)

	return
}

// ReachStop marks a stop of the trip under way reached, tells its passengers the
// driver is there and the next stop's that they are next, and completes the trip at
// its last stop.
func ReachStop(ctx *gin.Context, sessionId, driverId string, request ReachStopRequest) (resp TripDetailResponse, err error) {
	logger.LogInfo("Request received in ReachStop", sessionId)

	change, err := reachStop(ctx, sessionId, driverId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "mark the stop"))
		return
	}

	notifyStopReached(ctx, sessionId, change)

	resp, err = GetTrip(ctx, sessionId, driverId, change.Occurrence.ShiftID, change.Occurrence.OccurrenceDate)

	logger.LogInfo("Response returned from ReachStop", sessionId)

	return
}

// GetTrip is one trip as its owner, its driver or the owner of its vehicle sees it.
func GetTrip(ctx *gin.Context, sessionId, userId, shiftId, date string) (resp TripDetailResponse, err error) {
	logger.LogInfo("Request received in GetTrip", sessionId)

	if resp, err = tripView(ctx, userId, shiftId, date, false); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the trip"))
		return
	}

	logger.LogInfo("Response returned from GetTrip", sessionId)

	return
}

// GetPassengerTrip is one trip as one of its passengers sees it.
func GetPassengerTrip(ctx *gin.Context, sessionId, passengerId, shiftId, date string) (resp TripDetailResponse, err error) {
	logger.LogInfo("Request received in GetPassengerTrip", sessionId)

	if resp, err = tripView(ctx, passengerId, shiftId, date, true); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the trip"))
		return
	}

	logger.LogInfo("Response returned from GetPassengerTrip", sessionId)

	return
}

// GetDriverTrips lists the trips the calling driver drives: the ones still to come, the
// one under way and the ones behind them, as the filter asks.
func GetDriverTrips(ctx *gin.Context, sessionId, driverId string, filter tripFilter, page int) (resp TripsResponse, err error) {
	logger.LogInfo("Request received in GetDriverTrips", sessionId)

	rows, totalRows, err := listTrips(ctx, func(query *gorm.DB) *gorm.DB {
		return query.Where("shift_occurrences.driver_id = ?", driverId)
	}, "", filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the trips error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the trips")
		return
	}

	resp = tripsPage(rows, totalRows, false)

	logger.LogInfo("Response returned from GetDriverTrips", sessionId)

	return
}

// GetPassengerTrips lists the trips the passenger is on, with their stop, whether they
// travel and what they rated each driver.
func GetPassengerTrips(ctx *gin.Context, sessionId, passengerId string, filter tripFilter, page int) (resp TripsResponse, err error) {
	logger.LogInfo("Request received in GetPassengerTrips", sessionId)

	rows, totalRows, err := listTrips(ctx, func(query *gorm.DB) *gorm.DB {
		return query
	}, passengerId, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the trips error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the trips")
		return
	}

	resp = tripsPage(rows, totalRows, true)

	logger.LogInfo("Response returned from GetPassengerTrips", sessionId)

	return
}

func AddShiftRequest(ctx *gin.Context, sessionId, passengerId string, request ShiftRequestInput) (requestId, openURL string, err error) {
	logger.LogInfo("Request received in AddShiftRequest", sessionId)

	if requestId, err = createShiftRequest(ctx, sessionId, passengerId, request); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "shift request"))
		return
	}

	openURL = publishShareLink(sessionId, constants.LIKE_TYPE_SHIFT_REQUEST_URL, requestId)

	logger.LogInfo("Response returned from AddShiftRequest", sessionId)
	logger.LogDebug2("Response returned from AddShiftRequest", sessionId, requestId)

	return
}

func GetMyShiftRequests(ctx *gin.Context, sessionId, passengerId string, filter shiftRequestSearch, page int) (resp ShiftRequestsResponse, err error) {
	logger.LogInfo("Request received in GetMyShiftRequests", sessionId)

	rows, locations, totalRows, err := getShiftRequests(ctx, func(query *gorm.DB) *gorm.DB {
		return query.Where("shift_requests.passenger_id = ?", passengerId)
	}, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the shift requests error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shift requests")
		return
	}

	resp = shiftRequestsPage(rows, locations, totalRows)

	logger.LogInfo("Response returned from GetMyShiftRequests", sessionId)

	return
}

func DeleteShiftRequest(ctx *gin.Context, sessionId, passengerId, requestId string) (err error) {
	logger.LogInfo("Request received in DeleteShiftRequest", sessionId)

	if err = deleteShiftRequest(ctx, sessionId, passengerId, requestId); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "shift request"))
		return
	}

	retractShareLink(sessionId, constants.LIKE_TYPE_SHIFT_REQUEST_URL, requestId)

	logger.LogInfo("Response returned from DeleteShiftRequest", sessionId)

	return
}

// SearchShiftRequests lets an owner find passengers' requirements. A request addressed
// to another service is never shown to them.
func SearchShiftRequests(ctx *gin.Context, sessionId, ownerId string, filter shiftRequestSearch, page int) (resp ShiftRequestsResponse, err error) {
	logger.LogInfo("Request received in SearchShiftRequests", sessionId)

	service, err := database.GetActiveServiceByOwner(ctx, ownerId)
	if err != nil {
		err = ownerError(sessionId, err)
		return
	}

	rows, locations, totalRows, err := getShiftRequests(ctx, func(query *gorm.DB) *gorm.DB {
		return query.Where("(COALESCE(shift_requests.service_id, '') = '' OR shift_requests.service_id = ?)", service.ID)
	}, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to search the shift requests error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "search the shift requests")
		return
	}

	resp = shiftRequestsPage(rows, locations, totalRows)

	logger.LogInfo("Response returned from SearchShiftRequests", sessionId)

	return
}

// OpenShift resolves a shift's or a shift request's share link to its id, and refuses
// once the shift has ended or been deleted, or the request has been taken back. Nothing
// but the id leaves here, what it shows is read, with the reader's own standing, by the
// calls the app makes once it opens.
func OpenShift(ctx *gin.Context, sessionId, code string, isShift bool) (id string, err error) {
	logger.LogInfo("Request received in OpenShift", sessionId)

	what := "shift request"
	if isShift {
		what = "shift"
	}

	if id, err = resolveShareLink(ctx, sessionId, code, isShift); err != nil {
		logger.LogError(sessionId, "failed to open the shift link error: "+err.Error())
		return "", fmt.Errorf(constants.Failed_To_Do_Job, "open the "+what)
	}

	if id == "" {
		return "", fmt.Errorf(constants.Not_Found, what)
	}

	logger.LogInfo("Response returned from OpenShift", sessionId)

	return
}
