package ride

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strings"
	"time"
)

func ValidateRideCreation(sessionId, driverId string, request *RideCreationRequest) error {
	logger.LogInfo("Request received in ValidateRideCreation", sessionId)
	logger.LogDebug("Request received in ValidateRideCreation", sessionId, "driver id:"+driverId)

	if !utils.PKValidation(driverId) {
		return fmt.Errorf(constants.Invalid_Data, "driver id")
	}

	var errMessage string
	if utils.IsStringEmptyWithKey(request.StartDatetime, "Start Date", &errMessage) ||
		utils.IsStringEmptyWithKey(request.EstimatedEndDatetime, "Estimated End Date", &errMessage) ||
		utils.IsStringEmptyWithKey(request.StartLocation, "Start Location", &errMessage) ||
		utils.IsStringEmptyWithKey(request.EndLocation, "End Location", &errMessage) ||
		utils.IsStringEmptyWithKey(request.RouteDetails, "Route Details", &errMessage) {
		logger.LogError(sessionId, errMessage)
		return fmt.Errorf(constants.Missing_Data, errMessage)
	}

	// Length validations
	startDateLen := len(request.StartDatetime)
	estimatedEndDatetimeLen := len(request.EstimatedEndDatetime)
	startLocationLen := len(request.StartLocation)
	endLocationLen := len(request.EndLocation)
	routeDetailsLen := len(request.RouteDetails)
	routePointsLen := len(request.RoutePoints)

	if request.NumberOfSeats < constants.Number_Of_Seats_Min_Value || request.NumberOfSeats > constants.Number_Of_Seats_Max_Value {
		return fmt.Errorf("value of the number of seats should be between %v and %v", constants.Number_Of_Seats_Min_Value, constants.Number_Of_Seats_Max_Value)
	}
	if request.Fare < constants.Fare_Min_Len || request.Fare > constants.Fare_Max_Len {
		return fmt.Errorf("value of the fare should be between %v and %v", constants.Fare_Min_Len, constants.Fare_Max_Len)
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
	// a ride has to go somewhere, the same place typed in another case is still the same place
	if utils.NormalizePlace(request.StartLocation) == utils.NormalizePlace(request.EndLocation) {
		return errors.New(constants.Same_Start_End_Location)
	}
	if routeDetailsLen < constants.RouteDetails_Min_Len || routeDetailsLen > constants.RouteDetails_Max_Len {
		return fmt.Errorf("length of the route details should be between %v and %v characters", constants.RouteDetails_Min_Len, constants.RouteDetails_Max_Len)
	}
	if routePointsLen != 0 && routePointsLen > constants.RoutePoints_Max_Len {
		return fmt.Errorf("route points should be not be more then %v", constants.RoutePoints_Max_Len)
	}
	for _, point := range request.RoutePoints {
		if len(point) > constants.General_Max_Len {
			return fmt.Errorf("length of each route point should be at most %v characters", constants.General_Max_Len)
		}
		if err := utils.RefuseMarkup("Route point", point); err != nil {
			return err
		}
	}

	// rides are shown to everybody, on the board and through their links
	for field, text := range map[string]string{"Start location": request.StartLocation, "End location": request.EndLocation,
		"Route details": request.RouteDetails} {
		if err := utils.RefuseMarkup(field, text); err != nil {
			return err
		}
	}

	// ride times are Pakistan wall clock, the worker closes rides and the clash checks
	// read them the same way, whatever time zone the server runs in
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

	if request.IsRecurring {
		if request.Frequency == 0 {
			return fmt.Errorf(constants.Missing_Data, "frequency")
		}
		if request.Period == 0 {
			return fmt.Errorf(constants.Missing_Data, "period")
		}
		lenDOW := len(request.DaysOfWeek)
		if request.Period == WEEKLY && lenDOW == 0 {
			return fmt.Errorf(constants.Missing_Data, "days of week")
		}

		if request.Period == DAILY {
			if request.Frequency > constants.Max_Daily_Frequency {
				return fmt.Errorf("Daily frequency cannot be more than %d", constants.Max_Daily_Frequency)
			}
		} else if request.Period == WEEKLY {
			if lenDOW > 7 {
				return errors.New("There cannot be more than 7 days")
			}
			if request.Frequency > constants.Max_Weekly_Frequency {
				return fmt.Errorf("Weekly frequency cannot be more than %d", constants.Max_Weekly_Frequency)
			}
			for _, day := range request.DaysOfWeek {
				if day != MONDAY &&
					day != TUESDAY &&
					day != WEDNESDAY &&
					day != THRUSDAY &&
					day != FRIDAY &&
					day != SATURDAY &&
					day != SUNDAY {
					return errors.New("Week days are invalid")
				}
			}
		} else if request.Period == MONTHLY {
			if request.Frequency > constants.Max_Monthly_Frequency {
				return fmt.Errorf("Monthly frequency cannot be more than %d in a week", constants.Max_Monthly_Frequency)
			}
		} else {
			return fmt.Errorf(constants.Invalid_Data, "period")
		}
	}

	return nil
}

func ValidateFilteredRides(page int, startTime, endTime, searchLoc string) error {
	if page != 0 {
		if page < constants.Page_Min_Value || page > constants.Page_Max_Value {
			return fmt.Errorf("value of the page number should be between %v and %v", constants.Page_Min_Value, constants.Page_Max_Value)
		}
	}
	if !utils.IsStringEmpty(startTime) {
		if len(startTime) < constants.General_Min_Len || len(startTime) > constants.General_Max_Len {
			return fmt.Errorf("length of the start time should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
		}
	}
	if !utils.IsStringEmpty(endTime) {
		if len(endTime) < constants.General_Min_Len || len(endTime) > constants.General_Max_Len {
			return fmt.Errorf("length of the end time should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
		}
	}
	if !utils.IsStringEmpty(searchLoc) {
		if len(searchLoc) < constants.General_Min_Len || len(searchLoc) > constants.General_Max_Len {
			return fmt.Errorf("length of the start location should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
		}
	}

	return nil
}

func ValidateDriverRide(driverId, status string) error {
	if !utils.PKValidation(driverId) {
		return fmt.Errorf(constants.Invalid_Data, "driver id")
	}

	if !(strings.EqualFold(status, constants.Ride_Status_Active) ||
		strings.EqualFold(status, constants.Ride_Status_InActive) ||
		strings.EqualFold(status, constants.Ride_Status_All)) {
		return fmt.Errorf(constants.Invalid_Data, "ride status")
	}

	return nil
}

// validateRideEdit checks what can be checked of an edit without the ride: that each
// sent field is well formed. Whether it fits the ride, and whether there is still time
// to change it, is decided with the ride in hand.
func validateRideEdit(request UpdateRideRequest) error {
	if request.Fare != nil && (*request.Fare < constants.Fare_Min_Len || *request.Fare > constants.Fare_Max_Len) {
		return fmt.Errorf("value of the fare should be between %v and %v", constants.Fare_Min_Len, constants.Fare_Max_Len)
	}

	for field, value := range map[string]*string{
		"start date": request.StartDatetime, "estimated end date": request.EstimatedEndDatetime,
	} {
		if value == nil {
			continue
		}

		if _, err := time.ParseInLocation(constants.DateTimeLayout, *value, constants.Business_Location); err != nil {
			return fmt.Errorf("invalid %s", field)
		}
	}

	for field, value := range map[string]*string{
		"Start location": request.StartLocation, "End location": request.EndLocation,
	} {
		if value == nil {
			continue
		}

		if len(*value) < constants.General_Min_Len || len(*value) > constants.General_Max_Len {
			return fmt.Errorf("length of the %s should be between %v and %v characters", strings.ToLower(field), constants.General_Min_Len, constants.General_Max_Len)
		}

		if err := utils.RefuseMarkup(field, *value); err != nil {
			return err
		}
	}

	if request.RouteDetails != nil {
		if len(*request.RouteDetails) < constants.RouteDetails_Min_Len || len(*request.RouteDetails) > constants.RouteDetails_Max_Len {
			return fmt.Errorf("length of the route details should be between %v and %v characters", constants.RouteDetails_Min_Len, constants.RouteDetails_Max_Len)
		}

		if err := utils.RefuseMarkup("Route details", *request.RouteDetails); err != nil {
			return err
		}
	}

	if request.RoutePoints != nil {
		if len(*request.RoutePoints) > constants.RoutePoints_Max_Len {
			return fmt.Errorf("route points should be not be more then %v", constants.RoutePoints_Max_Len)
		}

		for _, point := range *request.RoutePoints {
			if len(point) == 0 || len(point) > constants.General_Max_Len {
				return fmt.Errorf("length of each route point should be between 1 and %v characters", constants.General_Max_Len)
			}

			if err := utils.RefuseMarkup("Route point", point); err != nil {
				return err
			}
		}
	}

	return nil
}

func ValidateUpdateRide(rideId string, request UpdateRideRequest) error {
	if !utils.PKValidation(rideId) {
		return fmt.Errorf(constants.Invalid_Data, "ride id")
	}

	if request.Status != nil && !utils.IsStringEmpty(*request.Status) && !(strings.EqualFold(*request.Status, constants.Ride_Status_Active) ||
		strings.EqualFold(*request.Status, constants.Ride_Status_InActive)) {
		return fmt.Errorf(constants.Invalid_Data, "ride status")
	}

	return validateRideEdit(request)
}

func ValidateBookRide(sessionId string, request *BookSeatRequest) error {
	if !utils.PKValidation(request.RideId) {
		return fmt.Errorf(constants.Invalid_Data, "ride id")
	}

	nameLen := len(request.Name)

	if nameLen < constants.Name_Min_Len || nameLen > constants.Name_Max_Len {
		return fmt.Errorf("value of the name should be between %v and %v", constants.Name_Min_Len, constants.Name_Max_Len)
	}

	return nil
}
