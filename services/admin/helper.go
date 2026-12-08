package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// getAdmin finds an admin by the username their profile keeps. An admin is a user
// like anybody else, they just sign in by name instead of by number, which is why
// users.mobile is allowed to be empty for them.
func getAdmin(orgCtx *gin.Context, username string) (admin postgress.UserAccount, err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = database.UserAccountQuery(database.DatabaseConn.Postgres.WithContext(ctx), constants.Role_Admin).
		Where("admin_profiles.username = ?", username).
		Where("users.status = ?", constants.Status_Active).
		Where("user_roles.status = ?", constants.Status_Active).
		Take(&admin).Error

	return
}

func loginTokenCreation(sessionId string, request AdminLoginRequest, admin postgress.UserAccount) (token string, err error) {
	if err = utils.ComparePassword(admin.Password, request.Password); err != nil {
		logger.LogError(sessionId, "invalid password error")
		err = errors.New(constants.Invalid_Password)
		return
	}

	excryptedAdminId, err := utils.EncryptAES(sessionId, admin.ID)
	if err != nil {
		logger.LogError(sessionId, "failed to set session error: "+err.Error())
		err = errors.New(constants.Login_Failed)
		return
	}

	err = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, excryptedAdminId)
	if err != nil {
		logger.LogError(sessionId, "trying to delete session before new login error: "+err.Error())
	}

	// the same token every other signed in person carries, saying it holds the admin
	// role and nothing else
	token, err = utils.CreateJWT(sessionId,
		utils.NewUserTokenClaims(excryptedAdminId, []string{constants.Role_Admin}, constants.Role_Admin))
	if err != nil {
		logger.LogError(sessionId, "failed to created jwt token error: "+err.Error())
		err = errors.New(constants.Login_Failed)
		return
	}

	err = redis.SetRedisValueTTL(database.DatabaseConn.RedisConn, excryptedAdminId, token, time.Duration(configuration.ConfigurationData.Auth.ExpirationTime)*time.Second)
	if err != nil {
		logger.LogError(sessionId, "session deleted error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, "login the admin")
		return
	}

	return
}

func getAllRides(orgCtx *gin.Context, page int) (rides []postgress.RideDetails, totalRows int64, err error) {
	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("rides").
		Select(`
			rides.id,
			rides.driver_id,
			drivers.name AS driver_name,
			COALESCE(drivers.mobile, '') AS driver_mobile,
			vehicles.vehicle_number,
			vehicles.vehicle_info,
			rides.start_datetime,
			rides.estimated_end_datetime,
			rides.number_of_seats,
			rides.seats_taken,
			rides.start_location,
			rides.end_location,
			rides.fare,
			rides.route_details,
			rides.is_active,
			rides.created_at,
			rides.updated_at
		`).
		Joins("JOIN users AS drivers ON rides.driver_id = drivers.id").
		Joins("JOIN vehicles ON rides.vehicle_id = vehicles.id")

	// counted before Limit/Offset are applied, on a clean clone, or this would never
	// report more than one page
	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Order("rides.created_at desc, rides.id").Limit(pageSize).Offset(offset).Find(&rides).Error

	return
}

func getAllVehicles(orgCtx *gin.Context, page int) (vehicles []postgress.Vehicle, totalRows int64, err error) {
	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).
		Table("vehicles").
		Select(`
			id,
			driver_id,
			vehicle_number,
			vehicle_info,
			number_of_seats,
			has_ac,
			has_heating,
			status,
			created_at,
			updated_at
		`)

	// counted on a clean clone, the old count ran against the limited query and so
	// could never report more than one page
	countQuery := query.Session(&gorm.Session{})
	if err = countQuery.Count(&totalRows).Error; err != nil {
		return
	}

	err = query.
		Order("vehicles.created_at desc, vehicles.id").
		Limit(pageSize).
		Offset(offset).
		Find(&vehicles).Error

	return
}

func getAllDriversWithVehicles(orgCtx *gin.Context, page int) (drivers []AdminDriverRow, totalRows int64, err error) {
	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	// Step 1: count the accounts that hold an active driver role
	err = db.Model(&postgress.UserRole{}).
		Joins("JOIN users ON users.id = user_roles.user_id").
		Where("user_roles.role = ?", constants.Role_Driver).
		Where("user_roles.status = ?", constants.Status_Active).
		Where("users.status = ?", constants.Status_Active).
		Count(&totalRows).Error
	if err != nil {
		return
	}

	// Step 2: read one page of them
	var accounts []postgress.UserAccount
	err = database.UserAccountQuery(db, constants.Role_Driver).
		Where("users.status = ?", constants.Status_Active).
		Where("user_roles.status = ?", constants.Status_Active).
		Order("users.created_at DESC, users.id").
		Limit(pageSize).
		Offset(offset).
		Scan(&accounts).Error
	if err != nil || len(accounts) == 0 {
		return
	}

	// Step 3: their vehicles, in one more query rather than one per driver
	driverIds := make([]string, 0, len(accounts))
	for _, account := range accounts {
		driverIds = append(driverIds, account.ID)
	}

	var vehicles []postgress.Vehicle
	if err = db.Where("driver_id IN ?", driverIds).Find(&vehicles).Error; err != nil {
		return
	}

	byDriver := map[string][]postgress.Vehicle{}
	for _, vehicle := range vehicles {
		byDriver[vehicle.DriverId] = append(byDriver[vehicle.DriverId], vehicle)
	}

	for _, account := range accounts {
		drivers = append(drivers, AdminDriverRow{UserAccount: account, Vehicles: byDriver[account.ID]})
	}

	return
}

func createAdminBroadcastRequest(req AdminBroadcastRequest, adminId string) postgress.BroadcastNotificationRequests {
	return postgress.BroadcastNotificationRequests{
		ScheduledAt:      req.ScheduleAt,
		CreatedBy:        adminId,
		ID:               database.GenerateUUID(),
		UserType:         req.UserType,
		Title:            req.Title,
		Message:          req.Message,
		NotificationType: req.NotificationType,
	}
}

func createAnnouncementRequest(req AnnouncementRequest, adminId string) postgress.AnnouncementRequests {
	return postgress.AnnouncementRequests{
		ID:          database.GenerateUUID(),
		Title:       req.Title,
		Message:     req.Message,
		Type:        string(req.Type),
		Link:        req.Link,
		ScheduledAt: req.ScheduleAt,
		CreatedBy:   adminId,
	}
}

func createAdminBroadcast(orgCtx *gin.Context, sessionId string, request AdminBroadcastRequest) error {
	logger.LogInfo("Request received in createAdminBroadcast", sessionId)

	broadcastReq := createAdminBroadcastRequest(request, orgCtx.GetString(constants.User_KEY))
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	err := db.Create(&broadcastReq).Error
	if err != nil {
		logger.LogError(sessionId, err)
		return err
	}

	logger.LogInfo("Response returned from createAdminBroadcast", sessionId)
	return nil
}

func createAnnouncement(orgCtx *gin.Context, sessionId string, request AnnouncementRequest) error {
	logger.LogInfo("Request received in createAnnouncement", sessionId)

	broadcastReq := createAnnouncementRequest(request, orgCtx.GetString(constants.User_KEY))
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	err := db.Create(&broadcastReq).Error
	if err != nil {
		logger.LogError(sessionId, err)
		return err
	}

	logger.LogInfo("Response returned from createAnnouncement", sessionId)
	return nil
}

func getApprochRequests(orgCtx *gin.Context, sessionId, approchType string, page int) (approchs []postgress.ApprochInfo, totalRows int64, err error) {
	logger.LogInfo("Request received in getApprochRequests", sessionId)
	logger.LogDebug("Request received in getApprochRequests", sessionId, fmt.Sprintf("approch type: %s, page: %d", approchType, page))

	pageSize := configuration.ConfigurationData.PageSize
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * pageSize

	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	// Base query (shared for count + fetch)
	baseQuery := db.Model(&postgress.ApprochInfo{})

	if !utils.IsStringEmpty(approchType) {
		baseQuery = baseQuery.Where("type = ?", approchType)
	}

	// Step 1: Count total rows
	err = baseQuery.Count(&totalRows).Error
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	// Step 2: Fetch paginated data
	query := baseQuery.
		Order("created_at DESC, id").
		Limit(pageSize).
		Offset(offset)

	err = query.Find(&approchs).Error
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	logger.LogInfo("Response returned from getApprochRequests", sessionId)
	logger.LogDebug("Response returned from getApprochRequests", sessionId, approchs)

	return
}

func createAccouncement(orgCtx *gin.Context, sessionId string, request AdminBroadcastRequest) error {
	logger.LogInfo("Request received in createAccouncement", sessionId)

	broadcastReq := createAdminBroadcastRequest(request, orgCtx.GetString(constants.User_KEY))
	ctx, cancel := context.WithTimeout(
		orgCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	err := db.Create(&broadcastReq).Error
	if err != nil {
		logger.LogError(sessionId, err)
		return err
	}

	logger.LogInfo("Response returned from createAccouncement", sessionId)
	return nil
}

// getPlatformOverview counts the whole product in a single round trip rather than a
// dozen, since every number on the admin's first screen is just a count.
func getPlatformOverview(orgCtx *gin.Context, sessionId string) (overview postgress.PlatformOverview, err error) {
	logger.LogInfo("Request received in getPlatformOverview", sessionId)

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Raw(`
		SELECT
			-- a driver and a passenger are the same table now, told apart by the
			-- role they hold, and one person counted on both sides is one person
			-- who really does both
			(SELECT COUNT(*) FROM user_roles WHERE role = 'driver')    AS total_drivers,
			(SELECT COUNT(*) FROM user_roles r JOIN users u ON u.id = r.user_id
				WHERE r.role = 'driver' AND r.status = ? AND u.status = ?) AS active_drivers,
			(SELECT COUNT(*) FROM user_roles WHERE role = 'passenger') AS total_passengers,
			(SELECT COUNT(*) FROM user_roles r JOIN users u ON u.id = r.user_id
				WHERE r.role = 'passenger' AND r.status = ? AND u.status = ?) AS active_passengers,
			(SELECT COUNT(*) FROM vehicles)                           AS total_vehicles,
			(SELECT COUNT(*) FROM vehicles WHERE number_of_seats > 0) AS seated_vehicles,
			(SELECT COUNT(*) FROM rides)                              AS total_rides,
			(SELECT COUNT(*) FROM rides WHERE is_active = true)       AS active_rides,
			(SELECT COUNT(*) FROM pick_drop_services)                 AS total_services,
			(SELECT COUNT(*) FROM pick_drop_services WHERE status = ?) AS active_services,
			(SELECT COUNT(*) FROM shifts)                             AS total_shifts,
			(SELECT COUNT(*) FROM shifts WHERE status = ?)            AS active_shifts,
			(SELECT COUNT(*) FROM pick_drop_advertisements)           AS total_advertisements,
			(SELECT COUNT(*) FROM shift_requests)                     AS open_shift_requests,
			(SELECT COUNT(*) FROM pick_drop_drivers WHERE status = ?)
				+ (SELECT COUNT(*) FROM pick_drop_vehicles WHERE status = ?)
				+ (SELECT COUNT(*) FROM pick_drop_passengers WHERE status = ?) AS pending_join_requests
	`,
		// active drivers: the role and the account both have to be active
		constants.Status_Active, constants.Status_Active,
		// active passengers, the same way
		constants.Status_Active, constants.Status_Active,
		constants.Status_Active,
		constants.Shift_Status_Active,
		constants.Membership_Status_Pending,
		constants.Membership_Status_Pending,
		constants.Membership_Status_Pending,
	).Scan(&overview).Error

	logger.LogInfo("Response returned from getPlatformOverview", sessionId)

	return
}

// getAllPassengers lists passenger accounts, optionally narrowed by status or by a
// search across the name and the mobile number.
func getAllPassengers(orgCtx *gin.Context, sessionId, search, status string, page int) (passengers []postgress.UserAccount, totalRows int64, err error) {
	logger.LogInfo("Request received in getAllPassengers", sessionId)

	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := database.UserAccountQuery(database.DatabaseConn.Postgres.WithContext(ctx), constants.Role_Passenger)

	// the status the console filters on is the passenger role's own, so switching
	// somebody's riding off does not hide the driver they also are
	if !utils.IsStringEmpty(status) {
		query = query.Where("user_roles.status = ?", status)
	}

	if !utils.IsStringEmpty(search) {
		term := utils.LikeTerm(search)
		query = query.Where("users.name ILIKE ? OR users.mobile ILIKE ?", term, term)
	}

	countQuery := query.Session(&gorm.Session{})
	if err = countQuery.Count(&totalRows).Error; err != nil {
		logger.LogError(sessionId, err)
		return
	}

	err = query.
		Order("users.created_at DESC, users.id").
		Limit(pageSize).
		Offset(offset).
		Scan(&passengers).Error

	logger.LogInfo("Response returned from getAllPassengers", sessionId)

	return
}

func getPassengerById(orgCtx *gin.Context, passengerId string) (passenger postgress.UserAccount, err error) {
	return database.GetPassengerById(orgCtx, passengerId)
}

// Suspending somebody suspends the role, not the person. One account can drive and
// ride, so an admin stopping their riding must leave their driving, their vehicles
// and their shifts exactly where they were. That is what the status on user_roles is
// for, and it is the only status these two touch.
// updatePassengerStatus switches a passenger's role. Suspending one takes them off
// every active shift in the same transaction, giving the seats back, and returns what
// each owner who lost a passenger is told once it commits. Restoring them puts them
// back on nothing: the owner seats them again.
func updatePassengerStatus(orgCtx *gin.Context, sessionId, passengerId, status, updatedBy string) (notices []database.OwnerNotice, err error) {
	logger.LogInfo("Request received in updatePassengerStatus", sessionId)

	err = withRoleStatus(orgCtx, passengerId, constants.Role_Passenger, status, updatedBy, func(tx *gorm.DB) error {
		if status != constants.Status_InActive {
			return nil
		}

		shiftIds, e := database.RemovePassengerFromActiveShifts(tx, passengerId, "", constants.Removal_Reason_Suspended, updatedBy)
		if e != nil || len(shiftIds) == 0 {
			return e
		}

		notices, e = database.ShiftOwnerNotices(tx, shiftIds, passengerId, constants.NOTIFICATION_TYPE_SHIFT_PASSENGER,
			constants.NOTIFICATION_TITLE_SHIFT_PASSENGER, constants.NOTIFICATION_MESSAGE_SHIFT_PASSENGER_SUSPENDED)
		return e
	})

	logger.LogInfo("Response returned from updatePassengerStatus", sessionId)

	return
}

// updateDriverStatus switches a driver's role. A suspended driver's shifts are left as
// they are, with nobody able to drive them, so every owner whose shift they drive is
// told to assign somebody else; the shift reads driverSuspended until they do.
func updateDriverStatus(orgCtx *gin.Context, sessionId, driverId, status, updatedBy string) (notices []database.OwnerNotice, onHold []database.RideOnHold, err error) {
	logger.LogInfo("Request received in updateDriverStatus", sessionId)

	err = withRoleStatus(orgCtx, driverId, constants.Role_Driver, status, updatedBy, func(tx *gorm.DB) error {
		if status != constants.Status_InActive {
			return nil
		}

		// the driver's rides drop out of sight while they cannot drive, and the riders
		// already holding seats on them are told
		var e error
		if onHold, e = database.RidesOnHold(tx, driverId); e != nil {
			return e
		}

		var shiftIds []string
		if e := tx.Model(&postgress.Shift{}).
			Where("driver_id = ? AND status = ?", driverId, constants.Shift_Status_Active).
			Pluck("id", &shiftIds).Error; e != nil || len(shiftIds) == 0 {
			return e
		}

		notices, e = database.ShiftOwnerNotices(tx, shiftIds, driverId, constants.NOTIFICATION_TYPE_SHIFT_ASSIGNED,
			constants.NOTIFICATION_TITLE_SHIFT_ASSIGNED, constants.NOTIFICATION_MESSAGE_SHIFT_DRIVER_SUSPENDED)
		return e
	})

	logger.LogInfo("Response returned from updateDriverStatus", sessionId)

	return
}

// withRoleStatus writes a role's status and whatever has to change with it in one
// transaction.
func withRoleStatus(orgCtx *gin.Context, userId, role, status, updatedBy string, also func(tx *gorm.DB) error) error {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&postgress.UserRole{}).
			Where("user_id = ? AND role = ?", userId, role).
			Updates(map[string]interface{}{
				"status":     status,
				"suspended":  status != constants.Status_Active,
				"update_by":  updatedBy,
				"updated_at": time.Now(),
			})

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		return also(tx)
	})
}

////////////////////////////// PICK & DROP OVERSIGHT //////////////////////////////
// Read only. services/admin never imports services/pickdrop or services/shift, so
// these queries are written again here against the shared postgres models rather
// than reusing the owner-scoped ones those packages keep to themselves.

// getAllPickDropServices lists every Pick & Drop service on the platform, active or
// disabled, with the same roster counts an owner sees on their own service.
func getAllPickDropServices(orgCtx *gin.Context, search, status string, page int) (services []postgress.PickDropServiceDetails, totalRows int64, err error) {
	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).
		Table("pick_drop_services").
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_services.owner_driver_id")

	if !utils.IsStringEmpty(status) {
		query = query.Where("pick_drop_services.status = ?", status)
	}

	if !utils.IsStringEmpty(search) {
		term := utils.LikeTerm(search)
		query = query.Where("pick_drop_services.name ILIKE ? OR drivers.name ILIKE ? OR COALESCE(drivers.mobile, '') ILIKE ?", term, term, term)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(`
			pick_drop_services.id,
			pick_drop_services.name,
			pick_drop_services.description,
			pick_drop_services.owner_driver_id,
			COALESCE(drivers.name, '') AS owner_name,
			COALESCE(drivers.mobile, '') AS owner_mobile,
			pick_drop_services.status,
			(SELECT COUNT(*) FROM pick_drop_drivers d WHERE d.service_id = pick_drop_services.id AND d.status = ?) AS driver_count,
			(SELECT COUNT(*) FROM pick_drop_vehicles v WHERE v.service_id = pick_drop_services.id AND v.status = ?) AS vehicle_count,
			(SELECT COUNT(*) FROM pick_drop_passengers p WHERE p.service_id = pick_drop_services.id AND p.status = ?) AS passenger_count,
			(SELECT COUNT(*) FROM shifts s WHERE s.service_id = pick_drop_services.id AND s.status = ?) AS shift_count,
			pick_drop_services.created_at
		`,
		constants.Membership_Status_Approved,
		constants.Membership_Status_Approved,
		constants.Membership_Status_Approved,
		constants.Shift_Status_Active,
	).
		Order("pick_drop_services.created_at DESC, pick_drop_services.id").
		Limit(pageSize).
		Offset(offset).
		Find(&services).Error

	return
}

// pickDropServiceCountsRow is the same roster breakdown an owner's own dashboard
// works out, counted in one round trip.
type pickDropServiceCountsRow struct {
	ApprovedDrivers       int64
	ApprovedVehicleOwners int64
	ApprovedVehicles      int64
	ApprovedPassengers    int64
	PendingRequests       int64
	ActiveShifts          int64
}

// getPickDropServiceAdminDetail reads one service, whoever owns it and whatever its
// status, with its roster counts and every shift it has ever had that is still active.
func getPickDropServiceAdminDetail(orgCtx *gin.Context, serviceId string) (
	service postgress.PickDropServiceDetails,
	counts pickDropServiceCountsRow,
	shifts []postgress.ShiftDetails,
	err error,
) {
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if err = db.Table("pick_drop_services").
		Select(`
			pick_drop_services.id,
			pick_drop_services.name,
			pick_drop_services.description,
			pick_drop_services.owner_driver_id,
			COALESCE(drivers.name, '') AS owner_name,
			COALESCE(drivers.mobile, '') AS owner_mobile,
			pick_drop_services.status,
			pick_drop_services.created_at
		`).
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_services.owner_driver_id").
		Where("pick_drop_services.id = ?", serviceId).
		Take(&service).Error; err != nil {
		return
	}

	if err = db.Raw(`
		SELECT
			(SELECT COUNT(*) FROM pick_drop_drivers
				WHERE service_id = @service AND status = @approved AND join_type = @driverJoin) AS approved_drivers,
			(SELECT COUNT(*) FROM pick_drop_drivers
				WHERE service_id = @service AND status = @approved AND join_type = @vehiclesJoin) AS approved_vehicle_owners,
			(SELECT COUNT(*) FROM pick_drop_vehicles
				JOIN vehicles ON vehicles.id = pick_drop_vehicles.vehicle_id AND vehicles.status = @active
				WHERE pick_drop_vehicles.service_id = @service AND pick_drop_vehicles.status = @approved) AS approved_vehicles,
			(SELECT COUNT(*) FROM pick_drop_passengers WHERE service_id = @service AND status = @approved) AS approved_passengers,
			(SELECT COUNT(*) FROM pick_drop_drivers WHERE service_id = @service AND status = @pending)
				+ (SELECT COUNT(*) FROM pick_drop_vehicles WHERE service_id = @service AND status = @pending)
				+ (SELECT COUNT(*) FROM pick_drop_passengers WHERE service_id = @service AND status = @pending) AS pending_requests,
			(SELECT COUNT(*) FROM shifts WHERE service_id = @service AND status = @activeShift) AS active_shifts
	`,
		map[string]interface{}{
			"service":      serviceId,
			"approved":     constants.Membership_Status_Approved,
			"pending":      constants.Membership_Status_Pending,
			"active":       constants.Status_Active,
			"activeShift":  constants.Shift_Status_Active,
			"driverJoin":   constants.Join_Type_Driver,
			"vehiclesJoin": constants.Join_Type_Vehicles,
		},
	).Scan(&counts).Error; err != nil {
		return
	}

	err = shiftAdminJoins(db).
		Where("shifts.service_id = ?", serviceId).
		Select(shiftAdminColumns).
		Order("shifts.status ASC, shifts.start_time ASC").
		Find(&shifts).Error

	return
}

// shiftAdminJoins is the platform-wide equivalent of the shift join services/shift
// keeps to itself: every shift, whichever service or driver, with the service, the
// driver, the vehicle and the vehicle's own owner (who is not always who drives it).
func shiftAdminJoins(db *gorm.DB) *gorm.DB {
	return db.Table("shifts").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = shifts.service_id").
		Joins("LEFT JOIN users AS drivers ON drivers.id = shifts.driver_id").
		Joins("LEFT JOIN vehicles ON vehicles.id = shifts.vehicle_id").
		Joins("LEFT JOIN users AS vehicle_owners ON vehicle_owners.id = vehicles.driver_id")
}

const shiftAdminColumns = `
	shifts.id,
	shifts.name,
	shifts.service_id,
	COALESCE(pick_drop_services.name, '') AS service_name,
	COALESCE(pick_drop_services.owner_driver_id, '') AS owner_driver_id,
	shifts.driver_id,
	COALESCE(drivers.name, '') AS driver_name,
	COALESCE(drivers.mobile, '') AS driver_mobile,
	shifts.vehicle_id,
	COALESCE(vehicles.vehicle_number, '') AS vehicle_number,
	COALESCE(vehicles.vehicle_info, '') AS vehicle_info,
	COALESCE(vehicles.driver_id, '') AS vehicle_owner_id,
	COALESCE(vehicle_owners.name, '') AS vehicle_owner_name,
	shifts.days_of_week,
	shifts.start_date,
	shifts.end_date,
	shifts.start_time,
	shifts.end_time,
	shifts.seat_capacity,
	shifts.occupied_seats,
	shifts.status,
	shifts.created_at,
	shifts.updated_at`

func applyAdminShiftFilter(query *gorm.DB, filter adminShiftFilter) *gorm.DB {
	if filter.Status != constants.Shift_Status_All {
		query = query.Where("shifts.status = ?", filter.Status)
	}

	if filter.DayOfWeek > 0 {
		query = query.Where("? = ANY(shifts.days_of_week)", filter.DayOfWeek)
	}

	if !utils.IsStringEmpty(filter.Search) {
		term := utils.LikeTerm(filter.Search)
		query = query.Where(`(
			shifts.name ILIKE ?
			OR pick_drop_services.name ILIKE ?
			OR drivers.name ILIKE ?
			OR EXISTS (SELECT 1 FROM shift_locations WHERE shift_locations.shift_id = shifts.id AND shift_locations.location ILIKE ?)
		)`, term, term, term, term)
	}

	if !utils.IsStringEmpty(filter.StartTime) {
		query = query.Where("shifts.start_time >= ?", filter.StartTime)
	}

	if !utils.IsStringEmpty(filter.EndTime) {
		query = query.Where("shifts.end_time <= ?", filter.EndTime)
	}

	return query
}

// listShiftsAdmin is every shift on the platform, in any service, searchable the same
// way an owner searches their own.
func listShiftsAdmin(orgCtx *gin.Context, filter adminShiftFilter, page int) (shifts []postgress.ShiftDetails, totalRows int64, err error) {
	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := applyAdminShiftFilter(shiftAdminJoins(database.DatabaseConn.Postgres.WithContext(ctx)), filter)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(shiftAdminColumns).
		Order("shifts.start_time ASC, shifts.created_at DESC, shifts.id").
		Limit(pageSize).
		Offset(offset).
		Find(&shifts).Error

	return
}

// listShiftRequestsAdmin is every open shift request on the platform, addressed to a
// service or still open to any of them, searchable the same way an owner searches.
func listShiftRequestsAdmin(orgCtx *gin.Context, filter adminShiftFilter, page int) (requests []postgress.ShiftRequestDetails, totalRows int64, err error) {
	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("shift_requests").
		Joins("LEFT JOIN users AS passengers ON passengers.id = shift_requests.passenger_id").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = shift_requests.service_id")

	if !utils.IsStringEmpty(filter.Search) {
		term := utils.LikeTerm(filter.Search)
		query = query.Where(`(
			shift_requests.start_location ILIKE ?
			OR shift_requests.end_location ILIKE ?
			OR passengers.name ILIKE ?
			OR EXISTS (SELECT 1 FROM unnest(shift_requests.route_points) AS point WHERE point ILIKE ?)
		)`, term, term, term, term)
	}

	if filter.DayOfWeek > 0 {
		query = query.Where("? = ANY(shift_requests.days_of_week)", filter.DayOfWeek)
	}

	if !utils.IsStringEmpty(filter.StartTime) {
		query = query.Where("shift_requests.start_time >= ?", filter.StartTime)
	}

	if !utils.IsStringEmpty(filter.EndTime) {
		query = query.Where("shift_requests.end_time <= ?", filter.EndTime)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(`
			shift_requests.id,
			shift_requests.passenger_id,
			COALESCE(passengers.name, '') AS passenger_name,
			COALESCE(shift_requests.service_id, '') AS service_id,
			COALESCE(pick_drop_services.name, '') AS service_name,
			shift_requests.contact_number,
			shift_requests.note,
			shift_requests.days_of_week,
			shift_requests.start_time,
			shift_requests.end_time,
			shift_requests.created_at
		`).
		Order("shift_requests.created_at DESC, shift_requests.id").
		Limit(pageSize).
		Offset(offset).
		Find(&requests).Error

	return
}

// listAdvertisementsAdmin is every advertisement on the platform, whatever the
// status of the service that posted it.
func listAdvertisementsAdmin(orgCtx *gin.Context, search string, page int) (ads []postgress.AdvertisementDetails, totalRows int64, err error) {
	pageSize := configuration.ConfigurationData.PageSize
	offset := (page - 1) * pageSize

	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("pick_drop_advertisements").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = pick_drop_advertisements.service_id").
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_services.owner_driver_id")

	if !utils.IsStringEmpty(search) {
		term := utils.LikeTerm(search)
		query = query.Where(`(
			pick_drop_advertisements.title ILIKE ?
			OR pick_drop_advertisements.start_location ILIKE ?
			OR pick_drop_advertisements.end_location ILIKE ?
			OR pick_drop_services.name ILIKE ?
		)`, term, term, term, term)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(`
			pick_drop_advertisements.id,
			pick_drop_advertisements.service_id,
			COALESCE(pick_drop_services.name, '') AS service_name,
			COALESCE(pick_drop_services.owner_driver_id, '') AS owner_driver_id,
			COALESCE(drivers.name, '') AS owner_name,
			COALESCE(drivers.mobile, '') AS owner_mobile,
			pick_drop_advertisements.title,
			pick_drop_advertisements.description,
			pick_drop_advertisements.fare,
			pick_drop_advertisements.days_of_week,
			pick_drop_advertisements.start_time,
			pick_drop_advertisements.end_time,
			(SELECT COUNT(*) FROM pick_drop_vehicles
				JOIN vehicles ON vehicles.id = pick_drop_vehicles.vehicle_id AND vehicles.status = ?
				WHERE pick_drop_vehicles.service_id = pick_drop_advertisements.service_id
				  AND pick_drop_vehicles.status = ?) AS vehicle_count,
			pick_drop_advertisements.created_at
		`, constants.Status_Active, constants.Membership_Status_Approved).
		Order("pick_drop_advertisements.created_at DESC, pick_drop_advertisements.id").
		Limit(pageSize).
		Offset(offset).
		Find(&ads).Error

	return
}

////////////////////////////// ADMIN ACCOUNTS, AUDIT, COMPLAINTS, SETTINGS //////////////////////////////

func timeoutContext(orgCtx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
}

// auditAdmin writes the line for something the signed in admin just did
func auditAdmin(ctx *gin.Context, action, targetType, targetId, detail string) {
	database.RecordAudit(ctx, ctx.GetString(constants.User_KEY), action, targetType, targetId, detail, ctx.ClientIP())
}

func adminAccountsQuery(db *gorm.DB) *gorm.DB {
	return db.Table("users").
		Select(`users.id AS id,
			admin_profiles.username AS username,
			users.name AS name,
			COALESCE(users.mobile, '') AS mobile,
			admin_profiles.admin_role AS role,
			user_roles.status AS status,
			users.created_at AS created_at`).
		Joins("JOIN user_roles ON user_roles.user_id = users.id AND user_roles.role = ?", constants.Role_Admin).
		Joins("JOIN admin_profiles ON admin_profiles.user_id = users.id")
}

func getAdminAccounts(orgCtx *gin.Context, search, role, status string, page int) (admins []AdminAccountItem, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := configuration.ConfigurationData.PageSize

	query := adminAccountsQuery(database.DatabaseConn.Postgres.WithContext(ctx))
	if search = strings.TrimSpace(search); search != "" {
		query = query.Where(`users.name ILIKE ? OR admin_profiles.username ILIKE ?`, utils.LikeTerm(search), utils.LikeTerm(search))
	}
	if role != "" {
		query = query.Where("admin_profiles.admin_role = ?", role)
	}
	if status != "" {
		query = query.Where("user_roles.status = ?", status)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Order("users.created_at, users.id").Limit(pageSize).Offset((page - 1) * pageSize).Scan(&admins).Error

	return
}

func getAdminAccount(orgCtx *gin.Context, adminId string) (admin AdminAccountItem, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err = adminAccountsQuery(database.DatabaseConn.Postgres.WithContext(ctx)).
		Where("users.id = ?", adminId).Take(&admin).Error

	return
}

func createAdminAccount(orgCtx *gin.Context, sessionId string, request CreateAdminRequest) (adminId string, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	hashed, err := utils.HashPassword(sessionId, request.Password)
	if err != nil {
		return
	}

	adminId = database.GenerateUUID()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var taken int64
		if err := tx.Model(&postgress.AdminProfile{}).Where("LOWER(username) = LOWER(?)", request.Username).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return errors.New(constants.Admin_Username_Taken)
		}

		if err := tx.Create(&postgress.User{
			ID:          adminId,
			Name:        request.Name,
			Password:    hashed,
			Status:      constants.Status_Active,
			AccountType: constants.AccountType_Standard,
			UpdateBy:    orgCtx.GetString(constants.User_KEY),
		}).Error; err != nil {
			return err
		}

		if err := tx.Create(&postgress.UserRole{
			ID:     database.GenerateUUID(),
			UserID: adminId,
			Role:   constants.Role_Admin,
			Status: constants.Status_Active,
		}).Error; err != nil {
			return err
		}

		return tx.Create(&postgress.AdminProfile{UserID: adminId, Username: request.Username, AdminRole: request.Role}).Error
	})

	return
}

func updateAdminAccount(orgCtx *gin.Context, adminId string, request UpdateAdminRequest) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if request.Name != nil {
			if err := tx.Model(&postgress.User{}).Where("id = ?", adminId).Update("name", *request.Name).Error; err != nil {
				return err
			}
		}

		if request.Role != nil {
			if err := tx.Model(&postgress.AdminProfile{}).Where("user_id = ?", adminId).Update("admin_role", *request.Role).Error; err != nil {
				return err
			}
		}

		if request.Status != nil {
			return tx.Model(&postgress.UserRole{}).Where("user_id = ? AND role = ?", adminId, constants.Role_Admin).
				Updates(map[string]any{"status": *request.Status, "update_by": orgCtx.GetString(constants.User_KEY)}).Error
		}

		return nil
	})
}

func setAdminPassword(orgCtx *gin.Context, sessionId, adminId, newPassword string) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	hashed, err := utils.HashPassword(sessionId, newPassword)
	if err != nil {
		return
	}

	return database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.User{}).Where("id = ?", adminId).
		Updates(map[string]any{"password": hashed, "update_by": orgCtx.GetString(constants.User_KEY)}).Error
}

// endAdminSession signs an admin out everywhere, which is what changing what they
// may do or their password has to mean
func endAdminSession(sessionId, adminId string) {
	encrypted, err := utils.EncryptAES(sessionId, adminId)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	if err = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, encrypted); err != nil {
		logger.LogError(sessionId, err)
	}
}

// removeAdminRole takes the console role away. The account itself goes only when
// that was all it was, somebody who also drives or rides keeps being that.
func removeAdminRole(orgCtx *gin.Context, adminId string) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND role = ?", adminId, constants.Role_Admin).Delete(&postgress.UserRole{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", adminId).Delete(&postgress.AdminProfile{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&postgress.Complaint{}).Where("assigned_to = ?", adminId).Update("assigned_to", "").Error; err != nil {
			return err
		}

		var remaining int64
		if err := tx.Model(&postgress.UserRole{}).Where("user_id = ?", adminId).Count(&remaining).Error; err != nil {
			return err
		}
		if remaining == 0 {
			return tx.Where("id = ?", adminId).Delete(&postgress.User{}).Error
		}

		return nil
	})
}

func getAuditEntries(orgCtx *gin.Context, filter AuditFilter, page int) (entries []postgress.AuditLogDetails, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := configuration.ConfigurationData.PageSize

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("audit_logs").
		Select(`audit_logs.*, COALESCE(admin_profiles.username, '') AS admin_username, COALESCE(users.name, '') AS admin_name`).
		Joins("LEFT JOIN users ON users.id = audit_logs.admin_id").
		Joins("LEFT JOIN admin_profiles ON admin_profiles.user_id = audit_logs.admin_id")

	if filter.AdminId != "" {
		query = query.Where("audit_logs.admin_id = ?", filter.AdminId)
	}
	if filter.Action != "" {
		query = query.Where("audit_logs.action LIKE ?", utils.LikeTerm(filter.Action)[1:]) // prefix match: "driver." finds every driver action
	}
	if filter.TargetType != "" {
		query = query.Where("audit_logs.target_type = ?", filter.TargetType)
	}
	if filter.TargetId != "" {
		query = query.Where("audit_logs.target_id = ?", filter.TargetId)
	}
	if filter.From != nil {
		query = query.Where("audit_logs.created_at >= ?", *filter.From)
	}
	if filter.To != nil {
		query = query.Where("audit_logs.created_at < ?", *filter.To)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Order("audit_logs.created_at desc, audit_logs.id").Limit(pageSize).Offset((page - 1) * pageSize).Scan(&entries).Error

	return
}

func complaintsQuery(db *gorm.DB) *gorm.DB {
	return db.Table("complaints").
		Select(`complaints.*,
			users.name AS user_name,
			COALESCE(users.mobile, '') AS user_mobile,
			COALESCE(assignees.name, '') AS assigned_to_name`).
		Joins("JOIN users ON users.id = complaints.user_id").
		Joins("LEFT JOIN users AS assignees ON assignees.id = NULLIF(complaints.assigned_to, '')")
}

func getComplaints(orgCtx *gin.Context, adminId string, filter ComplaintFilter, page int) (complaints []postgress.ComplaintDetails, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := configuration.ConfigurationData.PageSize

	query := complaintsQuery(database.DatabaseConn.Postgres.WithContext(ctx))
	if filter.Status != constants.Complaint_Status_All {
		query = query.Where("complaints.status = ?", filter.Status)
	}
	if filter.Category != "" {
		query = query.Where("complaints.category = ?", filter.Category)
	}
	switch filter.Assigned {
	case "":
	case "me":
		query = query.Where("complaints.assigned_to = ?", adminId)
	case "none":
		query = query.Where("complaints.assigned_to = ''")
	default:
		query = query.Where("complaints.assigned_to = ?", filter.Assigned)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		term := utils.LikeTerm(search)
		query = query.Where(`complaints.subject ILIKE ? OR complaints.message ILIKE ? OR users.name ILIKE ? OR users.mobile ILIKE ?`, term, term, term, term)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Order("complaints.created_at desc, complaints.id").Limit(pageSize).Offset((page - 1) * pageSize).Scan(&complaints).Error

	return
}

func getComplaint(orgCtx *gin.Context, complaintId string) (complaint postgress.ComplaintDetails, thread []postgress.ComplaintMessageDetails, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if err = complaintsQuery(db).Where("complaints.id = ?", complaintId).Take(&complaint).Error; err != nil {
		return
	}

	err = db.Table("complaint_messages").
		Select("complaint_messages.*, COALESCE(users.name, '') AS author_name").
		Joins("LEFT JOIN users ON users.id = complaint_messages.author_id").
		Where("complaint_messages.complaint_id = ?", complaintId).
		Order("complaint_messages.created_at, complaint_messages.id").
		Scan(&thread).Error

	return
}

func updateComplaint(orgCtx *gin.Context, complaintId string, request UpdateComplaintRequest) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	changes := map[string]any{}
	if request.Status != nil {
		changes["status"] = *request.Status
		if *request.Status == constants.Complaint_Status_Done {
			changes["resolved_at"] = time.Now()
		} else {
			changes["resolved_at"] = nil
		}
	}
	if request.AssignedTo != nil {
		changes["assigned_to"] = *request.AssignedTo
	}

	return database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.Complaint{}).Where("id = ?", complaintId).Updates(changes).Error
}

// addComplaintMessage writes a reply or a note. A reply to a complaint nobody has
// started on moves it to in progress, and assigns it to whoever answered if it has no
// owner yet.
func addComplaintMessage(orgCtx *gin.Context, complaintId, kind, body string) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	adminId := orgCtx.GetString(constants.User_KEY)

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&postgress.ComplaintMessage{
			ID:          database.GenerateUUID(),
			ComplaintID: complaintId,
			Kind:        kind,
			AuthorID:    adminId,
			Body:        body,
		}).Error; err != nil {
			return err
		}

		if kind != constants.Complaint_Msg_Reply {
			return nil
		}

		if err := tx.Model(&postgress.Complaint{}).Where("id = ? AND status = ?", complaintId, constants.Complaint_Status_Open).
			Update("status", constants.Complaint_Status_Working).Error; err != nil {
			return err
		}

		return tx.Model(&postgress.Complaint{}).Where("id = ? AND assigned_to = ''", complaintId).Update("assigned_to", adminId).Error
	})
}

func isActiveAdmin(orgCtx *gin.Context, adminId string) bool {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	var found int64
	database.DatabaseConn.Postgres.WithContext(ctx).Table("user_roles").
		Where("user_id = ? AND role = ? AND status = ?", adminId, constants.Role_Admin, constants.Status_Active).Count(&found)

	return found > 0
}

func saveSettings(orgCtx *gin.Context, values map[string]any) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	adminId := orgCtx.GetString(constants.User_KEY)

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			encoded, err := json.Marshal(value)
			if err != nil {
				return err
			}

			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value", "updated_by", "updated_at"}),
			}).Create(&postgress.AppSetting{Key: key, Value: string(encoded), UpdatedBy: adminId, UpdatedAt: time.Now()}).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func getBroadcastHistory(orgCtx *gin.Context, kind string, page int) (items []postgress.BroadcastHistoryItem, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := configuration.ConfigurationData.PageSize

	// an announcement has no processing step, it is out once its time has come
	const history = `
		SELECT b.id, 'notification' AS kind, b.user_type AS audience, b.notification_type AS type,
			b.title, b.message, '' AS link, b.processed AS processed, b.scheduled_at,
			COALESCE(b.created_by, '') AS created_by, b.created_at
		FROM broadcast_notification_requests b
		UNION ALL
		SELECT a.id, 'announcement', 'all', a.type, a.title, a.message, COALESCE(a.link, ''),
			(a.scheduled_at IS NULL OR a.scheduled_at <= now()), a.scheduled_at,
			COALESCE(a.created_by, ''), a.created_at
		FROM announcement_requests a`

	where := ""
	args := []any{}
	if kind != "" {
		where = " WHERE h.kind = ?"
		args = append(args, kind)
	}

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if err = db.Raw("SELECT COUNT(*) FROM ("+history+") h"+where, args...).Scan(&totalRows).Error; err != nil {
		return
	}

	args = append(args, pageSize, (page-1)*pageSize)
	err = db.Raw(`SELECT h.*, COALESCE(users.name, '') AS sender_name FROM (`+history+`) h
		LEFT JOIN users ON users.id = NULLIF(h.created_by, '')`+where+`
		ORDER BY h.created_at DESC, h.id LIMIT ? OFFSET ?`, args...).Scan(&items).Error

	return
}

func updateAnnouncement(orgCtx *gin.Context, announcementId string, request UpdateAnnouncementRequest) (rows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	changes := map[string]any{}
	if request.Title != nil {
		changes["title"] = *request.Title
	}
	if request.Message != nil {
		changes["message"] = *request.Message
	}
	if request.Link != nil {
		changes["link"] = *request.Link
	}
	if request.Type != nil {
		changes["type"] = *request.Type
	}
	if request.ScheduleAt != nil {
		changes["scheduled_at"] = *request.ScheduleAt
	}

	result := database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.AnnouncementRequests{}).Where("id = ?", announcementId).Updates(changes)

	return result.RowsAffected, result.Error
}

func deleteAnnouncement(orgCtx *gin.Context, announcementId string) (rows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	result := database.DatabaseConn.Postgres.WithContext(ctx).Where("id = ?", announcementId).Delete(&postgress.AnnouncementRequests{})

	return result.RowsAffected, result.Error
}

// deleteBroadcast cancels a push broadcast that has not gone out yet
func deleteBroadcast(orgCtx *gin.Context, broadcastId string) (rows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	result := database.DatabaseConn.Postgres.WithContext(ctx).
		Where("id = ? AND processed = false", broadcastId).Delete(&postgress.BroadcastNotificationRequests{})

	return result.RowsAffected, result.Error
}

func getAdminById(orgCtx *gin.Context, adminId string) (admin postgress.UserAccount, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err = database.UserAccountQuery(database.DatabaseConn.Postgres.WithContext(ctx), constants.Role_Admin).
		Where("users.id = ?", adminId).Take(&admin).Error

	return
}
