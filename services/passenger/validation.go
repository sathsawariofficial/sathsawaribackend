package passenger

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strings"
	"time"
	"unicode/utf8"
)

func ValidateBookSeat(sessionId string, request *BookSeatRequest) error {
	if !utils.PKValidation(request.RideId) {
		return fmt.Errorf(constants.Invalid_Data, "ride id")
	}

	request.Name = utils.CleanName(request.Name)
	nameLen := utf8.RuneCountInString(request.Name)
	if !(nameLen >= constants.Name_Min_Len && nameLen <= constants.Name_Max_Len) {
		return fmt.Errorf("length of the name should be between %v and %v characters", constants.Name_Min_Len, constants.Name_Max_Len)
	}

	if err := utils.RefuseMarkup("Name", request.Name); err != nil {
		return err
	}

	if err := utils.IsValidMobileNumber(request.MobileNumber); err != nil {
		return err
	}

	if request.Seats <= 0 {
		return fmt.Errorf(constants.Missing_Data, "seats")
	}

	var errMessage string
	if utils.IsStringEmptyWithKey(request.Code, "Code", &errMessage) {
		logger.LogError(sessionId, errMessage)
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	return nil
}

func ValidateRideRequest(sessionId string, request RideRequest) error {
	logger.LogInfo("Request received in ValidateRideRequest", sessionId)

	var errMessage string
	if utils.IsStringEmptyWithKey(request.StartDatetime, "Start Date", &errMessage) ||
		utils.IsStringEmptyWithKey(request.EstimatedEndDatetime, "Estimated End Date", &errMessage) ||
		utils.IsStringEmptyWithKey(request.StartLocation, "Start Location", &errMessage) ||
		utils.IsStringEmptyWithKey(request.EndLocation, "End Location", &errMessage) {
		logger.LogError(sessionId, errMessage)
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	if err := utils.IsValidMobileNumber(request.ContactNumber); err != nil {
		return err
	}

	// Length validations
	startDateLen := len(request.StartDatetime)
	estimatedEndDatetimeLen := len(request.EstimatedEndDatetime)
	startLocationLen := len(request.StartLocation)
	endLocationLen := len(request.EndLocation)
	routeDetailsLen := len(request.RouteDetails)

	if request.NumberOfSeats < constants.Number_Of_Seats_Min_Value || request.NumberOfSeats > constants.Number_Of_Seats_Max_Value {
		return fmt.Errorf("value of the number of seats should be between %v and %v", constants.Number_Of_Seats_Min_Value, constants.Number_Of_Seats_Max_Value)
	}
	if startDateLen < constants.General_Min_Len || startDateLen > constants.General_Max_Len {
		return fmt.Errorf("length of the start date should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
	}
	if estimatedEndDatetimeLen < constants.General_Min_Len || estimatedEndDatetimeLen > constants.General_Max_Len {
		return fmt.Errorf("length of the estimated end date should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
	}
	if startLocationLen < constants.General_Min_Len || startLocationLen > constants.General_Max_Len {
		return fmt.Errorf("length of the start location should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
	}
	if endLocationLen < constants.General_Min_Len || endLocationLen > constants.General_Max_Len {
		return fmt.Errorf("length of the end location should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
	}
	if !utils.IsStringEmpty(request.RouteDetails) && (routeDetailsLen < constants.RouteDetails_Min_Len || routeDetailsLen > constants.RouteDetails_Max_Len) {
		return fmt.Errorf("length of the route details should be between %v and %v characters", constants.RouteDetails_Min_Len, constants.RouteDetails_Max_Len)
	}

	if err := utils.RefuseMarkup("Start location", request.StartLocation); err != nil {
		return err
	}
	if err := utils.RefuseMarkup("End location", request.EndLocation); err != nil {
		return err
	}
	if err := utils.RefuseMarkup("Route details", request.RouteDetails); err != nil {
		return err
	}

	// request times are Pakistan wall clock like ride times, whatever time zone the
	// server runs in (the production image has no zone data, so its local time is UTC)
	startDate, err := time.ParseInLocation(constants.DateTimeLayout, request.StartDatetime, constants.Business_Location)
	if err != nil {
		return fmt.Errorf("invalid start date")
	}

	endDate, err := time.ParseInLocation(constants.DateTimeLayout, request.EstimatedEndDatetime, constants.Business_Location)
	if err != nil {
		return fmt.Errorf("invalid estimated end date")
	}

	now := time.Now()

	now = now.Truncate(time.Second)
	startDate = startDate.Truncate(time.Second)
	endDate = endDate.Truncate(time.Second)
	maxAllowedStartDate := now.AddDate(0, 0, constants.Max_Start_Date_Gap)
	maxAllowedEndDate := startDate.AddDate(0, 0, constants.Max_End_Date_Gap)

	if startDate.Before(now) {
		return fmt.Errorf("start date cannot be in the past")
	}
	if endDate.Before(now) {
		return fmt.Errorf("estimated end date cannot be in the past")
	}
	if endDate.Before(startDate) {
		return fmt.Errorf("estimated end date cannot be before start date")
	}
	if startDate.After(maxAllowedStartDate) {
		return fmt.Errorf("startDate cannot be more than %d days from now", constants.Max_Start_Date_Gap)
	}
	if endDate.After(maxAllowedEndDate) {
		return fmt.Errorf("endDate cannot be more than %d hours from start date", constants.Max_End_Date_Gap*24)
	}

	return nil
}

func ValidateGetRideRequest(sessionId string, request GetRideRequest) error {
	logger.LogInfo("Request received in ValidateGetRideRequest", sessionId)

	if !utils.IsStringEmpty(request.StartDatetime) {
		if len(request.StartDatetime) < constants.General_Min_Len || len(request.StartDatetime) > constants.General_Max_Len {
			return fmt.Errorf("length of the start time should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
		}
	}
	if !utils.IsStringEmpty(request.EstimatedEndDatetime) {
		if len(request.EstimatedEndDatetime) < constants.General_Min_Len || len(request.EstimatedEndDatetime) > constants.General_Max_Len {
			return fmt.Errorf("length of the end time should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
		}
	}
	if !utils.IsStringEmpty(request.StartLocation) {
		if len(request.StartLocation) < constants.General_Min_Len || len(request.StartLocation) > constants.General_Max_Len {
			return fmt.Errorf("length of the start location should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
		}
	}
	if !utils.IsStringEmpty(request.EndLocation) {
		if len(request.EndLocation) < constants.General_Min_Len || len(request.EndLocation) > constants.General_Max_Len {
			return fmt.Errorf("length of the end location should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
		}
	}

	return nil
}

func ValidatePassengerId(passengerId string) error {
	if !utils.PKValidation(passengerId) {
		return fmt.Errorf(constants.Invalid_Data, "passenger id")
	}

	return nil
}

// ValidateAvailability checks the weekly requirement and cleans it in place. A day may
// appear once, a day that is not required carries no places, and a required day
// carries one to six places reached one after another.
func ValidateAvailability(request *AvailabilityRequest) error {
	if len(request.Days) == 0 {
		return fmt.Errorf(constants.Missing_Data, "Days")
	}

	if len(request.Days) > constants.Day_Of_Week_Max_Value {
		return fmt.Errorf("no more than %v days can be sent", constants.Day_Of_Week_Max_Value)
	}

	seen := map[int]bool{}

	for index := range request.Days {
		day := &request.Days[index]

		if day.DayOfWeek < constants.Day_Of_Week_Min_Value || day.DayOfWeek > constants.Day_Of_Week_Max_Value {
			return fmt.Errorf(constants.Invalid_Data, "day of week, use 1 for Monday to 7 for Sunday")
		}

		if seen[day.DayOfWeek] {
			return fmt.Errorf(constants.Invalid_Data, "days, a day is repeated")
		}
		seen[day.DayOfWeek] = true

		if !day.IsRequired {
			if len(day.Locations) > 0 {
				return fmt.Errorf("day %d is not required, it cannot carry locations", day.DayOfWeek)
			}
			continue
		}

		cleaned, err := utils.ValidateRouteLocations(day.Locations, 1, constants.Availability_Locations_Max_Len, true)
		if err != nil {
			return fmt.Errorf("day %d: %s", day.DayOfWeek, err.Error())
		}
		day.Locations = cleaned
	}

	return nil
}

func ValidateNotificationSettings(request *NotificationSettingsRequest) (err error) {
	if err = ValidateDeviceId(request.DeviceId); err != nil {
		return err
	}

	if utils.IsStringEmpty(request.FCM) {
		return fmt.Errorf(constants.Missing_Data, "fcm")
	}
	if len(request.FCM) > constants.FCM_Max_Len {
		return fmt.Errorf(constants.Invalid_Data, "fcm")
	}

	// places are kept in the form they are matched in
	request.Places, err = utils.NormalizePlaces(request.Places)

	return err
}

func ValidateDeviceId(deviceId string) error {
	if utils.IsStringEmpty(deviceId) {
		return fmt.Errorf(constants.Missing_Data, "device id")
	}
	if len(deviceId) > constants.DeviceId_Max_Len {
		return fmt.Errorf(constants.Invalid_Data, "device id")
	}

	return nil
}

func ValidateRateRide(request *RateRideRequest) error {
	if !utils.PKValidation(request.RideId) {
		return fmt.Errorf(constants.Invalid_Data, "ride id")
	}

	return utils.ValidateDriverRating(request.Rating, &request.Comment)
}

func ValidateAccountType(request *AccountTypeRequest) error {
	request.AccountType = strings.ToLower(strings.TrimSpace(request.AccountType))
	if !constants.SelfSelectableAccountType(request.AccountType) {
		return errors.New(constants.Account_Type_Invalid)
	}

	return nil
}

// cleanSubAccountName trims the name and collapses runs of spaces, so that the same
// name typed twice is recognised as the same name.
func cleanSubAccountName(name string) string {
	return utils.CleanName(name)
}

func validateSubAccountDetails(name *string, gender *utils.Gender) error {
	*name = cleanSubAccountName(*name)

	nameLen := utf8.RuneCountInString(*name)
	if nameLen < constants.Name_Min_Len || nameLen > constants.Name_Max_Len {
		return fmt.Errorf("length of the name should be between %v and %v characters", constants.Name_Min_Len, constants.Name_Max_Len)
	}

	if !gender.IsValid() {
		return fmt.Errorf(constants.Invalid_Data, "gender")
	}

	return utils.RefuseMarkup("Name", *name)
}

func ValidateCreateSubAccount(request *CreateSubAccountRequest) error {
	return validateSubAccountDetails(&request.Name, &request.Gender)
}

func ValidateUpdateSubAccount(request *UpdateSubAccountRequest) error {
	if !utils.PKValidation(request.SubAccountId) {
		return fmt.Errorf(constants.Invalid_Data, "sub account id")
	}

	return validateSubAccountDetails(&request.Name, &request.Gender)
}

func ValidateSubAccountId(subAccountId string) error {
	if !utils.PKValidation(subAccountId) {
		return fmt.Errorf(constants.Invalid_Data, "sub account id")
	}

	return nil
}

func ValidateCancelSeat(request *CancelSeatRequest) error {
	if utils.IsStringEmpty(request.BookingId) {
		return fmt.Errorf(constants.Invalid_Data, "booking id")
	}

	return utils.IsValidMobileNumber(request.MobileNumber)
}
