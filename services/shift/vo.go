package shift

import (
	"encoding/json"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/utils"
	"time"
)

func successResp(message string, data any) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: message,
		Data:    data,
	}
}

// seatInfo is worked out from the counter the database keeps in step, and never shows
// a negative remainder.
func seatInfo(total, occupied int) SeatInfo {
	remaining := total - occupied
	if remaining < 0 {
		remaining = 0
	}

	return SeatInfo{
		TotalSeats:     total,
		OccupiedSeats:  occupied,
		RemainingSeats: remaining,
	}
}

func mapShiftSummary(details postgress.ShiftDetails, now time.Time) ShiftSummary {
	next, openURL := "", ""
	if details.Status == constants.Shift_Status_Active {
		next = database.NextOccurrence(detailsWindow(details), now)
		openURL = utils.CreateOpenRideLink(constants.LIKE_TYPE_SHIFT_URL, utils.GenerateShortCode(details.ID))
	}

	return ShiftSummary{
		ID:               details.ID,
		Name:             details.Name,
		ServiceId:        details.ServiceID,
		ServiceName:      details.ServiceName,
		DriverId:         details.DriverID,
		DriverName:       details.DriverName,
		DriverMobile:     details.DriverMobile,
		DriverSuspended:  details.DriverSuspended,
		VehicleId:        details.VehicleID,
		VehicleNumber:    details.VehicleNumber,
		VehicleInfo:      details.VehicleInfo,
		VehicleOwnerId:   details.VehicleOwnerID,
		VehicleOwnerName: details.VehicleOwnerName,
		DaysOfWeek:       database.IntsFromArray(details.DaysOfWeek),
		StartDate:        details.StartDate,
		EndDate:          details.EndDate,
		StartTime:        details.StartTime,
		EndTime:          details.EndTime,
		Seats:            seatInfo(details.SeatCapacity, details.OccupiedSeats),
		Status:           details.Status,
		Term:             details.Term,
		ReturnOfShiftId:  details.ReturnOfShiftID,
		EndingSoon: details.Term && details.Status == constants.Shift_Status_Active && details.EndDate != "" &&
			details.EndDate <= database.AddDays(database.BusinessToday(), constants.Shift_Ending_Notice_Days),
		NextOccurrence: next,
		OpenURL:        openURL,
		CreatedAt:      details.CreatedAt,
	}
}

func mapRoute(locations []postgress.ShiftLocation) []ShiftLocationDetail {
	route := []ShiftLocationDetail{}

	for _, location := range locations {
		route = append(route, ShiftLocationDetail{
			Sequence: location.Sequence,
			Location: location.Location,
			Lat:      location.Lat,
			Lng:      location.Lng,
			Time:     location.Time,
		})
	}

	return route
}

// shiftDetailResp builds a shift view. When a passenger is reading it the other
// passengers are shown by name and stop only, and their own stop is picked out.
func shiftDetailResp(view shiftView, viewerPassengerId string, now time.Time) ShiftDetailResponse {
	resp := ShiftDetailResponse{
		Shift:             mapShiftSummary(view.Details, now),
		Route:             mapRoute(view.Locations),
		Passengers:        []ShiftPassengerDetail{},
		Announcements:     mapAnnouncements(view.Announcements),
		AnnouncementPages: utils.CalculatePagesize(view.TotalAnnouncements),
	}

	for _, passenger := range view.Passengers {
		stop := locationBySequence(view.Locations, passenger.LocationSequence)
		addedAt := passenger.AddedAt

		entry := ShiftPassengerDetail{
			PassengerId:      passenger.PassengerID,
			PassengerName:    passenger.PassengerName,
			PassengerMobile:  passenger.PassengerMobile,
			LocationSequence: passenger.LocationSequence,
			Location:         stop.Location,
			Time:             stop.Time,
			AddedAt:          &addedAt,
		}

		if !utils.IsStringEmpty(viewerPassengerId) {
			entry.PassengerMobile = ""
			entry.AddedAt = nil

			if passenger.PassengerID == viewerPassengerId {
				mine := entry
				resp.MyStop = &mine
			}
		}

		resp.Passengers = append(resp.Passengers, entry)
	}

	return resp
}

func shiftsPage(rows []postgress.ShiftDetails, totalRows int64, now time.Time) ShiftsResponse {
	shifts := []ShiftSummary{}
	for _, row := range rows {
		shifts = append(shifts, mapShiftSummary(row, now))
	}

	return ShiftsResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Shifts:     shifts,
	}
}

func shiftHistoryPage(rows []postgress.ShiftHistoryDetails, totalRows int64) ShiftHistoryResponse {
	shifts := []ShiftHistoryItem{}

	for _, row := range rows {
		shifts = append(shifts, ShiftHistoryItem{
			ID:            row.ID,
			Name:          row.Name,
			DriverName:    row.DriverName,
			VehicleNumber: row.VehicleNumber,
			DaysOfWeek:    database.IntsFromArray(row.DaysOfWeek),
			StartDate:     row.StartDate,
			EndDate:       row.EndDate,
			StartTime:     row.StartTime,
			EndTime:       row.EndTime,
			Status:        row.Status,
			CreatedAt:     row.CreatedAt,
			DeletedAt:     row.DeletedAt,
		})
	}

	return ShiftHistoryResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Shifts:     shifts,
	}
}

func passengerHistoryPage(rows []postgress.ShiftParticipationDetails, totalRows int64) PassengerHistoryResponse {
	history := []PassengerHistoryItem{}

	for _, row := range rows {
		history = append(history, PassengerHistoryItem{
			ShiftPassengerId: row.ID,
			ShiftId:          row.ShiftID,
			ShiftName:        row.ShiftName,
			ShiftStatus:      row.ShiftStatus,
			PassengerId:      row.PassengerID,
			PassengerName:    row.PassengerName,
			PassengerMobile:  row.PassengerMobile,
			LocationSequence: row.LocationSequence,
			Status:           row.Status,
			RemovalReason:    row.RemovalReason,
			JoinedServiceAt:  row.JoinedServiceAt,
			AddedAt:          row.AddedAt,
			RemovedAt:        row.RemovedAt,
			TripsPresent:     row.TripsPresent,
			TripsAbsent:      row.TripsAbsent,
		})
	}

	return PassengerHistoryResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		History:    history,
	}
}

// mapTripSummary builds a trip the way the lists show it. While it is still to come or
// under way it says where the driver heads next: the next stop somebody travels from,
// or the last stop once nobody is left to pick up.
func mapTripSummary(row postgress.ShiftTripDetails, asPassenger bool) TripSummary {
	route := parseRoute(row.Route)

	trip := TripSummary{
		OccurrenceId:    row.ID,
		ShiftId:         row.ShiftID,
		ShiftName:       row.ShiftName,
		ServiceId:       row.ServiceID,
		ServiceName:     row.ServiceName,
		Date:            row.OccurrenceDate,
		StartTime:       row.StartTime,
		EndTime:         row.EndTime,
		DriverId:        row.DriverID,
		DriverName:      row.DriverName,
		DriverMobile:    row.DriverMobile,
		VehicleNumber:   row.VehicleNumber,
		Status:          row.Status,
		StartedAt:       row.StartedAt,
		CompletedAt:     row.CompletedAt,
		AutoCompleted:   row.AutoCompleted,
		StopCount:       len(route),
		ReachedSequence: row.ReachedSequence,
		PresentCount:    row.PresentCount,
		AbsentCount:     row.AbsentCount,
	}

	if row.ReachedSequence > 0 {
		reached := stopAt(route, row.ReachedSequence)
		trip.ReachedStop = &reached
	}

	if row.Status == constants.Occurrence_Status_Scheduled || row.Status == constants.Occurrence_Status_In_Transit {
		next := len(route)
		if row.NextSequence != nil {
			next = *row.NextSequence
		}

		if next > 0 {
			stop := stopAt(route, next)
			trip.NextStop = &stop
		}
	}

	if asPassenger {
		rating := row.MyRating
		trip.MyStop = &ShiftPassengerDetail{
			LocationSequence: row.LocationSequence,
			Location:         row.Location,
			Time:             row.LocationTime,
		}
		trip.MyAttendance = row.Attendance
		trip.MyRating = &rating
	}

	return trip
}

func tripsPage(rows []postgress.ShiftTripDetails, totalRows int64, asPassenger bool) TripsResponse {
	trips := []TripSummary{}
	for _, row := range rows {
		trips = append(trips, mapTripSummary(row, asPassenger))
	}

	return TripsResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Trips:      trips,
	}
}

// tripDetailResp lays a trip out stop by stop, each with how far the driver has got
// with it and who travels from it that day.
func tripDetailResp(summary postgress.ShiftTripDetails, attendance []postgress.ShiftAttendanceDetails, marked []postgress.ShiftOccurrenceStop,
	announcements []postgress.ShiftAnnouncementDetails, totalAnnouncements int64, viewerId string, asPassenger bool) TripDetailResponse {
	resp := TripDetailResponse{
		Trip:              mapTripSummary(summary, asPassenger),
		Stops:             []TripStop{},
		Absent:            []AttendanceEntry{},
		Announcements:     mapAnnouncements(announcements),
		AnnouncementPages: utils.CalculatePagesize(totalAnnouncements),
	}

	passed := map[int]postgress.ShiftOccurrenceStop{}
	for _, stop := range marked {
		passed[stop.Sequence] = stop
	}

	travelling := map[int][]AttendanceEntry{}
	for _, entry := range attendanceEntries(attendance, viewerId, asPassenger) {
		travelling[entry.LocationSequence] = append(travelling[entry.LocationSequence], entry)
		if entry.Status == constants.Attendance_Absent {
			resp.Absent = append(resp.Absent, entry)
		}
	}

	for _, location := range parseRoute(summary.Route) {
		stop := TripStop{
			Sequence:   location.Sequence,
			Location:   location.Location,
			Lat:        location.Lat,
			Lng:        location.Lng,
			Time:       location.Time,
			Status:     constants.Stop_Status_Pending,
			Passengers: travelling[location.Sequence],
		}

		if stop.Passengers == nil {
			stop.Passengers = []AttendanceEntry{}
		}

		if row, found := passed[location.Sequence]; found {
			reachedAt := row.ReachedAt
			stop.Status = row.Status
			stop.ReachedAt = &reachedAt
		}

		resp.Stops = append(resp.Stops, stop)
	}

	return resp
}

func mapAnnouncements(rows []postgress.ShiftAnnouncementDetails) []AnnouncementItem {
	announcements := []AnnouncementItem{}

	for _, row := range rows {
		announcements = append(announcements, AnnouncementItem{
			ID:         row.ID,
			Message:    row.Message,
			AuthorId:   row.AuthorID,
			AuthorName: row.AuthorName,
			AuthorRole: row.AuthorRole,
			CreatedAt:  row.CreatedAt,
		})
	}

	return announcements
}

func announcementsPage(view shiftView) AnnouncementsResponse {
	return AnnouncementsResponse{
		TotalPages:    utils.CalculatePagesize(view.TotalAnnouncements),
		Announcements: mapAnnouncements(view.Announcements),
	}
}

func attendanceEntries(rows []postgress.ShiftAttendanceDetails, viewerId string, asPassenger bool) []AttendanceEntry {
	entries := []AttendanceEntry{}

	for _, row := range rows {
		entry := AttendanceEntry{
			PassengerId:      row.PassengerID,
			PassengerName:    row.PassengerName,
			PassengerMobile:  row.PassengerMobile,
			LocationSequence: row.LocationSequence,
			Location:         row.Location,
			Time:             row.LocationTime,
			Status:           row.Status,
			MarkedAt:         row.MarkedAt,
			MarkedBy:         row.MarkedBy,
		}

		if asPassenger {
			entry.PassengerMobile = ""
			entry.IsMe = row.PassengerID == viewerId
		}

		entries = append(entries, entry)
	}

	return entries
}

func passengerChangeResp(change passengerChange) UpdateShiftPassengersResponse {
	ids := func(rows []postgress.ShiftPassenger) []string {
		passengerIds := []string{}
		for _, row := range rows {
			passengerIds = append(passengerIds, row.PassengerID)
		}
		return passengerIds
	}

	return UpdateShiftPassengersResponse{
		Added:   ids(change.Added),
		Moved:   ids(change.Moved),
		Removed: ids(change.Removed),
		Seats:   seatInfo(change.Shift.SeatCapacity, change.Shift.OccupiedSeats),
	}
}

// parseRoute reads back the route an occurrence froze.
func parseRoute(route string) []ShiftLocationDetail {
	stops := []ShiftLocationDetail{}

	if err := json.Unmarshal([]byte(route), &stops); err != nil || stops == nil {
		return []ShiftLocationDetail{}
	}

	return stops
}

func shiftRequestsPage(rows []postgress.ShiftRequestDetails, locations []postgress.ShiftRequestLocation, totalRows int64) ShiftRequestsResponse {
	byRequest := map[string][]utils.RouteLocation{}
	for _, location := range locations {
		byRequest[location.ShiftRequestID] = append(byRequest[location.ShiftRequestID], utils.RouteLocation{
			Location: location.Location,
			Lat:      location.Lat,
			Lng:      location.Lng,
			Time:     location.Time,
		})
	}

	requests := []ShiftRequestItem{}
	for _, row := range rows {
		requestLocations := byRequest[row.ID]
		if requestLocations == nil {
			requestLocations = []utils.RouteLocation{}
		}

		requests = append(requests, ShiftRequestItem{
			ID:            row.ID,
			ServiceId:     row.ServiceID,
			ServiceName:   row.ServiceName,
			PassengerName: row.PassengerName,
			ContactNumber: row.ContactNumber,
			Note:          row.Note,
			DaysOfWeek:    database.IntsFromArray(row.DaysOfWeek),
			StartTime:     row.StartTime,
			EndTime:       row.EndTime,
			Locations:     requestLocations,
			OpenURL:       utils.CreateOpenRideLink(constants.LIKE_TYPE_SHIFT_REQUEST_URL, utils.GenerateShortCode(row.ID)),
			CreatedAt:     row.CreatedAt,
		})
	}

	return ShiftRequestsResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Requests:   requests,
	}
}

func shiftJoinsPage(rows []postgress.ShiftJoinRequestDetails, totalRows int64, asOwner bool) ShiftJoinsResponse {
	requests := []ShiftJoinItem{}
	for _, row := range rows {
		item := ShiftJoinItem{
			ID:               row.ID,
			ShiftId:          row.ShiftID,
			ShiftName:        row.ShiftName,
			ShiftStatus:      row.ShiftStatus,
			ServiceId:        row.ServiceID,
			ServiceName:      row.ServiceName,
			PassengerId:      row.PassengerID,
			PassengerName:    row.PassengerName,
			LocationSequence: row.LocationSequence,
			Location:         row.Location,
			Time:             row.LocationTime,
			Note:             row.Note,
			Status:           row.Status,
			Seats:            seatInfo(row.SeatCapacity, row.OccupiedSeats),
			RequestedAt:      row.RequestedAt,
			DecidedAt:        row.DecidedAt,
			DecisionNote:     row.DecisionNote,
		}

		if asOwner {
			item.PassengerMobile = row.PassengerMobile
		}

		requests = append(requests, item)
	}

	return ShiftJoinsResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Requests:   requests,
	}
}
