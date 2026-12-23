package passenger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func getRideRequestFromQuery(orgCtx *gin.Context, sessionId string) GetRideRequest {
	logger.LogInfo("Request received in getRideRequestFromQuery", sessionId)

	request := GetRideRequest{
		StartDatetime:        orgCtx.Query("startDatetime"),
		EstimatedEndDatetime: orgCtx.Query("estimatedEndDatetime"),
		StartLocation:        orgCtx.Query("startLocation"),
		EndLocation:          orgCtx.Query("endLocation"),
	}

	logger.LogInfo("Response returned from getRideRequestFromQuery", sessionId)
	logger.LogDebug("Response returned from getRideRequestFromQuery", sessionId, request)

	return request
}

// bookRide books the seats when the code is right and the ride can take them.
// wrongCode says the ride is there and the code given was not its code, which is the
// one refusal that counts against the ride's code attempts.
func bookRide(orgCtx *gin.Context, sessionId string, request BookSeatRequest) (bookingId string, wrongCode bool, err error) {
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	tx := database.DatabaseConn.Postgres.WithContext(ctx).Begin()

	result := tx.Exec(`
		UPDATE rides
		SET seats_taken = seats_taken + ?
		WHERE id = ?
		  AND code = ?
		  AND is_active = true
		  AND seats_taken + ? <= number_of_seats
		  AND `+database.DriveableRide("rides.driver_id")+`
	`,
		request.Seats,
		request.RideId,
		request.Code,
		request.Seats,
	)

	if result.Error != nil {
		tx.Rollback()
		return bookingId, false, result.Error
	}

	if result.RowsAffected == 0 {
		// a wrong code, a full ride and one that is gone or whose driver cannot drive all
		// look the same to the rider, who is told it cannot be booked rather than that
		// something failed, so the refusal never says whether the code was right. Only
		// the attempt counting needs to know.
		if e := tx.Raw(`SELECT code <> ? FROM rides WHERE id = ?`, request.Code, request.RideId).Scan(&wrongCode).Error; e != nil {
			logger.LogError(sessionId, e)
		}
		tx.Rollback()
		return bookingId, wrongCode, constants.Refuse(constants.Ride_Not_Bookable)
	}

	if err = database.RefuseRepeatBooking(tx, request.RideId, request.MobileNumber); err != nil {
		tx.Rollback()
		return bookingId, false, err
	}

	bookingId = fmt.Sprintf("SS-%s", database.GenerateUUID())
	if err = tx.Create(&postgress.RideBooking{
		ID:           database.GenerateUUID(),
		BookingID:    bookingId,
		RideID:       request.RideId,
		MobileNumber: request.MobileNumber,
		Name:         request.Name,
		Seats:        request.Seats,
	}).Error; err != nil {
		logger.LogError(sessionId, err)
		tx.Rollback()
		return bookingId, false, fmt.Errorf(constants.Registeration_Failed, "booking")
	}

	if err = database.OpenRideChat(tx, request.RideId); err != nil {
		logger.LogError(sessionId, err)
		tx.Rollback()
		return bookingId, false, fmt.Errorf(constants.Registeration_Failed, "booking")
	}

	// whoever had asked the driver about this ride before booking it is told in that chat
	posted, err := database.PostBookedInquiryMessages(tx, request.RideId, request.MobileNumber, request.Name)
	if err != nil {
		logger.LogError(sessionId, err)
		tx.Rollback()
		return bookingId, false, fmt.Errorf(constants.Registeration_Failed, "booking")
	}

	if err = tx.Commit().Error; err == nil {
		utils.DeliverBookedInquiryMessages(sessionId, posted)
	}

	return bookingId, false, err
}

func mapRideRequest(request RideRequest) postgress.RideRequest {
	return postgress.RideRequest{
		ID:                   database.GenerateUUID(),
		StartDatetime:        request.StartDatetime,
		EstimatedEndDatetime: request.EstimatedEndDatetime,
		NumberOfSeats:        request.NumberOfSeats,
		StartLocation:        request.StartLocation,
		EndLocation:          request.EndLocation,
		RouteDetails:         request.RouteDetails,
		ContactNumber:        request.ContactNumber,
		IsActive:             true,
	}
}

// a passenger has no account, the setting belongs to the device and carries its fcm
func mapNotificationSetting(request NotificationSettingsRequest) postgress.PlaceNotificationSetting {
	return postgress.PlaceNotificationSetting{
		ID:       database.GenerateUUID(),
		UserType: constants.Role_Passenger,
		UserId:   request.DeviceId,
		FCM:      request.FCM,
		Enabled:  request.Enabled,
		Places:   request.Places,
	}
}

func getFilterAndPaginateRideRequests(
	orgCtx *gin.Context,
	page int,
	startTime,
	endTime,
	startLoc,
	endLoc string,
) (rides []postgress.RideRequest, totalPages int, err error) {
	// 1. Setup pagination variables
	pageSize := configuration.ConfigurationData.PageSize
	if pageSize <= 0 {
		pageSize = 10 // Fallback default
	}
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * pageSize

	// 2. Manage context with timeout
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	// 3. Build the base query
	query := database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.RideRequest{}).Where("is_active = ?", true)

	// 4. Apply conditional location filters (ILIKE)
	if startLoc = strings.TrimSpace(startLoc); startLoc != "" {
		query = query.Where("start_location ILIKE ?", utils.LikeTerm(startLoc))
	}
	if endLoc = strings.TrimSpace(endLoc); endLoc != "" {
		query = query.Where("end_location ILIKE ?", utils.LikeTerm(endLoc))
	}

	// 5. Apply conditional date/time filters
	startTime = strings.TrimSpace(startTime)
	endTime = strings.TrimSpace(endTime)

	if startTime != "" && endTime != "" {
		query = query.Where("start_datetime >= ? AND estimated_end_datetime <= ?", startTime, endTime)
	} else if startTime != "" {
		query = query.Where("start_datetime >= ?", startTime)
	} else if endTime != "" {
		query = query.Where("estimated_end_datetime <= ?", endTime)
	}

	// 6. Get total count using a session clone to avoid polluting the execution query
	var totalRows int64
	err = query.Session(&gorm.Session{}).Count(&totalRows).Error
	if err != nil {
		return nil, 0, err
	}

	// 7. Execute paginated query
	err = query.
		Order("start_datetime ASC, id").
		Limit(pageSize).
		Offset(offset).
		Find(&rides).
		Error
	if err != nil {
		return nil, 0, err
	}

	// 8. Calculate total pages
	totalPages = int(math.Ceil(float64(totalRows) / float64(pageSize)))
	if totalPages == 0 {
		totalPages = 1
	}

	return rides, totalPages, nil
}

func getRideRequestByID(orgCtx *gin.Context, rideRequestID string) (postgress.RideRequest, error) {
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	var rideRequest postgress.RideRequest

	err := database.DatabaseConn.Postgres.
		WithContext(ctx).
		Where("is_active = ?", true).
		First(&rideRequest, "id = ?", rideRequestID).
		Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return rideRequest, fmt.Errorf("ride request not found")
		}
		return rideRequest, err
	}

	return rideRequest, nil
}

// saveAvailability replaces the days it is given in one transaction: the day rows are
// upserted in one statement on the unique (passenger, day) index, and the places of
// those days are rewritten with one delete and one insert.
func saveAvailability(orgCtx *gin.Context, sessionId, passengerId string, days []AvailabilityDay) (err error) {
	logger.LogInfo("Request received in saveAvailability", sessionId)

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	rows := make([]postgress.PassengerAvailability, 0, len(days))
	dayNumbers := make([]int, 0, len(days))
	locations := []postgress.PassengerAvailabilityLocation{}

	for _, day := range days {
		rows = append(rows, postgress.PassengerAvailability{
			ID:          database.GenerateUUID(),
			PassengerID: passengerId,
			DayOfWeek:   day.DayOfWeek,
			IsRequired:  day.IsRequired,
		})
		dayNumbers = append(dayNumbers, day.DayOfWeek)

		for index, location := range day.Locations {
			locations = append(locations, postgress.PassengerAvailabilityLocation{
				ID:          database.GenerateUUID(),
				PassengerID: passengerId,
				DayOfWeek:   day.DayOfWeek,
				Sequence:    index + 1,
				Location:    strings.TrimSpace(location.Location),
				Lat:         location.Lat,
				Lng:         location.Lng,
				Time:        location.Time,
			})
		}
	}

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "passenger_id"}, {Name: "day_of_week"}},
			DoUpdates: clause.AssignmentColumns([]string{"is_required", "updated_at"}),
		}).Create(&rows).Error; e != nil {
			return e
		}

		if e := tx.Where("passenger_id = ?", passengerId).
			Where("day_of_week IN ?", dayNumbers).
			Delete(&postgress.PassengerAvailabilityLocation{}).Error; e != nil {
			return e
		}

		if len(locations) == 0 {
			return nil
		}

		return tx.Create(&locations).Error
	})

	logger.LogInfo("Response returned from saveAvailability", sessionId)

	return
}

func getAvailability(orgCtx *gin.Context, passengerId string) (days []postgress.PassengerAvailability, locations []postgress.PassengerAvailabilityLocation, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if err = db.Where("passenger_id = ?", passengerId).Order("day_of_week ASC").Find(&days).Error; err != nil {
		return
	}

	err = db.Where("passenger_id = ?", passengerId).Order("day_of_week ASC, sequence ASC").Find(&locations).Error

	return
}

// checkRideRateable returns the driver of the ride when this passenger booked a seat
// on it and it has started, and refuses otherwise.
func checkRideRateable(orgCtx *gin.Context, rideId, mobile string) (driverId string, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	var ride postgress.Ride
	if err = database.DatabaseConn.Postgres.WithContext(ctx).Where("id = ?", rideId).First(&ride).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", constants.Refuse(fmt.Sprintf(constants.Not_Found, "ride"))
		}
		return
	}

	var booked int64
	if err = database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.RideBooking{}).
		Where("ride_id = ?", rideId).
		Where("mobile_number = ?", mobile).
		Count(&booked).Error; err != nil {
		return
	}
	if booked == 0 {
		return "", constants.Refuse(constants.Rating_Not_On_Ride)
	}

	start, err := time.ParseInLocation(constants.DateTimeLayout, ride.StartDatetime, constants.Business_Location)
	if err != nil {
		return
	}
	if start.After(time.Now()) {
		return "", constants.Refuse(constants.Rating_Trip_Not_Started)
	}

	return ride.DriverID, nil
}

////////////////////////////// SUB ACCOUNTS //////////////////////////////

// lockedAccount reads an account and holds its row until the transaction ends, so two
// requests changing the same parent's sub accounts at once take turns and the limit
// cannot be passed by racing them.
func lockedAccount(tx *gorm.DB, userId string) (user postgress.User, err error) {
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", userId).Take(&user).Error

	return
}

// setAccountType switches the account type of a passenger. A type that can have sub
// accounts is open to anybody holding the passenger role, which the route already
// guarantees, and going back to standard is refused while any sub account is left,
// because they would be left managed by nobody.
func setAccountType(orgCtx context.Context, passengerId, accountType string) (err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		user, err := lockedAccount(tx, passengerId)
		if err != nil {
			return err
		}

		if user.AccountType == accountType {
			return nil
		}

		if user.ParentID != nil {
			return utils.Refuse(constants.Sub_Account_Cannot_Do)
		}

		var subAccounts int64
		if err = tx.Model(&postgress.User{}).Where("parent_id = ?", passengerId).Count(&subAccounts).Error; err != nil {
			return err
		}

		if subAccounts > 0 {
			return utils.Refuse(constants.Has_Sub_Accounts)
		}

		return tx.Model(&postgress.User{}).
			Where("id = ?", passengerId).
			Updates(map[string]interface{}{"account_type": accountType, "updated_at": time.Now()}).Error
	})
}

// unusablePassword is what a sub account holds in place of a password. It is the hash
// of random bytes nobody ever sees, so even if a number were later attached to the
// account there is no password that signs it in.
func unusablePassword(sessionId string) (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}

	return utils.HashPassword(sessionId, hex.EncodeToString(secret))
}

// createSubAccount makes a managed account under a parent, as one passenger user row
// of its own. It checks, with the parent's row held, that the parent's account type
// allows sub accounts, that the limit has not been reached and that the name is not
// already one of their sub accounts.
func createSubAccount(orgCtx context.Context, sessionId, parentId string, request CreateSubAccountRequest) (account postgress.User, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	password, err := unusablePassword(sessionId)
	if err != nil {
		return
	}

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		parent, err := lockedAccount(tx, parentId)
		if err != nil {
			return err
		}

		policy, ok := constants.SubAccountPolicyFor(parent.AccountType)
		if !ok || parent.ParentID != nil {
			return utils.Refuse(constants.Not_Parent_Account)
		}

		var existing []postgress.User
		if err = tx.Where("parent_id = ?", parentId).Find(&existing).Error; err != nil {
			return err
		}

		if len(existing) >= policy.Max {
			return utils.Refuse(fmt.Sprintf(constants.Sub_Account_Limit, parent.AccountType, policy.Max))
		}

		for _, other := range existing {
			if strings.EqualFold(other.Name, request.Name) {
				return utils.Refuse(fmt.Sprintf(constants.Sub_Account_Name_Taken, other.Name))
			}
		}

		account = postgress.User{
			ID:          database.GenerateUUID(),
			Name:        request.Name,
			Gender:      request.Gender.String(),
			Password:    password,
			Status:      constants.Status_Active,
			AccountType: policy.SubAccountType,
			ParentID:    &parentId,
			UpdateBy:    parentId,
		}
		if err = tx.Create(&account).Error; err != nil {
			return err
		}

		role := postgress.UserRole{
			ID:       database.GenerateUUID(),
			UserID:   account.ID,
			Role:     policy.Role,
			Status:   constants.Status_Active,
			UpdateBy: parentId,
		}
		if err = tx.Create(&role).Error; err != nil {
			return err
		}

		return database.SetRoleProfile(tx, account.ID, policy.Role)
	})

	return
}

// updateSubAccount renames a sub account or changes its gender. Only its parent can,
// and the new name has to be different from their other sub accounts.
func updateSubAccount(orgCtx context.Context, parentId string, request UpdateSubAccountRequest) (account postgress.User, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockedAccount(tx, parentId); err != nil {
			return err
		}

		var siblings []postgress.User
		if err := tx.Where("parent_id = ?", parentId).Find(&siblings).Error; err != nil {
			return err
		}

		found := false
		for _, sibling := range siblings {
			if sibling.ID == request.SubAccountId {
				found = true
				account = sibling
				continue
			}

			if strings.EqualFold(sibling.Name, request.Name) {
				return utils.Refuse(fmt.Sprintf(constants.Sub_Account_Name_Taken, sibling.Name))
			}
		}

		if !found {
			return utils.Refuse(constants.Sub_Account_Not_Found)
		}

		account.Name = request.Name
		account.Gender = request.Gender.String()
		account.UpdateBy = parentId

		return tx.Model(&postgress.User{}).
			Where("id = ?", account.ID).
			Updates(map[string]interface{}{
				"name":       account.Name,
				"gender":     account.Gender,
				"update_by":  parentId,
				"updated_at": time.Now(),
			}).Error
	})

	return
}

// getOwnSubAccount reads a sub account that belongs to this parent, switched on or not.
func getOwnSubAccount(orgCtx *gin.Context, parentId, subAccountId string) (account postgress.UserAccount, err error) {
	account, err = database.GetPassengerById(orgCtx, subAccountId)
	if err != nil {
		return
	}

	if account.ParentID != parentId {
		err = gorm.ErrRecordNotFound
	}

	return
}
