package driver

import (
	"context"
	"errors"
	"fmt"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func mapVehicleData(request VehicleRegistrationRequest, driverId string) postgress.Vehicle {
	return postgress.Vehicle{
		ID:            database.GenerateUUID(),
		DriverId:      driverId,
		VehicleNumber: request.VehicleNumber,
		VehicleInfo:   request.VehicleInfo,
		NumberOfSeats: request.NumberOfSeats,
		HasAC:         request.HasAC,
		HasHeating:    request.HasHeating,
		Picture:       request.Picture,
		Status:        constants.Status_Active,
	}
}

func mapVehicleUpdateData(
	request VehicleUpdateRequest,
	existingVehicle postgress.Vehicle,
	driverId string,
) postgress.Vehicle {
	updated := existingVehicle

	// Only update if value is provided (non-empty)
	if request.VehicleNumber != "" {
		updated.VehicleNumber = request.VehicleNumber
	}

	if request.VehicleInfo != "" {
		updated.VehicleInfo = request.VehicleInfo
	}

	if request.NumberOfSeats > 0 {
		updated.NumberOfSeats = request.NumberOfSeats
	}

	// the comfort flags arrive as pointers, so switching one off is told apart from
	// simply not mentioning it
	if request.HasAC != nil {
		updated.HasAC = *request.HasAC
	}

	if request.HasHeating != nil {
		updated.HasHeating = *request.HasHeating
	}

	if request.Status != "" {
		updated.Status = request.Status
		if request.Status == constants.Status_InActive {
			updated.VehicleNumber = fmt.Sprintf("DEL_%v_%s", time.Now(), updated.VehicleNumber)
		}
	}

	return updated
}

func getActiveVehiclesByDriverId(orgCtx *gin.Context, driverId, status string) (vehicles []postgress.Vehicle, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Where(`driver_id = ?`, driverId)
	if !utils.IsStringEmpty(status) {
		query = query.Where(`status = ?`, status)
	}
	err = query.Find(&vehicles).Error
	return
}

func saveDriverPin(orgCtx *gin.Context, sessionId, driverId, pin string) (err error) {
	driver, err := database.GetActiveDriverById(orgCtx, driverId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	if !utils.IsStringEmpty(driver.Pin) {
		err = errors.New("pin in already set")
		logger.LogError(sessionId, err)
		return
	}

	excryptedPin, err := utils.HashPassword(sessionId, pin)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Invalid_Data, "pin")
		return
	}

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	if err := database.DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.DriverProfile{}).
		Where("user_id = ?", driver.ID).
		Updates(map[string]interface{}{
			"pin":        excryptedPin,
			"updated_at": time.Now(),
		}).Error; err != nil {

		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Failed_To_Do_Job, "add pin")
	}

	return
}

// init a db transaction saves vehicle
func saveVehicleInfo(orgCtx *gin.Context, sessionId, driverId string, request VehicleRegistrationRequest) (vehicleId string, err error) {
	logger.LogInfo("Request received in saveVehicleInfo", sessionId)

	// Begin a new transaction
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	tx := database.DatabaseConn.Postgres.WithContext(ctx).Begin()

	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	if err = database.ClaimVehiclePlate(tx, utils.VehicleNumberKey(request.VehicleNumber), request.VehicleNumber, ""); err != nil {
		tx.Rollback()
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Registeration_Failed, "vehicle"))
		return
	}

	// Save the vehicle
	vehicle := mapVehicleData(request, driverId)
	if err = tx.Create(&vehicle).Error; err != nil {
		logger.LogError(sessionId, err)
		tx.Rollback() // Roll back the transaction if there is an error
		err = fmt.Errorf(constants.Registeration_Failed, "vehicle")
		return
	}
	vehicleId = vehicle.ID

	// Commit the transaction if all operations succeed
	if err = tx.Commit().Error; err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Unknown_Error)
		return
	}

	logger.LogInfo("Response returned from saveVehicleInfo", sessionId)

	return vehicleId, nil
}

func updateVehicleInfo(orgCtx *gin.Context, sessionId, driverId string, request VehicleUpdateRequest) error {
	logger.LogInfo("Request received in updateVehicleInfo", sessionId)

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	tx := database.DatabaseConn.Postgres.WithContext(ctx).Begin()

	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var existingVehicle postgress.Vehicle
	if err := tx.Where(
		"id = ? AND driver_id = ? AND status = ?",
		request.VehicleId,
		driverId,
		constants.Status_Active,
	).First(&existingVehicle).Error; err != nil {
		tx.Rollback()
		logger.LogError(sessionId, err)
		return errors.New(constants.Vehicle_Not_Found)
	}

	if request.VehicleNumber != "" {
		if err := database.ClaimVehiclePlate(tx, utils.VehicleNumberKey(request.VehicleNumber), request.VehicleNumber, request.VehicleId); err != nil {
			tx.Rollback()
			return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "vehicle"))
		}
	}

	// Archive and delete if vehicle is being inactivated
	if request.Status == constants.Status_InActive {
		////////// PICK & DROP TIES //////////
		// retiring the vehicle deletes the row outright, so an active shift still
		// running on it would be left pointing at nothing
		_, activeShifts, countErr := database.CountActiveShiftAssignments(tx, "", []string{request.VehicleId})
		if countErr != nil {
			tx.Rollback()
			logger.LogError(sessionId, countErr)
			return errors.New(constants.General_Error)
		}

		if activeShifts > 0 {
			tx.Rollback()
			err := fmt.Errorf(constants.On_Active_Shifts, "This vehicle is", activeShifts)
			logger.LogError(sessionId, err)
			return err
		}

		// retiring it would delete its rides, and riders holding seats on one would lose
		// them without a word
		if err := database.RefuseBookedRides(tx, "vehicle_id", request.VehicleId, "This vehicle has"); err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "vehicle"))
		}

		// the service it was offered to stops counting on it
		if err := database.EndOpenMemberships(tx, &postgress.PickDropVehicle{}, "vehicle_id", request.VehicleId, driverId); err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}

		////////// DELETE TEMPLATES //////////
		var templates []postgress.RideTemplate
		err := tx.Where("vehicle_id = ?", request.VehicleId).Find(&templates).Error
		if err != nil {
			tx.Rollback()
			return err
		}

		for _, template := range templates {
			if err := tx.Delete(&postgress.RideTemplate{}, "id = ?", template.ID).Error; err != nil {
				tx.Rollback()
				return errors.New(constants.General_Error)
			}
		}

		////// DELETE RIDES //////
		var rides []postgress.Ride
		err = tx.Where("vehicle_id = ? AND is_active = ?", request.VehicleId, true).Find(&rides).Error
		if err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return fmt.Errorf(constants.Update_Failed, "vehicle")
		}

		rideIds := make([]string, 0, len(rides))
		for _, ride := range rides {
			rideIds = append(rideIds, ride.ID)
		}

		endedChats, err := database.ArchiveRideChats(tx, rideIds, constants.Chat_Archive_Cancelled)
		if err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}

		for _, ride := range rides {
			delRide := postgress.DELRide{
				ID:                   ride.ID,
				DriverID:             ride.DriverID,
				VehicleID:            ride.VehicleID,
				StartDatetime:        ride.StartDatetime,
				EstimatedEndDatetime: ride.EstimatedEndDatetime,
				NumberOfSeats:        ride.NumberOfSeats,
				SeatsTaken:           ride.SeatsTaken,
				StartLocation:        ride.StartLocation,
				EndLocation:          ride.EndLocation,
				RoutePoints:          ride.RoutePoints,
				Fare:                 ride.Fare,
				RouteDetails:         ride.RouteDetails,
				IsActive:             false,
				ParentRideId:         ride.ParentRideId,
				Code:                 ride.Code,
				CreatedAt:            ride.CreatedAt,
				UpdatedAt:            time.Now(),
			}

			if err := tx.Create(&delRide).Error; err != nil {
				tx.Rollback()
				return errors.New(constants.General_Error)
			}

			if err := tx.Delete(&postgress.Ride{}, "id = ?", ride.ID).Error; err != nil {
				tx.Rollback()
				return errors.New(constants.General_Error)
			}
		}

		///// DELETE VEHICLE /////
		delVehicle := postgress.DELVehicle{
			ID:            existingVehicle.ID,
			DriverId:      existingVehicle.DriverId,
			VehicleNumber: fmt.Sprintf("DEL_%s_%s", existingVehicle.VehicleNumber, time.Now().Format("20060102150405.000000000")),
			VehicleInfo:   existingVehicle.VehicleInfo,
			Status:        constants.Status_InActive,
			CreatedAt:     existingVehicle.CreatedAt,
			UpdatedAt:     time.Now(),
		}

		if err := tx.Create(&delVehicle).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return fmt.Errorf(constants.Update_Failed, "vehicle")
		}

		if err := tx.Delete(&postgress.Vehicle{}, "id = ?", existingVehicle.ID).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return fmt.Errorf(constants.Update_Failed, "vehicle")
		}

		if err := tx.Commit().Error; err != nil {
			logger.LogError(sessionId, err)
			return errors.New(constants.Unknown_Error)
		}

		database.PublishRideChatsEnded(sessionId, endedChats)

		logger.LogInfo("Response returned from updateVehicleInfo", sessionId)
		return nil
	}

	// an active shift holds the seat count of its vehicle, so the vehicle can never
	// drop below the passengers such a shift already carries, and every active shift
	// on it takes the new count with it
	if request.NumberOfSeats > 0 && request.NumberOfSeats != existingVehicle.NumberOfSeats {
		var carried int
		if err := tx.Model(&postgress.Shift{}).
			Where("vehicle_id = ?", request.VehicleId).
			Where("status = ?", constants.Shift_Status_Active).
			Select("COALESCE(MAX(occupied_seats), 0)").
			Scan(&carried).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}

		if request.NumberOfSeats < carried {
			tx.Rollback()
			err := fmt.Errorf("an active shift carries %d passenger(s) in this vehicle, it cannot drop to %d seat(s)", carried, request.NumberOfSeats)
			logger.LogError(sessionId, err)
			return err
		}

		if err := tx.Model(&postgress.Shift{}).
			Where("vehicle_id = ?", request.VehicleId).
			Where("status = ?", constants.Shift_Status_Active).
			Update("seat_capacity", request.NumberOfSeats).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}
	}

	// a shift is named after its vehicle, so a renamed vehicle renames its active
	// shifts and the trips they have not made yet
	if request.VehicleNumber != "" && request.VehicleNumber != existingVehicle.VehicleNumber {
		if err := tx.Model(&postgress.Shift{}).
			Where("vehicle_id = ?", request.VehicleId).
			Where("status = ?", constants.Shift_Status_Active).
			Update("name", request.VehicleNumber).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}

		if err := tx.Model(&postgress.ShiftOccurrence{}).
			Where("vehicle_id = ?", request.VehicleId).
			Where("status = ?", constants.Occurrence_Status_Scheduled).
			Where("starts_at > ?", database.BusinessNowMinute()).
			Updates(map[string]interface{}{
				"shift_name":     request.VehicleNumber,
				"vehicle_number": request.VehicleNumber,
			}).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}
	}

	// Normal update
	updatedVehicle := mapVehicleUpdateData(request, existingVehicle, driverId)
	updatedVehicle.ID = existingVehicle.ID
	updatedVehicle.CreatedAt = existingVehicle.CreatedAt

	if err := tx.Model(&existingVehicle).Updates(updatedVehicle).Error; err != nil {
		tx.Rollback()
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Update_Failed, "vehicle")
	}

	// updating from a struct skips false values, so switching a comfort flag off
	// has to be written explicitly or the vehicle would keep claiming it
	comfortUpdates := map[string]interface{}{}
	if request.HasAC != nil {
		comfortUpdates["has_ac"] = *request.HasAC
	}
	if request.HasHeating != nil {
		comfortUpdates["has_heating"] = *request.HasHeating
	}

	if len(comfortUpdates) > 0 {
		if err := tx.Model(&postgress.Vehicle{}).Where("id = ?", existingVehicle.ID).Updates(comfortUpdates).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return fmt.Errorf(constants.Update_Failed, "vehicle")
		}
	}

	if err := tx.Commit().Error; err != nil {
		logger.LogError(sessionId, err)
		return errors.New(constants.Unknown_Error)
	}

	logger.LogInfo("Response returned from updateVehicleInfo", sessionId)
	return nil
}

func mapRating(request RateDriverRequest) postgress.PassengerRating {
	return postgress.PassengerRating{
		ID:                    database.GenerateUUID(),
		DriverID:              request.DriverId,
		RideID:                request.RideId,
		PassengerMobileNumber: request.MobileNumber,
	}
}

func updateRating(orgCtx *gin.Context, driverId, updatedRating, updatedCount string) (err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	if err = database.DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.DriverProfile{}).
		Where("user_id = ?", driverId).
		Updates(map[string]interface{}{
			"rating":          updatedRating,
			"number_of_votes": updatedCount,
			"updated_at":      time.Now(),
		}).Error; err != nil {
		return
	}

	return
}

func calculateRating(sessionId string, oldAverage float64, oldCount int, newRating float64) (newAverage float64, newCount int) {
	newAverage = (oldAverage*float64(oldCount) + newRating) / float64(oldCount+1)
	newCount = oldCount + 1
	logger.LogDebug("Response returned from calculateRating", sessionId, fmt.Sprintf("new rating: %v, new count: %v", newAverage, newCount))
	return
}

// getDriverDetails reads the driving side of one account: the person from users and
// the pin and rating from the profile that only exists while they drive.
func getDriverDetails(orgCtx *gin.Context, driverId string) (response postgress.DriverDetails, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).
		Table("users AS drivers").
		Select(`
			drivers.id,
			vehicles.id AS vehicle_id,
			COALESCE(drivers.mobile, '') AS driver_mobile,
			drivers.name AS driver_name,
			COALESCE(driver_profiles.rating, '') AS rating,
			COALESCE(driver_profiles.verified, false) AS verified,
			CASE
				WHEN driver_profiles.pin IS NOT NULL AND driver_profiles.pin <> '' THEN true
				ELSE false
			END AS has_pin
		`).
		Joins("JOIN user_roles ON user_roles.user_id = drivers.id AND user_roles.role = ?", constants.Role_Driver).
		Joins("LEFT JOIN driver_profiles ON driver_profiles.user_id = drivers.id").
		Joins("LEFT JOIN vehicles ON drivers.id = vehicles.driver_id").
		Where("drivers.id = ?", driverId).
		Scan(&response).Error

	return
}

func getActiveDriverAndVehicles(orgCtx *gin.Context, sessionId, driverId, status string) (vehicles []postgress.Vehicle, err error) {
	logger.LogInfo("Request recevied in getActiveDriverAndVehicles", sessionId)
	logger.LogDebug("Request recevied in getActiveDriverAndVehicles", sessionId, fmt.Sprintf("driverId: %s, status: %s", driverId, status))

	var driver postgress.UserAccount
	driver, err = database.GetActiveDriverById(orgCtx, driverId)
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

	vehicles, err = getActiveVehiclesByDriverId(orgCtx, driverId, status)
	if err != nil {
		logger.LogError(sessionId, "get vehicle error: "+err.Error())
		err = errors.New(constants.Vehicle_Not_Found)
		return
	}

	logger.LogInfo("Response returned from getActiveDriverAndVehicles", sessionId)
	return
}

func validatePin(orgCtx *gin.Context, sessionId string, driver postgress.UserAccount, pin string) bool {
	driverPin := driver.Pin
	if utils.IsStringEmpty(driverPin) {
		// a credential check, not a status check: an inactive driver still has to prove
		// their pin to reactivate their own profile, so this must not filter by status
		driver, err := database.GetDriverById(orgCtx, driver.ID)
		if err != nil {
			logger.LogError(sessionId, err)
			err = fmt.Errorf(constants.Invalid_Data, "pin")
			return false
		}
		if utils.IsStringEmpty(driver.Pin) {
			err = errors.New("please set pin for driver " + driver.ID)
			logger.LogError(sessionId, err)
			return false
		}
		driverPin = driver.Pin
	}

	if err := utils.ComparePassword(driverPin, pin); err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Invalid_Data, "pin")
		return false
	}

	logger.LogDebug("pin is valid", sessionId, driver.ID)

	return true
}

func bookRide(orgCtx *gin.Context, sessionId, driverID string, request BookSeatRequest) (string, error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	var uuid string
	tx := database.DatabaseConn.Postgres.WithContext(ctx).Begin()

	result := tx.Exec(`
		UPDATE rides
		SET seats_taken = seats_taken + $1
		WHERE id = $2
		  AND driver_id = $3
		  AND is_active = true
		  AND seats_taken + $1 <= number_of_seats
	`, request.Seats, request.RideId, driverID)

	if result.Error != nil {
		tx.Rollback()
		return uuid, result.Error
	}

	if result.RowsAffected == 0 {
		tx.Rollback()
		return uuid, constants.Refuse(constants.Ride_Not_Bookable_Driver)
	}

	if err := database.RefuseRepeatBooking(tx, request.RideId, request.MobileNumber); err != nil {
		tx.Rollback()
		return uuid, err
	}

	uuid = fmt.Sprintf("SS-%s", database.GenerateUUID())
	if err := tx.Create(&postgress.RideBooking{
		ID:           database.GenerateUUID(),
		RideID:       request.RideId,
		BookingID:    uuid,
		MobileNumber: request.MobileNumber,
		Name:         request.Name,
		Seats:        request.Seats,
	}).Error; err != nil {
		logger.LogError(sessionId, err)
		tx.Rollback()
		return uuid, fmt.Errorf(constants.Registeration_Failed, "driver")
	}

	if err := database.OpenRideChat(tx, request.RideId); err != nil {
		logger.LogError(sessionId, err)
		tx.Rollback()
		return uuid, fmt.Errorf(constants.Registeration_Failed, "driver")
	}

	posted, err := database.PostBookedInquiryMessages(tx, request.RideId, request.MobileNumber, request.Name)
	if err != nil {
		logger.LogError(sessionId, err)
		tx.Rollback()
		return uuid, fmt.Errorf(constants.Registeration_Failed, "driver")
	}

	if err = tx.Commit().Error; err == nil {
		utils.DeliverBookedInquiryMessages(sessionId, posted)
	}

	return uuid, err
}

func unBookRide(orgCtx *gin.Context, sessionId, driverID string, request BookSeatRequest) error {
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	tx := database.DatabaseConn.Postgres.WithContext(ctx).Begin()

	var booking postgress.RideBooking

	err := tx.Where(
		"ride_id = ? AND mobile_number = ?",
		request.RideId,
		request.MobileNumber,
	).First(&booking).Error

	if err != nil {
		tx.Rollback()
		return fmt.Errorf("booking not found")
	}

	result := tx.Delete(&booking)

	if result.Error != nil {
		tx.Rollback()
		return result.Error
	}

	result = tx.Exec(`
		UPDATE rides
		SET seats_taken = seats_taken - $1
		WHERE id = $2
		  AND driver_id = $3
		  AND is_active = true
		  AND seats_taken >= $1
	`, booking.Seats, request.RideId, driverID)

	if result.Error != nil {
		tx.Rollback()
		return result.Error
	}

	if result.RowsAffected == 0 {
		tx.Rollback()
		return fmt.Errorf("ride not found or cannot unbook seats")
	}

	return tx.Commit().Error
}

func getBookedSeatsByRideID(orgCtx *gin.Context, driverID, rideID string) ([]postgress.RideBooking, error) {
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var owned int64
	if err := db.Model(&postgress.Ride{}).Where("id = ? AND driver_id = ?", rideID, driverID).Count(&owned).Error; err != nil {
		return nil, err
	}
	if owned == 0 {
		return nil, gorm.ErrRecordNotFound
	}

	var bookings []postgress.RideBooking

	err := db.
		Model(&postgress.RideBooking{}).
		Where("ride_id = ?", rideID).
		Order("name ASC").
		Find(&bookings).Error

	if err != nil {
		return nil, err
	}

	return bookings, nil
}

func reserveRideBooking(orgCtx *gin.Context, sessionId, bookingID, driverID string) error {
	logger.LogInfo("Request received in reserveRideBooking", sessionId)
	logger.LogDebug("Request received in reserveRideBooking", sessionId, fmt.Sprintf("booking id: %s, driver id: %s", bookingID, driverID))

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	result := database.DatabaseConn.Postgres.WithContext(ctx).Exec(`
		UPDATE ride_bookings rb
		SET reserved = true,
		    updated_at = NOW()
		FROM rides r
		WHERE rb.ride_id = r.id
		  AND rb.booking_id = $1
		  AND r.driver_id = $2
		  AND r.is_active = true
	`, bookingID, driverID)
	if result.Error != nil {
		logger.LogError(sessionId, result.Error)
		return result.Error
	}

	if result.RowsAffected == 0 {
		err := fmt.Errorf("booking not found")
		logger.LogError(sessionId, err)
		return err
	}

	logger.LogInfo("Response returned from reserveRideBooking", sessionId)

	return nil
}

func countRides(ctx *gin.Context, driverID string) (int64, error) {
	var count int64

	err := database.DatabaseConn.Postgres.
		WithContext(ctx).
		Model(&postgress.Ride{}).
		Where("driver_id = ?", driverID).
		Count(&count).Error
	if err != nil {
		return 0, err
	}

	return count, nil
}

func countVehicles(ctx *gin.Context, driverID string) (int64, error) {
	var count int64

	err := database.DatabaseConn.Postgres.
		WithContext(ctx).
		Model(&postgress.Vehicle{}).
		Where("driver_id = ?", driverID).
		Count(&count).Error
	if err != nil {
		return 0, err
	}

	return count, nil
}

// a driver's setting belongs to the driver, who is reached through the fcm of their login
func mapNotificationSetting(driverId string, request NotificationSettingsRequest) postgress.PlaceNotificationSetting {
	return postgress.PlaceNotificationSetting{
		ID:       database.GenerateUUID(),
		UserType: constants.Role_Driver,
		UserId:   driverId,
		Enabled:  request.Enabled,
		Places:   request.Places,
	}
}

// setWeeklyTips switches the weekly nudge on or off on the driver's profile, and
// returns false when the account holds no driver profile.
func setWeeklyTips(orgCtx *gin.Context, driverId string, enabled bool) (found bool, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	result := database.DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.DriverProfile{}).
		Where("user_id = ?", driverId).
		Update("weekly_tips_off", !enabled)

	return result.RowsAffected > 0, result.Error
}

// getWeeklyTips says whether the driver still gets the weekly nudge, on unless they
// turned it off.
func getWeeklyTips(orgCtx *gin.Context, driverId string) (enabled bool, found bool, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	var profiles []postgress.DriverProfile
	err = database.DatabaseConn.Postgres.WithContext(ctx).
		Select("user_id", "weekly_tips_off").
		Where("user_id = ?", driverId).
		Limit(1).
		Find(&profiles).Error
	if err != nil || len(profiles) == 0 {
		return false, false, err
	}

	return !profiles[0].WeeklyTipsOff, true, nil
}

// getDriverRatings reads one page of the reviews a driver received, newest first, with
// the ride's route or the shift's name to say what each was for.
func getDriverRatings(orgCtx *gin.Context, driverId string, page int) (ratings []postgress.DriverRatingDetails, totalRows int64, err error) {
	limit := configuration.ConfigurationData.PageSize
	offset := (page - 1) * limit

	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).
		Table("driver_ratings").
		Joins("LEFT JOIN rides ON driver_ratings.source = ? AND rides.id = driver_ratings.trip_id", constants.Rating_Source_Ride).
		Joins("LEFT JOIN shift_occurrences ON driver_ratings.source = ? AND shift_occurrences.id = driver_ratings.trip_id", constants.Rating_Source_Shift).
		Where("driver_ratings.driver_id = ? AND driver_ratings.hidden = ?", driverId, false)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(`
			driver_ratings.id,
			driver_ratings.source,
			driver_ratings.rating,
			driver_ratings.comment,
			driver_ratings.created_at,
			COALESCE(shift_occurrences.shift_name, rides.start_location || ' to ' || rides.end_location, '') AS trip_name,
			COALESCE(shift_occurrences.occurrence_date, SUBSTRING(rides.start_datetime FROM 1 FOR 10), '') AS trip_date
		`).
		Order("driver_ratings.created_at DESC, driver_ratings.id").
		Limit(limit).
		Offset(offset).
		Find(&ratings).Error

	return
}

// refuseTakenPlate refuses a plate another live vehicle already has, early and cheaply.
// database.ClaimVehiclePlate makes the same check again inside the write, under a
// lock, for two spellings of one plate sent at the same moment.
func refuseTakenPlate(ctx *gin.Context, sessionId, number, exceptId string) error {
	taken, err := database.VehicleNumberTaken(ctx, utils.VehicleNumberKey(number), exceptId)
	if err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
	}

	if taken {
		return fmt.Errorf(constants.Vehicle_Number_Taken, number)
	}

	return nil
}

// getDashboard reads everything the dashboard shows: every count in one query, then the
// ride and the trip next in line, the driver's rating and their latest reviews. Ride
// times are PKT text, YYYY-MM-DD HH:MM:SS, so they compare as text.
func getDashboard(orgCtx *gin.Context, driverId string) (data dashboardData, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	now := database.BusinessNow()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, constants.Business_Location)
	nextMonth := monthStart.AddDate(0, 1, 0)

	data.Today = now.Format(constants.Date_Layout)
	data.Month = now.Format(constants.Month_Layout)
	data.Now = now.Format(constants.DateTimeLayout)
	nowText := data.Now

	if err = db.Raw(`
		SELECT
			(SELECT COUNT(*) FROM rides WHERE driver_id = @driver AND is_active
				AND start_datetime <= @now AND estimated_end_datetime > @now) AS in_progress,
			(SELECT COUNT(*) FROM rides WHERE driver_id = @driver AND is_active AND start_datetime > @now) AS upcoming,
			(SELECT COUNT(*) FROM rides WHERE driver_id = @driver
				AND start_datetime >= @todayStart AND start_datetime < @tomorrowStart) AS today,
			(SELECT COALESCE(SUM(number_of_seats), 0) FROM rides WHERE driver_id = @driver AND is_active
				AND start_datetime > @now) AS seats_offered,
			(SELECT COALESCE(SUM(seats_taken), 0) FROM rides WHERE driver_id = @driver AND is_active
				AND start_datetime > @now) AS seats_booked,
			(SELECT COUNT(*) FROM ride_bookings JOIN rides ON rides.id = ride_bookings.ride_id
				WHERE rides.driver_id = @driver AND rides.is_active AND NOT ride_bookings.reserved) AS bookings_to_confirm,
			(SELECT COUNT(*) FROM ride_requests WHERE is_active AND start_datetime > @now) AS open_ride_requests,
			(SELECT COUNT(*) FROM rides WHERE driver_id = @driver AND NOT is_active
				AND start_datetime >= @monthStart AND start_datetime <= @now) AS completed_rides,
			(SELECT COUNT(*) FROM del_rides WHERE driver_id = @driver
				AND start_datetime >= @monthStart AND start_datetime < @nextMonth) AS cancelled_rides,
			(SELECT COALESCE(SUM(seats_taken), 0) FROM rides WHERE driver_id = @driver
				AND start_datetime >= @monthStart AND start_datetime <= @now) AS seats_sold,
			(SELECT COALESCE(SUM(seats_taken * fare), 0) FROM rides WHERE driver_id = @driver
				AND start_datetime >= @monthStart AND start_datetime <= @now) AS estimated_fares,
			(SELECT COUNT(*) FROM vehicles WHERE driver_id = @driver AND status = @active) AS active_vehicles,
			(SELECT COUNT(*) FROM shifts WHERE driver_id = @driver AND status = @active) AS active_shifts,
			(SELECT COUNT(*) FROM shift_occurrences WHERE driver_id = @driver AND occurrence_date = @today) AS trips_today,
			(SELECT COUNT(*) FROM shift_occurrences WHERE driver_id = @driver AND occurrence_date = @today
				AND status = @completed) AS completed_today,
			(SELECT COUNT(*) FROM shift_occurrences WHERE driver_id = @driver AND status = @inTransit) AS in_transit,
			(SELECT COUNT(*) FROM shift_occurrences WHERE driver_id = @driver AND status = @completed
				AND occurrence_date >= @monthDate AND occurrence_date < @nextMonthDate) AS completed_trips,
			(SELECT COUNT(*) FROM shift_occurrences WHERE driver_id = @driver AND status = @missed
				AND occurrence_date >= @monthDate AND occurrence_date < @nextMonthDate) AS missed_trips,
			(SELECT COUNT(*) FROM pick_drop_driver_payments WHERE driver_id = @driver
				AND acknowledgement = @ackPending) AS to_acknowledge,
			(SELECT COALESCE(SUM(amount), 0) FROM pick_drop_driver_payments WHERE driver_id = @driver
				AND acknowledgement = @ackPending) AS to_acknowledge_amount,
			(SELECT COALESCE(SUM(amount), 0) FROM pick_drop_driver_payments WHERE driver_id = @driver
				AND acknowledgement = @ackReceived AND paid_at >= @monthTime AND paid_at < @nextMonthTime) AS received_this_month,
			(SELECT COALESCE(ROUND(AVG(rating)::numeric, 1), 0) FROM driver_ratings WHERE driver_id = @driver
				AND created_at >= @since) AS recent_average,
			(SELECT COUNT(*) FROM driver_ratings WHERE driver_id = @driver AND created_at >= @since) AS recent_count
	`, map[string]interface{}{
		"driver":        driverId,
		"now":           nowText,
		"todayStart":    data.Today + " 00:00:00",
		"tomorrowStart": database.AddDays(data.Today, 1) + " 00:00:00",
		"monthStart":    monthStart.Format(constants.DateTimeLayout),
		"nextMonth":     nextMonth.Format(constants.DateTimeLayout),
		"monthDate":     monthStart.Format(constants.Date_Layout),
		"nextMonthDate": nextMonth.Format(constants.Date_Layout),
		"monthTime":     monthStart,
		"nextMonthTime": nextMonth,
		"today":         data.Today,
		"active":        constants.Status_Active,
		"completed":     constants.Occurrence_Status_Completed,
		"missed":        constants.Occurrence_Status_Missed,
		"inTransit":     constants.Occurrence_Status_In_Transit,
		"ackPending":    constants.Payment_Ack_Pending,
		"ackReceived":   constants.Payment_Ack_Received,
		"since":         now.AddDate(0, 0, -constants.Dashboard_Rating_Days),
	}).Scan(&data.Counts).Error; err != nil {
		return
	}

	// the ride under way, or else the next one, whichever ends first of those not over
	var rides []dashboardRideRow
	if err = db.Table("rides").
		Joins("LEFT JOIN vehicles ON vehicles.id = rides.vehicle_id").
		Select(`rides.id, rides.start_datetime, rides.estimated_end_datetime, rides.start_location,
			rides.end_location, rides.number_of_seats, rides.seats_taken, rides.fare,
			COALESCE(vehicles.vehicle_number, '') AS vehicle_number`).
		Where("rides.driver_id = ?", driverId).
		Where("rides.is_active").
		Where("rides.estimated_end_datetime > ?", nowText).
		Order("rides.start_datetime, rides.id").
		Limit(1).
		Find(&rides).Error; err != nil {
		return
	}
	if len(rides) > 0 {
		data.NextRide = &rides[0]
	}

	// the trip under way comes first, then the next one still to be driven
	var trips []postgress.ShiftOccurrence
	if err = db.Where("driver_id = ?", driverId).
		Where("status IN ?", []string{constants.Occurrence_Status_Scheduled, constants.Occurrence_Status_In_Transit}).
		Order(fmt.Sprintf("CASE WHEN status = '%s' THEN 0 ELSE 1 END, starts_at, id", constants.Occurrence_Status_In_Transit)).
		Limit(1).
		Find(&trips).Error; err != nil {
		return
	}
	if len(trips) > 0 {
		data.NextTrip = &trips[0]
	}

	if data.Driver, err = database.GetDriverById(orgCtx, driverId); err != nil {
		return
	}

	if err = pendingBookingsQuery(db, driverId).
		Order("rides.start_datetime, ride_bookings.created_at, ride_bookings.id").
		Limit(constants.Bulk_Request_Max_Len).
		Pluck("ride_bookings.booking_id", &data.PendingBookingIds).Error; err != nil {
		return
	}

	data.Reviews, _, err = getDriverRatings(orgCtx, driverId, 1)
	if len(data.Reviews) > constants.Dashboard_Recent_Reviews {
		data.Reviews = data.Reviews[:constants.Dashboard_Recent_Reviews]
	}

	return
}

// pendingBookingsQuery is the bookings on the driver's active rides they have not
// reserved yet, with the ride and its vehicle joined in.
func pendingBookingsQuery(db *gorm.DB, driverId string) *gorm.DB {
	return db.Table("ride_bookings").
		Joins("JOIN rides ON rides.id = ride_bookings.ride_id").
		Joins("LEFT JOIN vehicles ON vehicles.id = rides.vehicle_id").
		Where("rides.driver_id = ?", driverId).
		Where("rides.is_active").
		Where("NOT ride_bookings.reserved")
}

// getPendingBookings reads one page of the bookings waiting to be reserved, the ride
// that starts soonest first.
func getPendingBookings(orgCtx *gin.Context, driverId string, page int) (rows []pendingBookingRow, totalRows int64, err error) {
	limit := configuration.ConfigurationData.PageSize
	offset := (page - 1) * limit

	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := pendingBookingsQuery(database.DatabaseConn.Postgres.WithContext(ctx), driverId)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(`
			ride_bookings.booking_id,
			ride_bookings.name,
			ride_bookings.mobile_number,
			ride_bookings.seats,
			rides.id AS ride_id,
			rides.start_datetime,
			rides.start_location,
			rides.end_location,
			COALESCE(vehicles.vehicle_number, '') AS vehicle_number`).
		Order("rides.start_datetime, ride_bookings.created_at, ride_bookings.id").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error

	return
}

// reserveBookings reserves several bookings of the driver's active rides at once. The
// bookings are locked first, so a booking reserved by another call at the same moment
// comes back skipped rather than reserved twice. One that is not on an active ride of
// this driver is skipped as not found, whoever it belongs to.
func reserveBookings(orgCtx *gin.Context, driverId string, bookingIds []string) (applied, skipped []ReserveBookingResult, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var found []struct {
			BookingID string
			Reserved  bool
		}
		if e := tx.Table("ride_bookings").
			Joins("JOIN rides ON rides.id = ride_bookings.ride_id").
			Select("ride_bookings.booking_id, ride_bookings.reserved").
			Where("rides.driver_id = ?", driverId).
			Where("rides.is_active").
			Where("ride_bookings.booking_id IN ?", bookingIds).
			Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "ride_bookings"}}).
			Find(&found).Error; e != nil {
			return e
		}

		reserved := map[string]bool{}
		for _, row := range found {
			reserved[row.BookingID] = row.Reserved
		}

		applied, skipped = nil, nil
		eligible := []string{}
		for _, id := range bookingIds {
			already, ok := reserved[id]
			switch {
			case !ok:
				skipped = append(skipped, ReserveBookingResult{BookingId: id, Reason: constants.Booking_Not_Found})
			case already:
				skipped = append(skipped, ReserveBookingResult{BookingId: id, Reason: constants.Booking_Already_Reserved})
			default:
				eligible = append(eligible, id)
				applied = append(applied, ReserveBookingResult{BookingId: id, Applied: true})
			}
		}

		if len(eligible) == 0 {
			return nil
		}

		return tx.Model(&postgress.RideBooking{}).
			Where("booking_id IN ?", eligible).
			Updates(map[string]interface{}{"reserved": true, "updated_at": time.Now()}).Error
	})

	return
}

// swapVehiclePicture points a vehicle of this driver at a new picture and returns the
// one it had, so the caller deletes that file only once the row has changed.
func swapVehiclePicture(orgCtx *gin.Context, driverId, vehicleId, path string) (old string, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var vehicle postgress.Vehicle
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND driver_id = ?", vehicleId, driverId).Take(&vehicle).Error; err != nil {
			return err
		}

		old = vehicle.Picture

		return tx.Model(&postgress.Vehicle{}).Where("id = ?", vehicleId).Update("picture", path).Error
	})

	return
}
