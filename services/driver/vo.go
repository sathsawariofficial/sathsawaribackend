package driver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/utils"
	"time"
)

func registerVehicleResp(vehicleId, otp, picture string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Registered_Successfully, "Vehicle"),
		Data: VehicleRegistrationResponse{
			VehicleId: vehicleId,
			Picture:   utils.MediaURL(picture),
			OTP:       utils.ExposeOTP(otp),
		},
	}
}

func updateVehicleResp(vehicleId, status string) utils.APIResponse {
	msg := fmt.Sprintf(constants.Updated_Successfully, "Vehicle")
	if status == constants.Status_InActive {
		msg = fmt.Sprintf(constants.Deleted_Successfully, "Vehicle")
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: msg,
		Data: VehicleUpdateResponse{
			VehicleId: vehicleId,
		},
	}
}

func rateDriverResp() utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Added_Successfully, "Rating"),
	}
}

func dirverProfileResp(driverDetails postgress.DriverDetails) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: DriverProfileInfoResponse{
			DriverDetails: DriverDetails{
				ID:           driverDetails.ID,
				DriverMobile: driverDetails.DriverMobile,
				DriverName:   driverDetails.DriverName,
				Rating:       driverDetails.Rating,
				HasPin:       driverDetails.HasPin,
				Verified:     driverDetails.Verified,
			},
		},
	}
}

func vehicleInfoResp(vehicles []postgress.Vehicle) utils.APIResponse {
	var vehicleDetails []Vehicles

	for _, val := range vehicles {
		vehicleDetails = append(vehicleDetails, Vehicles{
			ID:            val.ID,
			DriverId:      val.DriverId,
			VehicleNumber: val.VehicleNumber,
			VehicleInfo:   val.VehicleInfo,
			NumberOfSeats: val.NumberOfSeats,
			HasAC:         val.HasAC,
			HasHeating:    val.HasHeating,
			Status:        val.Status,
			Picture:       utils.MediaURL(val.Picture),
		})
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: &VehiclesResponse{
			Vehicles: vehicleDetails,
		},
	}
}

func changePinResp(otp string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.SENT_OTP_Successfully,
		Data: ChangePinResponse{
			OTP: utils.ExposeOTP(otp),
		},
	}
}

func forgotPinResp(otp string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.SENT_OTP_Successfully,
		Data: ForgotPinResponse{
			OTP: utils.ExposeOTP(otp),
		},
	}
}

func getBookedSeatsResp(bookings []postgress.RideBooking) utils.APIResponse {
	var bookedSeats []BookedSeat

	for _, val := range bookings {
		bookedSeats = append(bookedSeats, BookedSeat{
			ID:           val.ID,
			BookingID:    val.BookingID,
			MobileNumber: val.MobileNumber,
			Name:         val.Name,
			Seats:        val.Seats,
			Reserved:     val.Reserved,
		})
	}

	msg := constants.Success
	if len(bookedSeats) == 0 {
		msg = "No Seat has been booked yet."
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: msg,
		Data: &BookedSeatsResponse{
			Bookings: bookedSeats,
		},
	}
}

func bookSeatResponse(msg, uuid string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: msg,
		Data: BookSeatResponse{
			BookingId: uuid,
		},
	}
}

func notificationSettingsResp(setting postgress.PlaceNotificationSetting) utils.APIResponse {
	places := []string(setting.Places)
	if places == nil {
		places = []string{}
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: NotificationSettingsResponse{
			Enabled: setting.Enabled,
			Places:  places,
		},
	}
}

func weeklyTipsResp(enabled bool) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data:    WeeklyTipsResponse{Enabled: enabled},
	}
}

func ratingsResp(driver postgress.UserAccount, rows []postgress.DriverRatingDetails, totalRows int64) DriverRatingsResponse {
	items := []RatingItem{}
	for _, row := range rows {
		items = append(items, RatingItem{
			Id:        row.ID,
			Source:    row.Source,
			Rating:    row.Rating,
			Comment:   row.Comment,
			TripName:  row.TripName,
			TripDate:  row.TripDate,
			CreatedAt: row.CreatedAt,
		})
	}

	return DriverRatingsResponse{
		Rating:     driver.Rating,
		Votes:      utils.ToInt(driver.NumberOfVotes),
		TotalPages: utils.CalculatePagesize(totalRows),
		Ratings:    items,
	}
}

func dashboardResp(data dashboardData) utils.APIResponse {
	counts := data.Counts

	resp := DashboardResponse{
		Date:           data.Today,
		Month:          data.Month,
		ActiveVehicles: counts.ActiveVehicles,
		Rides: DashboardRides{
			InProgress:        counts.InProgress,
			Upcoming:          counts.Upcoming,
			Today:             counts.Today,
			SeatsOffered:      counts.SeatsOffered,
			SeatsBooked:       counts.SeatsBooked,
			BookingsToConfirm: counts.BookingsToConfirm,
			OpenRideRequests:  counts.OpenRideRequests,
			ThisMonth: DashboardRideMonth{
				Completed:      counts.CompletedRides,
				Cancelled:      counts.CancelledRides,
				SeatsSold:      counts.SeatsSold,
				EstimatedFares: counts.EstimatedFares,
			},
		},
		Shifts: DashboardShifts{
			ActiveShifts:       counts.ActiveShifts,
			TripsToday:         counts.TripsToday,
			CompletedToday:     counts.CompletedToday,
			InTransit:          counts.InTransit,
			CompletedThisMonth: counts.CompletedTrips,
			MissedThisMonth:    counts.MissedTrips,
		},
		Payments: DashboardPayments{
			ToAcknowledge:       counts.ToAcknowledge,
			ToAcknowledgeAmount: counts.ToAcknowledgeAmount,
			ReceivedThisMonth:   counts.ReceivedThisMonth,
		},
		Rating: DashboardRating{
			Average:       data.Driver.Rating,
			Votes:         utils.ToInt(data.Driver.NumberOfVotes),
			RecentAverage: counts.RecentAverage,
			RecentCount:   counts.RecentCount,
			LatestReviews: ratingsResp(data.Driver, data.Reviews, 0).Ratings,
		},
		Attention: []AttentionItem{},
	}

	if ride := data.NextRide; ride != nil {
		resp.Rides.NextRide = &DashboardRide{
			RideId:               ride.ID,
			InProgress:           ride.StartDatetime <= data.Now,
			StartDatetime:        ride.StartDatetime,
			EstimatedEndDatetime: ride.EstimatedEndDatetime,
			StartLocation:        ride.StartLocation,
			EndLocation:          ride.EndLocation,
			NumberOfSeats:        ride.NumberOfSeats,
			SeatsTaken:           ride.SeatsTaken,
			Fare:                 ride.Fare,
			VehicleNumber:        ride.VehicleNumber,
		}
		resp.Rides.NextRide.Actions = rideActions(*resp.Rides.NextRide)
	}

	if trip := data.NextTrip; trip != nil {
		resp.Shifts.NextTrip = &DashboardTrip{
			ShiftId:       trip.ShiftID,
			ShiftName:     trip.ShiftName,
			ServiceName:   trip.ServiceName,
			Date:          trip.OccurrenceDate,
			StartTime:     trip.StartTime,
			EndTime:       trip.EndTime,
			Status:        trip.Status,
			VehicleNumber: trip.VehicleNumber,
			CanStart:      tripStartable(*trip),
		}
		resp.Shifts.NextTrip.Actions = tripActions(*resp.Shifts.NextTrip)
	}

	if counts.ActiveVehicles == 0 {
		resp.Attention = append(resp.Attention, AttentionItem{
			Type:    constants.Attention_No_Vehicle,
			Message: constants.Attention_Message_No_Vehicle,
			Actions: []DashboardAction{
				{Kind: constants.Action_Kind_Form, Label: constants.Action_Label_Register_Vehicle, Method: http.MethodPost, Path: apiPath("/vehicle/register")},
			},
		})
	}

	if trip := resp.Shifts.NextTrip; trip != nil && trip.CanStart {
		resp.Attention = append(resp.Attention, AttentionItem{
			Type:    constants.Attention_Trip_To_Start,
			Count:   1,
			Message: fmt.Sprintf(constants.Attention_Message_Trip_To_Start, trip.ShiftName, trip.StartTime),
			Actions: tripActions(*trip)[:2],
		})
	}

	if counts.BookingsToConfirm > 0 {
		resp.Attention = append(resp.Attention, AttentionItem{
			Type:    constants.Attention_Bookings_To_Confirm,
			Count:   counts.BookingsToConfirm,
			Message: fmt.Sprintf(constants.Attention_Message_Bookings_To_Confirm, counts.BookingsToConfirm),
			Actions: []DashboardAction{
				{Kind: constants.Action_Kind_Request, Label: constants.Action_Label_Reserve_All, Method: http.MethodPatch,
					Path: apiPath("/driver/bookings/reserve"), Body: ReserveBookingsRequest{BookingIds: data.PendingBookingIds}},
				{Kind: constants.Action_Kind_List, Label: constants.Action_Label_Review_Bookings, Method: http.MethodGet,
					Path: apiPath("/driver/bookings/pending", constants.Page_Key, "1")},
			},
		})
	}

	if counts.ToAcknowledge > 0 {
		resp.Attention = append(resp.Attention, AttentionItem{
			Type:   constants.Attention_Payments_To_Acknowledge,
			Count:  counts.ToAcknowledge,
			Amount: counts.ToAcknowledgeAmount,
			Message: fmt.Sprintf(constants.Attention_Message_Payments_To_Acknowledge,
				counts.ToAcknowledge, utils.Rupees(counts.ToAcknowledgeAmount)),
			Actions: []DashboardAction{
				{Kind: constants.Action_Kind_List, Label: constants.Action_Label_Review_Payments, Method: http.MethodGet,
					Path: apiPath("/pickdrop/payments/mine", constants.Status_Key, constants.Payment_Ack_Pending, constants.Page_Key, "1")},
			},
		})
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data:    resp,
	}
}

// rideActions is what the driver can do with their next ride: see who booked it,
// change its seats, and cancel it while nobody has booked and it has not started, the
// same cases the update itself allows.
func rideActions(ride DashboardRide) []DashboardAction {
	update := apiPath("/driver/ride/update", constants.Ride_Key, ride.RideId)
	actions := []DashboardAction{}

	if ride.SeatsTaken > 0 {
		actions = append(actions, DashboardAction{Kind: constants.Action_Kind_List, Label: constants.Action_Label_Ride_Bookings,
			Method: http.MethodGet, Path: apiPath("/driver/bookings", constants.Ride_Key, ride.RideId)})
	}

	actions = append(actions, DashboardAction{Kind: constants.Action_Kind_Form, Label: constants.Action_Label_Change_Seats,
		Method: http.MethodPatch, Path: update, Body: map[string]interface{}{"numberOfSeats": ride.NumberOfSeats}})

	if ride.SeatsTaken == 0 && !ride.InProgress {
		actions = append(actions, DashboardAction{Kind: constants.Action_Kind_Request, Label: constants.Action_Label_Cancel_Ride,
			Method: http.MethodPatch, Path: update, Body: map[string]interface{}{"status": constants.Ride_Status_InActive}})
	}

	return actions
}

// tripActions is what the driver can do with their next trip: start it when it can be
// started, open it, and tell its passengers something. Start, when present, comes
// first and open second, which the attention item for a trip to start relies on.
func tripActions(trip DashboardTrip) []DashboardAction {
	actions := []DashboardAction{}

	if trip.CanStart {
		actions = append(actions, DashboardAction{Kind: constants.Action_Kind_Request, Label: constants.Action_Label_Start_Trip,
			Method: http.MethodPost, Path: apiPath("/shift/trip/start"), Body: map[string]interface{}{"shiftId": trip.ShiftId}})
	}

	return append(actions,
		DashboardAction{Kind: constants.Action_Kind_List, Label: constants.Action_Label_Open_Trip, Method: http.MethodGet,
			Path: apiPath("/shift/trip", constants.Shift_Key, trip.ShiftId, constants.Date_Key, trip.Date)},
		DashboardAction{Kind: constants.Action_Kind_Form, Label: constants.Action_Label_Announce, Method: http.MethodPost,
			Path: apiPath("/shift/announcement"), Body: map[string]interface{}{"shiftId": trip.ShiftId}},
	)
}

// apiPath is an endpoint of this API with its query, given as key, value pairs.
func apiPath(path string, query ...string) string {
	values := url.Values{}
	for i := 0; i+1 < len(query); i += 2 {
		values.Add(query[i], query[i+1])
	}

	if len(values) == 0 {
		return constants.Api_Prefix + path
	}

	return constants.Api_Prefix + path + "?" + values.Encode()
}

func pendingBookingsResp(rows []pendingBookingRow, totalRows int64) utils.APIResponse {
	bookings := []PendingBooking{}
	for _, row := range rows {
		bookings = append(bookings, PendingBooking{
			BookingId:     row.BookingID,
			Name:          row.Name,
			MobileNumber:  row.MobileNumber,
			Seats:         row.Seats,
			RideId:        row.RideID,
			StartDatetime: row.StartDatetime,
			StartLocation: row.StartLocation,
			EndLocation:   row.EndLocation,
			VehicleNumber: row.VehicleNumber,
		})
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data:    PendingBookingsResponse{TotalPages: utils.CalculatePagesize(totalRows), Bookings: bookings},
	}
}

func reserveBookingsResp(applied, skipped []ReserveBookingResult) utils.APIResponse {
	if applied == nil {
		applied = []ReserveBookingResult{}
	}
	if skipped == nil {
		skipped = []ReserveBookingResult{}
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Success_Info, "Bookings reserved"),
		Data:    ReserveBookingsResponse{Applied: applied, Skipped: skipped},
	}
}

// tripStartable says a trip still to be driven can be started now, which the server
// allows from an hour before it is due.
func tripStartable(trip postgress.ShiftOccurrence) bool {
	if trip.Status != constants.Occurrence_Status_Scheduled {
		return false
	}

	startsAt, err := time.ParseInLocation(constants.Minute_Datetime_Layout, trip.StartsAt, constants.Business_Location)
	if err != nil {
		return false
	}

	return !time.Now().Before(startsAt.Add(-constants.Trip_Start_Early_Minutes * time.Minute))
}

func mapVerificationRequest(request postgress.VerificationRequest) *VerificationRequestItem {
	documents := []VerificationDocumentItem{}
	var stored []database.VerificationDocument
	if json.Unmarshal([]byte(request.Documents), &stored) == nil {
		for _, document := range stored {
			documents = append(documents, VerificationDocumentItem{ID: document.ID, Label: document.Label, UploadedAt: document.UploadedAt})
		}
	}

	return &VerificationRequestItem{
		Documents:  documents,
		ID:         request.ID,
		Kind:       request.Kind,
		Status:     request.Status,
		Message:    request.Message,
		ReviewNote: request.ReviewNote,
		ReviewedAt: request.ReviewedAt,
		CreatedAt:  request.CreatedAt,
	}
}

func verificationStatusResp(verified bool, verifiedAt *time.Time, latest *postgress.VerificationRequest, message string) utils.APIResponse {
	status := VerificationStatusResponse{
		Verified:   verified,
		VerifiedAt: verifiedAt,
		CanApply:   !verified && (latest == nil || latest.Status != constants.Verification_Status_Pending),
	}

	if latest != nil {
		status.Request = mapVerificationRequest(*latest)
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: utils.ChoiseMaker(message, constants.Success),
		Data:    status,
	}
}
