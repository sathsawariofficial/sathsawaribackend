package passenger

import (
	"errors"
	"fmt"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func BookSeat(ctx *gin.Context, sessionId string, request BookSeatRequest) (uuid string, err error) {
	logger.LogInfo("Request returned from BookSeat", sessionId)

	driverId, vehicleNumber, driverMobile, err := database.GetDriverByRideId(ctx, request.RideId)
	if err != nil {
		logger.LogError(sessionId, "failed to get driver error: "+err.Error())
		err = fmt.Errorf(constants.Not_Found, "ride")
		return uuid, err
	}

	// the code is six digits, so a ride only takes so many wrong ones before booking it
	// with a code waits out the window, whoever is asking and whatever number they give
	attempt, allowed := utils.ReserveRideCodeAttempt(sessionId, request.RideId)
	if !allowed {
		logger.LogError(sessionId, "ride code attempts used up for ride "+request.RideId)
		return uuid, utils.RateLimited(constants.Ride_Code_Locked)
	}

	uuid, wrongCode, err := bookRide(ctx, sessionId, request)
	if wrongCode {
		limits := configuration.ConfigurationData.Auth.RideCode
		if attempt == int64(limits.MaxFailedAttempts) {
			utils.SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_RIDE_CODE_LOCKED, driverId, constants.Role_Driver,
				constants.NOTIFICATION_TITLE_RIDE_CODE_LOCK,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_RIDE_CODE_LOCK, limits.MaxFailedAttempts, vehicleNumber, limits.LockoutSeconds/60),
				map[string]string{constants.NOTIFICATION_KEY_RIDE_ID: request.RideId})
		}
	} else {
		utils.ReleaseRideCodeAttempt(sessionId, request.RideId)
	}

	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "book the seat"))
		return uuid, err
	}

	// the agent who brought the rider earns for the booking, which is found by the
	// number it was made with. A side effect, it never fails the booking.
	if bonusErr := database.RecordAgentActivity(ctx, "", request.MobileNumber, constants.Role_Passenger, constants.Agent_Activity_Booking, uuid); bonusErr != nil {
		logger.LogError(sessionId, "failed to record the agent bonus error: "+bonusErr.Error())
	}

	message := fmt.Sprintf(constants.NOTIFICATION_MESSSGE_RIDE_BOOKED_DRIVER, request.Seats, vehicleNumber)
	utils.SendNotification(ctx, sessionId, constants.NOTIFICATION_TITLE_RIDE_BOOKED, driverId, constants.NOTIFICATION_TITLE_RIDE_BOOKED, message, map[string]string{
		constants.SMS_KEY_MOBILE_NUMBER:    driverMobile,
		constants.SMS_KEY_MESSAGE:          message,
		constants.NOTIFICATION_KEY_RIDE_ID: request.RideId,
	})

	logger.LogInfo("Response returned from BookSeat", sessionId)

	return
}

// CancelSeat lets a rider give a booking back, using the booking id and the number it was
// made with. The driver is told, and the seats are free to book again.
func CancelSeat(ctx *gin.Context, sessionId string, request CancelSeatRequest) (err error) {
	logger.LogInfo("Request received in CancelSeat", sessionId)

	cancelled, err := database.CancelRideBooking(ctx, request.BookingId, request.MobileNumber, "")
	if err != nil {
		logger.LogError(sessionId, "failed to cancel seat error: "+err.Error())
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf(constants.Not_Found, "booking")
		}
		return fmt.Errorf(constants.Failed_To_Do_Job, "cancel the seat")
	}

	utils.SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_SEAT_CANCELLED, cancelled.DriverID, constants.Role_Driver,
		constants.NOTIFICATION_TITLE_SEAT_CANCELLED,
		fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SEAT_CANCELLED_BY_PASSENGER, cancelled.Name, cancelled.Seats, cancelled.VehicleNumber),
		map[string]string{constants.NOTIFICATION_KEY_RIDE_ID: cancelled.RideID})

	logger.LogInfo("Response returned from CancelSeat", sessionId)

	return nil
}

func RequestRide(ctx *gin.Context, sessionId string, request RideRequest) (requestId, openURL string, err error) {
	logger.LogInfo("Request returned from RequestRide", sessionId)

	rideRequest := mapRideRequest(request)
	if err = database.DatabaseConn.Postgres.Create(&rideRequest).Error; err != nil {
		logger.LogError(sessionId, "failed to create ride request error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "broadcasted request")
		return
	}
	requestId = rideRequest.ID

	shortCode := utils.GenerateShortCode(rideRequest.ID)
	openURL = utils.CreateOpenRideLink(constants.LIKE_TYPE_RIDE_REQUEST_URL, shortCode)
	redis.SetRedisValue(database.DatabaseConn.RedisConn, shortCode, rideRequest.ID)

	// drivers following the pick up or the drop off place hear about the request, with its link
	go utils.NotifyPlaceSubscribers(sessionId, constants.Role_Driver, constants.NOTIFICATION_TYPE_RIDE_REQUEST_PLACE_ALERT,
		[]string{request.StartLocation, request.EndLocation},
		constants.NOTIFICATION_TITLE_RIDE_REQUEST_PLACE_ALERT,
		fmt.Sprintf(constants.NOTIFICATION_MESSAGE_RIDE_REQUEST_PLACE_ALERT, request.NumberOfSeats, request.StartLocation, request.EndLocation, utils.DisplayDateTime(request.StartDatetime)),
		openURL, map[string]string{constants.NOTIFICATION_KEY_REQUEST_ID: requestId})

	logger.LogInfo("Response returned from RequestRide", sessionId)

	return
}

// SaveNotificationSettings keeps the places a passenger's device wants to hear about,
// replacing whatever the device saved before.
func SaveNotificationSettings(ctx *gin.Context, sessionId string, request NotificationSettingsRequest) (setting postgress.PlaceNotificationSetting, err error) {
	logger.LogInfo("Request received in SaveNotificationSettings", sessionId)

	setting = mapNotificationSetting(request)
	if err = database.SavePlaceNotificationSetting(ctx, &setting); err != nil {
		logger.LogError(sessionId, "failed to save notification settings error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "save the notification settings")
		return
	}

	logger.LogInfo("Response returned from SaveNotificationSettings", sessionId)

	return
}

// GetNotificationSettings returns what a passenger's device saved, switched off with no
// places when it never saved anything.
func GetNotificationSettings(ctx *gin.Context, sessionId, deviceId string) (setting postgress.PlaceNotificationSetting, err error) {
	logger.LogInfo("Request received in GetNotificationSettings", sessionId)

	if setting, err = database.GetPlaceNotificationSetting(ctx, constants.Role_Passenger, deviceId); err != nil {
		logger.LogError(sessionId, "failed to get notification settings error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the notification settings")
		return
	}
	setting.UserId = deviceId

	logger.LogInfo("Response returned from GetNotificationSettings", sessionId)

	return
}

func GetRequestedRides(ctx *gin.Context, sessionId string, request GetRideRequest) (rides []postgress.RideRequest, totalPages int, err error) {
	logger.LogInfo("Request returned from GetRequestedRides", sessionId)

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "page")
		return
	}

	if rides, totalPages, err = getFilterAndPaginateRideRequests(ctx,
		page,
		request.StartDatetime,
		request.EstimatedEndDatetime,
		request.StartLocation,
		request.EndLocation); err != nil {
		logger.LogError(sessionId, "failed to get requested rides error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "fetch request data")
		return
	}

	logger.LogInfo("Response returned from GetRequestedRides", sessionId)

	return
}

func GetRequestedRide(ctx *gin.Context, sessionId, rideId string) (rideRequest postgress.RideRequest, err error) {
	logger.LogInfo("Request returned from GetRequestedRide", sessionId)
	logger.LogDebug("Request returned from GetRequestedRide", sessionId, rideId)

	rideRequest, err = getRideRequestByID(ctx, rideId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get ride")
		return
	}

	logger.LogInfo("Response returned from GetRequestedRide", sessionId)
	logger.LogDebug("Response returned from GetRequestedRide", sessionId, rideRequest)

	return
}

// DeletePassengerProfile gives up the riding role. The account survives it unless
// riding was the only thing this person did here.
func DeletePassengerProfile(ctx *gin.Context, sessionId, passengerId string) (err error) {
	logger.LogInfo("Request received in DeletePassengerProfile", sessionId)

	passenger, err := database.GetPassengerById(ctx, passengerId)
	if err != nil {
		logger.LogError(sessionId, "get passenger error: "+err.Error())
		err = errors.New(constants.Passenger_Not_Found)
		return
	}

	// the shared helper also takes them off their active shifts, ends their Pick &
	// Drop membership and archives their availability and shift requests, so nothing
	// is left pointing at a deleted account. It gives up the passenger role rather
	// than destroying the person: somebody who also drives keeps their account.
	accountRemoved, err := database.DeletePassenger(ctx, passenger, passengerId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "passenger"))
		return
	}

	// The session belongs to the person, not to the role, so it is only ended when
	// the person is. Somebody who also drives stays signed in and simply stops being
	// able to reach the passenger apis, which the middleware sees on the next
	// request. Ending it here would log a working driver out for giving up riding.
	if accountRemoved {
		if err = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, ctx.GetString(constants.Encrypted_User_KEY)); err != nil {
			logger.LogError(sessionId, "session deleted error: "+err.Error())
			err = nil
		}
	}

	logger.LogInfo("Response returned from DeletePassengerProfile", sessionId)

	return
}

// SetAvailability records the weekly requirement of a passenger. It is only open to a
// passenger who has been approved into a Pick & Drop service, it is what that
// service's owner reads while building shifts, and it never creates a shift by itself.
func SetAvailability(ctx *gin.Context, sessionId, passengerId string, request AvailabilityRequest) (err error) {
	logger.LogInfo("Request received in SetAvailability", sessionId)

	if _, err = database.GetApprovedPassengerMembership(ctx, passengerId); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = errors.New(constants.Not_Service_Member)
		} else {
			logger.LogError(sessionId, "failed to read the membership error: "+err.Error())
			err = errors.New(constants.Unknown_Error)
		}
		logger.LogError(sessionId, err)
		return
	}

	if err = saveAvailability(ctx, sessionId, passengerId, request.Days); err != nil {
		logger.LogError(sessionId, "failed to save the availability error: "+err.Error())
		err = fmt.Errorf(constants.Update_Failed, "availability")
		return
	}

	logger.LogInfo("Response returned from SetAvailability", sessionId)

	return
}

func GetAvailability(ctx *gin.Context, sessionId, passengerId string) (serviceId string, days []postgress.PassengerAvailability, locations []postgress.PassengerAvailabilityLocation, err error) {
	logger.LogInfo("Request received in GetAvailability", sessionId)

	membership, e := database.GetApprovedPassengerMembership(ctx, passengerId)
	if e == nil {
		serviceId = membership.ServiceID
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		logger.LogError(sessionId, "failed to read the membership error: "+e.Error())
		err = errors.New(constants.Unknown_Error)
		return
	}

	if days, locations, err = getAvailability(ctx, passengerId); err != nil {
		logger.LogError(sessionId, "failed to get the availability error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the availability")
		return
	}

	logger.LogInfo("Response returned from GetAvailability", sessionId)

	return
}

// RateRide lets a passenger rate the driver of a ride they booked a seat on, once the
// ride has started. Ride seats are booked by phone number, so the passenger is matched
// to their booking by the number on their account.
func RateRide(ctx *gin.Context, sessionId, passengerId string, request RateRideRequest) (resp RateRideResponse, err error) {
	logger.LogInfo("Request received in RateRide", sessionId)

	passenger, err := database.GetActivePassengerById(ctx, passengerId)
	if err != nil {
		logger.LogError(sessionId, "failed to get passenger error: "+err.Error())
		err = errors.New(constants.Passenger_Not_Found)
		return
	}

	driverId, err := checkRideRateable(ctx, request.RideId, passenger.Mobile)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "rate the driver"))
		return
	}

	rating := postgress.DriverRating{
		ID:          database.GenerateUUID(),
		DriverID:    driverId,
		PassengerID: passengerId,
		Source:      constants.Rating_Source_Ride,
		TripID:      request.RideId,
		Rating:      request.Rating,
		Comment:     request.Comment,
	}
	if err = database.SaveDriverRating(ctx, &rating); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "rate the driver"))
		return
	}

	resp = RateRideResponse{RideId: request.RideId, Rating: request.Rating}

	logger.LogInfo("Response returned from RateRide", sessionId)

	return
}

////////////////////////////// SUB ACCOUNTS //////////////////////////////

// SetAccountType switches the caller between a standard account and an account type
// that can have sub accounts.
func SetAccountType(ctx *gin.Context, sessionId, passengerId string, request AccountTypeRequest) (err error) {
	logger.LogInfo("Request received in SetAccountType", sessionId)

	if err = setAccountType(ctx, passengerId, request.AccountType); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "account type"))
		return
	}

	logger.LogInfo("Response returned from SetAccountType", sessionId)

	return
}

// GetSubAccounts lists the caller's sub accounts together with the limit their account
// type puts on them. It is open to a standard account too, which simply has none and a
// limit of zero, so the app can tell the two apart without a second call.
func GetSubAccounts(ctx *gin.Context, sessionId, passengerId string) (accountType string, maxSubAccounts int, accounts []postgress.UserAccount, err error) {
	logger.LogInfo("Request received in GetSubAccounts", sessionId)

	user, err := database.GetUserById(ctx, passengerId)
	if err != nil {
		logger.LogError(sessionId, "failed to get the account error: "+err.Error())
		err = errors.New(constants.Passenger_Not_Found)
		return
	}

	accountType = user.AccountType
	if policy, ok := constants.SubAccountPolicyFor(accountType); ok {
		maxSubAccounts = policy.Max
	}

	if accounts, err = database.GetSubAccounts(ctx, passengerId); err != nil {
		logger.LogError(sessionId, "failed to get the sub accounts error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the sub accounts")
		return
	}

	logger.LogInfo("Response returned from GetSubAccounts", sessionId)

	return
}

func CreateSubAccount(ctx *gin.Context, sessionId, passengerId string, request CreateSubAccountRequest) (account postgress.User, err error) {
	logger.LogInfo("Request received in CreateSubAccount", sessionId)

	if account, err = createSubAccount(ctx, sessionId, passengerId, request); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "sub account"))
		return
	}

	logger.LogInfo("Response returned from CreateSubAccount", sessionId)

	return
}

func UpdateSubAccount(ctx *gin.Context, sessionId, passengerId string, request UpdateSubAccountRequest) (account postgress.User, err error) {
	logger.LogInfo("Request received in UpdateSubAccount", sessionId)

	if account, err = updateSubAccount(ctx, passengerId, request); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "sub account"))
		return
	}

	logger.LogInfo("Response returned from UpdateSubAccount", sessionId)

	return
}

// DeleteSubAccount removes a sub account for good. It comes off every active shift
// with its seats given back, its Pick & Drop memberships end, and its availability and
// shift requests are archived, exactly as for a passenger deleting their account.
func DeleteSubAccount(ctx *gin.Context, sessionId, passengerId, subAccountId string) (err error) {
	logger.LogInfo("Request received in DeleteSubAccount", sessionId)

	subAccount, err := getOwnSubAccount(ctx, passengerId, subAccountId)
	if err != nil {
		logger.LogError(sessionId, "failed to get the sub account error: "+err.Error())
		err = errors.New(constants.Sub_Account_Not_Found)
		return
	}

	if _, err = database.DeletePassenger(ctx, subAccount, passengerId); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "sub account"))
		return
	}

	logger.LogInfo("Response returned from DeleteSubAccount", sessionId)

	return
}
