package driver

import (
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/utils"
)

func registerVehicleResp(vehicleId, otp string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Registered_Successfully, "Vehicle"),
		Data: VehicleRegistrationResponse{
			VehicleId: vehicleId,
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
