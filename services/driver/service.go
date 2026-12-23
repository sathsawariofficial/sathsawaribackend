package driver

import (
	"errors"
	"fmt"
	"gorm.io/gorm"
	"mime/multipart"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// DriverProfileInfo is the driving side of one account: the vehicle, the rating and
// whether the pin has been set. The account itself is read through /user/info.
func DriverProfileInfo(ctx *gin.Context, sessionId, driverId string) (driverDetails postgress.DriverDetails, err error) {
	logger.LogInfo("Request returned from DriverProfileInfo", sessionId)

	driverDetails, err = getDriverDetails(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, "error failed to get driver info: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	logger.LogInfo("Response returned from DriverProfileInfo", sessionId)

	return
}

// DeleteProfile gives up the driving role. It leaves the person behind it alone
// unless driving was the only thing they did here, which database.DeleteDriver
// decides, so somebody who also rides keeps their account and their trips.
func DeleteProfile(ctx *gin.Context, sessionId, driverId, pin string) (err error) {
	logger.LogInfo("Request returned from DeleteProfile", sessionId)
	logger.LogDebug("Request returned from DeleteProfile", sessionId, driverId)

	if !validatePin(ctx, sessionId, postgress.UserAccount{ID: driverId}, pin) {
		logger.LogError(sessionId, "error failed to validate pin")
		err = fmt.Errorf(constants.Invalid_Data, "pin")
		return
	}

	driver, err := database.GetActiveDriverById(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, "error failed to get driver status: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "find driver")
		return
	}

	if !strings.EqualFold(driver.RoleStatus, constants.Status_Active) {
		err = fmt.Errorf(constants.Failed_To_Do_Job, "delete the driver")
		logger.LogError(sessionId, "error failed to delete driver: "+err.Error())
		return
	}

	accountRemoved, err := database.DeleteDriver(ctx, driver, driverId)
	if err != nil {
		// a business rule turning this down says why, and the caller needs to hear it:
		// "you own an active Pick & Drop service" is something they can act on,
		// "failed to finish operation" is not
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "finish operation"))
		return
	}

	// only when driving was the last thing they did here, for the reason spelled out
	// in the passenger side of this
	if accountRemoved {
		if err = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, ctx.GetString(constants.Encrypted_User_KEY)); err != nil {
			logger.LogError(sessionId, "session deleted error: "+err.Error())
			err = nil
		}
	}

	logger.LogInfo("Response returned from DeleteProfile", sessionId)

	return
}

func SetDriverPin(ctx *gin.Context, sessionId, driverId, pin string) (err error) {
	logger.LogInfo("Request received in SetDriverPin", sessionId)

	err = saveDriverPin(ctx, sessionId, driverId, pin)
	if err != nil {
		logger.LogError(sessionId, "failed to set driver pin error: "+err.Error())
		return
	}

	driver, err := database.GetDriverById(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = nil
		return
	}

	message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PIN_CREATION, pin)
	utils.SendNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_PIN_CREATED, driverId, constants.NOTIFICATION_TITLE_PIN_CREATION, message, map[string]string{
		constants.SMS_KEY_MOBILE_NUMBER: driver.Mobile,
		constants.SMS_KEY_MESSAGE:       message,
	})

	logger.LogInfo("Response returned from SetDriverPin", sessionId)

	return
}

func RegisterVehicle(ctx *gin.Context, sessionId string, request VehicleRegistrationRequest) (vehicleId, otp string, err error) {
	logger.LogInfo("Request received in RegisterDriver", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	driver, err := database.GetActiveDriverById(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, "failed to get driver error: "+err.Error())
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	if !validatePin(ctx, sessionId, driver, request.Pin) {
		logger.LogError(sessionId, "error failed to validate pin")
		err = fmt.Errorf(constants.Invalid_Data, "pin")
		return
	}

	if err = refuseTakenPlate(ctx, sessionId, request.VehicleNumber, ""); err != nil {
		return
	}

	// Save the vehicle info in the database
	vehicleId, err = saveVehicleInfo(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "failed to create vehicle error: "+err.Error())
		return
	}

	logger.LogInfo("Response returned from RegisterDriver", sessionId)
	logger.LogDebug2("Response returned from RegisterDriver", sessionId, fmt.Sprintf("vehicleId: %v, driverId: %v", vehicleId, driverId))

	return
}

func RateDriver(ctx *gin.Context, sessionId string, request RateDriverRequest) (err error) {
	logger.LogInfo("Request returned from RateDriver", sessionId)
	// get the driver details from rideid  and save the number of persion who gave the review
	driver, err := database.GetActiveDriverById(ctx, request.DriverId)
	if err != nil {
		logger.LogError(sessionId, "get driver error: "+err.Error())
		err = errors.New(constants.Driver_Not_Found)
		return
	}
	if utils.IsStringEmpty(driver.ID) {
		logger.LogError(sessionId, "driver not found error")
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	rating, count := calculateRating(sessionId, utils.ToFloat64(driver.Rating), utils.ToInt(driver.NumberOfVotes), float64(request.Rating))
	updatedRating := fmt.Sprintf("%.2f", rating)
	logger.LogDebug("rating after 2 decimal places", sessionId, updatedRating)

	err = updateRating(ctx, request.DriverId, updatedRating, utils.ToString(count))
	if err != nil {
		logger.LogError(sessionId, "failed to update rating: %s"+err.Error())
		return
	}

	rideRating := mapRating(request)
	if err = database.DatabaseConn.Postgres.Create(&rideRating).Error; err != nil {
		logger.LogError(sessionId, "failed to save passanger rating error: "+err.Error())
		err = errors.New(constants.General_Error)
		return
	}

	logger.LogInfo("Response returned from RateDriver", sessionId)

	return
}

func UpdateVehicle(ctx *gin.Context, sessionId string, request VehicleUpdateRequest) (err error) {
	logger.LogInfo("Request returned from UpdateVehicle", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	if !validatePin(ctx, sessionId, postgress.UserAccount{ID: driverId}, request.Pin) {
		logger.LogError(sessionId, "error failed to validate pin")
		err = fmt.Errorf(constants.Invalid_Data, "pin")
		return
	}

	if request.VehicleNumber != "" {
		if err = refuseTakenPlate(ctx, sessionId, request.VehicleNumber, request.VehicleId); err != nil {
			return
		}
	}

	// Save the vehicle info in the database
	err = updateVehicleInfo(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, "failed to update vehicle error: "+err.Error())
		return
	}

	logger.LogInfo("Response returned from UpdateVehicle", sessionId)
	logger.LogDebug2("Response returned from UpdateVehicle", sessionId, fmt.Sprintf("vehicleId: %v, driverId: %v", request.VehicleId, driverId))

	return
}

func GetVehicles(ctx *gin.Context, sessionId, driverId, status string) (vehicles []postgress.Vehicle, err error) {
	logger.LogInfo("Request received in GetVehicles", sessionId)

	vehicles, err = getActiveDriverAndVehicles(ctx, sessionId, driverId, status)
	if err != nil {
		logger.LogError(sessionId, "get vehicle error: "+err.Error())
		return
	}

	if len(vehicles) == 0 {
		logger.LogInfo(sessionId, "no vehicles found")
		err = errors.New(constants.Vehicle_Not_Found)
		return
	}

	logger.LogInfo("Response returned from GetVehicles", sessionId)
	logger.LogDebug2("Response returned from GetVehicles", sessionId, vehicles)

	return
}

func ChangePin(ctx *gin.Context, sessionId, driverId string, request ChangePinRequest) (otp string, err error) {
	logger.LogInfo("Request received in ChangePin", sessionId)

	// make sure driver exist
	driver, err := database.GetActiveDriverById(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, "get driver error: "+err.Error())
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	err = utils.ComparePassword(driver.Pin, request.OldPin)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Invalid_Data, "existing Pin")
		return
	}

	// save the Pin
	excryptedNewPin, err := utils.HashPassword(sessionId, request.NewPin)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Unable_To_Do_Job, "change Pin")
		return
	}

	// send otp
	otp, err = utils.SendOTP(ctx, sessionId, driver.Mobile, constants.UPDATE_PIN_OPERATION)
	if err != nil {
		logger.LogError(sessionId, "failed to send otp: "+err.Error())
		if !errors.Is(err, utils.ErrTooManyAttempts) {
			err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		}
		return
	}

	err = redis.SetRedisValueTTL(database.DatabaseConn.RedisConn, utils.PendingKey(driver.Mobile, constants.UPDATE_PIN_OPERATION), excryptedNewPin, time.Duration(configuration.ConfigurationData.Database.Redis.TTL)*time.Second)
	if err != nil {
		logger.LogError(sessionId, "pasword not found in cache error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	logger.LogInfo("Response returned from ChangePin", sessionId)
	logger.LogDebug2("Response returned from ChangePin", sessionId, otp)

	return
}

func ForgotPin(ctx *gin.Context, sessionId, mobileNumber string) (otp string, err error) {
	logger.LogInfo("Request received in ForgotPin", sessionId)

	// make sure driver exist
	driver, err := utils.GetDriver(ctx, mobileNumber)
	if err != nil {
		logger.LogError(sessionId, "get driver error: "+err.Error())
		// NOTE: we dont want to let the people know weather a number actuly exist or not
		err = nil
		return
	}
	if utils.IsStringEmpty(driver.ID) {
		logger.LogError(sessionId, "driver not found error")
		err = errors.New(constants.Unknown_Error)
		return
	}

	// send otp
	otp, err = utils.SendOTP(ctx, sessionId, driver.Mobile, constants.FORGOT_PIN_OPERATION)
	if err != nil {
		logger.LogError(sessionId, "failed to send otp: "+err.Error())
		if !errors.Is(err, utils.ErrTooManyAttempts) {
			err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		}
		return
	}

	logger.LogInfo("Response returned from ForgotPin", sessionId)
	logger.LogDebug2("Response returned from ForgotPin", sessionId, otp)

	return
}

func BookSeat(ctx *gin.Context, sessionId, driverId string, request BookSeatRequest) (uuid string, err error) {
	logger.LogInfo("Request returned from BookSeat", sessionId)

	if request.IsBook {
		if uuid, err = bookRide(ctx, sessionId, driverId, request); err != nil {
			err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "book the seat"))
			return
		}
	} else {
		if err = unBookRide(ctx, sessionId, driverId, request); err != nil {
			logger.LogError(sessionId, "failed to unbook ride error: "+err.Error())
			err = fmt.Errorf(constants.Failed_To_Do_Job, "unbook the seat")
			return
		}
	}

	logger.LogInfo("Response returned from BookSeat", sessionId)

	return
}

// GetBookedSeat lists the bookings of one of the driver's own rides. The names and
// numbers on a booking belong to the people riding, so another driver is told the
// ride does not exist rather than shown them.
func GetBookedSeat(ctx *gin.Context, sessionId, driverId, rideId string) (bookings []postgress.RideBooking, err error) {
	logger.LogInfo("Request returned from GetBookedSeat", sessionId)

	if bookings, err = getBookedSeatsByRideID(ctx, driverId, rideId); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = errors.New(constants.Ride_Not_Yours)
			return
		}
		logger.LogError(sessionId, "failed to book ride error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the bookings")
		return
	}

	logger.LogInfo("Response returned from GetBookedSeat", sessionId)

	return
}

func ReserveSeat(ctx *gin.Context, sessionId, bookingID, driverID string) (err error) {
	logger.LogInfo("Request returned from ReserveSeat", sessionId)
	logger.LogDebug("Request received in ReserveSeat", sessionId, fmt.Sprintf("booking id: %s, driver id: %s", bookingID, driverID))

	if err = reserveRideBooking(ctx, sessionId, bookingID, driverID); err != nil {
		logger.LogError(sessionId, "failed to reserve seat error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "reserve seat")
		return
	}

	logger.LogInfo("Response returned from ReserveSeat", sessionId)

	return
}

// CancelSeat lets a driver cancel a booking on one of their own rides. The rider is told
// when they have the app, and the seats are free to book again.
func CancelSeat(ctx *gin.Context, sessionId, bookingId, driverId string) (err error) {
	logger.LogInfo("Request received in CancelSeat", sessionId)

	cancelled, err := database.CancelRideBooking(ctx, bookingId, "", driverId)
	if err != nil {
		logger.LogError(sessionId, "failed to cancel seat error: "+err.Error())
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf(constants.Not_Found, "booking")
		}
		return fmt.Errorf(constants.Failed_To_Do_Job, "cancel the seat")
	}

	// a rider who booked by number alone has no app to be told on
	if rider, e := database.GetUserByMobile(ctx, cancelled.MobileNumber); e == nil {
		utils.SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_SEAT_CANCELLED, rider.ID, constants.Role_Passenger,
			constants.NOTIFICATION_TITLE_SEAT_CANCELLED,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SEAT_CANCELLED_BY_DRIVER, cancelled.Seats, cancelled.StartLocation, cancelled.EndLocation, utils.DisplayDateTime(cancelled.StartDatetime)),
			map[string]string{constants.NOTIFICATION_KEY_RIDE_ID: cancelled.RideID})
	}

	logger.LogInfo("Response returned from CancelSeat", sessionId)

	return nil
}

// SaveNotificationSettings keeps the places a driver wants to hear about, replacing
// whatever they saved before.
func SaveNotificationSettings(ctx *gin.Context, sessionId, driverId string, request NotificationSettingsRequest) (setting postgress.PlaceNotificationSetting, err error) {
	logger.LogInfo("Request received in SaveNotificationSettings", sessionId)

	setting = mapNotificationSetting(driverId, request)
	if err = database.SavePlaceNotificationSetting(ctx, &setting); err != nil {
		logger.LogError(sessionId, "failed to save notification settings error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "save the notification settings")
		return
	}

	logger.LogInfo("Response returned from SaveNotificationSettings", sessionId)

	return
}

// GetNotificationSettings returns what a driver saved, switched off with no places when
// they never saved anything.
func GetNotificationSettings(ctx *gin.Context, sessionId, driverId string) (setting postgress.PlaceNotificationSetting, err error) {
	logger.LogInfo("Request received in GetNotificationSettings", sessionId)

	if setting, err = database.GetPlaceNotificationSetting(ctx, constants.Role_Driver, driverId); err != nil {
		logger.LogError(sessionId, "failed to get notification settings error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the notification settings")
		return
	}

	logger.LogInfo("Response returned from GetNotificationSettings", sessionId)

	return
}

// SaveWeeklyTips turns the weekly "post a ride" nudge on or off for a driver.
func SaveWeeklyTips(ctx *gin.Context, sessionId, driverId string, enabled bool) (err error) {
	logger.LogInfo("Request received in SaveWeeklyTips", sessionId)

	found, err := setWeeklyTips(ctx, driverId, enabled)
	if err != nil {
		logger.LogError(sessionId, "failed to save weekly tips error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "save the weekly tips setting")
		return
	}
	if !found {
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	logger.LogInfo("Response returned from SaveWeeklyTips", sessionId)

	return
}

// GetWeeklyTips says whether a driver still gets the weekly nudge.
func GetWeeklyTips(ctx *gin.Context, sessionId, driverId string) (enabled bool, err error) {
	logger.LogInfo("Request received in GetWeeklyTips", sessionId)

	enabled, found, err := getWeeklyTips(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, "failed to get weekly tips error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the weekly tips setting")
		return
	}
	if !found {
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	logger.LogInfo("Response returned from GetWeeklyTips", sessionId)

	return
}

// GetDriverRatings is the driver's average and the reviews it is made of, one page at a
// time. The average also counts votes from before reviews were kept, so it can be
// drawn from more votes than there are reviews listed.
func GetDriverRatings(ctx *gin.Context, sessionId, driverId string, page int) (resp DriverRatingsResponse, err error) {
	logger.LogInfo("Request received in GetDriverRatings", sessionId)

	driver, err := database.GetDriverById(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, "get driver error: "+err.Error())
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	rows, totalRows, err := getDriverRatings(ctx, driverId, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the ratings error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the ratings")
		return
	}

	resp = ratingsResp(driver, rows, totalRows)

	logger.LogInfo("Response returned from GetDriverRatings", sessionId)

	return
}

// GetDashboard is the driver's dashboard tab: their rides, the Pick & Drop trips they
// drive, what owners paid them, their rating, and what is waiting on them.
func GetDashboard(ctx *gin.Context, sessionId, driverId string) (resp utils.APIResponse, err error) {
	logger.LogInfo("Request received in GetDashboard", sessionId)

	data, err := getDashboard(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, "failed to read the dashboard error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the dashboard")
		return
	}

	resp = dashboardResp(data)

	logger.LogInfo("Response returned from GetDashboard", sessionId)

	return
}

// GetPendingBookings lists the bookings on the driver's active rides still waiting to
// be reserved.
func GetPendingBookings(ctx *gin.Context, sessionId, driverId string, page int) (resp utils.APIResponse, err error) {
	logger.LogInfo("Request received in GetPendingBookings", sessionId)

	rows, totalRows, err := getPendingBookings(ctx, driverId, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the pending bookings error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the bookings")
		return
	}

	resp = pendingBookingsResp(rows, totalRows)

	logger.LogInfo("Response returned from GetPendingBookings", sessionId)

	return
}

// ReserveBookings reserves several bookings at once. One that cannot be reserved comes
// back skipped with the reason, and the rest are still reserved.
func ReserveBookings(ctx *gin.Context, sessionId, driverId string, request ReserveBookingsRequest) (resp utils.APIResponse, err error) {
	logger.LogInfo("Request received in ReserveBookings", sessionId)

	applied, skipped, err := reserveBookings(ctx, driverId, request.BookingIds)
	if err != nil {
		logger.LogError(sessionId, "failed to reserve the bookings error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "reserve the bookings")
		return
	}

	resp = reserveBookingsResp(applied, skipped)

	logger.LogInfo("Response returned from ReserveBookings", sessionId)

	return
}

////////////////////////////// VERIFICATION //////////////////////////////

// ApplyForVerification opens a request for the verified badge. An admin answers it, and
// the driver is told when they do.
func ApplyForVerification(ctx *gin.Context, sessionId, driverId string, request VerificationApplyRequest) (resp utils.APIResponse, err error) {
	logger.LogInfo("Request received in ApplyForVerification", sessionId)

	if _, err = database.GetActiveDriverById(ctx, driverId); err != nil {
		logger.LogError(sessionId, "failed to get the driver error: "+err.Error())
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	created, err := database.CreateVerificationRequest(ctx, driverId, constants.Role_Driver, request.Kind, request.Message)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "apply for verification"))
		return
	}

	logger.LogInfo("Response returned from ApplyForVerification", sessionId)

	return verificationStatusResp(false, nil, &created, "Verification requested"), nil
}

// GetVerification says whether the driver is verified and what became of their
// latest request.
func GetVerification(ctx *gin.Context, sessionId, driverId string) (resp utils.APIResponse, err error) {
	logger.LogInfo("Request received in GetVerification", sessionId)

	verified, verifiedAt, latest, err := database.GetVerificationStatus(ctx, driverId, constants.Role_Driver)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the verification"))
		return
	}

	logger.LogInfo("Response returned from GetVerification", sessionId)

	return verificationStatusResp(verified, verifiedAt, latest, ""), nil
}

// WithdrawVerification takes back a request nobody has answered yet.
func WithdrawVerification(ctx *gin.Context, sessionId, driverId, requestId string) (resp utils.APIResponse, err error) {
	logger.LogInfo("Request received in WithdrawVerification", sessionId)

	if err = database.WithdrawVerificationRequest(ctx, driverId, constants.Role_Driver, requestId); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "withdraw the verification request"))
		return
	}

	verified, verifiedAt, latest, err := database.GetVerificationStatus(ctx, driverId, constants.Role_Driver)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the verification"))
		return
	}

	logger.LogInfo("Response returned from WithdrawVerification", sessionId)

	return verificationStatusResp(verified, verifiedAt, latest, "Verification request withdrawn"), nil
}

// SetVehiclePicture keeps a new picture as the car's, replacing the one it had. It asks
// for the pin like every other change to a vehicle does.
func SetVehiclePicture(ctx *gin.Context, sessionId, vehicleId, pin string, header *multipart.FileHeader) (picture string, err error) {
	logger.LogInfo("Request received in SetVehiclePicture", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	if !validatePin(ctx, sessionId, postgress.UserAccount{ID: driverId}, pin) {
		logger.LogError(sessionId, "error failed to validate pin")
		err = fmt.Errorf(constants.Invalid_Data, "pin")
		return
	}

	path, err := utils.SaveImage(constants.Media_Vehicles, header)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	old, err := swapVehiclePicture(ctx, driverId, vehicleId, path)
	if err != nil {
		logger.LogError(sessionId, err)
		utils.DeleteImage(path)
		err = errors.New(constants.Vehicle_Not_Found)
		return
	}

	utils.DeleteImage(old)

	return utils.MediaURL(path), nil
}

func UploadVerificationDocument(ctx *gin.Context, sessionId, driverId, requestId, label string, header *multipart.FileHeader) (items []VerificationDocumentItem, err error) {
	logger.LogInfo("Request received in UploadVerificationDocument", sessionId)

	file, err := utils.SavePrivateImage(constants.Media_KYC, header)
	if err != nil {
		return
	}

	documents, err := database.AddVerificationDocument(ctx, driverId, requestId, label, file)
	if err != nil {
		utils.DeletePrivateImage(file)
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "save the document"))
		return
	}

	items = []VerificationDocumentItem{}
	for _, document := range documents {
		items = append(items, VerificationDocumentItem{ID: document.ID, Label: document.Label, UploadedAt: document.UploadedAt})
	}

	return
}
