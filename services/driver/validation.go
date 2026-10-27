package driver

import (
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/utils"
	"strings"
)

func ValidatePin(pin string) error {
	pinLen := len(pin)

	if pinLen != constants.Pin_Len {
		return fmt.Errorf("length of the pin should be %v", constants.Pin_Len)
	}

	return nil
}

func ValidateVehicleRegistration(request *VehicleRegistrationRequest) error {
	request.VehicleNumber = utils.NormalizeVehicleNumber(request.VehicleNumber)
	vehicleNumberLen := len(request.VehicleNumber)
	vehicleInfoLen := len(request.VehicleInfo)

	if !(vehicleNumberLen >= constants.VehicleNumber_Min_Len && vehicleNumberLen <= constants.VehicleNumber_Max_Len) {
		return fmt.Errorf("length of the vehicle number should be between %v and %v characters", constants.VehicleNumber_Min_Len, constants.VehicleNumber_Max_Len)
	}
	if !(vehicleInfoLen >= constants.VehicleInfo_Min_Len && vehicleInfoLen <= constants.VehicleInfo_Max_Len) {
		return fmt.Errorf("length of the vehicle information should be between %v and %v characters", constants.VehicleInfo_Min_Len, constants.VehicleInfo_Max_Len)
	}

	// seats stay optional here so a carpool only vehicle can still be registered,
	// a vehicle is stopped from joining a fleet later if it never declared them
	if err := validateSeatCount(request.NumberOfSeats); err != nil {
		return err
	}

	return ValidatePin(request.Pin)
}

// validateSeatCount allows a vehicle to say nothing about its seats, but never to
// claim a number outside what a vehicle can actually hold.
func validateSeatCount(numberOfSeats int) error {
	if numberOfSeats == 0 {
		return nil
	}

	if numberOfSeats < constants.Number_Of_Seats_Min_Value || numberOfSeats > constants.Number_Of_Seats_Max_Value {
		return fmt.Errorf("value of the number of seats should be between %v and %v", constants.Number_Of_Seats_Min_Value, constants.Number_Of_Seats_Max_Value)
	}

	return nil
}

func ValidateVehicleUpdate(request *VehicleUpdateRequest) error {
	request.VehicleNumber = utils.NormalizeVehicleNumber(request.VehicleNumber)
	vehicleNumberLen := len(request.VehicleNumber)
	vehicleInfoLen := len(request.VehicleInfo)

	if utils.IsStringEmpty(request.VehicleId) {
		return fmt.Errorf("vehicle id not found")
	}
	if !utils.IsStringEmpty(request.VehicleNumber) && !(vehicleNumberLen >= constants.VehicleNumber_Min_Len && vehicleNumberLen <= constants.VehicleNumber_Max_Len) {
		return fmt.Errorf("length of the vehicle number should be between %v and %v characters", constants.VehicleNumber_Min_Len, constants.VehicleNumber_Max_Len)
	}
	if !utils.IsStringEmpty(request.VehicleInfo) && !(vehicleInfoLen >= constants.VehicleInfo_Min_Len && vehicleInfoLen <= constants.VehicleInfo_Max_Len) {
		return fmt.Errorf("length of the vehicle information should be between %v and %v characters", constants.VehicleInfo_Min_Len, constants.VehicleInfo_Max_Len)
	}
	if !utils.IsStringEmpty(request.Status) &&
		(request.Status != constants.Status_InActive &&
			request.Status != constants.Status_Active) {
		return fmt.Errorf(constants.Invalid_Data, "status")
	}

	if err := validateSeatCount(request.NumberOfSeats); err != nil {
		return err
	}

	return ValidatePin(request.Pin)
}

func ValidateRateDriver(request *RateDriverRequest) error {
	var errMessage string
	if utils.IsStringEmptyWithKey(request.MobileNumber, "Mobile Number", &errMessage) ||
		utils.IsStringEmptyWithKey(request.DriverId, "Driver Id", &errMessage) {
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	mobileLen := len(request.MobileNumber)

	if !(mobileLen > constants.MobileNumber_Min_Len && mobileLen <= constants.MobileNumber_Max_Len) {
		return fmt.Errorf("length of the mobile number should be between %v and %v characters", constants.MobileNumber_Min_Len, constants.MobileNumber_Max_Len)
	}
	if !(request.Rating > constants.Rating_Min_Value && request.Rating <= constants.Rating_Max_Value) {
		return fmt.Errorf("rating should be between %v and %v characters", constants.Rating_Min_Value, constants.Rating_Max_Value)
	}

	if !constants.Mobile_Regex.MatchString(request.MobileNumber) {
		return fmt.Errorf("invalid mobile number %v", request.MobileNumber)
	}

	return nil
}

func ValidateDriverProfileInfo(driverId string) error {
	if !utils.PKValidation(driverId) {
		return fmt.Errorf(constants.Invalid_Data, "driver id")
	}

	return nil
}

func ValidateChangePin(driverId string, request *ChangePinRequest) error {
	if !utils.PKValidation(driverId) {
		return fmt.Errorf(constants.Invalid_Data, "driver id")
	}

	if err := ValidatePin(request.OldPin); err != nil {
		return err
	}

	if err := ValidatePin(request.NewPin); err != nil {
		return err
	}

	return nil
}

func ValidateForgotPin(mobileNumber string) error {
	mobileLen := len(mobileNumber)

	if !(mobileLen > constants.MobileNumber_Min_Len && mobileLen <= constants.MobileNumber_Max_Len) {
		return fmt.Errorf("length of the mobile number should be between %v and %v characters", constants.MobileNumber_Min_Len, constants.MobileNumber_Max_Len)
	}

	return nil
}

func ValidateBookSeat(sessionId string, request *BookSeatRequest) error {
	if !utils.PKValidation(request.RideId) {
		return fmt.Errorf(constants.Invalid_Data, "ride id")
	}

	if request.IsBook {
		request.Name = utils.CleanName(request.Name)
		nameLen := len([]rune(request.Name))
		if !(nameLen >= constants.Name_Min_Len && nameLen <= constants.Name_Max_Len) {
			return fmt.Errorf("length of the name should be between %v and %v characters", constants.Name_Min_Len, constants.Name_Max_Len)
		}
		if err := utils.RefuseMarkup("Name", request.Name); err != nil {
			return err
		}
		if request.Seats <= 0 {
			return fmt.Errorf(constants.Missing_Data, "seats")
		}
	}

	if err := utils.IsValidMobileNumber(request.MobileNumber); err != nil {
		return err
	}

	return nil
}

func ValidateGetBookSeat(sessionId, rideId string) error {
	if !utils.PKValidation(rideId) {
		return fmt.Errorf(constants.Invalid_Data, "ride id")
	}

	return nil
}

func ValidateReserveSeat(sessionId, bookingId string) error {
	if utils.IsStringEmpty(bookingId) {
		return fmt.Errorf(constants.Invalid_Data, "booking id")
	}

	return nil
}

func ValidateNotificationSettings(driverId string, request *NotificationSettingsRequest) (err error) {
	if !utils.PKValidation(driverId) {
		return fmt.Errorf(constants.Invalid_Data, "driver id")
	}

	// places are kept in the form they are matched in
	request.Places, err = utils.NormalizePlaces(request.Places)

	return err
}

// ValidateReserveBookings takes 1 to 100 distinct booking ids.
func ValidateReserveBookings(request *ReserveBookingsRequest) error {
	if len(request.BookingIds) == 0 {
		return fmt.Errorf(constants.Missing_Data, "bookingIds")
	}

	if len(request.BookingIds) > constants.Bulk_Request_Max_Len {
		return fmt.Errorf("no more than %v bookings can be reserved in one call", constants.Bulk_Request_Max_Len)
	}

	seen := map[string]bool{}
	for i, id := range request.BookingIds {
		id = strings.TrimSpace(id)
		if id == "" {
			return fmt.Errorf(constants.Missing_Data, "booking id")
		}
		if seen[id] {
			return fmt.Errorf(constants.Invalid_Data, "bookingIds, "+id+" is sent twice")
		}
		seen[id] = true
		request.BookingIds[i] = id
	}

	return nil
}

// ValidateVerificationApply fills in the kind when it was left out and checks the rest.
func ValidateVerificationApply(request *VerificationApplyRequest) error {
	request.Kind = strings.ToLower(strings.TrimSpace(request.Kind))
	if request.Kind == "" {
		request.Kind = constants.Verification_Kind_Identity
	}

	if !constants.VerificationKindAllowed(request.Kind, constants.Role_Driver) {
		return fmt.Errorf(constants.Invalid_Data, "kind")
	}

	request.Message = strings.TrimSpace(request.Message)
	if len(request.Message) > constants.Verification_Note_Max_Len {
		return fmt.Errorf("length of the message should be at most %v characters", constants.Verification_Note_Max_Len)
	}

	return utils.RefuseMarkup("message", request.Message)
}
