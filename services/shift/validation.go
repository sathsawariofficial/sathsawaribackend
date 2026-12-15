package shift

import (
	"errors"
	"fmt"
	"math"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/utils"
	"strings"
	"time"
)

func ValidateId(id, key string) error {
	if !utils.PKValidation(id) {
		return fmt.Errorf(constants.Invalid_Data, key)
	}

	return nil
}

func validateDate(value *string, key string) error {
	*value = strings.TrimSpace(*value)

	if utils.IsStringEmpty(*value) {
		return fmt.Errorf(constants.Missing_Data, key)
	}

	_, err := utils.ParseBusinessDate(*value, strings.ToLower(key))
	return err
}

// validateEndDate allows no end date at all, a shift may run until it is changed.
func validateEndDate(value *string, startDate string) error {
	*value = strings.TrimSpace(*value)

	if utils.IsStringEmpty(*value) {
		return nil
	}

	if _, err := utils.ParseBusinessDate(*value, "end date"); err != nil {
		return err
	}

	if *value < database.BusinessToday() {
		return errors.New(constants.End_Date_In_The_Past)
	}

	if startDate != "" && *value < startDate {
		return fmt.Errorf(constants.Invalid_Data, "end date, it cannot be before the start date")
	}

	return nil
}

// validateTermEnd holds a term shift to an end date that is no further off than a
// year, so a typo cannot park a shift for decades.
func validateTermEnd(endDate string) error {
	if utils.IsStringEmpty(endDate) {
		return errors.New(constants.Term_Shift_Needs_End_Date)
	}

	if endDate > database.AddDays(database.BusinessToday(), constants.Term_Shift_Max_Days) {
		return fmt.Errorf(constants.Term_Shift_Too_Long, constants.Term_Shift_Max_Days)
	}

	return nil
}

// ValidateExtendShift checks the shape of an extension, the service judges it against
// the end date the shift has now.
func ValidateExtendShift(request *ExtendShiftRequest) error {
	if err := ValidateId(request.ShiftId, "shift id"); err != nil {
		return err
	}

	if utils.IsStringEmpty(request.EndDate) {
		return fmt.Errorf(constants.Missing_Data, "End date")
	}

	if err := validateEndDate(&request.EndDate, ""); err != nil {
		return err
	}

	return validateTermEnd(request.EndDate)
}

func ValidateShiftJoin(request *ShiftJoinInput) error {
	if err := ValidateId(request.ShiftId, "shift id"); err != nil {
		return err
	}

	if request.LocationSequence < 1 || request.LocationSequence > constants.Shift_Locations_Max_Len {
		return fmt.Errorf(constants.Invalid_Data, "location sequence, the number of the stop you board at")
	}

	request.Note = strings.TrimSpace(request.Note)
	if len(request.Note) > constants.General_Max_Len {
		return fmt.Errorf("length of the note should not be more than %v characters", constants.General_Max_Len)
	}

	return utils.RefuseMarkup("note", request.Note)
}

func ValidateDecideShiftJoins(request *DecideShiftJoinsRequest) error {
	if len(request.Decisions) == 0 {
		return fmt.Errorf(constants.Missing_Data, "Decisions")
	}

	if len(request.Decisions) > constants.Number_Of_Seats_Max_Value {
		return fmt.Errorf("no more than %v requests can be decided in one call", constants.Number_Of_Seats_Max_Value)
	}

	seen := map[string]bool{}
	for index := range request.Decisions {
		decision := &request.Decisions[index]

		if err := ValidateId(decision.RequestId, "request id"); err != nil {
			return err
		}

		if seen[decision.RequestId] {
			return fmt.Errorf(constants.Invalid_Data, "decisions, a request is listed twice")
		}
		seen[decision.RequestId] = true

		decision.Reason = strings.TrimSpace(decision.Reason)
		if len(decision.Reason) > constants.General_Max_Len {
			return fmt.Errorf("length of the reason should not be more than %v characters", constants.General_Max_Len)
		}

		if err := utils.RefuseMarkup("reason", decision.Reason); err != nil {
			return err
		}
	}

	return nil
}

// ParseTermFilter reads the term query: true, false or nothing.
func ParseTermFilter(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return "", nil
	case "true":
		return "true", nil
	case "false":
		return "false", nil
	}

	return "", fmt.Errorf(constants.Invalid_Data, "term, use true or false")
}

// validatePassengerInputs checks passengers placed on stops. stops is the length of
// the route when it is known, otherwise only the lower bound can be checked here.
func validatePassengerInputs(passengers []ShiftPassengerInput, stops int, seen map[string]bool) error {
	for _, passenger := range passengers {
		if err := ValidateId(passenger.PassengerId, "passenger id"); err != nil {
			return err
		}

		if seen[passenger.PassengerId] {
			return fmt.Errorf(constants.Invalid_Data, "passengers, a passenger is listed twice")
		}
		seen[passenger.PassengerId] = true

		if passenger.LocationSequence < 1 || (stops > 0 && passenger.LocationSequence > stops) {
			return fmt.Errorf(constants.Invalid_Data, fmt.Sprintf("location sequence of passenger %s", passenger.PassengerId))
		}
	}

	return nil
}

func ValidateCreateShift(request *CreateShiftRequest) (err error) {
	if err = ValidateId(request.DriverId, "driver id"); err != nil {
		return
	}

	if err = ValidateId(request.VehicleId, "vehicle id"); err != nil {
		return
	}

	if err = utils.ValidateDaysOfWeek(request.DaysOfWeek); err != nil {
		return
	}

	if err = validateDate(&request.StartDate, "Start date"); err != nil {
		return
	}

	if request.StartDate < database.BusinessToday() {
		return errors.New(constants.Shift_In_The_Past)
	}

	if err = refuseFarStart(request.StartDate); err != nil {
		return
	}

	if err = validateEndDate(&request.EndDate, request.StartDate); err != nil {
		return
	}

	if request.Term {
		if err = validateTermEnd(request.EndDate); err != nil {
			return
		}
	}

	if request.Locations, err = utils.ValidateRouteLocations(request.Locations, constants.Shift_Locations_Min_Len, constants.Shift_Locations_Max_Len, true); err != nil {
		return
	}

	if err = utils.RefuseStationaryRoute(request.Locations); err != nil {
		return
	}

	if len(request.Passengers) > constants.Number_Of_Seats_Max_Value {
		return fmt.Errorf("no more than %v passengers can be sent in one call", constants.Number_Of_Seats_Max_Value)
	}

	if err = validatePassengerInputs(request.Passengers, len(request.Locations), map[string]bool{}); err != nil {
		return
	}

	return validateReturnShift(request)
}

// validateReturnShift checks the way back of a new shift. It is a route like any other,
// and as everybody on the outbound shift rides back at the stop mirroring theirs, it
// needs the same number of stops when there is anybody to place.
func validateReturnShift(request *CreateShiftRequest) (err error) {
	if request.ReturnShift == nil {
		return nil
	}

	if request.ReturnShift.Locations, err = utils.ValidateRouteLocations(request.ReturnShift.Locations, constants.Shift_Locations_Min_Len, constants.Shift_Locations_Max_Len, true); err != nil {
		return
	}

	if err = utils.RefuseStationaryRoute(request.ReturnShift.Locations); err != nil {
		return
	}

	if len(request.Passengers) > 0 && len(request.ReturnShift.Locations) != len(request.Locations) {
		return fmt.Errorf(constants.Invalid_Data, "return route, it needs the same number of stops as the route of the shift while it carries passengers")
	}

	return nil
}

// ValidateUpdateShift checks the shape of an edit. Whether a new start date is in
// the past is judged by the service, which knows whether it changed at all.
func ValidateUpdateShift(request *UpdateShiftRequest) (err error) {
	if err = ValidateId(request.ShiftId, "shift id"); err != nil {
		return
	}

	if request.DriverId == nil && request.VehicleId == nil && request.DaysOfWeek == nil &&
		request.StartDate == nil && request.EndDate == nil && request.Locations == nil {
		return fmt.Errorf(constants.Missing_Data, "At least one change")
	}

	if request.DriverId != nil {
		if err = ValidateId(*request.DriverId, "driver id"); err != nil {
			return
		}
	}

	if request.VehicleId != nil {
		if err = ValidateId(*request.VehicleId, "vehicle id"); err != nil {
			return
		}
	}

	if request.DaysOfWeek != nil {
		if err = utils.ValidateDaysOfWeek(request.DaysOfWeek); err != nil {
			return
		}
	}

	startDate := ""
	if request.StartDate != nil {
		if err = validateDate(request.StartDate, "Start date"); err != nil {
			return
		}
		if err = refuseFarStart(*request.StartDate); err != nil {
			return
		}
		startDate = *request.StartDate
	}

	if request.EndDate != nil {
		if err = validateEndDate(request.EndDate, startDate); err != nil {
			return
		}
	}

	if request.Locations != nil {
		if request.Locations, err = utils.ValidateRouteLocations(request.Locations, constants.Shift_Locations_Min_Len, constants.Shift_Locations_Max_Len, true); err != nil {
			return
		}

		if err = utils.RefuseStationaryRoute(request.Locations); err != nil {
			return
		}
	}

	return nil
}

func ValidateUpdateShiftPassengers(request *UpdateShiftPassengersRequest) error {
	if err := ValidateId(request.ShiftId, "shift id"); err != nil {
		return err
	}

	total := len(request.Add) + len(request.Move) + len(request.Remove)
	if total == 0 {
		return fmt.Errorf(constants.Missing_Data, "Passengers to add, move or remove")
	}

	if total > constants.Number_Of_Seats_Max_Value {
		return fmt.Errorf("no more than %v passengers can be changed in one call", constants.Number_Of_Seats_Max_Value)
	}

	seen := map[string]bool{}

	if err := validatePassengerInputs(request.Add, 0, seen); err != nil {
		return err
	}

	if err := validatePassengerInputs(request.Move, 0, seen); err != nil {
		return err
	}

	for _, passengerId := range request.Remove {
		if err := ValidateId(passengerId, "passenger id"); err != nil {
			return err
		}

		if seen[passengerId] {
			return fmt.Errorf(constants.Invalid_Data, "passengers, a passenger is listed twice")
		}
		seen[passengerId] = true
	}

	return nil
}

func ValidateMarkAttendance(request *MarkAttendanceRequest) error {
	if err := ValidateId(request.ShiftId, "shift id"); err != nil {
		return err
	}

	if err := validateDate(&request.Date, "Date"); err != nil {
		return err
	}

	if request.Status != constants.Attendance_Absent && request.Status != constants.Attendance_Present {
		return fmt.Errorf(constants.Invalid_Data, "status, use absent or present")
	}

	return nil
}

// ValidateDriverAttendance checks the trip, the status and the passengers, each named
// once, no more than a vehicle could carry.
func ValidateDriverAttendance(request *DriverAttendanceRequest) error {
	if err := ValidateId(request.ShiftId, "shift id"); err != nil {
		return err
	}

	if err := validateDate(&request.Date, "Date"); err != nil {
		return err
	}

	if request.Status != constants.Attendance_Absent && request.Status != constants.Attendance_Present {
		return fmt.Errorf(constants.Invalid_Data, "status, use absent or present")
	}

	if len(request.PassengerIds) == 0 {
		return fmt.Errorf(constants.Invalid_Data, "passengerIds, name at least one passenger")
	}

	if len(request.PassengerIds) > constants.Max_Bulk_Attendance {
		return fmt.Errorf(constants.Invalid_Data, fmt.Sprintf("passengerIds, at most %d at a time", constants.Max_Bulk_Attendance))
	}

	seen := map[string]bool{}
	for _, passengerId := range request.PassengerIds {
		if err := ValidateId(passengerId, "passenger id"); err != nil {
			return err
		}

		if seen[passengerId] {
			return fmt.Errorf(constants.Invalid_Data, "passengerIds, a passenger is listed twice")
		}
		seen[passengerId] = true
	}

	return nil
}

func ValidateRateShiftTrip(request *RateShiftTripRequest) error {
	if err := ValidateId(request.ShiftId, "shift id"); err != nil {
		return err
	}

	if err := validateDate(&request.Date, "Date"); err != nil {
		return err
	}

	return utils.ValidateDriverRating(request.Rating, &request.Comment)
}

// ValidateTripQuery checks the shift and the day one trip is read by, a day no further
// ahead than attendance can be marked for.
func ValidateTripQuery(shiftId string, date *string) error {
	if err := ValidateId(shiftId, "shift id"); err != nil {
		return err
	}

	if err := validateDate(date, "Date"); err != nil {
		return err
	}

	if *date > database.AddDays(database.BusinessToday(), constants.Attendance_Horizon_Days) {
		return fmt.Errorf(constants.Trip_Date_Too_Far, constants.Attendance_Horizon_Days)
	}

	return nil
}

func ValidateStartTrip(request *StartTripRequest) error {
	return ValidateId(request.ShiftId, "shift id")
}

func ValidateReachStop(request *ReachStopRequest) error {
	if err := ValidateId(request.ShiftId, "shift id"); err != nil {
		return err
	}

	if request.Sequence < 1 || request.Sequence > constants.Shift_Locations_Max_Len {
		return fmt.Errorf(constants.Invalid_Data, "sequence, use the number of a stop on the route")
	}

	return nil
}

func ValidateAnnouncement(request *AnnouncementRequest) error {
	if err := ValidateId(request.ShiftId, "shift id"); err != nil {
		return err
	}

	request.Message = strings.TrimSpace(request.Message)

	if utils.IsStringEmpty(request.Message) {
		return fmt.Errorf(constants.Missing_Data, "Message")
	}

	if len(request.Message) > constants.Message_Max_Len {
		return fmt.Errorf("length of the message should not be more than %v characters", constants.Message_Max_Len)
	}

	return utils.RefuseMarkup("Message", request.Message)
}

// ParseTripFilter reads the optional narrowing of a trip list: a status, every one of
// them when none is asked for, a day, as far ahead as attendance can be marked, and a
// shift.
func ParseTripFilter(status, date, shiftId string) (filter tripFilter, err error) {
	switch status {
	case "", constants.Shift_Status_All:
		filter.Status = constants.Shift_Status_All
	case constants.Occurrence_Status_Scheduled, constants.Occurrence_Status_In_Transit,
		constants.Occurrence_Status_Completed, constants.Occurrence_Status_Missed:
		filter.Status = status
	default:
		return filter, fmt.Errorf(constants.Invalid_Data, "status, use scheduled, in_transit, completed, missed or all")
	}

	if !utils.IsStringEmpty(strings.TrimSpace(date)) {
		if err = validateDate(&date, "Date"); err != nil {
			return
		}

		if date > database.AddDays(database.BusinessToday(), constants.Attendance_Horizon_Days) {
			return filter, fmt.Errorf(constants.Trip_Date_Too_Far, constants.Attendance_Horizon_Days)
		}

		filter.Date = date
	}

	if shiftId = strings.TrimSpace(shiftId); !utils.IsStringEmpty(shiftId) {
		if err = ValidateId(shiftId, "shift id"); err != nil {
			return
		}

		filter.ShiftId = shiftId
	}

	return filter, nil
}

func ValidateShiftRequest(request *ShiftRequestInput) (err error) {
	request.ServiceId = strings.TrimSpace(request.ServiceId)
	request.Note = strings.TrimSpace(request.Note)

	if !utils.IsStringEmpty(request.ServiceId) {
		if err = ValidateId(request.ServiceId, "service id"); err != nil {
			return
		}
	}

	if err = utils.ValidateDaysOfWeek(request.DaysOfWeek); err != nil {
		return
	}

	if err = utils.IsValidMobileNumber(request.ContactNumber); err != nil {
		return
	}

	if len(request.Note) > constants.Description_Max_Len {
		return fmt.Errorf("length of the note should not be more than %v characters", constants.Description_Max_Len)
	}

	if err = utils.RefuseMarkup("Note", request.Note); err != nil {
		return
	}

	if request.Locations, err = utils.ValidateRouteLocations(request.Locations, constants.Shift_Request_Locations_Min_Len, constants.Shift_Request_Locations_Max_Len, true); err != nil {
		return
	}

	return utils.RefuseStationaryRoute(request.Locations)
}

// ParseShiftListFilter reads the optional narrowing of a shift list, the active
// shifts are listed when no status is asked for.
func ParseShiftListFilter(status, dayOfWeek, search, startTime, endTime string) (filter shiftListFilter, err error) {
	if !utils.IsStringEmpty(startTime) {
		if filter.StartTime, err = utils.NormalizeClock(startTime); err != nil {
			return filter, fmt.Errorf(constants.Invalid_Data, "start time, use HH:MM")
		}
	}

	if !utils.IsStringEmpty(endTime) {
		if filter.EndTime, err = utils.NormalizeClock(endTime); err != nil {
			return filter, fmt.Errorf(constants.Invalid_Data, "end time, use HH:MM")
		}
	}

	switch status {
	case "":
		filter.Status = constants.Shift_Status_Active
	case constants.Shift_Status_Active, constants.Shift_Status_Completed, constants.Shift_Status_All:
		filter.Status = status
	default:
		return filter, fmt.Errorf(constants.Invalid_Data, "status, use active, completed or all")
	}

	if !utils.IsStringEmpty(dayOfWeek) {
		filter.DayOfWeek = utils.ToInt(dayOfWeek)
		if filter.DayOfWeek < constants.Day_Of_Week_Min_Value || filter.DayOfWeek > constants.Day_Of_Week_Max_Value {
			return filter, fmt.Errorf(constants.Invalid_Data, "day of week, use 1 for Monday to 7 for Sunday")
		}
	}

	filter.Search = strings.TrimSpace(search)
	if len(filter.Search) > constants.General_Max_Len {
		return filter, fmt.Errorf("length of the search should not be more than %v characters", constants.General_Max_Len)
	}

	return filter, nil
}

func ParseShiftRequestSearch(search, dayOfWeek, startTime, endTime string) (filter shiftRequestSearch, err error) {
	filter.Search = strings.TrimSpace(search)
	if len(filter.Search) > constants.General_Max_Len {
		return filter, fmt.Errorf("length of the search should not be more than %v characters", constants.General_Max_Len)
	}

	if !utils.IsStringEmpty(dayOfWeek) {
		filter.DayOfWeek = utils.ToInt(dayOfWeek)
		if filter.DayOfWeek < constants.Day_Of_Week_Min_Value || filter.DayOfWeek > constants.Day_Of_Week_Max_Value {
			return filter, fmt.Errorf(constants.Invalid_Data, "day of week, use 1 for Monday to 7 for Sunday")
		}
	}

	if !utils.IsStringEmpty(startTime) {
		if filter.StartTime, err = utils.NormalizeClock(startTime); err != nil {
			return filter, fmt.Errorf(constants.Invalid_Data, "start time, use HH:MM")
		}
	}

	if !utils.IsStringEmpty(endTime) {
		if filter.EndTime, err = utils.NormalizeClock(endTime); err != nil {
			return filter, fmt.Errorf(constants.Invalid_Data, "end time, use HH:MM")
		}
	}

	return filter, nil
}

// refuseFarStart keeps a shift from being set up further ahead than an owner can
// sensibly plan, the same season attendance can be marked for.
func refuseFarStart(startDate string) error {
	if startDate > database.AddDays(database.BusinessToday(), constants.Shift_Max_Start_Days) {
		return fmt.Errorf(constants.Shift_Start_Too_Far, constants.Shift_Max_Start_Days)
	}

	return nil
}

// ParseJoinStatus reads the status of a join request list, falling back to the given
// default when none is asked for.
func ParseJoinStatus(value, fallback string) (string, error) {
	switch value {
	case "":
		return fallback, nil
	case constants.Join_Request_Pending, constants.Join_Request_Approved, constants.Join_Request_Rejected,
		constants.Join_Request_Withdrawn, constants.Join_Request_Cancelled, constants.Shift_Status_All:
		return value, nil
	}

	return "", fmt.Errorf(constants.Invalid_Data, "status, use pending, approved, rejected, withdrawn, cancelled or all")
}

// ValidateShiftFromPoll checks what names things. The shift itself is checked like any
// other once the poll has given it its route and its passengers.
func ValidateShiftFromPoll(request *CreateShiftFromPollRequest) (err error) {
	if err = ValidateId(request.PollId, "poll id"); err != nil {
		return
	}

	if !utils.IsStringEmpty(request.DriverId) {
		if err = ValidateId(request.DriverId, "driver id"); err != nil {
			return
		}
	}

	if len(request.ExtraStops) > constants.Shift_Locations_Max_Len {
		return fmt.Errorf("no more than %d locations can be sent", constants.Shift_Locations_Max_Len)
	}

	if len(request.ExcludePassengerIds) > constants.Chat_Members_Per_Call {
		return fmt.Errorf(constants.Invalid_Data, "excluded passengers")
	}

	// the stops added by the owner are ordered among the poll's by their time
	for index := range request.ExtraStops {
		if request.ExtraStops[index].Time, err = utils.NormalizeClock(request.ExtraStops[index].Time); err != nil {
			return fmt.Errorf(constants.Invalid_Data, fmt.Sprintf("time of extra stop %d, use HH:MM", index+1))
		}
	}

	return nil
}

// ValidateTripLocation also fills in the time of a point that carries none, and pulls
// one from a phone whose clock runs ahead back to now.
func ValidateTripLocation(request *TripLocationRequest) error {
	if request.Latitude == nil || request.Longitude == nil {
		return fmt.Errorf(constants.Missing_Data, "lat and lon")
	}

	// written this way round so that NaN is refused too
	if !(*request.Latitude >= -90 && *request.Latitude <= 90 && *request.Longitude >= -180 && *request.Longitude <= 180) {
		return fmt.Errorf(constants.Invalid_Data, "lat or lon")
	}

	for _, value := range []float64{request.Accuracy, request.Speed, request.Bearing} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf(constants.Invalid_Data, "accuracy, speed or bearing")
		}
	}

	if now := time.Now().Unix(); request.Timestamp <= 0 || request.Timestamp > now {
		request.Timestamp = now
	}

	return nil
}
