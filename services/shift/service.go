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
// A returnShift builds the way back as a linked shift of its own in the same go.
func CreateShift(ctx *gin.Context, sessionId, ownerId string, request CreateShiftRequest) (resp CreateShiftResponse, err error) {
	logger.LogInfo("Request received in CreateShift", sessionId)

	result, returned, err := createShift(ctx, sessionId, ownerId, request)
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

	if returned.Shift.ID != "" {
		notifyShiftCreated(ctx, sessionId, ownerId, returned)
		resp.ReturnShiftId = returned.Shift.ID
		resp.ReturnOpenURL = publishShareLink(sessionId, constants.LIKE_TYPE_SHIFT_URL, returned.Shift.ID)
	}

	logger.LogInfo("Response returned from CreateShift", sessionId)
	logger.LogDebug2("Response returned from CreateShift", sessionId, resp)

	return
}

// CreateShiftFromPoll builds a shift from a chat poll. The stops and times are the
// poll's options, plus any the owner adds, and everybody who voted rides from the stop
// they picked. It goes through the same checks as any new shift, and the group the
// poll was in hears the shift's trips from then on.
func CreateShiftFromPoll(ctx *gin.Context, sessionId, ownerId string, request CreateShiftFromPollRequest) (resp CreateShiftResponse, err error) {
	logger.LogInfo("Request received in CreateShiftFromPoll", sessionId)

	result, returned, posted, err := createShiftFromPoll(ctx, ownerId, request)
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

	if returned.Shift.ID != "" {
		notifyShiftCreated(ctx, sessionId, ownerId, returned)
		resp.ReturnShiftId = returned.Shift.ID
		resp.ReturnOpenURL = publishShareLink(sessionId, constants.LIKE_TYPE_SHIFT_URL, returned.Shift.ID)
	}

	// the voters were just told of their shift, the group is not pushed a second time
	utils.DeliverChatMessage(sessionId, posted.Group, posted.Message, "", "", nil)

	logger.LogInfo("Response returned from CreateShiftFromPoll", sessionId)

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

// ExtendShift gives a term shift a later end date and tells everybody on it.
func ExtendShift(ctx *gin.Context, sessionId, ownerId string, request ExtendShiftRequest) (resp ShiftDetailResponse, err error) {
	logger.LogInfo("Request received in ExtendShift", sessionId)

	before, after, err := updateShift(ctx, sessionId, ownerId, UpdateShiftRequest{
		ShiftId:    request.ShiftId,
		EndDate:    &request.EndDate,
		extendOnly: true,
	})
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "shift"))
		return
	}

	notifyShiftExtended(ctx, sessionId, ownerId, before, after)

	resp, err = GetShift(ctx, sessionId, ownerId, after.Shift.ID)

	logger.LogInfo("Response returned from ExtendShift", sessionId)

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

	riding := onShift(view.Passengers, passengerId)

	// a member of the service may look at a shift they are not on: its route, its
	// seats and who drives it, not who rides it nor what is announced to the riders
	if !riding {
		member, memberErr := passengerMember(ctx, view.Details.ServiceID, passengerId)
		if memberErr != nil {
			logger.LogError(sessionId, "failed to check the membership error: "+memberErr.Error())
			err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shift")
			return
		}

		if !member {
			err = errors.New(constants.Not_Shift_Passenger)
			logger.LogError(sessionId, err)
			return
		}

		view.Passengers = nil
		view.Announcements = nil
		view.TotalAnnouncements = 0
	}

	resp = shiftDetailResp(view, passengerId, database.BusinessNow())

	_, pending, err := passengerStanding(ctx, passengerId, []string{shiftId})
	if err != nil {
		logger.LogError(sessionId, "failed to read where the passenger stands error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shift")
		return
	}

	markStanding(&resp.Shift, riding, pending[shiftId])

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

	if err = markShiftsForPassenger(ctx, passengerId, &resp); err != nil {
		logger.LogError(sessionId, "failed to read where the passenger stands error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shifts")
		return
	}

	logger.LogInfo("Response returned from GetPassengerShifts", sessionId)

	return
}

// GetServiceShiftsForPassenger lists the shifts of the services the passenger belongs
// to, theirs and the ones they are not on, with how they stand with each and whether
// they can ask for a seat. One service when serviceId is given.
func GetServiceShiftsForPassenger(ctx *gin.Context, sessionId, passengerId, serviceId string, filter shiftListFilter, page int) (resp ShiftsResponse, err error) {
	logger.LogInfo("Request received in GetServiceShiftsForPassenger", sessionId)

	if !utils.IsStringEmpty(serviceId) {
		var member bool
		if member, err = passengerMember(ctx, serviceId, passengerId); err != nil {
			logger.LogError(sessionId, "failed to check the membership error: "+err.Error())
			err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shifts")
			return
		}

		if !member {
			err = errors.New(constants.Not_Service_Member)
			logger.LogError(sessionId, err)
			return
		}
	}

	rows, totalRows, err := listShifts(ctx, func(query *gorm.DB) *gorm.DB {
		query = query.Where(`shifts.service_id IN (
			SELECT service_id FROM pick_drop_passengers WHERE passenger_id = ? AND status = ?
		)`, passengerId, constants.Membership_Status_Approved)

		if !utils.IsStringEmpty(serviceId) {
			query = query.Where("shifts.service_id = ?", serviceId)
		}

		return query
	}, filter, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the shifts error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shifts")
		return
	}

	resp = shiftsPage(rows, totalRows, database.BusinessNow())

	if err = markShiftsForPassenger(ctx, passengerId, &resp); err != nil {
		logger.LogError(sessionId, "failed to read where the passenger stands error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shifts")
		return
	}

	logger.LogInfo("Response returned from GetServiceShiftsForPassenger", sessionId)

	return
}

func markShiftsForPassenger(ctx *gin.Context, passengerId string, resp *ShiftsResponse) error {
	ids := make([]string, 0, len(resp.Shifts))
	for _, summary := range resp.Shifts {
		ids = append(ids, summary.ID)
	}

	riding, pending, err := passengerStanding(ctx, passengerId, ids)
	if err != nil {
		return err
	}

	for index := range resp.Shifts {
		markStanding(&resp.Shifts[index], riding[resp.Shifts[index].ID], pending[resp.Shifts[index].ID])
	}

	return nil
}

func passengerMember(ctx *gin.Context, serviceId, passengerId string) (bool, error) {
	reqCtx, cancel := withTimeout(ctx)
	defer cancel()

	return isServiceMember(database.DatabaseConn.Postgres.WithContext(reqCtx), serviceId, passengerId)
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

// DriverMarkAttendance lets the driver of a trip mark passengers absent, or travelling
// again, tells each of them and the owner, and returns the trip as the driver now sees
// it, with everybody absent listed.
func DriverMarkAttendance(ctx *gin.Context, sessionId, driverId string, request DriverAttendanceRequest) (resp TripDetailResponse, err error) {
	logger.LogInfo("Request received in DriverMarkAttendance", sessionId)

	change, err := driverMarkAttendance(ctx, sessionId, driverId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "attendance"))
		return
	}

	notifyDriverAttendance(ctx, sessionId, change)

	resp, err = GetTrip(ctx, sessionId, driverId, change.Occurrence.ShiftID, change.Occurrence.OccurrenceDate)

	logger.LogInfo("Response returned from DriverMarkAttendance", sessionId)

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
	tellChatTripStarted(sessionId, change)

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
	tellChatStopReached(sessionId, change)
	if change.Completed {
		endTripLocation(ctx, sessionId, change.Occurrence)
	}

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

// RequestShiftSeat is a passenger asking for a seat on a term shift of their service.
func RequestShiftSeat(ctx *gin.Context, sessionId, passengerId string, request ShiftJoinInput) (resp ShiftJoinResponse, err error) {
	logger.LogInfo("Request received in RequestShiftSeat", sessionId)

	result, err := createShiftJoin(ctx, sessionId, passengerId, request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "shift join request"))
		return
	}

	notifyJoinRequested(ctx, sessionId, result)

	resp = ShiftJoinResponse{RequestId: result.Request.ID}

	logger.LogInfo("Response returned from RequestShiftSeat", sessionId)

	return
}

func WithdrawShiftSeatRequest(ctx *gin.Context, sessionId, passengerId, requestId string) (err error) {
	logger.LogInfo("Request received in WithdrawShiftSeatRequest", sessionId)

	if err = withdrawShiftJoin(ctx, sessionId, passengerId, requestId); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "shift join request"))
		return
	}

	logger.LogInfo("Response returned from WithdrawShiftSeatRequest", sessionId)

	return
}

func GetMyShiftJoins(ctx *gin.Context, sessionId, passengerId, status string, page int) (resp ShiftJoinsResponse, err error) {
	logger.LogInfo("Request received in GetMyShiftJoins", sessionId)

	rows, totalRows, err := getShiftJoins(ctx, func(query *gorm.DB) *gorm.DB {
		return query.Where("shift_join_requests.passenger_id = ?", passengerId)
	}, status, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the join requests error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the join requests")
		return
	}

	resp = shiftJoinsPage(rows, totalRows, false)

	logger.LogInfo("Response returned from GetMyShiftJoins", sessionId)

	return
}

// GetShiftJoins lists the requests for seats on the owner's shifts, one shift when
// shiftId is given.
func GetShiftJoins(ctx *gin.Context, sessionId, ownerId, shiftId, status string, page int) (resp ShiftJoinsResponse, err error) {
	logger.LogInfo("Request received in GetShiftJoins", sessionId)

	rows, totalRows, err := getShiftJoins(ctx, func(query *gorm.DB) *gorm.DB {
		query = query.Where("pick_drop_services.owner_driver_id = ?", ownerId).
			Where("pick_drop_services.status = ?", constants.Status_Active)

		if !utils.IsStringEmpty(shiftId) {
			query = query.Where("shift_join_requests.shift_id = ?", shiftId)
		}

		return query
	}, status, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the join requests error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the join requests")
		return
	}

	resp = shiftJoinsPage(rows, totalRows, true)

	logger.LogInfo("Response returned from GetShiftJoins", sessionId)

	return
}

// DecideShiftJoins approves or rejects requests one by one, each in a transaction of
// its own, so one that cannot be given a seat does not hold up the others.
func DecideShiftJoins(ctx *gin.Context, sessionId, ownerId string, request DecideShiftJoinsRequest) (resp DecideShiftJoinsResponse, err error) {
	logger.LogInfo("Request received in DecideShiftJoins", sessionId)

	resp = DecideShiftJoinsResponse{Applied: []ShiftJoinResult{}, Skipped: []ShiftJoinResult{}}

	for _, decision := range request.Decisions {
		result := ShiftJoinResult{RequestId: decision.RequestId, Approved: decision.Approve}

		decided, e := decideShiftJoin(ctx, sessionId, ownerId, decision)
		if e != nil {
			result.Reason = utils.ClientError(sessionId, e, constants.General_Error).Error()
			resp.Skipped = append(resp.Skipped, result)
			continue
		}

		notifyJoinDecided(ctx, sessionId, ownerId, decided)

		result.Applied = true
		resp.Applied = append(resp.Applied, result)
	}

	logger.LogInfo("Response returned from DecideShiftJoins", sessionId)

	return
}

// ShareTripLocation takes a point from the phone of the driver whose trip is under way.
func ShareTripLocation(ctx *gin.Context, sessionId, driverId string, request TripLocationRequest) (resp TripLocationResponse, err error) {
	if resp, err = shareTripLocation(ctx, sessionId, driverId, request); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "share the location"))
	}

	return
}

// GetTripLocation is where a trip's driver is, for its owner, the owner of its vehicle,
// its driver or, asking as a passenger, one of its passengers.
func GetTripLocation(ctx *gin.Context, sessionId, userId, shiftId, date string, asPassenger bool) (resp TripLocationResponse, err error) {
	if resp, err = tripLocationView(ctx, sessionId, userId, shiftId, date, asPassenger); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "read the location"))
	}

	return
}
