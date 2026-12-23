package database

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/logger"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

////////////////////////////// IDENTITY //////////////////////////////

// UserAccountQuery reads a user in one of their roles, together with that role's own
// table where it has one. It is the single place that knows identity is spread over
// users, user_roles and the profile tables, so a role gaining a table of its own is
// one more left join here and nothing anywhere else.
func UserAccountQuery(db *gorm.DB, role string) *gorm.DB {
	return db.Table("users").
		Select(`users.id AS id,
			COALESCE(users.mobile, '') AS mobile,
			users.name AS name,
			users.gender AS gender,
			users.password AS password,
			users.status AS status,
			user_roles.role AS role,
			user_roles.status AS role_status,
			COALESCE(driver_profiles.pin, '') AS pin,
			COALESCE(driver_profiles.rating, '') AS rating,
			COALESCE(driver_profiles.number_of_votes, '') AS number_of_votes,
			COALESCE(driver_profiles.verified, false) AS verified,
			COALESCE(admin_profiles.username, '') AS username,
			COALESCE(admin_profiles.admin_role, '') AS admin_role,
			users.created_at AS created_at,
			users.account_type AS account_type,
			COALESCE(users.parent_id, '') AS parent_id`).
		Joins("JOIN user_roles ON user_roles.user_id = users.id AND user_roles.role = ?", role).
		Joins("LEFT JOIN driver_profiles ON driver_profiles.user_id = users.id").
		Joins("LEFT JOIN admin_profiles ON admin_profiles.user_id = users.id")
}

// GetUserAccount reads the person behind an id in the role they are acting in. It
// returns gorm.ErrRecordNotFound when they hold no such role, which is how a
// passenger reaching a driver only api is turned away.
func GetUserAccount(orgCtx context.Context, userId, role string) (account postgress.UserAccount, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = UserAccountQuery(DatabaseConn.Postgres.WithContext(ctx), role).
		Where("users.id = ?", userId).
		Take(&account).Error

	return
}

// GetActiveUserAccount is GetUserAccount for somebody who is allowed to act right
// now: the account itself is active and so is the role they are acting in.
func GetActiveUserAccount(orgCtx context.Context, userId, role string) (account postgress.UserAccount, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = UserAccountQuery(DatabaseConn.Postgres.WithContext(ctx), role).
		Where("users.id = ?", userId).
		Where("users.status = ?", constants.Status_Active).
		Where("user_roles.status = ?", constants.Status_Active).
		Take(&account).Error

	return
}

// GetUserAccountByMobile is how a registration or a login finds somebody, since the
// mobile number is the one thing a person types that the platform knows them by.
func GetUserAccountByMobile(orgCtx context.Context, mobile, role string) (account postgress.UserAccount, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = UserAccountQuery(DatabaseConn.Postgres.WithContext(ctx), role).
		Where("users.mobile = ?", mobile).
		Take(&account).Error

	return
}

// GetActiveDriverById is GetActiveUserAccount for the role the ride share side of
// the product is written in terms of. It is kept as its own name because the caller
// reads better for it, not because drivers are looked up any differently.
func GetActiveDriverById(orgCtx *gin.Context, driverId string) (postgress.UserAccount, error) {
	return GetActiveUserAccount(orgCtx, driverId, constants.Role_Driver)
}

func GetDriverById(orgCtx *gin.Context, driverId string) (postgress.UserAccount, error) {
	return GetUserAccount(orgCtx, driverId, constants.Role_Driver)
}

func GetActivePassengerById(orgCtx *gin.Context, passengerId string) (postgress.UserAccount, error) {
	return GetActiveUserAccount(orgCtx, passengerId, constants.Role_Passenger)
}

func GetPassengerById(orgCtx *gin.Context, passengerId string) (postgress.UserAccount, error) {
	return GetUserAccount(orgCtx, passengerId, constants.Role_Passenger)
}

// GetUserById reads the account without asking which role it is being read in, for
// the places that only need the name and the number of whoever this is.
func GetUserById(orgCtx context.Context, userId string) (user postgress.User, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Where("id = ?", userId).Take(&user).Error

	return
}

// GetUserByMobile finds an account by its number whatever roles it holds, which is
// what registration needs: the number may already be here wearing another hat.
func GetUserByMobile(orgCtx context.Context, mobile string) (user postgress.User, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Where("mobile = ?", mobile).Take(&user).Error

	return
}

// GetUserRoles lists the roles an account holds, active or not. The token carries
// what this returns, so one signed in person reaches every side of the product they
// belong to without signing in again.
func GetUserRoles(orgCtx context.Context, userId string) (roles []postgress.UserRole, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).
		Where("user_id = ?", userId).
		Order("role").
		Find(&roles).Error

	return
}

// ActiveRoleNames is GetUserRoles reduced to the names of the roles the holder may
// actually act in, which is what goes into a token.
func ActiveRoleNames(orgCtx context.Context, userId string) (names []string, err error) {
	roles, err := GetUserRoles(orgCtx, userId)
	if err != nil {
		return
	}

	for _, role := range roles {
		if role.Status == constants.Status_Active {
			names = append(names, role.Role)
		}
	}

	return
}

// SetRoleProfile writes the row a role keeps its own columns in. A role with nothing
// of its own still gets a row, so that "does this profile exist" is never a question
// with a different answer per role.
func SetRoleProfile(tx *gorm.DB, userId, role string) error {
	switch role {
	case constants.Role_Driver:
		return tx.Clauses(clause.OnConflict{DoNothing: true}).
			Create(&postgress.DriverProfile{UserID: userId}).Error
	case constants.Role_Passenger:
		return tx.Clauses(clause.OnConflict{DoNothing: true}).
			Create(&postgress.PassengerProfile{UserID: userId}).Error
	default:
		return nil
	}
}

// DeleteRoleProfile takes that row away again when the role is given up.
func DeleteRoleProfile(tx *gorm.DB, userId, role string) error {
	switch role {
	case constants.Role_Driver:
		return tx.Where("user_id = ?", userId).Delete(&postgress.DriverProfile{}).Error
	case constants.Role_Passenger:
		return tx.Where("user_id = ?", userId).Delete(&postgress.PassengerProfile{}).Error
	case constants.Role_Admin:
		return tx.Where("user_id = ?", userId).Delete(&postgress.AdminProfile{}).Error
	case constants.Role_Agent:
		return tx.Where("user_id = ?", userId).Delete(&postgress.AgentProfile{}).Error
	default:
		return nil
	}
}

// ActivateUserRole switches a role on once the number behind it has been proved, and
// brings the account itself out of pending with it. An account is only ever pending
// while its very first role is waiting, so the two go together.
//
// It lives here rather than in a service because two of them need it: the identity
// service on registration, and the otp verification when the code comes back.
//
// restarted holds the columns a registration begun again asked for, nil when there was
// none. They are written only while the account is not working, so they can never
// replace the password of one somebody is using.
func ActivateUserRole(orgCtx context.Context, mobile, role string, restarted map[string]interface{}) error {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	return DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user postgress.User
		if err := tx.Where("mobile = ?", mobile).Take(&user).Error; err != nil {
			return err
		}

		changes := map[string]interface{}{"status": constants.Status_Active, "updated_at": time.Now()}
		if user.Status != constants.Status_Active {
			for column, value := range restarted {
				changes[column] = value
			}
		}

		if err := tx.Model(&postgress.User{}).Where("id = ?", user.ID).Updates(changes).Error; err != nil {
			return err
		}

		result := tx.Model(&postgress.UserRole{}).
			Where("user_id = ? AND role = ? AND NOT suspended", user.ID, role).
			Updates(map[string]interface{}{"status": constants.Status_Active, "updated_at": time.Now()})

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected == 0 {
			return RoleUnchangedError(tx, user.ID, role)
		}

		return nil
	})
}

// RoleUnchangedError says why a write that skips suspended roles touched nothing:
// either an admin suspended the role, or the account does not hold it.
func RoleUnchangedError(tx *gorm.DB, userId, role string) error {
	var suspended int64
	if err := tx.Model(&postgress.UserRole{}).
		Where("user_id = ? AND role = ? AND suspended", userId, role).
		Count(&suspended).Error; err != nil {
		return err
	}

	if suspended > 0 {
		return constants.Refuse(fmt.Sprintf(constants.Role_Suspended, role))
	}

	return gorm.ErrRecordNotFound
}

// SetUserPassword writes the one password an account has. There is no longer a
// driver password and a passenger password to keep apart: the same person signing in
// on either side signs in with this.
func SetUserPassword(orgCtx context.Context, mobile, hashedPassword string) error {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	result := DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.User{}).
		Where("mobile = ?", mobile).
		Updates(map[string]interface{}{"password": hashedPassword, "updated_at": time.Now()})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

// SetDriverPin writes the pin, which unlike the password belongs to the driving role
// rather than to the account, so it goes into the driver profile.
func SetDriverPin(orgCtx context.Context, mobile, hashedPin string) error {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	result := DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.DriverProfile{}).
		Where("user_id IN (?)", DatabaseConn.Postgres.
			Model(&postgress.User{}).Select("id").Where("mobile = ?", mobile)).
		Updates(map[string]interface{}{"pin": hashedPin, "updated_at": time.Now()})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

// GetUserFCM reads the device a user hears on. A sub account has no device of its own,
// so what is meant for it reaches the phone of the parent that manages it.
func GetUserFCM(orgCtx context.Context, id string) (userFCM postgress.UserFCM, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).
		Where(`user_id = COALESCE((SELECT parent_id FROM users WHERE id = ?), ?)`, id, id).
		Find(&userFCM).Error
	return
}

// GetSubAccountLabel returns the name of a user when they are a sub account, and an
// empty string for everybody else. A notification for a sub account lands on its
// parent's phone, so it is labelled with whose it is.
func GetSubAccountLabel(orgCtx context.Context, id string) (label string) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.User{}).
		Where("id = ? AND parent_id IS NOT NULL", id).
		Pluck("name", &label)

	return
}

func parentIdOf(user postgress.User) string {
	if user.ParentID == nil {
		return ""
	}

	return *user.ParentID
}

// GetManagedSubAccount reads one sub account of a parent who is allowed to act as it
// right now: it has to be theirs, and both the account and its role have to be active.
// It returns gorm.ErrRecordNotFound for anybody else's, which is how a parent naming
// somebody else's child is turned away.
func GetManagedSubAccount(orgCtx context.Context, parentId, subAccountId string) (account postgress.UserAccount, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = UserAccountQuery(DatabaseConn.Postgres.WithContext(ctx), constants.Role_Passenger).
		Where("users.id = ?", subAccountId).
		Where("users.parent_id = ?", parentId).
		Where("users.status = ?", constants.Status_Active).
		Where("user_roles.status = ?", constants.Status_Active).
		Take(&account).Error

	return
}

// GetSubAccounts lists every sub account a parent has, oldest first.
func GetSubAccounts(orgCtx context.Context, parentId string) (accounts []postgress.UserAccount, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = UserAccountQuery(DatabaseConn.Postgres.WithContext(ctx), constants.Role_Passenger).
		Where("users.parent_id = ?", parentId).
		Order("users.created_at ASC").
		Scan(&accounts).Error

	return
}

func GetSMSFCM(orgCtx *gin.Context) (smsfcm postgress.SMSFCM, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Find(&smsfcm).Limit(1).Error
	return
}

func GetAllNotificationByUserId(orgCtx *gin.Context, userId string, page int) (notifications []postgress.NotificationRequest, totalRows int64, err error) {
	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	baseQuery := DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.NotificationRequest{}).
		Where("user_id = ?", userId)

	// Count total rows BEFORE applying limit/offset
	err = baseQuery.Count(&totalRows).Error
	if err != nil {
		return
	}

	// Apply pagination
	err = baseQuery.
		Limit(pageSize).
		Offset(offset).
		Order("created_at DESC"). // usually needed for notifications
		Find(&notifications).Error

	return
}

func GetAnnouncements(orgCtx *gin.Context, page int) (announcements []postgress.AnnouncementRequests, totalRows int64, err error) {
	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	baseQuery := DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.AnnouncementRequests{}).
		Where("scheduled_at IS NULL OR scheduled_at <= ?", time.Now())

	// Count total rows BEFORE applying limit/offset
	err = baseQuery.Count(&totalRows).Error
	if err != nil {
		return
	}

	// Apply pagination
	err = baseQuery.
		Limit(pageSize).
		Offset(offset).
		Order("created_at DESC").
		Find(&announcements).Error

	return
}

func SaveMissingLocation(orgCtx context.Context, request postgress.MissingLocations) (err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Create(&request).Error
	return
}

// checkDriverPickDropTies stops a driver being deleted out from under Pick & Drop. A
// service with a deleted owner would have nobody able to run it, and a shift whose
// driver or vehicle no longer exists would strand its passengers, so both are
// refused and the caller is told what to sort out first.
func checkDriverPickDropTies(ctx context.Context, driverId string) error {
	db := DatabaseConn.Postgres.WithContext(ctx)

	var ownedServices int64
	if err := db.Model(&postgress.PickDropService{}).
		Where("owner_driver_id = ?", driverId).
		Where("status = ?", constants.Status_Active).
		Count(&ownedServices).Error; err != nil {
		return err
	}

	if ownedServices > 0 {
		return constants.Refuse(constants.Owner_Cannot_Give_Up_Driving)
	}

	var vehicleIds []string
	if err := db.Model(&postgress.Vehicle{}).Where("driver_id = ?", driverId).Pluck("id", &vehicleIds).Error; err != nil {
		return err
	}

	driverShifts, vehicleShifts, err := CountActiveShiftAssignments(db, driverId, vehicleIds)
	if err != nil {
		return err
	}

	if driverShifts > 0 {
		return constants.Refuse(fmt.Sprintf(constants.On_Active_Shifts, "This driver is", driverShifts))
	}

	if vehicleShifts > 0 {
		return constants.Refuse(fmt.Sprintf(constants.On_Active_Shifts, "A vehicle of this driver is", vehicleShifts))
	}

	return nil
}

// DriveableRide is the condition a ride's driver has to meet for the ride to be seen
// and booked: their driver role and their account are both active. A suspended driver,
// or one who switched driving off, keeps their rides, and they come back with the role.
func DriveableRide(driverColumn string) string {
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM user_roles AS ride_driver_roles
		JOIN users AS ride_driver_accounts ON ride_driver_accounts.id = ride_driver_roles.user_id
		WHERE ride_driver_roles.user_id = %s AND ride_driver_roles.role = '%s' AND ride_driver_roles.status = '%s'
		AND ride_driver_accounts.status = '%s')`, driverColumn, constants.Role_Driver, constants.Status_Active, constants.Status_Active)
}

// RefuseBookedRides turns down a deletion while a ride still to come or under way that
// it would take with it has seats booked, the same rule as cancelling that one ride.
// The rides are locked first so a booking cannot land between the check and the
// delete. column is the rides column the deletion is keyed on, never client input.
func RefuseBookedRides(tx *gorm.DB, column, id, subject string) error {
	var rides []postgress.Ride
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where(column+" = ?", id).
		Where("is_active = ?", true).
		Find(&rides).Error; err != nil {
		return err
	}

	booked := 0
	for _, ride := range rides {
		if ride.SeatsTaken > 0 {
			booked++
		}
	}

	if booked > 0 {
		return constants.Refuse(fmt.Sprintf(constants.Rides_Have_Bookings, subject, booked))
	}

	return nil
}

// RidesOnHold reads the riders with an account holding seats on a driver's rides still
// to come or under way, to be told the ride is on hold once the driver's role is
// switched off. A rider who booked by number alone has no app to hear it on.
func RidesOnHold(tx *gorm.DB, driverId string) (rides []RideOnHold, err error) {
	err = tx.Table("ride_bookings").
		Select("DISTINCT riders.id AS user_id, rides.id AS ride_id, rides.start_location, rides.end_location, rides.start_datetime").
		Joins("JOIN rides ON rides.id = ride_bookings.ride_id").
		Joins("JOIN users AS riders ON riders.mobile = ride_bookings.mobile_number").
		Joins("JOIN user_roles AS rider_roles ON rider_roles.user_id = riders.id AND rider_roles.role = ? AND rider_roles.status = ?",
			constants.Role_Passenger, constants.Status_Active).
		Where("rides.driver_id = ?", driverId).
		Where("rides.is_active = ?", true).
		Where("riders.status = ?", constants.Status_Active).
		Where("riders.id <> rides.driver_id").
		Scan(&rides).Error

	return
}

// DeleteDriver gives up the driver role and everything that hung off it: the
// templates, the rides, the vehicles and the Pick & Drop ties. It does not
// necessarily delete the person. Somebody who also rides as a passenger keeps their
// account, their number and their history on that side, and only stops driving. The
// account itself goes when the role they are giving up was their last one, which
// dropUserIfRoleless decides.
// It reports whether the account went with the role, so the caller knows whether to
// end the session: a person who still rides keeps theirs.
func DeleteDriver(orgCtx *gin.Context, driver postgress.UserAccount, updateById string) (accountRemoved bool, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	if err = checkDriverPickDropTies(ctx, driver.ID); err != nil {
		return
	}

	tx := DatabaseConn.Postgres.WithContext(ctx).Begin()
	if tx.Error != nil {
		return false, tx.Error
	}

	// riders holding seats would lose them without a word, so the driver goes once
	// those rides are unbooked or over
	if err = RefuseBookedRides(tx, "driver_id", driver.ID, "This driver has"); err != nil {
		tx.Rollback()
		return
	}

	////////// DELETE TEMPLATES //////////
	var templates []postgress.RideTemplate
	if err = tx.Where("driver_id = ?", driver.ID).Find(&templates).Error; err != nil {
		tx.Rollback()
		return
	}

	for _, template := range templates {
		if err := tx.Delete(&postgress.RideTemplate{}, "id = ?", template.ID).Error; err != nil {
			tx.Rollback()
			return false, errors.New(constants.General_Error)
		}
	}

	////////// DELETE RIDES //////////
	var rides []postgress.Ride
	if err = tx.Where("driver_id = ?", driver.ID).Find(&rides).Error; err != nil {
		tx.Rollback()
		return
	}

	rideIds := make([]string, 0, len(rides))
	for _, ride := range rides {
		rideIds = append(rideIds, ride.ID)
	}

	endedChats, err := ArchiveRideChats(tx, rideIds, constants.Chat_Archive_Cancelled)
	if err != nil {
		tx.Rollback()
		return false, errors.New(constants.General_Error)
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
			return false, errors.New(constants.General_Error)
		}

		if err := tx.Delete(&postgress.Ride{}, "id = ?", ride.ID).Error; err != nil {
			tx.Rollback()
			return false, errors.New(constants.General_Error)
		}
	}

	////////// DELETE VEHICLES //////////
	var vehicles []postgress.Vehicle
	if err = DatabaseConn.Postgres.Where("driver_id = ?", driver.ID).Find(&vehicles).Error; err != nil {
		tx.Rollback()
		return
	}
	for _, vehicle := range vehicles {
		delVehicle := postgress.DELVehicle{
			ID:            vehicle.ID,
			DriverId:      vehicle.DriverId,
			VehicleNumber: fmt.Sprintf("DEL_%s_%s", vehicle.VehicleNumber, time.Now().String()),
			VehicleInfo:   vehicle.VehicleInfo,
			Status:        constants.Status_InActive,
			CreatedAt:     vehicle.CreatedAt,
			UpdatedAt:     time.Now(),
		}

		if err := tx.Create(&delVehicle).Error; err != nil {
			tx.Rollback()
			return false, fmt.Errorf(constants.Update_Failed, "vehicle")
		}

		if err := tx.Delete(&postgress.Vehicle{}, "id = ?", vehicle.ID).Error; err != nil {
			tx.Rollback()
			return false, fmt.Errorf(constants.Update_Failed, "vehicle")
		}
	}

	////////// LEAVE PICK & DROP //////////
	// the driver is on their way out, so their membership and the vehicles they
	// offered stop counting towards the service they belonged to
	if err := EndOpenMemberships(tx, &postgress.PickDropDriver{}, "driver_id", driver.ID, updateById); err != nil {
		tx.Rollback()
		return false, err
	}

	if err := EndOpenMemberships(tx, &postgress.PickDropVehicle{}, "driver_id", driver.ID, updateById); err != nil {
		tx.Rollback()
		return false, err
	}

	accountRemoved, err = dropUserRole(tx, driver.ID, constants.Role_Driver, updateById)
	if err != nil {
		tx.Rollback()
		return false, err
	}

	if err = tx.Commit().Error; err != nil {
		return false, err
	}

	PublishRideChatsEnded("", endedChats)

	return accountRemoved, nil
}

// dropUserRole takes one role off an account, with the table that role kept its own
// columns in, and then lets go of the account itself if that was the last role it
// held. Everything a role owns has already been unpicked by the caller.
// It reports whether the account itself went with the role, which the caller needs:
// a session belongs to the person, so it is ended only when the person is gone, and
// somebody who still drives must not be logged out for giving up riding.
func dropUserRole(tx *gorm.DB, userId, role, updateById string) (accountRemoved bool, err error) {
	// read what they hold before any of it is deleted, so the archive can record the
	// roles they had rather than the empty set left behind
	var held []string
	if err = tx.Model(&postgress.UserRole{}).
		Where("user_id = ?", userId).
		Order("role").
		Pluck("role", &held).Error; err != nil {
		return
	}

	if err = archiveVerificationRequests(tx, userId, role, updateById); err != nil {
		return
	}

	if err = DeleteRoleProfile(tx, userId, role); err != nil {
		return
	}

	// the places they followed as this role go with it. A driver's setting is keyed
	// to their account, so leaving it behind would quietly bring their old places
	// back the day they took driving up again. A passenger's is keyed to a device
	// rather than an account, so there is nothing of theirs here to match.
	if err = tx.Where("user_type = ? AND user_id = ?", role, userId).
		Delete(&postgress.PlaceNotificationSetting{}).Error; err != nil {
		return
	}

	if err = tx.Where("user_id = ? AND role = ?", userId, role).Delete(&postgress.UserRole{}).Error; err != nil {
		return
	}

	return dropUserIfRoleless(tx, userId, updateById, held)
}

// dropUserIfRoleless archives and removes an account that no longer wears any hat.
// The number is prefixed on the archive row rather than kept, so that whoever it
// belonged to is free to register with it again.
// heldRoles are the roles the account had before this deletion started, which is what
// the archive records: by the time we get here they have already been taken away.
func dropUserIfRoleless(tx *gorm.DB, userId, updateById string, heldRoles []string) (bool, error) {
	var remaining int64
	if err := tx.Model(&postgress.UserRole{}).Where("user_id = ?", userId).Count(&remaining).Error; err != nil {
		return false, err
	}

	if remaining > 0 {
		return false, nil
	}

	var user postgress.User
	if err := tx.Where("id = ?", userId).Take(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}

		return false, err
	}

	mobile := ""
	if user.Mobile != nil {
		mobile = *user.Mobile
	}

	deleted := postgress.DELUser{
		ID:          user.ID,
		Mobile:      fmt.Sprintf("DEL_%s_%s", mobile, time.Now().String()),
		Name:        user.Name,
		Gender:      user.Gender,
		Password:    user.Password,
		Status:      constants.Status_InActive,
		Roles:       strings.Join(heldRoles, ","),
		AccountType: user.AccountType,
		ParentID:    parentIdOf(user),
		DeletedBy:   updateById,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   time.Now(),
	}

	if err := tx.Create(&deleted).Error; err != nil {
		return false, err
	}

	if err := tx.Where("user_id = ?", userId).Delete(&postgress.UserFCM{}).Error; err != nil {
		return false, err
	}

	if err := tx.Where("id = ?", userId).Delete(&postgress.User{}).Error; err != nil {
		return false, err
	}

	return true, nil
}

// DeletePassenger gives up the passenger role and unpicks everything it was still
// attached to: it comes off its active shifts with the seats given back, its Pick &
// Drop membership ends, and its weekly availability and shift requests are archived.
// Like DeleteDriver it leaves the person behind it alone unless this was the last
// role they held, so somebody who also drives keeps their account and their vehicles.
//
// A passenger's sub accounts exist only through them, so they go first, each one
// unpicked the same way, and the account goes back to being a standard one.
func DeletePassenger(orgCtx *gin.Context, passenger postgress.UserAccount, updateById string) (accountRemoved bool, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	tx := DatabaseConn.Postgres.WithContext(ctx).Begin()
	if tx.Error != nil {
		return false, tx.Error
	}

	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var subAccountIds []string
	if err := tx.Model(&postgress.User{}).Where("parent_id = ?", passenger.ID).Pluck("id", &subAccountIds).Error; err != nil {
		tx.Rollback()
		return false, err
	}

	for _, subAccountId := range subAccountIds {
		if _, err := deletePassengerRole(tx, subAccountId, updateById); err != nil {
			tx.Rollback()
			return false, err
		}
	}

	if len(subAccountIds) > 0 || passenger.AccountType != constants.AccountType_Standard {
		if err := tx.Model(&postgress.User{}).
			Where("id = ?", passenger.ID).
			Updates(map[string]interface{}{"account_type": constants.AccountType_Standard, "updated_at": time.Now()}).Error; err != nil {
			tx.Rollback()
			return false, err
		}
	}

	accountRemoved, err = deletePassengerRole(tx, passenger.ID, updateById)
	if err != nil {
		tx.Rollback()
		return false, err
	}

	if err = tx.Commit().Error; err != nil {
		return false, err
	}

	return accountRemoved, nil
}

// deletePassengerRole is the unpicking of one passenger inside a transaction the
// caller owns, shared by a passenger giving up riding and by each of their sub accounts.
func deletePassengerRole(tx *gorm.DB, passengerId, updateById string) (accountRemoved bool, err error) {
	////////// COME OFF EVERY ACTIVE SHIFT //////////
	if _, err = RemovePassengerFromActiveShifts(tx, passengerId, "", constants.Removal_Reason_Account_Deleted, updateById); err != nil {
		return false, err
	}

	////////// LEAVE PICK & DROP //////////
	if err = EndOpenMemberships(tx, &postgress.PickDropPassenger{}, "passenger_id", passengerId, updateById); err != nil {
		return false, err
	}

	////////// ARCHIVE THE WEEKLY AVAILABILITY //////////
	if err = archivePassengerAvailability(tx, passengerId, updateById); err != nil {
		return false, err
	}

	////////// ARCHIVE THE SHIFT REQUESTS //////////
	if err = archivePassengerShiftRequests(tx, passengerId, updateById); err != nil {
		return false, err
	}

	return dropUserRole(tx, passengerId, constants.Role_Passenger, updateById)
}

func archivePassengerAvailability(tx *gorm.DB, passengerId, deletedBy string) error {
	var days []postgress.PassengerAvailability
	if err := tx.Where("passenger_id = ?", passengerId).Find(&days).Error; err != nil {
		return err
	}

	var locations []postgress.PassengerAvailabilityLocation
	if err := tx.Where("passenger_id = ?", passengerId).Find(&locations).Error; err != nil {
		return err
	}

	if len(days) > 0 {
		archived := make([]postgress.DELPassengerAvailability, 0, len(days))
		for _, day := range days {
			archived = append(archived, postgress.DELPassengerAvailability{
				ID:          day.ID,
				PassengerID: day.PassengerID,
				DayOfWeek:   day.DayOfWeek,
				IsRequired:  day.IsRequired,
				DeletedBy:   deletedBy,
				CreatedAt:   day.CreatedAt,
				UpdatedAt:   time.Now(),
			})
		}

		if err := tx.Create(&archived).Error; err != nil {
			return err
		}
	}

	if len(locations) > 0 {
		archived := make([]postgress.DELPassengerAvailabilityLocation, 0, len(locations))
		for _, location := range locations {
			archived = append(archived, postgress.DELPassengerAvailabilityLocation{
				ID:          location.ID,
				PassengerID: location.PassengerID,
				DayOfWeek:   location.DayOfWeek,
				Sequence:    location.Sequence,
				Location:    location.Location,
				Lat:         location.Lat,
				Lng:         location.Lng,
				Time:        location.Time,
				CreatedAt:   location.CreatedAt,
			})
		}

		if err := tx.Create(&archived).Error; err != nil {
			return err
		}
	}

	if err := tx.Where("passenger_id = ?", passengerId).Delete(&postgress.PassengerAvailabilityLocation{}).Error; err != nil {
		return err
	}

	return tx.Where("passenger_id = ?", passengerId).Delete(&postgress.PassengerAvailability{}).Error
}

func archivePassengerShiftRequests(tx *gorm.DB, passengerId, deletedBy string) error {
	var requests []postgress.ShiftRequest
	if err := tx.Where("passenger_id = ?", passengerId).Find(&requests).Error; err != nil {
		return err
	}

	if len(requests) == 0 {
		return nil
	}

	requestIds := make([]string, 0, len(requests))
	for _, request := range requests {
		requestIds = append(requestIds, request.ID)
	}

	return ArchiveShiftRequests(tx, requests, requestIds, deletedBy)
}

// ArchiveShiftRequests copies shift requests and their locations into the archive and
// hard deletes the originals, the same pattern rides follow.
func ArchiveShiftRequests(tx *gorm.DB, requests []postgress.ShiftRequest, requestIds []string, deletedBy string) error {
	var locations []postgress.ShiftRequestLocation
	if err := tx.Where("shift_request_id IN ?", requestIds).Find(&locations).Error; err != nil {
		return err
	}

	archived := make([]postgress.DELShiftRequest, 0, len(requests))
	for _, request := range requests {
		archived = append(archived, postgress.DELShiftRequest{
			ID:            request.ID,
			PassengerID:   request.PassengerID,
			ServiceID:     request.ServiceID,
			ContactNumber: request.ContactNumber,
			Note:          request.Note,
			DaysOfWeek:    request.DaysOfWeek,
			StartTime:     request.StartTime,
			EndTime:       request.EndTime,
			StartLocation: request.StartLocation,
			EndLocation:   request.EndLocation,
			RoutePoints:   request.RoutePoints,
			DeletedBy:     deletedBy,
			CreatedAt:     request.CreatedAt,
			UpdatedAt:     time.Now(),
		})
	}

	if err := tx.Create(&archived).Error; err != nil {
		return err
	}

	if len(locations) > 0 {
		archivedLocations := make([]postgress.DELShiftRequestLocation, 0, len(locations))
		for _, location := range locations {
			archivedLocations = append(archivedLocations, postgress.DELShiftRequestLocation{
				ID:             location.ID,
				ShiftRequestID: location.ShiftRequestID,
				Sequence:       location.Sequence,
				Location:       location.Location,
				Lat:            location.Lat,
				Lng:            location.Lng,
				Time:           location.Time,
				CreatedAt:      location.CreatedAt,
			})
		}

		if err := tx.Create(&archivedLocations).Error; err != nil {
			return err
		}
	}

	if err := tx.Where("shift_request_id IN ?", requestIds).Delete(&postgress.ShiftRequestLocation{}).Error; err != nil {
		return err
	}

	return tx.Where("id IN ?", requestIds).Delete(&postgress.ShiftRequest{}).Error
}

func GetDriverByRideId(orgCtx *gin.Context, rideId string) (
	driverID string,
	vehicleNumber string,
	driverMobile string,
	err error,
) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	row := DatabaseConn.Postgres.WithContext(ctx).
		Table("users AS drivers").
		Select("drivers.id, vehicles.vehicle_number, COALESCE(drivers.mobile, '')").
		Joins("JOIN rides ON rides.driver_id = drivers.id").
		Joins("JOIN vehicles ON vehicles.id = rides.vehicle_id").
		Where("rides.id = ?", rideId).
		Row()

	err = row.Scan(&driverID, &vehicleNumber, &driverMobile)
	return
}

////////////////////////////// PICK & DROP //////////////////////////////

// GetActiveServiceByOwner returns the Pick & Drop service a driver runs. A driver can
// run at most one, the database refuses a second.
func GetActiveServiceByOwner(orgCtx *gin.Context, driverId string) (service postgress.PickDropService, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).
		Where("owner_driver_id = ?", driverId).
		Where("status = ?", constants.Status_Active).
		First(&service).Error
	return
}

// GetHistoryServiceByOwner finds the service whose history an owner is reading. A
// service id names one they own or owned, in any state; without one it is their active
// service, or the last one they ran, so disabling a service never locks its owner out
// of the trips and passengers it had.
func GetHistoryServiceByOwner(orgCtx *gin.Context, ownerId, serviceId string) (service postgress.PickDropService, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := DatabaseConn.Postgres.WithContext(ctx).Where("owner_driver_id = ?", ownerId)
	if serviceId != "" {
		err = query.Where("id = ?", serviceId).First(&service).Error
		return
	}

	err = query.Order("status = 'active' DESC, created_at DESC").Take(&service).Error
	return
}

func GetActiveServiceById(orgCtx *gin.Context, serviceId string) (service postgress.PickDropService, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).
		Where("id = ?", serviceId).
		Where("status = ?", constants.Status_Active).
		First(&service).Error
	return
}

// GetApprovedPassengerMembership returns the membership a passenger currently holds.
// A passenger belongs to at most one service, so there is never more than one.
func GetApprovedPassengerMembership(orgCtx *gin.Context, passengerId string) (membership postgress.PickDropPassenger, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).
		Where("passenger_id = ?", passengerId).
		Where("status = ?", constants.Membership_Status_Approved).
		First(&membership).Error
	return
}

// EndOpenMemberships closes every open row of one person or vehicle: a request still
// waiting is withdrawn and an approved one has left. It is what walking away from a
// service looks like, whichever table the row lives in.
func EndOpenMemberships(tx *gorm.DB, model interface{}, column, id, endedBy string) error {
	now := time.Now()

	if err := tx.Model(model).
		Where(column+" = ?", id).
		Where("status = ?", constants.Membership_Status_Pending).
		Updates(map[string]interface{}{
			"status":   constants.Membership_Status_Withdrawn,
			"ended_by": endedBy,
			"ended_at": &now,
		}).Error; err != nil {
		return err
	}

	return tx.Model(model).
		Where(column+" = ?", id).
		Where("status = ?", constants.Membership_Status_Approved).
		Updates(map[string]interface{}{
			"status":   constants.Membership_Status_Left,
			"ended_by": endedBy,
			"ended_at": &now,
		}).Error
}

// CountActiveShiftAssignments reports how many active shifts a driver drives and how
// many run on any of the given vehicles. A driver or a vehicle cannot walk away from
// a shift people are counting on, so leaving is refused while either is above zero.
func CountActiveShiftAssignments(db *gorm.DB, driverId string, vehicleIds []string) (driverShifts, vehicleShifts int64, err error) {
	if driverId != "" {
		if err = db.Model(&postgress.Shift{}).
			Where("driver_id = ?", driverId).
			Where("status = ?", constants.Shift_Status_Active).
			Count(&driverShifts).Error; err != nil {
			return
		}
	}

	if len(vehicleIds) > 0 {
		err = db.Model(&postgress.Shift{}).
			Where("vehicle_id IN ?", vehicleIds).
			Where("status = ?", constants.Shift_Status_Active).
			Count(&vehicleShifts).Error
	}

	return
}

// RemovePassengerFromActiveShifts takes a passenger off every active shift, or only
// the shifts of one service when serviceId is given. The shift passenger rows are
// marked removed rather than deleted, so the participation stays on record, the
// attendance of trips that have not started yet is dropped since those trips will
// never include them, and the seats are given back. Attendance of trips already
// travelled is left exactly as it is.
func RemovePassengerFromActiveShifts(tx *gorm.DB, passengerId, serviceId, reason, removedBy string) (shiftIds []string, err error) {
	// whatever they were still waiting to join goes with them
	waiting := tx.Model(&postgress.ShiftJoinRequest{}).
		Where("passenger_id = ?", passengerId).
		Where("status = ?", constants.Join_Request_Pending)
	if serviceId != "" {
		waiting = waiting.Where("service_id = ?", serviceId)
	}
	if err = waiting.Updates(map[string]interface{}{"status": constants.Join_Request_Cancelled, "updated_at": time.Now()}).Error; err != nil {
		return
	}

	query := tx.Model(&postgress.ShiftPassenger{}).
		Joins("JOIN shifts ON shifts.id = shift_passengers.shift_id AND shifts.status = ?", constants.Shift_Status_Active).
		Where("shift_passengers.passenger_id = ?", passengerId).
		Where("shift_passengers.status = ?", constants.Shift_Passenger_Active)

	if serviceId != "" {
		query = query.Where("shift_passengers.service_id = ?", serviceId)
	}

	if err = query.Pluck("shift_passengers.shift_id", &shiftIds).Error; err != nil || len(shiftIds) == 0 {
		return
	}

	// taking the shift rows first serialises this with an owner adding somebody to
	// the same shift, so the seat count recomputed below always sees both changes
	if err = LockShifts(tx, shiftIds); err != nil {
		return
	}

	now := time.Now()

	if err = tx.Model(&postgress.ShiftPassenger{}).
		Where("passenger_id = ?", passengerId).
		Where("status = ?", constants.Shift_Passenger_Active).
		Where("shift_id IN ?", shiftIds).
		Updates(map[string]interface{}{
			"status":         constants.Shift_Passenger_Removed,
			"removed_by":     removedBy,
			"removed_at":     &now,
			"removal_reason": reason,
		}).Error; err != nil {
		return
	}

	if err = DeleteUpcomingAttendance(tx, shiftIds, []string{passengerId}); err != nil {
		return
	}

	err = SyncOccupiedSeats(tx, shiftIds)

	return
}

// LockShifts takes the rows of the given shifts for update, always in id order so two
// transactions locking overlapping sets can never deadlock each other.
func LockShifts(tx *gorm.DB, shiftIds []string) error {
	var locked []string

	return tx.Model(&postgress.Shift{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", shiftIds).
		Order("id").
		Pluck("id", &locked).Error
}

// DeleteUpcomingAttendance drops the attendance rows of trips that have not started
// yet. It is only ever used when somebody comes off a shift, a trip still ahead of
// us will simply not include them. A trip its driver started early is under way even
// before its start time, so it keeps everybody who was on it.
func DeleteUpcomingAttendance(tx *gorm.DB, shiftIds, passengerIds []string) error {
	return tx.Exec(`
		DELETE FROM shift_attendances
		WHERE passenger_id IN ?
		  AND occurrence_id IN (
			SELECT id FROM shift_occurrences
			WHERE shift_id IN ?
			  AND status = ?
			  AND starts_at > ?
		  )
	`, passengerIds, shiftIds, constants.Occurrence_Status_Scheduled, BusinessNowMinute()).Error
}

// SyncOccupiedSeats recomputes the taken seats of the given shifts from their active
// passengers. The CHECK constraint on shifts turns an overbooked result into an error.
func SyncOccupiedSeats(tx *gorm.DB, shiftIds []string) error {
	return tx.Exec(`
		UPDATE shifts
		SET occupied_seats = (
			SELECT COUNT(*) FROM shift_passengers
			WHERE shift_passengers.shift_id = shifts.id
			  AND shift_passengers.status = ?
		),
		updated_at = ?
		WHERE shifts.id IN ?
	`, constants.Shift_Passenger_Active, time.Now(), shiftIds).Error
}

////////////////////////////// SCHEDULE TIME //////////////////////////////

// BusinessNow is the current time on the business wall clock.
func BusinessNow() time.Time {
	return time.Now().In(constants.Business_Location)
}

func BusinessToday() string {
	return BusinessNow().Format(constants.Date_Layout)
}

func BusinessNowMinute() string {
	return BusinessNow().Format(constants.Minute_Datetime_Layout)
}

// AddDays moves a YYYY-MM-DD date by a number of days.
func AddDays(date string, days int) string {
	day, err := time.ParseInLocation(constants.Date_Layout, date, constants.Business_Location)
	if err != nil {
		return date
	}

	return day.AddDate(0, 0, days).Format(constants.Date_Layout)
}

func IntArray(values []int) pq.Int64Array {
	array := make(pq.Int64Array, 0, len(values))
	for _, value := range values {
		array = append(array, int64(value))
	}

	return array
}

func IntsFromArray(values pq.Int64Array) []int {
	ints := make([]int, 0, len(values))
	for _, value := range values {
		ints = append(ints, int(value))
	}

	return ints
}

// ISOWeekday numbers the days the way the whole product does, Monday 1 to Sunday 7.
func ISOWeekday(day time.Time) int {
	weekday := int(day.Weekday())
	if weekday == 0 {
		return 7
	}

	return weekday
}

// WeekdayDate labels a date for a person, "Wednesday 2026-09-16".
func WeekdayDate(date string) string {
	day, err := time.ParseInLocation(constants.Date_Layout, date, constants.Business_Location)
	if err != nil {
		return date
	}

	return day.Weekday().String() + " " + date
}

// mergeIds is the set union of two id lists, order kept and blanks dropped. It is
// how the clash checks stopped caring which seat somebody was being put in.
func mergeIds(lists ...[]string) []string {
	seen := map[string]bool{}
	merged := make([]string, 0)

	for _, list := range lists {
		for _, id := range list {
			if id == "" || seen[id] {
				continue
			}

			seen[id] = true
			merged = append(merged, id)
		}
	}

	return merged
}

func containsInt(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}

	return false
}

// OccursOn reports whether a shift runs on a given date.
func OccursOn(window ShiftWindow, date string) bool {
	if date < window.StartDate {
		return false
	}

	if window.EndDate != "" && date > window.EndDate {
		return false
	}

	day, err := time.ParseInLocation(constants.Date_Layout, date, constants.Business_Location)
	if err != nil {
		return false
	}

	return containsInt(window.DaysOfWeek, ISOWeekday(day))
}

// FirstSharedDate finds the first date both windows actually run on. Sharing a
// weekday is not enough: a Monday to Friday shift ending on the 10th and a Wednesday
// shift starting on the 20th never meet. Any seven consecutive days contain every
// weekday, so looking at most seven days into the overlap of the two date ranges
// settles it exactly.
func FirstSharedDate(a, b ShiftWindow) (string, bool) {
	start := a.StartDate
	if b.StartDate > start {
		start = b.StartDate
	}

	var end string
	switch {
	case a.EndDate == "":
		end = b.EndDate
	case b.EndDate == "":
		end = a.EndDate
	case a.EndDate < b.EndDate:
		end = a.EndDate
	default:
		end = b.EndDate
	}

	first, err := time.ParseInLocation(constants.Date_Layout, start, constants.Business_Location)
	if err != nil {
		return "", false
	}

	for offset := 0; offset < 7; offset++ {
		day := first.AddDate(0, 0, offset)
		date := day.Format(constants.Date_Layout)

		if end != "" && date > end {
			break
		}

		weekday := ISOWeekday(day)
		if containsInt(a.DaysOfWeek, weekday) && containsInt(b.DaysOfWeek, weekday) {
			return date, true
		}
	}

	return "", false
}

// NextOccurrence is the next date a shift runs that has not started yet, or empty
// when it will never run again.
func NextOccurrence(window ShiftWindow, now time.Time) string {
	today := now.Format(constants.Date_Layout)
	clock := now.Format(constants.Clock_Layout)

	start := today
	if window.StartDate > start {
		start = window.StartDate
	}

	first, err := time.ParseInLocation(constants.Date_Layout, start, constants.Business_Location)
	if err != nil {
		return ""
	}

	// eight days, today may already be under way
	for offset := 0; offset < 8; offset++ {
		date := first.AddDate(0, 0, offset).Format(constants.Date_Layout)

		if !OccursOn(window, date) {
			if window.EndDate != "" && date > window.EndDate {
				return ""
			}
			continue
		}

		if date == today && window.StartTime <= clock {
			continue
		}

		return date
	}

	return ""
}

// UpcomingWindow drops the part of a window already behind us. A shift that has run
// for months is judged only on the trips still to come, so a clash that only existed
// last month can never stop it being edited today.
func UpcomingWindow(window ShiftWindow) ShiftWindow {
	if today := BusinessToday(); window.StartDate < today {
		window.StartDate = today
	}

	return window
}

// rideOverlapsWindow walks every calendar day a ride touches and checks it against the
// shift's trip on that day, if the shift runs then. It returns the date of the first
// trip the ride runs into.
func rideOverlapsWindow(window ShiftWindow, start, end time.Time) (string, bool) {
	start, end = start.In(constants.Business_Location), end.In(constants.Business_Location)
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, constants.Business_Location)

	for !day.After(end) {
		date := day.Format(constants.Date_Layout)

		if OccursOn(window, date) {
			tripStart, err := time.ParseInLocation(constants.Minute_Datetime_Layout, date+" "+window.StartTime, constants.Business_Location)
			if err != nil {
				return "", false
			}

			tripEnd, err := time.ParseInLocation(constants.Minute_Datetime_Layout, date+" "+window.EndTime, constants.Business_Location)
			if err != nil {
				return "", false
			}

			if start.Before(tripEnd) && end.After(tripStart) {
				return date, true
			}
		}

		day = day.AddDate(0, 0, 1)
	}

	return "", false
}

////////////////////////////// CLASHES //////////////////////////////

type shiftClashRow struct {
	ID        string
	Name      string
	SubjectID string
	Subject   string
	// without the type gorm cannot parse the field and silently leaves it empty, and a
	// shift with no days never shares a date with anything, so every clash is missed
	DaysOfWeek pq.Int64Array `gorm:"type:integer[]"`
	StartDate  string
	EndDate    string
	StartTime  string
	EndTime    string
}

const shiftClashColumns = "shifts.id, shifts.name, shifts.days_of_week, shifts.start_date, shifts.end_date, shifts.start_time, shifts.end_time"

// shiftOverlapQuery narrows the active shifts down to the ones that could possibly
// clash with a window: their clock times overlap, they share a weekday and their date
// ranges touch. Touching times do not overlap, a shift ending at 09:00 leaves the
// driver free for one starting at 09:00. The exact shared date is settled afterwards.
func shiftOverlapQuery(db *gorm.DB, window ShiftWindow, excludeShiftId string) *gorm.DB {
	query := db.Table("shifts").
		Where("shifts.status = ?", constants.Shift_Status_Active).
		Where("shifts.start_time < ? AND shifts.end_time > ?", window.EndTime, window.StartTime).
		Where("shifts.days_of_week && ?::integer[]", IntArray(window.DaysOfWeek)).
		Where("(shifts.end_date = '' OR shifts.end_date >= ?)", window.StartDate)

	if window.EndDate != "" {
		query = query.Where("shifts.start_date <= ?", window.EndDate)
	}

	if excludeShiftId != "" {
		query = query.Where("shifts.id <> ?", excludeShiftId)
	}

	return query
}

// FindShiftClashes looks for any driver, vehicle or passenger already committed to an
// overlapping shift, in any Pick & Drop service. It costs one query per kind however
// many ids are asked about, and returns the clash of every id that has one.
func FindShiftClashes(db *gorm.DB, window ShiftWindow, driverIds, vehicleIds, passengerIds []string, excludeShiftId string) (clashes map[string]ShiftClash, err error) {
	clashes = map[string]ShiftClash{}
	window = UpcomingWindow(window)

	collect := func(kind string, rows []shiftClashRow) {
		for _, row := range rows {
			if _, known := clashes[row.SubjectID]; known {
				continue
			}

			other := ShiftWindow{
				DaysOfWeek: IntsFromArray(row.DaysOfWeek),
				StartDate:  row.StartDate,
				EndDate:    row.EndDate,
				StartTime:  row.StartTime,
				EndTime:    row.EndTime,
			}

			date, shared := FirstSharedDate(window, other)
			if !shared {
				continue
			}

			clashes[row.SubjectID] = ShiftClash{
				Kind:      kind,
				SubjectID: row.SubjectID,
				Subject:   row.Subject,
				ShiftName: row.Name,
				Date:      WeekdayDate(date),
				StartTime: row.StartTime,
				EndTime:   row.EndTime,
			}
		}
	}

	// Everybody whose time is being committed, whichever seat they are being put in.
	// One account can drive and ride now, so somebody put on a shift as a passenger
	// has to be checked against the shifts they DRIVE as well, and a driver against
	// the shifts they RIDE. Before there was one table per kind of user these were
	// different people by construction and neither check could have found the other.
	people := mergeIds(driverIds, passengerIds)

	if len(people) > 0 {
		var rows []shiftClashRow
		if err = shiftOverlapQuery(db, window, excludeShiftId).
			Select(shiftClashColumns+", shifts.driver_id AS subject_id, 'Driver ' || COALESCE(drivers.name, '') AS subject").
			Joins("LEFT JOIN users AS drivers ON drivers.id = shifts.driver_id").
			Where("shifts.driver_id IN ?", people).
			Find(&rows).Error; err != nil {
			return
		}
		collect(Clash_Kind_Driver, rows)
	}

	if len(vehicleIds) > 0 {
		var rows []shiftClashRow
		if err = shiftOverlapQuery(db, window, excludeShiftId).
			Select(shiftClashColumns+", shifts.vehicle_id AS subject_id, 'Vehicle ' || COALESCE(vehicles.vehicle_number, '') AS subject").
			Joins("LEFT JOIN vehicles ON vehicles.id = shifts.vehicle_id").
			Where("shifts.vehicle_id IN ?", vehicleIds).
			Find(&rows).Error; err != nil {
			return
		}
		collect(Clash_Kind_Vehicle, rows)
	}

	if len(people) > 0 {
		var rows []shiftClashRow
		if err = shiftOverlapQuery(db, window, excludeShiftId).
			Select(shiftClashColumns+", shift_passengers.passenger_id AS subject_id, 'Passenger ' || COALESCE(passengers.name, '') AS subject").
			Joins("JOIN shift_passengers ON shift_passengers.shift_id = shifts.id AND shift_passengers.status = ?", constants.Shift_Passenger_Active).
			Joins("LEFT JOIN users AS passengers ON passengers.id = shift_passengers.passenger_id").
			Where("shift_passengers.passenger_id IN ?", people).
			Find(&rows).Error; err != nil {
			return
		}
		collect(Clash_Kind_Passenger, rows)
	}

	return
}

// FindRideClashes looks for ride share rides of the given drivers or vehicles that
// overlap any trip of the window. A driver and a vehicle are the same things in both
// halves of the product, they cannot be on a ride and a shift at once.
func FindRideClashes(db *gorm.DB, window ShiftWindow, driverIds, vehicleIds []string) (clashes map[string]ShiftClash, err error) {
	clashes = map[string]ShiftClash{}

	if len(driverIds) == 0 && len(vehicleIds) == 0 {
		return
	}

	window = UpcomingWindow(window)

	// a ride already over is history, whatever date the window starts on
	from := window.StartDate + " 00:00:00"
	if now := BusinessNow().Format(constants.DateTimeLayout); now > from {
		from = now
	}

	query := db.Table("rides").
		Select("id, driver_id, vehicle_id, start_datetime, estimated_end_datetime").
		Where("is_active = ?", true).
		Where("(driver_id IN ? OR vehicle_id IN ?)", driverIds, vehicleIds).
		Where("estimated_end_datetime > ?", from)

	if window.EndDate != "" {
		query = query.Where("start_datetime <= ?", window.EndDate+" 23:59:59")
	}

	var rows []rideClashRow
	if err = query.Find(&rows).Error; err != nil {
		return
	}

	drivers := map[string]bool{}
	for _, id := range driverIds {
		drivers[id] = true
	}

	vehicles := map[string]bool{}
	for _, id := range vehicleIds {
		vehicles[id] = true
	}

	for _, ride := range rows {
		start, e := time.ParseInLocation(constants.DateTimeLayout, ride.StartDatetime, constants.Business_Location)
		if e != nil {
			continue
		}

		end, e := time.ParseInLocation(constants.DateTimeLayout, ride.EstimatedEndDatetime, constants.Business_Location)
		if e != nil {
			continue
		}

		if _, overlaps := rideOverlapsWindow(window, start, end); !overlaps {
			continue
		}

		clash := ShiftClash{
			IsRide:    true,
			StartTime: start.Format(constants.Minute_Datetime_Layout),
			EndTime:   end.Format(constants.Minute_Datetime_Layout),
		}

		if _, known := clashes[ride.DriverID]; drivers[ride.DriverID] && !known {
			clash.Kind, clash.SubjectID, clash.Subject = Clash_Kind_Driver, ride.DriverID, "The driver"
			clashes[ride.DriverID] = clash
		}

		if _, known := clashes[ride.VehicleID]; vehicles[ride.VehicleID] && !known {
			clash.Kind, clash.SubjectID, clash.Subject = Clash_Kind_Vehicle, ride.VehicleID, "The vehicle"
			clashes[ride.VehicleID] = clash
		}
	}

	return
}

type rideClashRow struct {
	ID                   string
	DriverID             string
	VehicleID            string
	StartDatetime        string
	EstimatedEndDatetime string
}

// FindRideScheduleClash is the ride share side of the same rule: whether any slot a
// ride request lays down overlaps an active ride of the driver on any vehicle, an
// active ride of the vehicle whoever drives it, or a trip of an active shift either
// of them is on. It costs two queries however long the series is, and returns the
// clash of the earliest slot. Run it in the transaction that writes the rides, after
// LockShiftResources has locked the driver and the vehicle.
func FindRideScheduleClash(tx *gorm.DB, driverId, vehicleId string, slots []RideSlot, excludeRideId string) (clash *ShiftClash, err error) {
	if len(slots) == 0 {
		return
	}

	first, last := slots[0].Start, slots[0].End
	for _, slot := range slots {
		if slot.Start.Before(first) {
			first = slot.Start
		}
		if slot.End.After(last) {
			last = slot.End
		}
	}
	first, last = first.In(constants.Business_Location), last.In(constants.Business_Location)

	query := tx.Table("rides").
		Select("id, driver_id, vehicle_id, start_datetime, estimated_end_datetime").
		Where("is_active = ?", true).
		Where("(driver_id = ? OR vehicle_id = ?)", driverId, vehicleId).
		Where("start_datetime < ? AND estimated_end_datetime > ?", last.Format(constants.DateTimeLayout), first.Format(constants.DateTimeLayout)).
		Order("start_datetime ASC")

	if excludeRideId != "" {
		query = query.Where("id <> ?", excludeRideId)
	}

	var rows []rideClashRow
	if err = query.Find(&rows).Error; err != nil {
		return
	}

	type booked struct {
		row        rideClashRow
		start, end time.Time
	}

	rides := make([]booked, 0, len(rows))
	for _, row := range rows {
		start, e := time.ParseInLocation(constants.DateTimeLayout, row.StartDatetime, constants.Business_Location)
		if e != nil {
			continue
		}

		end, e := time.ParseInLocation(constants.DateTimeLayout, row.EstimatedEndDatetime, constants.Business_Location)
		if e != nil {
			continue
		}

		rides = append(rides, booked{row: row, start: start, end: end})
	}

	// The shifts this ride could collide with: ones this person drives, ones their
	// vehicle is on, and — since one account can drive and ride — ones they are a
	// passenger on. Somebody being driven to work at 09:00 cannot also be at the
	// wheel of a carpool ride at 09:00, and before identity was unified that was not
	// a thing the database could even express.
	var shifts []postgress.Shift
	if err = tx.
		Where("status = ?", constants.Shift_Status_Active).
		Where(`(driver_id = ? OR vehicle_id = ? OR id IN (
			SELECT shift_id FROM shift_passengers WHERE passenger_id = ? AND status = ?))`,
			driverId, vehicleId, driverId, constants.Shift_Passenger_Active).
		Where("(end_date = '' OR end_date >= ?)", first.Format(constants.Date_Layout)).
		Where("start_date <= ?", last.Format(constants.Date_Layout)).
		Order("start_time ASC").
		Find(&shifts).Error; err != nil {
		return
	}

	// the driver is named when it is them, the vehicle only when somebody else drives it
	subject := func(isDriver bool) (string, string, string) {
		if isDriver {
			return Clash_Kind_Driver, driverId, "The driver"
		}

		return Clash_Kind_Vehicle, vehicleId, "The vehicle"
	}

	// a shift they are merely riding is neither of those: it is them, in the other seat
	shiftSubject := func(shift postgress.Shift) (string, string, string) {
		if shift.DriverID == driverId {
			return Clash_Kind_Driver, driverId, "The driver"
		}

		if shift.VehicleID == vehicleId {
			return Clash_Kind_Vehicle, vehicleId, "The vehicle"
		}

		return Clash_Kind_Passenger, driverId, "The driver, who is a passenger on it,"
	}

	for _, slot := range slots {
		for _, ride := range rides {
			if !slot.Start.Before(ride.end) || !slot.End.After(ride.start) {
				continue
			}

			found := ShiftClash{
				IsRide:    true,
				StartTime: ride.start.Format(constants.Minute_Datetime_Layout),
				EndTime:   ride.end.Format(constants.Minute_Datetime_Layout),
			}
			found.Kind, found.SubjectID, found.Subject = subject(ride.row.DriverID == driverId)

			return &found, nil
		}

		for _, shift := range shifts {
			window := ShiftWindow{
				DaysOfWeek: IntsFromArray(shift.DaysOfWeek),
				StartDate:  shift.StartDate,
				EndDate:    shift.EndDate,
				StartTime:  shift.StartTime,
				EndTime:    shift.EndTime,
			}

			date, overlaps := rideOverlapsWindow(window, slot.Start, slot.End)
			if !overlaps {
				continue
			}

			found := ShiftClash{
				ShiftName: shift.Name,
				Date:      WeekdayDate(date),
				StartTime: shift.StartTime,
				EndTime:   shift.EndTime,
			}
			found.Kind, found.SubjectID, found.Subject = shiftSubject(shift)

			return &found, nil
		}
	}

	return nil, nil
}

// LockShiftResources takes a transaction scoped advisory lock on every driver, vehicle
// and passenger about to be put on a shift or a ride. The clash checks read what is
// already committed, so without this two owners assigning the same driver at the same
// moment, or a driver creating a ride while their owner puts them on a shift, could
// both pass and both write. Keys are taken in sorted order so two assignments sharing
// resources can never deadlock, and the locks end with the transaction.
func LockShiftResources(tx *gorm.DB, driverIds, vehicleIds, passengerIds []string) error {
	seen := map[string]bool{}
	keys := []string{}

	add := func(kind string, ids []string) {
		for _, id := range ids {
			if id == "" {
				continue
			}

			key := "shift:" + kind + ":" + id
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}

	add(Clash_Kind_Driver, driverIds)
	add(Clash_Kind_Vehicle, vehicleIds)
	add(Clash_Kind_Passenger, passengerIds)

	sort.Strings(keys)

	for _, key := range keys {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", key).Error; err != nil {
			return err
		}
	}

	return nil
}

////////////////////////////// OCCURRENCES //////////////////////////////

// CreateOccurrences writes the trips active shifts make between two dates, one row a
// day, freezing the driver, vehicle, names and route as they stand. It is written in
// one statement however many shifts there are, never invents a trip from before the
// shift existed, and is safe to run again and again: a day already written is left
// untouched.
func CreateOccurrences(db *gorm.DB, fromDate, toDate, shiftId string) error {
	sql := `
		INSERT INTO shift_occurrences (
			id, shift_id, service_id, occurrence_date, start_time, end_time, starts_at, ends_at,
			driver_id, vehicle_id, shift_name, service_name, driver_name, driver_mobile, vehicle_number,
			route, status, created_at, updated_at
		)
		SELECT
			gen_random_uuid()::text, s.id, s.service_id, days.day, s.start_time, s.end_time,
			days.day || ' ' || s.start_time, days.day || ' ' || s.end_time,
			s.driver_id, s.vehicle_id, s.name,
			COALESCE(pick_drop_services.name, ''), COALESCE(drivers.name, ''),
			COALESCE(drivers.mobile, ''), COALESCE(vehicles.vehicle_number, ''),
			COALESCE((
				SELECT json_agg(json_build_object(
					'sequence', l.sequence, 'location', l.location, 'lat', l.lat, 'lng', l.lng, 'time', l.time
				) ORDER BY l.sequence)
				FROM shift_locations l WHERE l.shift_id = s.id
			)::text, '[]'),
			?, now(), now()
		FROM shifts s
		CROSS JOIN (
			SELECT to_char(g, 'YYYY-MM-DD') AS day, EXTRACT(ISODOW FROM g)::int AS weekday
			FROM generate_series(?::date, ?::date, interval '1 day') AS g
		) days
		LEFT JOIN pick_drop_services ON pick_drop_services.id = s.service_id
		LEFT JOIN users AS drivers ON drivers.id = s.driver_id
		LEFT JOIN vehicles ON vehicles.id = s.vehicle_id
		WHERE s.status = ?
		  AND days.weekday = ANY(s.days_of_week)
		  AND days.day >= s.start_date
		  AND (s.end_date = '' OR days.day <= s.end_date)
		  AND days.day || ' ' || s.start_time >= to_char(s.created_at AT TIME ZONE ?, 'YYYY-MM-DD HH24:MI')`

	args := []interface{}{
		constants.Occurrence_Status_Scheduled,
		fromDate,
		toDate,
		constants.Shift_Status_Active,
		constants.Business_Location_Name,
	}

	if shiftId != "" {
		sql += " AND s.id = ?"
		args = append(args, shiftId)
	}

	sql += " ON CONFLICT (shift_id, occurrence_date) DO NOTHING"

	return db.Exec(sql, args...).Error
}

// FillOccurrenceAttendance gives every passenger who was on a shift when a trip was
// due to start their present by default attendance row for that trip. Who was on it
// is read from when they were added and removed, never from who is on it now, so a
// replacement passenger never lands on a trip that was made before them, nor on one
// its driver has already started. Like CreateOccurrences it is idempotent.
func FillOccurrenceAttendance(db *gorm.DB, fromDate, toDate, shiftId string) error {
	sql := `
		INSERT INTO shift_attendances (
			id, occurrence_id, shift_id, passenger_id, occurrence_date,
			location_sequence, location, location_time, status, created_at, updated_at
		)
		SELECT
			gen_random_uuid()::text, o.id, o.shift_id, sp.passenger_id, o.occurrence_date,
			sp.location_sequence, COALESCE(l.location, ''), COALESCE(l.time, ''), ?, now(), now()
		FROM shift_occurrences o
		JOIN shift_passengers sp ON sp.shift_id = o.shift_id
		LEFT JOIN shift_locations l ON l.shift_id = o.shift_id AND l.sequence = sp.location_sequence
		WHERE o.occurrence_date >= ?
		  AND o.occurrence_date <= ?
		  AND o.status = ?
		  AND to_char(sp.added_at AT TIME ZONE ?, 'YYYY-MM-DD HH24:MI') <= o.starts_at
		  AND (sp.removed_at IS NULL OR to_char(sp.removed_at AT TIME ZONE ?, 'YYYY-MM-DD HH24:MI') > o.starts_at)`

	args := []interface{}{
		constants.Attendance_Present,
		fromDate,
		toDate,
		constants.Occurrence_Status_Scheduled,
		constants.Business_Location_Name,
		constants.Business_Location_Name,
	}

	if shiftId != "" {
		sql += " AND o.shift_id = ?"
		args = append(args, shiftId)
	}

	sql += " ON CONFLICT (occurrence_id, passenger_id) DO NOTHING"

	return db.Exec(sql, args...).Error
}

// MaterializeOccurrences writes the trips between two dates and their attendance.
func MaterializeOccurrences(db *gorm.DB, fromDate, toDate, shiftId string) error {
	if err := CreateOccurrences(db, fromDate, toDate, shiftId); err != nil {
		return err
	}

	return FillOccurrenceAttendance(db, fromDate, toDate, shiftId)
}

// GetPlaceNotificationSetting returns the place notification setting of one user, a
// setting with no id when they never saved one.
func GetPlaceNotificationSetting(orgCtx *gin.Context, userType string, userId string) (setting postgress.PlaceNotificationSetting, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).
		Where(`user_type = ? AND user_id = ?`, userType, userId).
		Limit(1).
		Find(&setting).Error
	return
}

// SavePlaceNotificationSetting writes a user's whole setting in one statement, the places
// sent replace the ones kept before.
func SavePlaceNotificationSetting(orgCtx *gin.Context, setting *postgress.PlaceNotificationSetting) (err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_type"}, {Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"fcm", "enabled", "places", "updated_at"}),
		}).
		Create(setting).Error
	return
}

// GetPlaceAlertRecipients returns one page of the devices that follow any of the places:
// users of the type with place notifications switched on, and for drivers only active
// ones with an fcm on record. The places overlap is served by the GIN index on places.
// Pages are walked by setting id, pass the last id of a page to read the next one.
func GetPlaceAlertRecipients(orgCtx context.Context, userType string, places []string, afterId string, limit int) (recipients []PlaceAlertRecipient, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := DatabaseConn.Postgres.WithContext(ctx).
		Table("place_notification_settings AS s").
		Where("s.user_type = ? AND s.enabled = ? AND s.places && ?", userType, true, pq.Array(places)).
		Where("s.id > ?", afterId).
		Order("s.id").
		Limit(limit)

	if userType == constants.Role_Driver {
		// the setting belongs to the account, so it only reaches somebody whose
		// account and whose driving are both switched on
		query = query.
			Select("s.id AS setting_id, f.fcm AS fcm").
			Joins("JOIN users u ON u.id = s.user_id AND u.status = ?", constants.Status_Active).
			Joins("JOIN user_roles r ON r.user_id = s.user_id AND r.role = ? AND r.status = ?", constants.Role_Driver, constants.Status_Active).
			Joins("JOIN user_fcms f ON f.user_id = s.user_id AND f.fcm <> ''")
	} else {
		query = query.
			Select("s.id AS setting_id, s.fcm AS fcm").
			Where("s.fcm <> ''")
	}

	err = query.Scan(&recipients).Error
	return
}

////////////////////////////// DRIVER RATING //////////////////////////////

// SaveDriverRating records what a passenger said about one trip and folds it into the
// driver's average, together, so the average is never out of step with the ratings.
// The driver's profile row is locked first: two passengers rating the same driver at
// once would otherwise both read the old average and one of them would be lost, and
// the same lock is what makes the already-rated check safe against a double tap.
//
// The average carries on from whatever was there before this table existed, which is
// why it is moved by one vote rather than recomputed from the ratings.
func SaveDriverRating(orgCtx *gin.Context, rating *postgress.DriverRating) error {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	return DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var profile postgress.DriverProfile
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", rating.DriverID).
			First(&profile).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return constants.Refuse(constants.Rating_Driver_Gone)
			}
			return err
		}

		var given int64
		if err := tx.Model(&postgress.DriverRating{}).
			Where("passenger_id = ?", rating.PassengerID).
			Where("source = ?", rating.Source).
			Where("trip_id = ?", rating.TripID).
			Count(&given).Error; err != nil {
			return err
		}
		if given > 0 {
			return constants.Refuse(constants.Rating_Already_Given)
		}

		if err := tx.Create(rating).Error; err != nil {
			return err
		}

		votes := 0
		if parsed, err := strconv.Atoi(profile.NumberOfVotes); err == nil && parsed > 0 {
			votes = parsed
		}
		average, _ := strconv.ParseFloat(profile.Rating, 64)
		average = (average*float64(votes) + float64(rating.Rating)) / float64(votes+1)

		return tx.Model(&postgress.DriverProfile{}).
			Where("user_id = ?", rating.DriverID).
			Updates(map[string]interface{}{
				"rating":          fmt.Sprintf("%.2f", average),
				"number_of_votes": strconv.Itoa(votes + 1),
				"updated_at":      time.Now(),
			}).Error
	})
}

// RefuseRepeatBooking refuses a second booking by the same number on one ride. It is
// called after the seats were taken with the guarded UPDATE, which locks the ride row,
// so two bookings racing with the same number are checked one after the other.
func RefuseRepeatBooking(tx *gorm.DB, rideId, mobileNumber string) error {
	var held int64
	if err := tx.Model(&postgress.RideBooking{}).
		Where("ride_id = ? AND mobile_number = ?", rideId, mobileNumber).
		Count(&held).Error; err != nil {
		return err
	}

	if held > 0 {
		return constants.Refuse(constants.Ride_Already_Booked_By_Number)
	}

	return nil
}

// VehicleNumberTaken says whether a live vehicle other than exceptId already has this
// plate, compared by its key (see utils.VehicleNumberKey: case, spaces and
// punctuation ignored), so "ICT-10A" and "ICT10A" are the same plate and rows stored
// before plates were normalised are matched too. key is the caller's
// utils.VehicleNumberKey of the plate. Deleted vehicles carry a DEL_ prefix and never
// count.
func VehicleNumberTaken(orgCtx context.Context, key, exceptId string) (bool, error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	return plateTaken(DatabaseConn.Postgres.WithContext(ctx), key, exceptId)
}

func plateTaken(tx *gorm.DB, key, exceptId string) (bool, error) {
	var taken int64
	err := tx.Model(&postgress.Vehicle{}).
		Where("REGEXP_REPLACE(UPPER(vehicle_number), '[[:space:][:punct:]]', '', 'g') = ?", key).
		Where("vehicle_number NOT LIKE 'DEL\\_%'").
		Where("id <> ?", exceptId).
		Count(&taken).Error

	return taken > 0, err
}

// ClaimVehiclePlate is the check VehicleNumberTaken makes, repeated inside the
// transaction that writes the plate and under a lock on its key. The unique index
// only stops an exact repeat, so without this two spellings of one plate ("ICT-10A"
// and "ICT10A") sent at the same moment could both pass the early check and both be
// written.
func ClaimVehiclePlate(tx *gorm.DB, key, number, exceptId string) error {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "vehicle:plate:"+key).Error; err != nil {
		return err
	}

	taken, err := plateTaken(tx, key, exceptId)
	if err != nil {
		return err
	}
	if taken {
		return constants.Refuse(fmt.Sprintf(constants.Vehicle_Number_Taken, number))
	}

	return nil
}

// ShiftOwnerNotices builds one notice per shift for the owner of its service, naming
// the person and the shift. An owner is not told about their own suspension.
func ShiftOwnerNotices(tx *gorm.DB, shiftIds []string, personId, notificationType, title, message string) (notices []OwnerNotice, err error) {
	var rows []struct {
		ShiftID   string
		ShiftName string
		ServiceID string
		OwnerID   string
		Person    string
	}

	if err = tx.Table("shifts").
		Select(`shifts.id AS shift_id, shifts.name AS shift_name, shifts.service_id,
			pick_drop_services.owner_driver_id AS owner_id, COALESCE(people.name, '') AS person`).
		Joins("JOIN pick_drop_services ON pick_drop_services.id = shifts.service_id").
		Joins("LEFT JOIN users AS people ON people.id = ?", personId).
		Where("shifts.id IN ?", shiftIds).
		Order("shifts.name").
		Scan(&rows).Error; err != nil {
		return
	}

	for _, row := range rows {
		if row.OwnerID == personId {
			continue
		}

		notices = append(notices, OwnerNotice{
			OwnerId: row.OwnerID,
			Type:    notificationType,
			Title:   title,
			Message: fmt.Sprintf(message, row.Person, row.ShiftName),
			Data:    map[string]string{"shiftId": row.ShiftID, "serviceId": row.ServiceID},
		})
	}

	return
}

////////////////////////////// VERIFICATION //////////////////////////////

// syncRoleVerified makes the badge on a role's profile say what the approved
// verification requests say: verified while at least one stands, and not otherwise.
// It is the only thing that writes the flag, so approving, revoking and a role being
// given up can never leave the two disagreeing. A role with no badge of its own does
// nothing, the day passengers can be verified it is one more case here.
func syncRoleVerified(tx *gorm.DB, userId, role string) error {
	switch role {
	case constants.Role_Driver:
		return tx.Exec(`
			UPDATE driver_profiles
			SET verified = EXISTS (
					SELECT 1 FROM verification_requests
					WHERE user_id = driver_profiles.user_id AND role = ? AND status = ?),
				verified_at = CASE
					WHEN EXISTS (
						SELECT 1 FROM verification_requests
						WHERE user_id = driver_profiles.user_id AND role = ? AND status = ?)
					THEN COALESCE(verified_at, NOW())
					ELSE NULL END,
				updated_at = NOW()
			WHERE user_id = ?`,
			role, constants.Verification_Status_Approved,
			role, constants.Verification_Status_Approved,
			userId).Error
	default:
		return nil
	}
}

// checkVerificationReady is where a kind of verification says whether a request has
// what it needs before an admin may approve it. Identity needs nothing today. A kind
// that checks documents refuses here until they are all in, and nothing around it
// has to change.
func checkVerificationReady(request postgress.VerificationRequest) error {
	switch request.Kind {
	default:
		return nil
	}
}

// archiveVerificationRequests copies a role's verification requests to their archive
// and removes them, because the role they were made in is going away.
func archiveVerificationRequests(tx *gorm.DB, userId, role, deletedBy string) error {
	var requests []postgress.VerificationRequest
	if err := tx.Where("user_id = ? AND role = ?", userId, role).Find(&requests).Error; err != nil {
		return err
	}

	for _, request := range requests {
		archived := postgress.DELVerificationRequest{
			ID:         request.ID,
			UserID:     request.UserID,
			Role:       request.Role,
			Kind:       request.Kind,
			Status:     request.Status,
			Message:    request.Message,
			Documents:  request.Documents,
			ReviewNote: request.ReviewNote,
			ReviewedBy: request.ReviewedBy,
			ReviewedAt: request.ReviewedAt,
			DeletedBy:  deletedBy,
			CreatedAt:  request.CreatedAt,
			UpdatedAt:  time.Now(),
		}

		if err := tx.Create(&archived).Error; err != nil {
			return err
		}
	}

	return tx.Where("user_id = ? AND role = ?", userId, role).Delete(&postgress.VerificationRequest{}).Error
}

// CreateVerificationRequest opens a request for a kind of verification in a role. A
// person who is already verified, or who already has a request waiting, is refused.
func CreateVerificationRequest(orgCtx context.Context, userId, role, kind, message string) (request postgress.VerificationRequest, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	if !constants.VerificationKindAllowed(kind, role) {
		return request, constants.Refuse(fmt.Sprintf(constants.Invalid_Data, "kind"))
	}

	err = DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// the profile row is locked so two applications, or an application and a
		// revoke, are taken one after the other
		var verified bool
		if err := tx.Table("driver_profiles").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("verified").
			Where("user_id = ?", userId).
			Take(&verified).Error; err != nil {
			return err
		}

		if verified {
			return constants.Refuse(constants.Verification_Already_Verified)
		}

		var open int64
		if err := tx.Model(&postgress.VerificationRequest{}).
			Where("user_id = ? AND role = ? AND kind = ? AND status = ?", userId, role, kind, constants.Verification_Status_Pending).
			Count(&open).Error; err != nil {
			return err
		}

		if open > 0 {
			return constants.Refuse(constants.Verification_Already_Pending)
		}

		request = postgress.VerificationRequest{
			ID:        GenerateUUID(),
			UserID:    userId,
			Role:      role,
			Kind:      kind,
			Status:    constants.Verification_Status_Pending,
			Message:   message,
			Documents: "[]",
		}

		return tx.Create(&request).Error
	})

	return
}

// VerificationDocument is one document sent with a verification request. File is where
// it is kept under the private folder and never leaves the server.
type VerificationDocument struct {
	ID         string    `json:"id"`
	Label      string    `json:"label"`
	File       string    `json:"file"`
	UploadedAt time.Time `json:"uploadedAt"`
}

// AddVerificationDocument attaches a stored document to a request still waiting for an
// answer, one that belongs to the person sending it
func AddVerificationDocument(orgCtx context.Context, userId, requestId, label, file string) (documents []VerificationDocument, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var request postgress.VerificationRequest
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ? AND status = ?", requestId, userId, constants.Verification_Status_Pending).
			Take(&request).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return constants.Refuse(constants.Verification_No_Open_Request)
			}
			return err
		}

		if err := json.Unmarshal([]byte(request.Documents), &documents); err != nil {
			documents = nil
		}

		if len(documents) >= constants.Verification_Max_Documents {
			return constants.Refuse(fmt.Sprintf(constants.Verification_Too_Many_Docs, constants.Verification_Max_Documents))
		}

		documents = append(documents, VerificationDocument{ID: GenerateUUID(), Label: label, File: file, UploadedAt: time.Now().UTC()})

		encoded, err := json.Marshal(documents)
		if err != nil {
			return err
		}

		return tx.Model(&postgress.VerificationRequest{}).Where("id = ?", requestId).
			Updates(map[string]any{"documents": string(encoded), "updated_at": time.Now()}).Error
	})

	return
}

// FindVerificationDocument is one document by its id, whichever request carries it
func FindVerificationDocument(orgCtx context.Context, documentId string) (document VerificationDocument, requestId string, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	needle, _ := json.Marshal([]map[string]string{{"id": documentId}})

	var request postgress.VerificationRequest
	if err = DatabaseConn.Postgres.WithContext(ctx).
		Where("documents @> ?::jsonb", string(needle)).Take(&request).Error; err != nil {
		return
	}

	var documents []VerificationDocument
	if err = json.Unmarshal([]byte(request.Documents), &documents); err != nil {
		return
	}

	for _, candidate := range documents {
		if candidate.ID == documentId {
			return candidate, request.ID, nil
		}
	}

	return document, "", gorm.ErrRecordNotFound
}

// WithdrawVerificationRequest takes back a request nobody has answered yet.
func WithdrawVerificationRequest(orgCtx context.Context, userId, role, requestId string) error {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	result := DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.VerificationRequest{}).
		Where("id = ? AND user_id = ? AND role = ? AND status = ?", requestId, userId, role, constants.Verification_Status_Pending).
		Updates(map[string]interface{}{"status": constants.Verification_Status_Withdrawn, "updated_at": time.Now()})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return constants.Refuse(constants.Verification_Not_Open)
	}

	return nil
}

// GetVerificationStatus says whether somebody is verified in a role, and gives the
// latest request they made for it, which is nil if they never asked.
func GetVerificationStatus(orgCtx context.Context, userId, role string) (verified bool, verifiedAt *time.Time, latest *postgress.VerificationRequest, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	db := DatabaseConn.Postgres.WithContext(ctx)

	var profile postgress.DriverProfile
	if role == constants.Role_Driver {
		if err = db.Where("user_id = ?", userId).Take(&profile).Error; err != nil {
			return
		}

		verified, verifiedAt = profile.Verified, profile.VerifiedAt
	}

	var requests []postgress.VerificationRequest
	if err = db.Where("user_id = ? AND role = ?", userId, role).
		Order("created_at DESC").Limit(1).Find(&requests).Error; err != nil {
		return
	}

	if len(requests) > 0 {
		latest = &requests[0]
	}

	return
}

// GetVerificationRequests lists the requests for a role, newest first, filtered by
// status (all of them for "all") and optionally by kind.
func GetVerificationRequests(orgCtx context.Context, role, status, kind string, page, pageSize int) (rows []postgress.VerificationDetails, totalRows int64, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	filter := func() *gorm.DB {
		query := DatabaseConn.Postgres.WithContext(ctx).
			Table("verification_requests").
			Where("verification_requests.role = ?", role)

		if status != constants.Verification_Status_All {
			query = query.Where("verification_requests.status = ?", status)
		}

		if kind != "" {
			query = query.Where("verification_requests.kind = ?", kind)
		}

		return query
	}

	if err = filter().Count(&totalRows).Error; err != nil {
		return
	}

	err = filter().
		Select(`verification_requests.id,
			verification_requests.user_id,
			users.name AS user_name,
			COALESCE(users.mobile, '') AS user_mobile,
			verification_requests.role,
			verification_requests.kind,
			verification_requests.status,
			verification_requests.message,
			verification_requests.documents::text AS documents,
			verification_requests.review_note,
			verification_requests.reviewed_by,
			verification_requests.reviewed_at,
			COALESCE(driver_profiles.rating, '') AS rating,
			COALESCE(driver_profiles.number_of_votes, '') AS number_of_votes,
			COALESCE(driver_profiles.verified, false) AS verified,
			verification_requests.created_at`).
		Joins("JOIN users ON users.id = verification_requests.user_id").
		Joins("LEFT JOIN driver_profiles ON driver_profiles.user_id = verification_requests.user_id").
		Order("verification_requests.created_at DESC, verification_requests.id").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Scan(&rows).Error

	return
}

// DecideVerificationRequest is the admin's answer to a request: approve or reject one
// that is waiting, or revoke one that was approved. The badge follows from the
// approved requests, so it is switched on and off by this and nothing else.
func DecideVerificationRequest(orgCtx context.Context, adminId, requestId, action, note string) (request postgress.VerificationRequest, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", requestId).
			Take(&request).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return constants.Refuse(constants.Verification_Not_Open)
			}

			return err
		}

		var next string
		switch action {
		case constants.Verification_Action_Approve:
			next = constants.Verification_Status_Approved
		case constants.Verification_Action_Reject:
			next = constants.Verification_Status_Rejected
		case constants.Verification_Action_Revoke:
			next = constants.Verification_Status_Revoked
		default:
			return constants.Refuse(fmt.Sprintf(constants.Invalid_Data, "action"))
		}

		if action == constants.Verification_Action_Revoke {
			if request.Status != constants.Verification_Status_Approved {
				return constants.Refuse(constants.Verification_Not_Approved)
			}
		} else if request.Status != constants.Verification_Status_Pending {
			return constants.Refuse(constants.Verification_Not_Open)
		}

		if action == constants.Verification_Action_Approve {
			if err := checkVerificationReady(request); err != nil {
				return err
			}
		}

		now := time.Now()
		if err := tx.Model(&postgress.VerificationRequest{}).
			Where("id = ?", request.ID).
			Updates(map[string]interface{}{
				"status":      next,
				"review_note": note,
				"reviewed_by": adminId,
				"reviewed_at": now,
				"updated_at":  now,
			}).Error; err != nil {
			return err
		}

		request.Status, request.ReviewNote, request.ReviewedBy, request.ReviewedAt = next, note, adminId, &now

		return syncRoleVerified(tx, request.UserID, request.Role)
	})

	return
}

////////////////////////////// ADMIN CONSOLE //////////////////////////////

// GetAdminRole reads the console role an admin holds, empty when they have none.
func GetAdminRole(orgCtx context.Context, userId string) (role string, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	var profile postgress.AdminProfile
	err = DatabaseConn.Postgres.WithContext(ctx).Where("user_id = ?", userId).Take(&profile).Error
	role = profile.AdminRole

	return
}

// RecordAudit writes one line of the audit trail. It never fails the action it
// describes, the trail losing a line is logged and nothing more.
func RecordAudit(orgCtx context.Context, adminId, action, targetType, targetId, detail, ip string) {
	if len(detail) > constants.Audit_Detail_Max_Length {
		detail = detail[:constants.Audit_Detail_Max_Length]
	}

	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err := DatabaseConn.Postgres.WithContext(ctx).Create(&postgress.AuditLog{
		ID:         GenerateUUID(),
		AdminID:    adminId,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetId,
		Detail:     detail,
		IP:         ip,
	}).Error
	if err != nil {
		logger.LogError("audit", err)
	}
}

// GetAppSettings is every setting with its value, the default where nobody set one.
func GetAppSettings(orgCtx context.Context) (values map[string]any, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	var rows []postgress.AppSetting
	if err = DatabaseConn.Postgres.WithContext(ctx).Find(&rows).Error; err != nil {
		return
	}

	values = make(map[string]any, len(constants.Settings))
	for _, def := range constants.Settings {
		values[def.Key] = def.Default
	}

	for _, row := range rows {
		var value any
		if _, known := values[row.Key]; known && json.Unmarshal([]byte(row.Value), &value) == nil {
			values[row.Key] = value
		}
	}

	return
}

////////////////////////////// PROFILE, PICTURES, RIDE EDITS //////////////////////////////

// SetUserMobile moves an account to a new number. The number is unique, so a number
// somebody took in the meantime is refused here whatever was checked before.
func SetUserMobile(orgCtx context.Context, userId, mobile string) error {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	result := DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.User{}).Where("id = ?", userId).
		Updates(map[string]any{"mobile": mobile, "updated_at": time.Now()})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

// RideRiders are the accounts holding a seat on a ride, found by the number they
// booked with. A rider who booked by number alone has no account and no app to tell.
func RideRiders(tx *gorm.DB, rideId string) (userIds []string, err error) {
	err = tx.Table("ride_bookings").
		Distinct("riders.id").
		Joins("JOIN users AS riders ON riders.mobile = ride_bookings.mobile_number").
		Where("ride_bookings.ride_id = ?", rideId).
		Where("riders.status = ?", constants.Status_Active).
		Pluck("riders.id", &userIds).Error

	return
}

// CancelledBooking is what a cancelled booking was, so the other side can be told.
type CancelledBooking struct {
	RideID        string
	DriverID      string
	VehicleNumber string
	Name          string
	MobileNumber  string
	Seats         int
	StartDatetime string
	StartLocation string
	EndLocation   string
}

// CancelRideBooking removes a seat booking and gives its seats back to the ride, in one
// transaction. Whoever cancels has to be the booking's own side: a rider gives the number
// the booking was made with, a driver is the ride's driver. The one that is not asking is
// left empty. A booking that is not theirs is reported as not found.
func CancelRideBooking(orgCtx context.Context, bookingId, mobileNumber, driverId string) (cancelled CancelledBooking, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var booking postgress.RideBooking
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("booking_id = ?", bookingId).First(&booking).Error; e != nil {
			return e
		}

		if mobileNumber != "" && booking.MobileNumber != mobileNumber {
			return gorm.ErrRecordNotFound
		}

		var ride struct {
			DriverID      string
			VehicleNumber string
			StartDatetime string
			StartLocation string
			EndLocation   string
		}
		if e := tx.Raw(`
			SELECT r.driver_id, COALESCE(v.vehicle_number, '') AS vehicle_number,
			       r.start_datetime, r.start_location, r.end_location
			FROM rides r LEFT JOIN vehicles v ON v.id = r.vehicle_id
			WHERE r.id = ?`, booking.RideID).Scan(&ride).Error; e != nil {
			return e
		}
		if driverId != "" && ride.DriverID != driverId {
			return gorm.ErrRecordNotFound
		}

		if e := tx.Delete(&postgress.RideBooking{}, "id = ?", booking.ID).Error; e != nil {
			return e
		}
		if e := tx.Exec(`UPDATE rides SET seats_taken = GREATEST(seats_taken - ?, 0) WHERE id = ?`,
			booking.Seats, booking.RideID).Error; e != nil {
			return e
		}

		cancelled = CancelledBooking{
			RideID: booking.RideID, DriverID: ride.DriverID, VehicleNumber: ride.VehicleNumber,
			Name: booking.Name, MobileNumber: booking.MobileNumber, Seats: booking.Seats,
			StartDatetime: ride.StartDatetime, StartLocation: ride.StartLocation, EndLocation: ride.EndLocation,
		}
		return nil
	})

	return
}

////////////////////////////// CHAT //////////////////////////////

// chatMemberStands is the rule for a member row (aliased m, its group aliased g) still
// counting: the row is approved, the account and the role it was taken in are active,
// and the person is still an approved member of the group's service on that side. A
// person who leaves the service therefore stops reading its groups without anything
// having to remember to take them out.
const chatMemberStands = `m.status = 'approved'
	AND EXISTS (SELECT 1 FROM users u JOIN user_roles r ON r.user_id = u.id AND r.role = m.role
		WHERE u.id = m.user_id AND u.status = 'active' AND r.status = 'active')
	AND ((m.role = 'passenger' AND EXISTS (SELECT 1 FROM pick_drop_passengers p
			WHERE p.service_id = g.service_id AND p.passenger_id = m.user_id AND p.status = 'approved'))
		OR (m.role = 'driver' AND EXISTS (SELECT 1 FROM pick_drop_drivers d
			WHERE d.service_id = g.service_id AND d.driver_id = m.user_id AND d.status = 'approved')))`

// ChatMemberStandsCondition is chatMemberStands for a query of its own, which has to
// alias chat_group_members as m and chat_groups as g.
func ChatMemberStandsCondition() string {
	return chatMemberStands
}

// RideSeatIsChilds is the rule for a booking (aliased b) being a sub account's (aliased
// child): bookings only carry the phone number, which is the parent's, so a booking made
// under the child's name is the child's. Names are compared without case or extra spaces.
const RideSeatIsChilds = `lower(btrim(regexp_replace(b.name, '\s+', ' ', 'g'))) = lower(btrim(regexp_replace(child.name, '\s+', ' ', 'g')))`

// ChatAudience is everybody who reads a group right now: the owner of its service and
// every member whose place still stands.
func ChatAudience(db *gorm.DB, groupId string) (recipients []postgress.ChatRecipient, err error) {
	err = db.Raw(`
		SELECT s.owner_driver_id AS user_id, 'driver' AS role, '' AS parent_id
		FROM chat_groups g
		JOIN pick_drop_services s ON s.id = g.service_id
		WHERE g.id = ?
		UNION
		SELECT m.user_id, m.role, COALESCE(users.parent_id, '') AS parent_id
		FROM chat_group_members m
		JOIN chat_groups g ON g.id = m.group_id
		JOIN users ON users.id = m.user_id
		WHERE g.id = ? AND `+chatMemberStands+`
		UNION
		SELECT g.created_by, 'driver', ''
		FROM chat_groups g
		WHERE g.id = ? AND g.ride_id <> ''
		AND EXISTS (SELECT 1 FROM users d WHERE d.id = g.created_by AND d.status = 'active')
		UNION
		SELECT asker.id, 'passenger', COALESCE(asker.parent_id, '')
		FROM chat_groups g
		JOIN users asker ON asker.id = g.passenger_id AND asker.status = 'active'
		WHERE g.id = ? AND g.passenger_id <> ''
		UNION
		SELECT riders.id, 'passenger', COALESCE(riders.parent_id, '')
		FROM chat_groups g
		JOIN ride_bookings b ON b.ride_id = g.ride_id
		JOIN users riders ON riders.mobile = b.mobile_number AND riders.status = 'active'
		WHERE g.id = ? AND g.passenger_id = ''
		UNION
		SELECT child.id, 'passenger', child.parent_id
		FROM chat_groups g
		JOIN ride_bookings b ON b.ride_id = g.ride_id
		JOIN users parent ON parent.mobile = b.mobile_number AND parent.status = 'active'
		JOIN users child ON child.parent_id = parent.id AND child.status = 'active'
		WHERE g.id = ? AND g.passenger_id = '' AND `+RideSeatIsChilds, groupId, groupId, groupId, groupId, groupId, groupId).Scan(&recipients).Error

	return
}

// EndedRideChat is a ride's chat that has just been archived, with who was reading it.
type EndedRideChat struct {
	GroupID  string
	RideID   string
	Audience []postgress.ChatRecipient
}

// PublishRideChatsEnded tells whoever was reading the chats of rides that have just
// been archived, so their apps drop them. Call it after the transaction committed. A
// failure is logged and no more: an app that missed it finds the chat gone the next
// time it looks.
func PublishRideChatsEnded(sessionId string, ended []EndedRideChat) {
	for _, chat := range ended {
		ids := make([]string, 0, len(chat.Audience))
		for _, recipient := range chat.Audience {
			ids = append(ids, recipient.UserID)
		}
		if len(ids) == 0 {
			continue
		}

		frame, err := json.Marshal(map[string]any{
			"type": constants.Chat_Event_Group_Ended,
			"data": map[string]string{constants.NOTIFICATION_KEY_GROUP_ID: chat.GroupID, "rideId": chat.RideID},
		})
		if err != nil {
			logger.LogError(sessionId, err)
			continue
		}

		if err = redis.PublishMessage(DatabaseConn.RedisConn, redis.CHAT_CHANNEL, redis.ChatEvent{UserIds: ids, Frame: frame}); err != nil {
			logger.LogError(sessionId, "failed to publish a chat event error: "+err.Error())
		}
	}
}

// ArchiveRideChats moves the chats of these rides out of the live tables, inside the
// caller's transaction: the group, its messages and its read marks are copied to the
// del_chat_* tables and then deleted. It is for rides that are over or cancelled, so a
// ride's conversation does not outlive the trip. Rides with no chat are skipped. The
// audience is read before anything goes, for telling open apps once the caller commits.
func ArchiveRideChats(tx *gorm.DB, rideIds []string, reason string) (ended []EndedRideChat, err error) {
	if len(rideIds) == 0 {
		return
	}

	var groups []postgress.ChatGroup
	if err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("ride_id IN ?", rideIds).Find(&groups).Error; err != nil || len(groups) == 0 {
		return
	}

	groupIds := make([]string, 0, len(groups))
	for _, group := range groups {
		audience, e := ChatAudience(tx, group.ID)
		if e != nil {
			return nil, e
		}
		ended = append(ended, EndedRideChat{GroupID: group.ID, RideID: group.RideID, Audience: audience})
		groupIds = append(groupIds, group.ID)
	}

	statements := []string{
		`INSERT INTO del_chat_groups (id, service_id, ride_id, passenger_id, blocked_at, name, description, status, created_by, created_at, updated_at, archive_reason, archived_at)
			SELECT id, service_id, ride_id, passenger_id, blocked_at, name, description, status, created_by, created_at, updated_at, ?, now()
			FROM chat_groups WHERE id IN ? ON CONFLICT (id) DO NOTHING`,
		`INSERT INTO del_chat_messages (id, seq, group_id, sender_id, kind, body, poll_id, data, client_message_id, deleted_by, deleted_at, created_at)
			SELECT id, seq, group_id, sender_id, kind, body, poll_id, data, client_message_id, deleted_by, deleted_at, created_at
			FROM chat_messages WHERE group_id IN ? ON CONFLICT (id) DO NOTHING`,
		`INSERT INTO del_chat_reads (group_id, user_id, read_seq, updated_at)
			SELECT group_id, user_id, read_seq, updated_at FROM chat_reads WHERE group_id IN ?
			ON CONFLICT (group_id, user_id) DO NOTHING`,
		`DELETE FROM chat_reads WHERE group_id IN ?`,
		`DELETE FROM chat_messages WHERE group_id IN ?`,
		`DELETE FROM chat_groups WHERE id IN ?`,
	}
	arguments := [][]any{{reason, groupIds}, {groupIds}, {groupIds}, {groupIds}, {groupIds}, {groupIds}}

	for index, statement := range statements {
		if err = tx.Exec(statement, arguments[index]...).Error; err != nil {
			return nil, err
		}
	}

	return
}

// ActiveChatGroupsOfShift is the groups that hear a shift's trips.
func ActiveChatGroupsOfShift(db *gorm.DB, shiftId string) (groups []postgress.ChatGroup, err error) {
	err = db.Table("chat_groups").
		Select("chat_groups.*").
		Joins("JOIN chat_group_shifts ON chat_group_shifts.group_id = chat_groups.id").
		Joins("JOIN pick_drop_services ON pick_drop_services.id = chat_groups.service_id").
		Where("chat_group_shifts.shift_id = ?", shiftId).
		Where("chat_groups.status = ?", constants.Chat_Group_Status_Active).
		Where("pick_drop_services.status = ?", constants.Status_Active).
		Find(&groups).Error

	return
}

// PostChatMessage writes a message inside the caller's transaction. It holds the
// group's row until that transaction ends, so the sequence numbers of one group are
// committed in the order they were handed out and a client catching up from the last
// one it saw can never miss one that was still being written.
func PostChatMessage(tx *gorm.DB, message *postgress.ChatMessage) error {
	var group postgress.ChatGroup
	if err := tx.Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).
		Where("id = ?", message.GroupID).
		Where("status = ?", constants.Chat_Group_Status_Active).
		Take(&group).Error; err != nil {
		return err
	}

	if message.ID == "" {
		message.ID = GenerateUUID()
	}
	message.CreatedAt = time.Now()

	if err := tx.Create(message).Error; err != nil {
		return err
	}

	return tx.Model(&postgress.ChatMessage{}).Where("id = ?", message.ID).Pluck("seq", &message.Seq).Error
}

// ChatPollVotes is the votes of a poll that still count: those of passengers whose place
// in the poll's group still stands. Somebody who left the group or the service stops
// counting, and stops holding a seat.
func ChatPollVotes(db *gorm.DB, pollId string) (votes []postgress.ChatVote, err error) {
	err = db.Raw(`
		SELECT v.user_id, users.name AS user_name, v.option_id
		FROM chat_poll_votes v
		JOIN chat_polls p ON p.id = v.poll_id
		JOIN chat_groups g ON g.id = p.group_id
		JOIN chat_group_members m ON m.group_id = g.id AND m.user_id = v.user_id AND m.role = 'passenger'
		JOIN users ON users.id = v.user_id
		WHERE v.poll_id = ? AND `+chatMemberStands+`
		ORDER BY v.created_at, v.user_id`, pollId).Scan(&votes).Error

	return
}

// OpenRideChat makes the chat of a ride when a seat is booked on it, so that it exists
// for the driver and the rider to write in before either has opened it. Run it inside
// the booking's transaction. A chat already open is left as it is.
func OpenRideChat(tx *gorm.DB, rideId string) error {
	return tx.Exec(`
		INSERT INTO chat_groups (id, service_id, ride_id, name, description, status, created_by, created_at, updated_at)
		SELECT ?, '', r.id, r.start_location || ' → ' || r.end_location, 'Departs ' || r.start_datetime, ?, r.driver_id, now(), now()
		FROM rides r WHERE r.id = ? AND r.is_active = true
		ON CONFLICT (ride_id) WHERE ride_id <> '' AND passenger_id = '' DO NOTHING`,
		GenerateUUID(), constants.Chat_Group_Status_Active, rideId).Error
}

// BookedInquiryMessage is a "Seat booked" system message posted into the inquiry chats
// the people who now hold a seat had opened with the ride's driver, so the driver sees
// that the person they were talking to has booked. The chats are kept as they are.
type BookedInquiryMessage struct {
	Group   postgress.ChatGroup
	Message postgress.ChatMessage
}

// PostBookedInquiryMessages runs inside the booking's transaction. The booking row is
// made under a phone number and a name, so the people it seats are the accounts with
// that number and the sub accounts of one of them with that name. It returns what was
// posted, for DeliverBookedInquiryMessages once the transaction has committed.
func PostBookedInquiryMessages(tx *gorm.DB, rideId, mobileNumber, name string) (posted []BookedInquiryMessage, err error) {
	var groups []postgress.ChatGroup
	if err = tx.Raw(`
		SELECT g.* FROM chat_groups g
		WHERE g.ride_id = ? AND g.passenger_id <> '' AND g.status = ?
			AND (g.passenger_id IN (SELECT id FROM users WHERE mobile = ? AND status = 'active')
				OR g.passenger_id IN (
					SELECT child.id FROM users parent
					JOIN users child ON child.parent_id = parent.id AND child.status = 'active'
					WHERE parent.mobile = ? AND parent.status = 'active'
						AND lower(btrim(regexp_replace(?, '\s+', ' ', 'g'))) = lower(btrim(regexp_replace(child.name, '\s+', ' ', 'g')))))`,
		rideId, constants.Chat_Group_Status_Active, mobileNumber, mobileNumber, name).Scan(&groups).Error; err != nil {
		return
	}

	for _, group := range groups {
		message := postgress.ChatMessage{GroupID: group.ID, Kind: constants.Chat_Message_System, Body: constants.Chat_System_Seat_Booked}
		if err = PostChatMessage(tx, &message); err != nil {
			return nil, err
		}
		posted = append(posted, BookedInquiryMessage{Group: group, Message: message})
	}

	return
}

////////////////////////////// AGENTS //////////////////////////////
// An agent brings people to the platform and is paid for it. What is shared between
// the agent's own app, the console, registration, the otp and the places an activity
// happens lives here, because none of those services may import another.

// NormalizeAgentCode is a code as it is stored, however somebody typed it
func NormalizeAgentCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	code = strings.ReplaceAll(code, "-", "")

	return strings.ReplaceAll(code, " ", "")
}

// newAgentCode is the code an agent is known by: a prefix and random letters and
// digits with the look-alikes left out, so it can be read out over a phone
func newAgentCode() (string, error) {
	chars := constants.Agent_Code_Chars
	code := make([]byte, constants.Agent_Code_Length)

	for i := range code {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			return "", err
		}

		code[i] = chars[n.Int64()]
	}

	return constants.Agent_Code_Prefix + string(code), nil
}

// CreateAgentProfile writes the agent's own row with a code nobody else has
func CreateAgentProfile(tx *gorm.DB, userId, address, createdBy string) (code string, err error) {
	for attempt := 0; attempt < 5; attempt++ {
		if code, err = newAgentCode(); err != nil {
			return
		}

		var taken int64
		if err = tx.Model(&postgress.AgentProfile{}).Where("code = ?", code).Count(&taken).Error; err != nil {
			return
		}

		if taken == 0 {
			err = tx.Create(&postgress.AgentProfile{UserID: userId, Code: code, Address: address, CreatedBy: createdBy}).Error
			return
		}
	}

	return "", errors.New("could not find a free agent code")
}

// GetAgentByCode finds the agent a referral code belongs to, working or not
func GetAgentByCode(orgCtx context.Context, code string) (profile postgress.AgentProfile, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Where("code = ?", NormalizeAgentCode(code)).Take(&profile).Error

	return
}

// AgentIsActive says whether an agent can still earn: their account and their agent
// role both work. Blocking an agent switches the role off, which is all this reads.
func AgentIsActive(db *gorm.DB, agentId string) bool {
	var working int64
	db.Table("user_roles").
		Joins("JOIN users ON users.id = user_roles.user_id").
		Where("user_roles.user_id = ? AND user_roles.role = ? AND user_roles.status = ? AND users.status = ?",
			agentId, constants.Role_Agent, constants.Status_Active, constants.Status_Active).
		Count(&working)

	return working > 0
}

// AgentRateFor is what an agent earns for people of one role: their own rate when the
// console set one, the rate everybody gets when not, and nothing when neither exists
func AgentRateFor(db *gorm.DB, agentId, role string) (rate postgress.AgentBonusRate) {
	// the empty id sorts first, so the agent's own row wins when there is one
	db.Where("role = ? AND agent_id IN (?, '')", role, agentId).Order("agent_id DESC").Limit(1).Take(&rate)

	return
}

// AttachReferral records that a person was brought by the agent the code belongs to.
// It is written in the transaction that makes the account, so there is never an
// account that was meant to be referred and is not. A person keeps the first agent
// they were given, and only the role of a referral still pending can be changed,
// which is a registration begun again as the other role.
func AttachReferral(tx *gorm.DB, userId, role, code string) error {
	var profile postgress.AgentProfile
	if err := tx.Where("code = ?", NormalizeAgentCode(code)).Take(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New(constants.Agent_Code_Invalid)
		}

		return err
	}

	if profile.UserID == userId {
		return errors.New(constants.Agent_Code_Invalid)
	}

	return tx.Exec(`
		INSERT INTO agent_referrals (id, agent_id, user_id, role, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET role = EXCLUDED.role WHERE agent_referrals.status = ?`,
		GenerateUUID(), profile.UserID, userId, role, constants.Agent_Referral_Pending, time.Now(), constants.Agent_Referral_Pending).Error
}

// AgentReferralNotice is what the agent is told once somebody they brought finishes
// registering. Blocked says the agent can no longer be reached or paid.
type AgentReferralNotice struct {
	AgentID      string
	Code         string
	ReferredName string
	Role         string
	Bonus        int64
	Blocked      bool
}

// ActivateAgentReferral counts a referral once the number it registered with has been
// proved, and pays the registration bonus that was in force at that moment. It returns
// nil for a person nobody brought, and for one whose referral is already counted, which
// is what keeps a code that is verified twice from paying twice.
func ActivateAgentReferral(orgCtx context.Context, mobile, role string) (notice *AgentReferralNotice, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user postgress.User
		if err := tx.Where("mobile = ?", mobile).Take(&user).Error; err != nil {
			return err
		}

		var referral postgress.AgentReferral
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND status = ? AND role = ?", user.ID, constants.Agent_Referral_Pending, role).
			Take(&referral).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		now := time.Now()
		if err := tx.Model(&postgress.AgentReferral{}).Where("id = ?", referral.ID).
			Updates(map[string]interface{}{"status": constants.Agent_Referral_Registered, "registered_at": now}).Error; err != nil {
			return err
		}

		var profile postgress.AgentProfile
		if err := tx.Where("user_id = ?", referral.AgentID).Take(&profile).Error; err != nil {
			return err
		}

		notice = &AgentReferralNotice{AgentID: referral.AgentID, Code: profile.Code, ReferredName: user.Name, Role: role}

		// a blocked agent earns nothing, though the person is still recorded as theirs
		if !AgentIsActive(tx, referral.AgentID) {
			notice.Blocked = true
			return nil
		}

		rate := AgentRateFor(tx, referral.AgentID, role)
		if rate.RegistrationBonus <= 0 {
			return nil
		}

		notice.Bonus = rate.RegistrationBonus

		return tx.Create(&postgress.AgentEarning{
			ID: GenerateUUID(), AgentID: referral.AgentID, ReferralID: referral.ID,
			Kind: constants.Agent_Earning_Registration, Role: role, Amount: rate.RegistrationBonus, RefID: referral.ID,
		}).Error
	})

	return
}

// RecordAgentActivity pays the agent of a person who did something worth a bonus: a
// driver posting a ride, a passenger booking a seat. refId is the ride or the booking,
// and the same one is never paid for twice. It does nothing for a person nobody
// brought, outside the bonus window, past the cap, for a blocked agent, or when no
// activity bonus is set, and says nothing about any of those: the person did what they
// came to do and this is only a side effect of it.
//
// A passenger is found by the number they booked with, because a booking only carries
// a number.
func RecordAgentActivity(orgCtx context.Context, userId, mobile, role, activity, refId string) (err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	return DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := tx.Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "agent_referrals"}}).
			Table("agent_referrals").
			Joins("JOIN users ON users.id = agent_referrals.user_id").
			Where("agent_referrals.status = ?", constants.Agent_Referral_Registered)

		if userId != "" {
			query = query.Where("agent_referrals.user_id = ?", userId)
		} else {
			query = query.Where("users.mobile = ?", mobile)
		}

		var referral postgress.AgentReferral
		if err := query.Select("agent_referrals.*").Take(&referral).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}

			return err
		}

		rate := AgentRateFor(tx, referral.AgentID, role)
		if rate.ActivityBonus <= 0 || referral.RegisteredAt == nil {
			return nil
		}

		if time.Now().After(referral.RegisteredAt.AddDate(0, 0, rate.PeriodDays)) {
			return nil
		}

		if !AgentIsActive(tx, referral.AgentID) {
			return nil
		}

		if rate.ActivityCap > 0 {
			var paid int64
			if err := tx.Model(&postgress.AgentEarning{}).
				Where("referral_id = ? AND kind = ? AND role = ?", referral.ID, constants.Agent_Earning_Activity, role).
				Count(&paid).Error; err != nil {
				return err
			}

			if paid >= int64(rate.ActivityCap) {
				return nil
			}
		}

		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&postgress.AgentEarning{
			ID: GenerateUUID(), AgentID: referral.AgentID, ReferralID: referral.ID,
			Kind: constants.Agent_Earning_Activity, Role: role, Amount: rate.ActivityBonus,
			RefID: activity + ":" + refId,
		}).Error
	})
}

// AgentTotals is how much an agent has brought and been paid for, and what is still
// owed: everything earned less everything paid, a voided payment counting for nothing
type AgentTotals struct {
	Referred   int64 `json:"referred"`
	Registered int64 `json:"registered"`
	Earned     int64 `json:"earned"`
	Paid       int64 `json:"paid"`
	Due        int64 `json:"due"`
}

func GetAgentTotals(orgCtx context.Context, agentId string) (totals AgentTotals, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Raw(`
		SELECT
			(SELECT COUNT(*) FROM agent_referrals WHERE agent_id = @agent) AS referred,
			(SELECT COUNT(*) FROM agent_referrals WHERE agent_id = @agent AND status = @registered) AS registered,
			COALESCE((SELECT SUM(amount) FROM agent_earnings WHERE agent_id = @agent), 0) AS earned,
			COALESCE((SELECT SUM(amount) FROM agent_payments WHERE agent_id = @agent AND status = @paid), 0) AS paid`,
		map[string]interface{}{"agent": agentId, "registered": constants.Agent_Referral_Registered, "paid": constants.Agent_Payment_Paid}).
		Scan(&totals).Error
	totals.Due = totals.Earned - totals.Paid

	return
}

// AgentReferrer is the agent who brought a person
type AgentReferrer struct {
	AgentID    string `json:"agentId"`
	AgentCode  string `json:"agentCode"`
	AgentName  string `json:"agentName"`
	Status     string `json:"status"`
	ReferredAs string `json:"referredAs"`
}

func GetUserReferrer(db *gorm.DB, userId string) *AgentReferrer {
	var referrer AgentReferrer
	result := db.Table("agent_referrals").
		Select(`agent_referrals.agent_id AS agent_id, agent_profiles.code AS agent_code, users.name AS agent_name,
			agent_referrals.status AS status, agent_referrals.role AS referred_as`).
		Joins("JOIN agent_profiles ON agent_profiles.user_id = agent_referrals.agent_id").
		Joins("JOIN users ON users.id = agent_referrals.agent_id").
		Where("agent_referrals.user_id = ?", userId).
		Limit(1).Scan(&referrer)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil
	}

	return &referrer
}

////////////////////////////// ID CARDS //////////////////////////////

// GetUserIDCard is the ID card somebody keeps, ErrRecordNotFound when they have none
func GetUserIDCard(orgCtx context.Context, userId string) (card postgress.UserIDCard, err error) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = DatabaseConn.Postgres.WithContext(ctx).Where("user_id = ?", userId).Take(&card).Error

	return
}

// SaveUserIDCard stores the sides that were given and keeps the ones that were not.
// The first card needs both sides. It returns the files that were replaced, which the
// caller deletes once the write has committed.
func SaveUserIDCard(tx *gorm.DB, userId, front, back string) (replaced []string, err error) {
	var card postgress.UserIDCard
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userId).Take(&card).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		if front == "" || back == "" {
			return nil, constants.Refuse(constants.IDCard_Both_Sides)
		}

		return nil, tx.Create(&postgress.UserIDCard{UserID: userId, FrontFile: front, BackFile: back}).Error
	}
	if err != nil {
		return nil, err
	}

	changes := map[string]interface{}{"updated_at": time.Now()}
	if front != "" {
		replaced = append(replaced, card.FrontFile)
		changes["front_file"] = front
	}
	if back != "" {
		replaced = append(replaced, card.BackFile)
		changes["back_file"] = back
	}

	return replaced, tx.Model(&postgress.UserIDCard{}).Where("user_id = ?", userId).Updates(changes).Error
}

// FindIDCardFile is where one side of somebody's card is kept
func FindIDCardFile(orgCtx context.Context, userId, side string) (file string, err error) {
	card, err := GetUserIDCard(orgCtx, userId)
	if err != nil {
		return
	}

	switch side {
	case constants.IDCard_Front:
		return card.FrontFile, nil
	case constants.IDCard_Back:
		return card.BackFile, nil
	default:
		return "", gorm.ErrRecordNotFound
	}
}
