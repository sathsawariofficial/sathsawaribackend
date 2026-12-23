package admin

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"mime/multipart"
	"net/http"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strconv"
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

////////////////////////////// LISTS, ERRORS AND SHARED QUERIES //////////////////////////////

const (
	defaultAdminLimit = 20
	maxAdminLimit     = 100
	adminLimitKey     = "admin_list_limit"

	rideStatusActive    = "active"
	rideStatusCompleted = "completed"
	rideStatusCancelled = "cancelled"
)

// ListParams reads the limit every console list accepts, 20 unless asked, never more
// than 100, and keeps it on the request for the queries and the page counts to read.
func ListParams() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		limit := defaultAdminLimit

		if raw := ctx.Query("limit"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 1 {
				ctx.AbortWithStatusJSON(http.StatusBadRequest, utils.APIResponse{
					Code:    http.StatusBadRequest,
					Message: fmt.Sprintf(constants.Invalid_Data, "limit"),
				})
				return
			}

			limit = min(value, maxAdminLimit)
		}

		ctx.Set(adminLimitKey, limit)
		ctx.Next()
	}
}

func pageSizeOf(ctx *gin.Context) int {
	if limit := ctx.GetInt(adminLimitKey); limit > 0 {
		return limit
	}

	return defaultAdminLimit
}

// listMeta is the page counts every list answers with
func listMeta(ctx *gin.Context, totalRows int64) PageMeta {
	page, _ := utils.GetPageNumber(ctx)
	limit := pageSizeOf(ctx)

	pages := int(math.Ceil(float64(totalRows) / float64(limit)))
	if pages == 0 {
		pages = 1
	}

	return PageMeta{TotalPages: pages, TotalCount: totalRows, Page: page, Limit: limit}
}

func searchOf(ctx *gin.Context) string {
	search := strings.TrimSpace(ctx.Query(constants.Search_Loc_Key))
	if len(search) > 100 {
		search = search[:100]
	}

	return search
}

// adminError is a failure that knows the status the console should see it with
type adminError struct {
	Status  int
	Message string
}

func (e adminError) Error() string { return e.Message }

func notFoundError(what string) error {
	return adminError{Status: http.StatusNotFound, Message: fmt.Sprintf(constants.Not_Found, what)}
}

func conflictError(message string) error {
	return adminError{Status: http.StatusConflict, Message: message}
}

func unprocessableError(message string) error {
	return adminError{Status: http.StatusUnprocessableEntity, Message: message}
}

// fail answers a failed console request with the status its error carries: a refusal
// from the shared code is a 409, a missing row a 404, anything else a 500 that says
// nothing about the cause.
func fail(ctx *gin.Context, sessionId string, err error, fallback string) {
	var coded adminError
	var refusal utils.Refusal

	switch {
	case errors.As(err, &coded):
		reject(ctx, sessionId, coded.Status, coded)
	case errors.As(err, &refusal):
		reject(ctx, sessionId, http.StatusConflict, errors.New(refusal.Message))
	case errors.Is(err, gorm.ErrRecordNotFound):
		reject(ctx, sessionId, http.StatusNotFound, errors.New(fallback))
	default:
		reject(ctx, sessionId, http.StatusInternalServerError, errors.New(fallback))
	}
}

// the rides still on or ended, and the ones that were cancelled, read as one table
const adminRidesUnion = `(
	SELECT r.id, r.driver_id, r.vehicle_id, r.start_datetime, r.estimated_end_datetime, r.number_of_seats,
		r.seats_taken, r.start_location, r.end_location, r.fare, r.route_details, r.created_at,
		CASE WHEN r.is_active THEN 'active' ELSE 'completed' END AS status
	FROM rides r
	UNION ALL
	SELECT d.id, d.driver_id, d.vehicle_id, d.start_datetime, d.estimated_end_datetime, d.number_of_seats,
		d.seats_taken, d.start_location, d.end_location, d.fare, d.route_details, d.created_at,
		'cancelled' AS status
	FROM del_rides d
) AS ride_rows`

func adminRidesQuery(db *gorm.DB) *gorm.DB {
	return db.Table(adminRidesUnion).
		Select(`ride_rows.id,
			ride_rows.driver_id,
			COALESCE(drivers.name, '') AS driver_name,
			COALESCE(drivers.mobile, '') AS driver_mobile,
			COALESCE(driver_profiles.rating, '') AS rating,
			COALESCE(driver_profiles.verified, false) AS driver_verified,
			ride_rows.vehicle_id,
			COALESCE(vehicles.vehicle_number, del_vehicles.vehicle_number, '') AS vehicle_number,
			COALESCE(vehicles.vehicle_info, del_vehicles.vehicle_info, '') AS vehicle_info,
			ride_rows.start_datetime,
			ride_rows.estimated_end_datetime,
			ride_rows.number_of_seats,
			ride_rows.seats_taken,
			ride_rows.start_location,
			ride_rows.end_location,
			ride_rows.fare,
			ride_rows.route_details,
			ride_rows.status,
			ride_rows.created_at`).
		Joins("LEFT JOIN users AS drivers ON drivers.id = ride_rows.driver_id").
		Joins("LEFT JOIN driver_profiles ON driver_profiles.user_id = ride_rows.driver_id").
		Joins("LEFT JOIN vehicles ON vehicles.id = ride_rows.vehicle_id").
		Joins("LEFT JOIN del_vehicles ON del_vehicles.id = ride_rows.vehicle_id")
}

func getAllRides(orgCtx *gin.Context, filter RideFilter, page int) (rides []adminRideRow, totalRows int64, err error) {
	pageSize := pageSizeOf(orgCtx)
	offset := (page - 1) * pageSize

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := adminRidesQuery(database.DatabaseConn.Postgres.WithContext(ctx))

	if filter.Search != "" {
		term := utils.LikeTerm(filter.Search)
		query = query.Where(`(ride_rows.start_location ILIKE ? OR ride_rows.end_location ILIKE ?
			OR drivers.name ILIKE ? OR COALESCE(drivers.mobile, '') ILIKE ?
			OR COALESCE(vehicles.vehicle_number, del_vehicles.vehicle_number, '') ILIKE ?)`, term, term, term, term, term)
	}
	if filter.DriverId != "" {
		query = query.Where("ride_rows.driver_id = ?", filter.DriverId)
	}
	if filter.Status != "" {
		query = query.Where("ride_rows.status = ?", filter.Status)
	}
	if filter.From != "" {
		query = query.Where("SUBSTRING(ride_rows.start_datetime FROM 1 FOR 10) >= ?", filter.From)
	}
	if filter.To != "" {
		query = query.Where("SUBSTRING(ride_rows.start_datetime FROM 1 FOR 10) <= ?", filter.To)
	}

	// counted before Limit/Offset are applied, on a clean clone, or this would never
	// report more than one page
	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Order("ride_rows.created_at desc, ride_rows.id").Limit(pageSize).Offset(offset).Scan(&rides).Error

	return
}

func getRideById(orgCtx *gin.Context, rideId string) (ride adminRideRow, bookings []AdminRideBooking, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if err = adminRidesQuery(db).Where("ride_rows.id = ?", rideId).Take(&ride).Error; err != nil {
		return
	}

	err = db.Table("ride_bookings").
		Select(`ride_bookings.id,
			COALESCE(ride_bookings.booking_id, '') AS booking_id,
			ride_bookings.name,
			ride_bookings.mobile_number AS mobile,
			ride_bookings.seats,
			ride_bookings.reserved,
			COALESCE(riders.id, '') AS passenger_id,
			COALESCE(riders.name, '') AS passenger_name,
			ride_bookings.created_at`).
		Joins("LEFT JOIN users AS riders ON riders.mobile = ride_bookings.mobile_number").
		Where("ride_bookings.ride_id = ?", rideId).
		Order("ride_bookings.created_at, ride_bookings.id").
		Scan(&bookings).Error

	return
}

// cancelRide takes a ride off the platform whatever its bookings: the ride is archived
// like any cancelled ride, the seats held on it are released, its chat is archived, and
// the riders with an account are returned so they can be told once it commits.
func cancelRide(orgCtx *gin.Context, sessionId, rideId string) (ride postgress.Ride, riders []string, ended []database.EndedRideChat, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", rideId).Take(&ride).Error; e != nil {
			if !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}

			var archived int64
			if tx.Model(&postgress.DELRide{}).Where("id = ?", rideId).Count(&archived); archived > 0 {
				return conflictError("This ride was already cancelled")
			}

			return notFoundError("Ride")
		}

		if !ride.IsActive {
			return conflictError("This ride has already ended")
		}

		var e error
		if riders, e = database.RideRiders(tx, rideId); e != nil {
			return e
		}

		if e = tx.Create(&postgress.DELRide{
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
		}).Error; e != nil {
			return e
		}

		if e = tx.Delete(&postgress.RideBooking{}, "ride_id = ?", rideId).Error; e != nil {
			return e
		}

		if e = tx.Delete(&postgress.Ride{}, "id = ?", rideId).Error; e != nil {
			return e
		}

		ended, e = database.ArchiveRideChats(tx, []string{rideId}, constants.Chat_Archive_Cancelled)
		return e
	})
	if err != nil {
		return
	}

	database.PublishRideChatsEnded(sessionId, ended)

	if e := redis.DeleteRedisValue(database.DatabaseConn.RedisConn, utils.GenerateShortCode(rideId)); e != nil {
		logger.LogError(sessionId, e)
	}

	return
}

// notifyRideCancelled tells the driver and every rider with an account that an admin
// took the ride off, and why
func notifyRideCancelled(orgCtx *gin.Context, sessionId string, ride postgress.Ride, riders []string, reason string) {
	data := map[string]string{"rideId": ride.ID, "reason": reason}

	for _, rider := range riders {
		utils.SendUserNotification(orgCtx, sessionId, constants.NOTIFICATION_TYPE_RIDE_CANCELLED, rider, constants.Role_Passenger,
			"Your ride was cancelled",
			fmt.Sprintf("Your ride from %s to %s on %s was cancelled by SathSawari. Reason: %s",
				ride.StartLocation, ride.EndLocation, utils.DisplayDateTime(ride.StartDatetime), reason), data)
	}

	utils.SendUserNotification(orgCtx, sessionId, constants.NOTIFICATION_TYPE_RIDE_CANCELLED, ride.DriverID, constants.Role_Driver,
		"Your ride was cancelled",
		fmt.Sprintf("Your ride from %s to %s on %s was cancelled by SathSawari. Reason: %s",
			ride.StartLocation, ride.EndLocation, utils.DisplayDateTime(ride.StartDatetime), reason), data)
}

func getAllVehicles(orgCtx *gin.Context, filter VehicleFilter, page int) (vehicles []adminVehicleRow, totalRows int64, err error) {
	pageSize := pageSizeOf(orgCtx)
	offset := (page - 1) * pageSize

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("vehicles").
		Select(`vehicles.*, COALESCE(owners.name, '') AS owner_name, COALESCE(owners.mobile, '') AS owner_mobile`).
		Joins("LEFT JOIN users AS owners ON owners.id = vehicles.driver_id")

	if filter.Search != "" {
		term := utils.LikeTerm(filter.Search)
		query = query.Where(`(vehicles.vehicle_number ILIKE ? OR vehicles.vehicle_info ILIKE ?
			OR owners.name ILIKE ? OR COALESCE(owners.mobile, '') ILIKE ?)`, term, term, term, term)
	}
	if filter.Status != "" {
		query = query.Where("vehicles.status = ?", filter.Status)
	}
	if filter.DriverId != "" {
		query = query.Where("vehicles.driver_id = ?", filter.DriverId)
	}

	// counted on a clean clone, the old count ran against the limited query and so
	// could never report more than one page
	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Order("vehicles.created_at desc, vehicles.id").Limit(pageSize).Offset(offset).Scan(&vehicles).Error

	return
}

func getAllDriversWithVehicles(orgCtx *gin.Context, filter DriverFilter, page int) (drivers []AdminDriverRow, totalRows int64, err error) {
	pageSize := pageSizeOf(orgCtx)
	offset := (page - 1) * pageSize

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	query := database.UserAccountQuery(db, constants.Role_Driver)

	if filter.Search != "" {
		term := utils.LikeTerm(filter.Search)
		query = query.Where(`(users.name ILIKE ? OR COALESCE(users.mobile, '') ILIKE ?
			OR EXISTS (SELECT 1 FROM vehicles WHERE vehicles.driver_id = users.id AND vehicles.vehicle_number ILIKE ?))`, term, term, term)
	}

	switch filter.Status {
	case constants.Status_Active:
		query = query.Where("users.status = ? AND user_roles.status = ?", constants.Status_Active, constants.Status_Active)
	case constants.Status_InActive:
		query = query.Where("(users.status <> ? OR user_roles.status <> ?)", constants.Status_Active, constants.Status_Active)
	}

	switch filter.Verified {
	case "true":
		query = query.Where("COALESCE(driver_profiles.verified, false) = ?", true)
	case "false":
		query = query.Where("COALESCE(driver_profiles.verified, false) = ?", false)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	var accounts []postgress.UserAccount
	err = query.
		Order("users.created_at DESC, users.id").
		Limit(pageSize).
		Offset(offset).
		Scan(&accounts).Error
	if err != nil || len(accounts) == 0 {
		return
	}

	// their vehicles, in one more query rather than one per driver
	driverIds := make([]string, 0, len(accounts))
	for _, account := range accounts {
		driverIds = append(driverIds, account.ID)
	}

	var vehicles []postgress.Vehicle
	if err = db.Where("driver_id IN ?", driverIds).Order("created_at, id").Find(&vehicles).Error; err != nil {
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
	data := ""
	if len(req.UserIds) > 0 {
		encoded, _ := json.Marshal(map[string][]string{"userIds": req.UserIds})
		data = string(encoded)
	}

	return postgress.BroadcastNotificationRequests{
		Data:             data,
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

	if serviceId, isService := strings.CutPrefix(request.UserType, constants.Broadcast_Audience_Service_Prefix); isService {
		var found int64
		if err := db.Model(&postgress.PickDropService{}).Where("id = ?", serviceId).Count(&found).Error; err != nil {
			return err
		}
		if found == 0 {
			return notFoundError("Service")
		}
	}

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

func approchQuery(db *gorm.DB) *gorm.DB {
	return db.Table("approch_infos").
		Select(`approch_infos.id, approch_infos.name, approch_infos.number, approch_infos.email, approch_infos.message,
			approch_infos.type, approch_infos.handled, approch_infos.handled_by,
			COALESCE(handlers.name, '') AS handled_by_name, approch_infos.handled_at,
			approch_infos.handled_note AS note, approch_infos.complaint_id, approch_infos.created_at`).
		Joins("LEFT JOIN users AS handlers ON handlers.id = NULLIF(approch_infos.handled_by, '')")
}

func getApprochRequests(orgCtx *gin.Context, sessionId string, filter ApprochFilter, page int) (approchs []ApprochInfo, totalRows int64, err error) {
	logger.LogInfo("Request received in getApprochRequests", sessionId)

	pageSize := pageSizeOf(orgCtx)

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := approchQuery(database.DatabaseConn.Postgres.WithContext(ctx))

	if filter.Type != "" {
		query = query.Where("approch_infos.type = ?", filter.Type)
	}
	if filter.Handled != "" {
		query = query.Where("approch_infos.handled = ?", filter.Handled == "true")
	}
	if filter.Search != "" {
		term := utils.LikeTerm(filter.Search)
		query = query.Where("(approch_infos.name ILIKE ? OR approch_infos.number ILIKE ? OR approch_infos.email ILIKE ? OR approch_infos.message ILIKE ?)", term, term, term, term)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		logger.LogError(sessionId, err)
		return
	}

	err = query.Order("approch_infos.created_at DESC, approch_infos.id").Limit(pageSize).Offset((page - 1) * pageSize).Scan(&approchs).Error
	if err != nil {
		logger.LogError(sessionId, err)
	}

	return
}

// markApprochHandled says somebody dealt with a message, or takes that back
func markApprochHandled(orgCtx *gin.Context, approchId string, request HandleApprochRequest) error {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	updates := map[string]any{"handled": request.Handled, "handled_by": "", "handled_at": nil, "handled_note": ""}
	if request.Handled {
		updates["handled_by"] = orgCtx.GetString(constants.User_KEY)
		updates["handled_at"] = time.Now()
		updates["handled_note"] = request.Note
	}

	result := database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.ApprochInfo{}).Where("id = ?", approchId).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return notFoundError("Message")
	}

	return nil
}

// convertApproch turns a message into a complaint of the person who sent it, found by
// the number they left, and marks the message handled. Somebody with no account has
// nobody to answer to, so that is refused.
func convertApproch(orgCtx *gin.Context, approchId string) (complaintId string, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	adminId := orgCtx.GetString(constants.User_KEY)

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var approch postgress.ApprochInfo
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", approchId).Take(&approch).Error; e != nil {
			if errors.Is(e, gorm.ErrRecordNotFound) {
				return notFoundError("Message")
			}
			return e
		}

		if approch.ComplaintID != "" {
			return conflictError("This message was already turned into a complaint")
		}

		var user postgress.User
		if e := tx.Where("mobile = ?", approch.Number).Take(&user).Error; e != nil {
			if errors.Is(e, gorm.ErrRecordNotFound) {
				return unprocessableError("Nobody has an account with " + approch.Number + ", so this cannot become a complaint. Mark it handled instead")
			}
			return e
		}

		role := constants.Role_Passenger
		var held int64
		tx.Model(&postgress.UserRole{}).Where("user_id = ? AND role = ?", user.ID, role).Count(&held)
		if held == 0 {
			role = constants.Role_Driver
		}

		subject := strings.TrimSpace(approch.Message)
		if runes := []rune(subject); len(runes) > constants.Complaint_Subject_Max {
			subject = string(runes[:constants.Complaint_Subject_Max-1]) + "…"
		}
		message := approch.Message
		if runes := []rune(message); len(runes) > constants.Complaint_Message_Max {
			message = string(runes[:constants.Complaint_Message_Max])
		}

		complaintId = database.GenerateUUID()
		if e := tx.Create(&postgress.Complaint{
			ID:       complaintId,
			UserID:   user.ID,
			Role:     role,
			Category: "other",
			Subject:  subject,
			Message:  message,
			Status:   constants.Complaint_Status_Open,
		}).Error; e != nil {
			return e
		}

		now := time.Now()
		return tx.Model(&postgress.ApprochInfo{}).Where("id = ?", approchId).Updates(map[string]any{
			"handled": true, "handled_by": adminId, "handled_at": now,
			"handled_note": "Turned into a complaint", "complaint_id": complaintId,
		}).Error
	})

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

	pageSize := pageSizeOf(orgCtx)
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
	pageSize := pageSizeOf(orgCtx)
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
	pageSize := pageSizeOf(orgCtx)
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
	pageSize := pageSizeOf(orgCtx)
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
	pageSize := pageSizeOf(orgCtx)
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

	pageSize := pageSizeOf(orgCtx)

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
			return conflictError(constants.Admin_Username_Taken)
		}

		var mobile *string
		if request.Mobile != "" {
			var holders int64
			if err := tx.Model(&postgress.User{}).Where("mobile = ?", request.Mobile).Count(&holders).Error; err != nil {
				return err
			}
			if holders > 0 {
				return conflictError(constants.Mobile_Already_Registered)
			}
			mobile = &request.Mobile
		}

		if err := tx.Create(&postgress.User{
			ID:          adminId,
			Name:        request.Name,
			Mobile:      mobile,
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

		if request.Mobile != nil {
			var value any
			if *request.Mobile != "" {
				var holders int64
				if err := tx.Model(&postgress.User{}).Where("mobile = ? AND id <> ?", *request.Mobile, adminId).Count(&holders).Error; err != nil {
					return err
				}
				if holders > 0 {
					return conflictError(constants.Mobile_Already_Registered)
				}
				value = *request.Mobile
			}
			if err := tx.Model(&postgress.User{}).Where("id = ?", adminId).Update("mobile", value).Error; err != nil {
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

	pageSize := pageSizeOf(orgCtx)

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

	pageSize := pageSizeOf(orgCtx)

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

	pageSize := pageSizeOf(orgCtx)

	// an announcement has no processing step, it is out once its time has come
	const history = `
		SELECT b.id, 'broadcast' AS kind, b.user_type AS audience, b.notification_type AS type,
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

////////////////////////////// DRIVER DETAIL AND EDITS //////////////////////////////

func adminReviewsQuery(db *gorm.DB) *gorm.DB {
	return db.Table("driver_ratings").
		Select(`driver_ratings.id,
			driver_ratings.driver_id,
			COALESCE(drivers.name, '') AS driver_name,
			driver_ratings.passenger_id,
			COALESCE(passengers.name, '') AS passenger_name,
			driver_ratings.source,
			driver_ratings.trip_id,
			driver_ratings.rating,
			driver_ratings.comment,
			driver_ratings.hidden,
			COALESCE(driver_ratings.hidden_by, '') AS hidden_by,
			driver_ratings.hidden_at,
			driver_ratings.created_at,
			COALESCE(shift_occurrences.shift_name, rides.start_location || ' to ' || rides.end_location, '') AS trip_name,
			COALESCE(shift_occurrences.occurrence_date, SUBSTRING(rides.start_datetime FROM 1 FOR 10), '') AS trip_date`).
		Joins("LEFT JOIN users AS drivers ON drivers.id = driver_ratings.driver_id").
		Joins("LEFT JOIN users AS passengers ON passengers.id = driver_ratings.passenger_id").
		Joins("LEFT JOIN rides ON driver_ratings.source = ? AND rides.id = driver_ratings.trip_id", constants.Rating_Source_Ride).
		Joins("LEFT JOIN shift_occurrences ON driver_ratings.source = ? AND shift_occurrences.id = driver_ratings.trip_id", constants.Rating_Source_Shift)
}

func getDriverDetail(orgCtx *gin.Context, driverId string) (detail AdminDriverDetailResponse, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var account postgress.UserAccount
	if err = database.UserAccountQuery(db, constants.Role_Driver).Where("users.id = ?", driverId).Take(&account).Error; err != nil {
		return
	}

	var profile postgress.DriverProfile
	_ = db.Where("user_id = ?", driverId).Take(&profile).Error

	var roles []string
	if err = db.Model(&postgress.UserRole{}).Where("user_id = ?", driverId).Order("role").Pluck("role", &roles).Error; err != nil {
		return
	}

	detail.Driver = AdminDriverDetail{
		ID:            account.ID,
		UserId:        account.ID,
		DriverName:    account.Name,
		DriverMobile:  account.Mobile,
		Gender:        account.Gender,
		Status:        effectiveStatus(account.Status, account.RoleStatus),
		AccountStatus: account.Status,
		RoleStatus:    account.RoleStatus,
		Suspended:     account.RoleStatus != constants.Status_Active,
		Verified:      account.Verified,
		VerifiedAt:    profile.VerifiedAt,
		HasPin:        account.HasPin(),
		Roles:         roles,
		CreatedAt:     account.CreatedAt,
	}

	var vehicles []postgress.Vehicle
	if err = db.Where("driver_id = ?", driverId).Order("created_at, id").Find(&vehicles).Error; err != nil {
		return
	}
	detail.Vehicles = []Vehicle{}
	for _, vehicle := range vehicles {
		detail.Vehicles = append(detail.Vehicles, mapDriverVehicle(vehicle))
	}

	detail.Rating = AdminRatingSummary{Average: account.Rating, Votes: account.NumberOfVotes, Recent: []AdminReviewItem{}}
	if err = adminReviewsQuery(db).Where("driver_ratings.driver_id = ?", driverId).
		Order("driver_ratings.created_at DESC, driver_ratings.id").Limit(5).Scan(&detail.Rating.Recent).Error; err != nil {
		return
	}

	detail.Verification = AdminVerificationState{Verified: account.Verified}
	var request postgress.VerificationRequest
	if e := db.Where("user_id = ? AND role = ?", driverId, constants.Role_Driver).
		Order("created_at DESC").Limit(1).Take(&request).Error; e == nil {
		detail.Verification.RequestId = request.ID
		detail.Verification.Kind = request.Kind
		detail.Verification.Status = request.Status
		detail.Verification.ReviewNote = request.ReviewNote
		detail.Verification.ReviewedAt = request.ReviewedAt
		detail.Verification.RequestedAt = &request.CreatedAt
	}

	detail.Services = AdminDriverServices{Owned: []AdminMembership{}, Joined: []AdminMembership{}}
	if err = db.Table("pick_drop_services").
		Select("id AS service_id, name AS service_name, status AS service_status, 'owner' AS status").
		Where("owner_driver_id = ?", driverId).Order("created_at").Scan(&detail.Services.Owned).Error; err != nil {
		return
	}
	if err = db.Table("pick_drop_drivers").
		Select(`pick_drop_services.id AS service_id, pick_drop_services.name AS service_name,
			pick_drop_services.status AS service_status, pick_drop_drivers.join_type, pick_drop_drivers.status`).
		Joins("JOIN pick_drop_services ON pick_drop_services.id = pick_drop_drivers.service_id").
		Where("pick_drop_drivers.driver_id = ? AND pick_drop_drivers.status = ?", driverId, constants.Membership_Status_Approved).
		Order("pick_drop_drivers.created_at").Scan(&detail.Services.Joined).Error; err != nil {
		return
	}

	var shifts []postgress.ShiftDetails
	if err = shiftAdminJoins(db).Where("shifts.driver_id = ?", driverId).Select(shiftAdminColumns).
		Order("shifts.created_at DESC, shifts.id").Limit(50).Find(&shifts).Error; err != nil {
		return
	}
	detail.Shifts = []AdminShiftSummary{}
	for _, shift := range shifts {
		detail.Shifts = append(detail.Shifts, mapShiftSummary(shift))
	}

	var rides []adminRideRow
	if err = adminRidesQuery(db).Where("ride_rows.driver_id = ?", driverId).
		Order("ride_rows.created_at DESC, ride_rows.id").Limit(20).Scan(&rides).Error; err != nil {
		return
	}
	detail.Rides = []RideDetail{}
	for _, ride := range rides {
		detail.Rides = append(detail.Rides, mapRide(ride))
	}

	return
}

// updateDriverAccount changes a driver's name, number and one of their vehicles in one
// transaction, and says what it changed for the audit trail
func updateDriverAccount(orgCtx *gin.Context, driverId string, request UpdateDriverRequest) (changes []string, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	adminId := orgCtx.GetString(constants.User_KEY)

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var holds int64
		if e := tx.Model(&postgress.UserRole{}).Where("user_id = ? AND role = ?", driverId, constants.Role_Driver).Count(&holds).Error; e != nil {
			return e
		}
		if holds == 0 {
			return notFoundError("Driver")
		}

		account := map[string]any{}
		if request.DriverName != nil {
			account["name"] = *request.DriverName
			changes = append(changes, "name="+*request.DriverName)
		}
		if request.DriverMobile != nil {
			var taken int64
			if e := tx.Model(&postgress.User{}).Where("mobile = ? AND id <> ?", *request.DriverMobile, driverId).Count(&taken).Error; e != nil {
				return e
			}
			if taken > 0 {
				return conflictError(constants.Mobile_Already_Registered)
			}
			account["mobile"] = *request.DriverMobile
			changes = append(changes, "mobile="+*request.DriverMobile)
		}
		if len(account) > 0 {
			account["update_by"] = adminId
			account["updated_at"] = time.Now()
			if e := tx.Model(&postgress.User{}).Where("id = ?", driverId).Updates(account).Error; e != nil {
				return e
			}
		}

		if request.VehicleNumber == nil && request.VehicleInfo == nil {
			return nil
		}

		var vehicle postgress.Vehicle
		if request.VehicleId != nil {
			if e := tx.Where("id = ? AND driver_id = ?", *request.VehicleId, driverId).Take(&vehicle).Error; e != nil {
				if errors.Is(e, gorm.ErrRecordNotFound) {
					return notFoundError("Vehicle")
				}
				return e
			}
		} else {
			var owned []postgress.Vehicle
			if e := tx.Where("driver_id = ?", driverId).Limit(2).Find(&owned).Error; e != nil {
				return e
			}
			if len(owned) != 1 {
				return unprocessableError("This driver has " + strconv.Itoa(len(owned)) + " vehicles, say which one with vehicleId")
			}
			vehicle = owned[0]
		}

		vehicleChanges := map[string]any{}
		if request.VehicleNumber != nil {
			if e := database.ClaimVehiclePlate(tx, utils.VehicleNumberKey(*request.VehicleNumber), *request.VehicleNumber, vehicle.ID); e != nil {
				return e
			}
			vehicleChanges["vehicle_number"] = *request.VehicleNumber
			changes = append(changes, "vehicleNumber="+*request.VehicleNumber)
		}
		if request.VehicleInfo != nil {
			vehicleChanges["vehicle_info"] = *request.VehicleInfo
			changes = append(changes, "vehicleInfo="+*request.VehicleInfo)
		}
		vehicleChanges["updated_at"] = time.Now()

		return tx.Model(&postgress.Vehicle{}).Where("id = ?", vehicle.ID).Updates(vehicleChanges).Error
	})

	return
}

func setVehicleStatus(orgCtx *gin.Context, vehicleId, status string) (vehicle postgress.Vehicle, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", vehicleId).Take(&vehicle).Error; e != nil {
			if errors.Is(e, gorm.ErrRecordNotFound) {
				return notFoundError("Vehicle")
			}
			return e
		}

		if vehicle.Status == status {
			return nil
		}

		return tx.Model(&postgress.Vehicle{}).Where("id = ?", vehicleId).
			Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
	})

	return
}

// lastLoginOf is when the admin last signed in, read from the audit trail
func lastLoginOf(orgCtx *gin.Context, adminId string) *time.Time {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	var last struct{ At *time.Time }
	if err := database.DatabaseConn.Postgres.WithContext(ctx).Table("audit_logs").
		Select("MAX(created_at) AS at").Where("admin_id = ? AND action = ?", adminId, "admin.login").Scan(&last).Error; err != nil {
		return nil
	}

	return last.At
}

////////////////////////////// REVIEWS, REQUESTS, BOOKINGS, ONE USER //////////////////////////////

func getAdminReviews(orgCtx *gin.Context, filter ReviewFilter, page int) (reviews []AdminReviewItem, totalRows int64, err error) {
	pageSize := pageSizeOf(orgCtx)

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := adminReviewsQuery(database.DatabaseConn.Postgres.WithContext(ctx))

	if filter.DriverId != "" {
		query = query.Where("driver_ratings.driver_id = ?", filter.DriverId)
	}
	if filter.Hidden != "" {
		query = query.Where("driver_ratings.hidden = ?", filter.Hidden == "true")
	}
	if filter.Search != "" {
		term := utils.LikeTerm(filter.Search)
		query = query.Where("(driver_ratings.comment ILIKE ? OR drivers.name ILIKE ? OR passengers.name ILIKE ?)", term, term, term)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Order("driver_ratings.created_at DESC, driver_ratings.id").Limit(pageSize).Offset((page - 1) * pageSize).Scan(&reviews).Error

	return
}

// setReviewHidden takes a review off the driver's profile, or puts it back. The rating
// itself keeps counting towards the average either way.
func setReviewHidden(orgCtx *gin.Context, reviewId string, hidden bool) error {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	updates := map[string]any{"hidden": hidden, "hidden_by": "", "hidden_at": nil}
	if hidden {
		updates["hidden_by"] = orgCtx.GetString(constants.User_KEY)
		updates["hidden_at"] = time.Now()
	}

	result := database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.DriverRating{}).Where("id = ?", reviewId).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return notFoundError("Review")
	}

	return nil
}

func getAdminRideRequests(orgCtx *gin.Context, search, active string, page int) (requests []AdminRideRequestItem, totalRows int64, err error) {
	pageSize := pageSizeOf(orgCtx)

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("ride_requests")
	if search != "" {
		term := utils.LikeTerm(search)
		query = query.Where("(start_location ILIKE ? OR end_location ILIKE ? OR contact_number ILIKE ?)", term, term, term)
	}
	if active != "" {
		query = query.Where("is_active = ?", active == "true")
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(`id, start_datetime, estimated_end_datetime, number_of_seats, start_location, end_location,
			route_details, contact_number, is_active, created_at`).
		Order("created_at DESC, id").Limit(pageSize).Offset((page - 1) * pageSize).Scan(&requests).Error

	return
}

func getAdminBookings(orgCtx *gin.Context, search, rideId string, page int) (bookings []AdminBookingItem, totalRows int64, err error) {
	pageSize := pageSizeOf(orgCtx)

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("ride_bookings").
		Joins("LEFT JOIN users AS riders ON riders.mobile = ride_bookings.mobile_number").
		Joins("LEFT JOIN (SELECT id, driver_id, start_location, end_location, start_datetime, 'on' AS state FROM rides UNION ALL SELECT id, driver_id, start_location, end_location, start_datetime, 'cancelled' FROM del_rides) AS booked_rides ON booked_rides.id = ride_bookings.ride_id").
		Joins("LEFT JOIN users AS drivers ON drivers.id = booked_rides.driver_id")

	if rideId != "" {
		query = query.Where("ride_bookings.ride_id = ?", rideId)
	}
	if search != "" {
		term := utils.LikeTerm(search)
		query = query.Where(`(ride_bookings.name ILIKE ? OR ride_bookings.mobile_number ILIKE ?
			OR booked_rides.start_location ILIKE ? OR booked_rides.end_location ILIKE ?)`, term, term, term, term)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(`ride_bookings.id,
			COALESCE(ride_bookings.booking_id, '') AS booking_id,
			ride_bookings.ride_id,
			ride_bookings.name,
			ride_bookings.mobile_number AS mobile,
			ride_bookings.seats,
			ride_bookings.reserved,
			COALESCE(riders.id, '') AS passenger_id,
			COALESCE(booked_rides.start_location, '') AS start_location,
			COALESCE(booked_rides.end_location, '') AS end_location,
			COALESCE(booked_rides.start_datetime, '') AS start_datetime,
			COALESCE(booked_rides.driver_id, '') AS driver_id,
			COALESCE(drivers.name, '') AS driver_name,
			COALESCE(booked_rides.state, '') AS ride_status,
			ride_bookings.created_at`).
		Order("ride_bookings.created_at DESC, ride_bookings.id").Limit(pageSize).Offset((page - 1) * pageSize).Scan(&bookings).Error

	return
}

func getUserView(orgCtx *gin.Context, userId string) (view AdminUserView, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var user postgress.User
	if err = db.Where("id = ?", userId).Take(&user).Error; err != nil {
		return
	}

	view = AdminUserView{
		ID:          user.ID,
		Name:        user.Name,
		Gender:      user.Gender,
		Status:      user.Status,
		AccountType: user.AccountType,
		CreatedAt:   user.CreatedAt,
		Roles:       []AdminUserRole{},
	}
	if user.Mobile != nil {
		view.Mobile = *user.Mobile
	}
	if user.ParentID != nil {
		view.ParentId = *user.ParentID
	}

	var roles []postgress.UserRole
	if err = db.Where("user_id = ?", userId).Order("role").Find(&roles).Error; err != nil {
		return
	}

	view.ReferredBy = database.GetUserReferrer(db, userId)

	held := map[string]bool{}
	for _, role := range roles {
		view.Roles = append(view.Roles, AdminUserRole{Role: role.Role, Status: role.Status, Suspended: role.Suspended})
		held[role.Role] = true
	}

	if held[constants.Role_Driver] {
		var profile postgress.DriverProfile
		_ = db.Where("user_id = ?", userId).Take(&profile).Error

		driver := &AdminUserDriver{Verified: profile.Verified, Rating: profile.Rating, NumberOfVotes: profile.NumberOfVotes}
		db.Model(&postgress.Vehicle{}).Where("driver_id = ?", userId).Count(&driver.Vehicles)
		db.Table("rides").Where("driver_id = ?", userId).Count(&driver.Rides)
		db.Model(&postgress.PickDropService{}).Where("owner_driver_id = ?", userId).Count(&driver.Services)
		view.Driver = driver
	}

	if held[constants.Role_Passenger] {
		passenger := &AdminUserPassenger{}
		if view.Mobile != "" {
			db.Model(&postgress.RideBooking{}).Where("mobile_number = ?", view.Mobile).Count(&passenger.Bookings)
		}
		db.Model(&postgress.PickDropPassenger{}).Where("passenger_id = ? AND status = ?", userId, constants.Membership_Status_Approved).Count(&passenger.Memberships)
		db.Model(&postgress.ShiftPassenger{}).Where("passenger_id = ? AND status = ?", userId, constants.Status_Active).Count(&passenger.ActiveShifts)
		db.Model(&postgress.User{}).Where("parent_id = ?", userId).Count(&passenger.SubAccounts)
		db.Model(&postgress.Complaint{}).Where("user_id = ?", userId).Count(&passenger.Complaints)
		view.Passenger = passenger
	}

	return
}

// generateTemporaryPassword is a password that passes the admin password rules, made
// of characters that survive being read out or copied
func generateTemporaryPassword() string {
	const (
		upper   = "ABCDEFGHJKLMNPQRSTUVWXYZ"
		lower   = "abcdefghijkmnopqrstuvwxyz"
		digits  = "23456789"
		special = "@#$%&*!?"
		all     = upper + lower + digits + special
	)

	pick := func(set string) byte {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		if err != nil {
			return set[0]
		}
		return set[n.Int64()]
	}

	password := []byte{pick(upper), pick(lower), pick(digits), pick(special)}
	for len(password) < 14 {
		password = append(password, pick(all))
	}

	// the four required kinds are not left at the front
	for i := len(password) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			continue
		}
		j := int(n.Int64())
		password[i], password[j] = password[j], password[i]
	}

	return string(password)
}

////////////////////////////// ONE SHIFT, ONE PASSENGER //////////////////////////////

func getShiftDetail(orgCtx *gin.Context, shiftId string) (detail AdminShiftDetailResponse, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var shift postgress.ShiftDetails
	if err = shiftAdminJoins(db).Where("shifts.id = ?", shiftId).Select(shiftAdminColumns + `,
		shifts.term, shifts.return_of_shift_id,
		(COALESCE(drivers.status, '') <> 'active' OR NOT EXISTS (
			SELECT 1 FROM user_roles WHERE user_roles.user_id = shifts.driver_id AND user_roles.role = 'driver' AND user_roles.status = 'active'
		)) AS driver_suspended`).Take(&shift).Error; err != nil {
		return
	}

	detail.Shift = mapShiftSummary(shift)
	detail.Term = shift.Term
	detail.ReturnOfShiftId = shift.ReturnOfShiftID
	detail.DriverSuspended = shift.DriverSuspended

	detail.Route = []AdminShiftStop{}
	if err = db.Table("shift_locations").Select("sequence, location, lat, lng, time").
		Where("shift_id = ?", shiftId).Order("sequence").Scan(&detail.Route).Error; err != nil {
		return
	}

	detail.Passengers = []AdminShiftPassenger{}
	if err = db.Table("shift_passengers").
		Select(`shift_passengers.id, shift_passengers.passenger_id, COALESCE(people.name, '') AS passenger_name,
			COALESCE(people.mobile, '') AS passenger_mobile, shift_passengers.location_sequence, shift_passengers.status,
			shift_passengers.added_at, shift_passengers.removed_at, COALESCE(shift_passengers.removal_reason, '') AS removal_reason`).
		Joins("LEFT JOIN users AS people ON people.id = shift_passengers.passenger_id").
		Where("shift_passengers.shift_id = ?", shiftId).
		Order("shift_passengers.status, shift_passengers.location_sequence, shift_passengers.added_at").
		Scan(&detail.Passengers).Error; err != nil {
		return
	}

	detail.Announcements = []AdminShiftAnnouncement{}
	if err = db.Table("shift_announcements").
		Select(`shift_announcements.id, shift_announcements.message, shift_announcements.author_id,
			COALESCE(authors.name, '') AS author_name, shift_announcements.author_role,
			shift_announcements.recipients, shift_announcements.created_at`).
		Joins("LEFT JOIN users AS authors ON authors.id = shift_announcements.author_id").
		Where("shift_announcements.shift_id = ?", shiftId).
		Order("shift_announcements.created_at DESC").Limit(50).Scan(&detail.Announcements).Error; err != nil {
		return
	}

	detail.Trips = []AdminShiftTrip{}
	if err = db.Table("shift_occurrences").
		Select(`shift_occurrences.id, shift_occurrences.occurrence_date AS date, shift_occurrences.start_time,
			shift_occurrences.end_time, shift_occurrences.status, shift_occurrences.driver_name,
			shift_occurrences.started_at, shift_occurrences.completed_at, shift_occurrences.auto_completed,
			shift_occurrences.reached_sequence,
			(SELECT COUNT(*) FROM shift_attendances a WHERE a.occurrence_id = shift_occurrences.id AND a.status = 'present') AS present,
			(SELECT COUNT(*) FROM shift_attendances a WHERE a.occurrence_id = shift_occurrences.id AND a.status = 'absent') AS absent`).
		Where("shift_occurrences.shift_id = ?", shiftId).
		Order("shift_occurrences.occurrence_date DESC").Limit(60).Scan(&detail.Trips).Error; err != nil {
		return
	}

	detail.Attendance = []AdminShiftAttendance{}
	err = db.Table("shift_attendances").
		Select(`shift_attendances.occurrence_date AS date, shift_attendances.passenger_id,
			COALESCE(people.name, '') AS passenger_name, shift_attendances.location, shift_attendances.status,
			shift_attendances.marked_by, shift_attendances.marked_at`).
		Joins("LEFT JOIN users AS people ON people.id = shift_attendances.passenger_id").
		Where("shift_attendances.shift_id = ? AND (shift_attendances.status <> 'present' OR shift_attendances.marked_at IS NOT NULL)", shiftId).
		Order("shift_attendances.occurrence_date DESC, people.name").Limit(200).Scan(&detail.Attendance).Error

	return
}

// getPassengerExtras is what the console shows about a passenger beyond the account:
// the services they belong to, the shifts they ride, their sub accounts or the parent
// that manages them, what they asked for and what they complained about
func getPassengerExtras(orgCtx *gin.Context, passenger postgress.UserAccount, detail *AdminPassengerProfileResponse) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	detail.Memberships = []AdminPassengerService{}
	if err = db.Table("pick_drop_passengers").
		Select(`pick_drop_services.id AS service_id, pick_drop_services.name AS service_name,
			pick_drop_services.status AS service_status, pick_drop_passengers.status,
			pick_drop_passengers.requested_at, pick_drop_passengers.decided_at`).
		Joins("JOIN pick_drop_services ON pick_drop_services.id = pick_drop_passengers.service_id").
		Where("pick_drop_passengers.passenger_id = ?", passenger.ID).
		Order("pick_drop_passengers.requested_at DESC").Limit(50).Scan(&detail.Memberships).Error; err != nil {
		return
	}

	detail.ActiveShifts = []AdminPassengerShift{}
	if err = db.Table("shift_passengers").
		Select(`shifts.id AS shift_id, shifts.name AS shift_name, shifts.service_id,
			COALESCE(pick_drop_services.name, '') AS service_name, COALESCE(drivers.name, '') AS driver_name,
			shift_passengers.location_sequence, shifts.days_of_week, shifts.start_time, shifts.end_time,
			shift_passengers.added_at`).
		Joins("JOIN shifts ON shifts.id = shift_passengers.shift_id").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = shifts.service_id").
		Joins("LEFT JOIN users AS drivers ON drivers.id = shifts.driver_id").
		Where("shift_passengers.passenger_id = ? AND shift_passengers.status = ? AND shifts.status = ?",
			passenger.ID, constants.Status_Active, constants.Shift_Status_Active).
		Order("shifts.start_time").Limit(50).Scan(&detail.ActiveShifts).Error; err != nil {
		return
	}

	detail.SubAccounts = []AdminSubAccountItem{}
	if err = db.Table("users").Select("id, name, COALESCE(mobile, '') AS mobile, status, created_at").
		Where("parent_id = ?", passenger.ID).Order("created_at").Scan(&detail.SubAccounts).Error; err != nil {
		return
	}

	if passenger.ParentID != "" {
		var parent AdminSubAccountItem
		if e := db.Table("users").Select("id, name, COALESCE(mobile, '') AS mobile, status, created_at").
			Where("id = ?", passenger.ParentID).Take(&parent).Error; e == nil {
			detail.Parent = &parent
		}
	}

	detail.ShiftRequests = []AdminPassengerRequest{}
	if err = db.Table("shift_requests").
		Select(`shift_requests.id, COALESCE(shift_requests.service_id, '') AS service_id,
			COALESCE(pick_drop_services.name, '') AS service_name, shift_requests.note,
			shift_requests.days_of_week, shift_requests.start_time, shift_requests.end_time, shift_requests.created_at`).
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = shift_requests.service_id").
		Where("shift_requests.passenger_id = ?", passenger.ID).
		Order("shift_requests.created_at DESC").Limit(50).Scan(&detail.ShiftRequests).Error; err != nil {
		return
	}

	detail.Complaints = []AdminPassengerComplaint{}
	err = db.Table("complaints").Select("id, subject, category, status, created_at").
		Where("user_id = ?", passenger.ID).Order("created_at DESC").Limit(20).Scan(&detail.Complaints).Error

	return
}

////////////////////////////// FINANCE AND REPORTS //////////////////////////////

// financeRange narrows a table by the day something was paid, the business day
func financeRange(query *gorm.DB, column string, filter FinanceFilter) *gorm.DB {
	day := fmt.Sprintf("to_char(%s AT TIME ZONE '%s', 'YYYY-MM-DD')", column, constants.Business_Location_Name)

	if filter.From != "" {
		query = query.Where(day+" >= ?", filter.From)
	}
	if filter.To != "" {
		query = query.Where(day+" <= ?", filter.To)
	}

	return query
}

func getFeePayments(orgCtx *gin.Context, filter FinanceFilter, page int) (payments []AdminFeePayment, totals AdminFeeTotals, totalRows int64, err error) {
	pageSize := pageSizeOf(orgCtx)

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("pick_drop_fee_payments").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = pick_drop_fee_payments.service_id").
		Joins("LEFT JOIN users AS passengers ON passengers.id = pick_drop_fee_payments.passenger_id").
		Joins("LEFT JOIN users AS recorders ON recorders.id = pick_drop_fee_payments.recorded_by").
		Where("pick_drop_fee_payments.status <> ?", constants.Fee_Status_Withdrawn)

	if filter.ServiceId != "" {
		query = query.Where("pick_drop_fee_payments.service_id = ?", filter.ServiceId)
	}
	query = financeRange(query, "pick_drop_fee_payments.paid_at", filter)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	if err = query.Session(&gorm.Session{}).Select(`
			COUNT(*) AS count,
			COALESCE(SUM(pick_drop_fee_payments.amount) FILTER (WHERE pick_drop_fee_payments.status = 'confirmed'), 0) AS confirmed,
			COALESCE(SUM(pick_drop_fee_payments.amount) FILTER (WHERE pick_drop_fee_payments.status = 'claimed'), 0) AS claimed,
			COALESCE(SUM(pick_drop_fee_payments.amount) FILTER (WHERE pick_drop_fee_payments.status = 'disputed'), 0) AS disputed`).
		Scan(&totals).Error; err != nil {
		return
	}

	err = query.Select(`pick_drop_fee_payments.id, pick_drop_fee_payments.service_id,
			COALESCE(pick_drop_services.name, '') AS service_name, pick_drop_fee_payments.month,
			pick_drop_fee_payments.passenger_id, COALESCE(passengers.name, '') AS passenger_name,
			pick_drop_fee_payments.amount, pick_drop_fee_payments.paid_at, pick_drop_fee_payments.status,
			pick_drop_fee_payments.note, pick_drop_fee_payments.recorded_by, pick_drop_fee_payments.recorder_role,
			COALESCE(recorders.name, '') AS recorder_name, pick_drop_fee_payments.decided_at,
			COALESCE(pick_drop_fee_payments.decision_note, '') AS decision_note`).
		Order("pick_drop_fee_payments.paid_at DESC, pick_drop_fee_payments.id").
		Limit(pageSize).Offset((page - 1) * pageSize).Scan(&payments).Error

	return
}

func getDriverPayments(orgCtx *gin.Context, filter FinanceFilter, page int) (payments []AdminDriverPayment, totals AdminDriverPaymentTotals, totalRows int64, err error) {
	pageSize := pageSizeOf(orgCtx)

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("pick_drop_driver_payments").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = pick_drop_driver_payments.service_id").
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_driver_payments.driver_id").
		Where("pick_drop_driver_payments.acknowledgement <> ?", constants.Payment_Ack_Withdrawn)

	if filter.DriverId != "" {
		query = query.Where("pick_drop_driver_payments.driver_id = ?", filter.DriverId)
	}
	if filter.ServiceId != "" {
		query = query.Where("pick_drop_driver_payments.service_id = ?", filter.ServiceId)
	}
	query = financeRange(query, "pick_drop_driver_payments.paid_at", filter)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	if err = query.Session(&gorm.Session{}).Select(`
			COUNT(*) AS count,
			COALESCE(SUM(pick_drop_driver_payments.amount), 0) AS amount,
			COALESCE(SUM(pick_drop_driver_payments.amount) FILTER (WHERE pick_drop_driver_payments.acknowledgement = 'received'), 0) AS received,
			COALESCE(SUM(pick_drop_driver_payments.amount) FILTER (WHERE pick_drop_driver_payments.acknowledgement = 'pending'), 0) AS pending,
			COALESCE(SUM(pick_drop_driver_payments.amount) FILTER (WHERE pick_drop_driver_payments.acknowledgement = 'not_received'), 0) AS not_received`).
		Scan(&totals).Error; err != nil {
		return
	}

	err = query.Select(`pick_drop_driver_payments.id, pick_drop_driver_payments.service_id,
			COALESCE(pick_drop_services.name, '') AS service_name, pick_drop_driver_payments.driver_id,
			COALESCE(drivers.name, '') AS driver_name, COALESCE(drivers.mobile, '') AS driver_mobile,
			pick_drop_driver_payments.amount, pick_drop_driver_payments.paid_at, pick_drop_driver_payments.note,
			pick_drop_driver_payments.acknowledgement, pick_drop_driver_payments.acknowledged_at,
			COALESCE(pick_drop_driver_payments.acknowledgement_note, '') AS acknowledgement_note`).
		Order("pick_drop_driver_payments.paid_at DESC, pick_drop_driver_payments.id").
		Limit(pageSize).Offset((page - 1) * pageSize).Scan(&payments).Error

	return
}

// reportDay is the business day a timestamp column falls on
func reportDay(column string) string {
	return fmt.Sprintf("to_char(%s AT TIME ZONE '%s', 'YYYY-MM-DD')", column, constants.Business_Location_Name)
}

// reportPeriod is the label of the period a day belongs to: the day, the Monday of its
// week, or its month
func reportPeriod(day, groupBy string) string {
	parsed, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}

	switch groupBy {
	case "week":
		offset := (int(parsed.Weekday()) + 6) % 7
		return parsed.AddDate(0, 0, -offset).Format("2006-01-02")
	case "month":
		return parsed.Format("2006-01")
	default:
		return day
	}
}

func buildReport(orgCtx *gin.Context, filter ReportFilter) (report AdminReportResponse, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	report = AdminReportResponse{From: filter.From, To: filter.To, GroupBy: filter.GroupBy,
		Periods: []AdminReportPeriod{}, TopDrivers: []AdminReportTopDriver{}, TopServices: []AdminReportTopService{}}

	// every period in the range exists, even the quiet ones
	first, _ := time.Parse("2006-01-02", filter.From)
	last, _ := time.Parse("2006-01-02", filter.To)
	index := map[string]*AdminReportPeriod{}
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		label := reportPeriod(day.Format("2006-01-02"), filter.GroupBy)
		if _, seen := index[label]; !seen {
			report.Periods = append(report.Periods, AdminReportPeriod{Period: label})
			index[label] = nil
		}
	}
	for i := range report.Periods {
		index[report.Periods[i].Period] = &report.Periods[i]
	}

	type dayCount struct {
		Day    string
		Key    string
		Count  int64
		Amount int64
	}
	slot := func(day string) *AdminReportPeriod { return index[reportPeriod(day, filter.GroupBy)] }

	var rows []dayCount

	if err = db.Table(adminRidesUnion).
		Select(reportDay("ride_rows.created_at")+" AS day, COUNT(*) AS count").
		Where(reportDay("ride_rows.created_at")+" BETWEEN ? AND ?", filter.From, filter.To).Group("day").Scan(&rows).Error; err != nil {
		return
	}
	for _, row := range rows {
		if period := slot(row.Day); period != nil {
			period.Rides += row.Count
		}
	}

	rows = nil
	if err = db.Table("shift_occurrences").
		Select("occurrence_date AS day, status AS key, COUNT(*) AS count").
		Where("occurrence_date BETWEEN ? AND ?", filter.From, filter.To).Group("day, key").Scan(&rows).Error; err != nil {
		return
	}
	for _, row := range rows {
		if period := slot(row.Day); period != nil {
			period.Trips += row.Count
			if row.Key == constants.Occurrence_Status_Completed {
				period.TripsCompleted += row.Count
			}
		}
	}

	rows = nil
	if err = db.Table("user_roles").
		Select(reportDay("created_at")+" AS day, role AS key, COUNT(*) AS count").
		Where("role IN ('driver', 'passenger')").
		Where(reportDay("created_at")+" BETWEEN ? AND ?", filter.From, filter.To).Group("day, key").Scan(&rows).Error; err != nil {
		return
	}
	for _, row := range rows {
		if period := slot(row.Day); period != nil {
			if row.Key == constants.Role_Driver {
				period.Signups.Driver += row.Count
			} else {
				period.Signups.Passenger += row.Count
			}
		}
	}

	rows = nil
	if err = db.Table("pick_drop_fee_payments").
		Select(reportDay("paid_at")+" AS day, status AS key, COALESCE(SUM(amount), 0) AS amount").
		Where("status <> ?", constants.Fee_Status_Withdrawn).
		Where(reportDay("paid_at")+" BETWEEN ? AND ?", filter.From, filter.To).Group("day, key").Scan(&rows).Error; err != nil {
		return
	}
	for _, row := range rows {
		if period := slot(row.Day); period != nil {
			switch row.Key {
			case constants.Fee_Status_Confirmed:
				period.Fees.Confirmed += row.Amount
			case constants.Fee_Status_Claimed:
				period.Fees.Claimed += row.Amount
			case constants.Fee_Status_Disputed:
				period.Fees.Disputed += row.Amount
			}
		}
	}

	rows = nil
	if err = db.Table("pick_drop_driver_payments").
		Select(reportDay("paid_at")+" AS day, COALESCE(SUM(amount), 0) AS amount").
		Where("acknowledgement <> ?", constants.Payment_Ack_Withdrawn).
		Where(reportDay("paid_at")+" BETWEEN ? AND ?", filter.From, filter.To).Group("day").Scan(&rows).Error; err != nil {
		return
	}
	for _, row := range rows {
		if period := slot(row.Day); period != nil {
			period.DriverPayments += row.Amount
		}
	}

	for _, period := range report.Periods {
		report.Totals.Rides += period.Rides
		report.Totals.Trips += period.Trips
		report.Totals.TripsCompleted += period.TripsCompleted
		report.Totals.Signups.Driver += period.Signups.Driver
		report.Totals.Signups.Passenger += period.Signups.Passenger
		report.Totals.Fees.Confirmed += period.Fees.Confirmed
		report.Totals.Fees.Claimed += period.Fees.Claimed
		report.Totals.Fees.Disputed += period.Fees.Disputed
		report.Totals.DriverPayments += period.DriverPayments
	}
	report.Totals.Period = "total"

	if err = db.Raw(`
		SELECT drivers.id AS driver_id, drivers.name AS name, COALESCE(drivers.mobile, '') AS mobile,
			COALESCE(r.rides, 0) AS rides, COALESCE(t.trips, 0) AS trips
		FROM users drivers
		LEFT JOIN (SELECT driver_id, COUNT(*) AS rides FROM `+adminRidesUnion+`
			WHERE `+reportDay("ride_rows.created_at")+` BETWEEN @from AND @to GROUP BY driver_id) r ON r.driver_id = drivers.id
		LEFT JOIN (SELECT driver_id, COUNT(*) AS trips FROM shift_occurrences
			WHERE status = 'completed' AND occurrence_date BETWEEN @from AND @to GROUP BY driver_id) t ON t.driver_id = drivers.id
		WHERE COALESCE(r.rides, 0) + COALESCE(t.trips, 0) > 0
		ORDER BY COALESCE(r.rides, 0) + COALESCE(t.trips, 0) DESC, drivers.name
		LIMIT 10`, map[string]any{"from": filter.From, "to": filter.To}).Scan(&report.TopDrivers).Error; err != nil {
		return
	}

	err = db.Raw(`
		SELECT s.id AS service_id, s.name AS name, COALESCE(owners.name, '') AS owner_name,
			COUNT(o.id) AS trips, COUNT(o.id) FILTER (WHERE o.status = 'completed') AS completed,
			(SELECT COUNT(*) FROM pick_drop_passengers p WHERE p.service_id = s.id AND p.status = 'approved') AS passengers
		FROM pick_drop_services s
		LEFT JOIN users owners ON owners.id = s.owner_driver_id
		JOIN shift_occurrences o ON o.service_id = s.id AND o.occurrence_date BETWEEN @from AND @to
		GROUP BY s.id, s.name, owners.name
		ORDER BY completed DESC, trips DESC, s.name
		LIMIT 10`, map[string]any{"from": filter.From, "to": filter.To}).Scan(&report.TopServices).Error

	return
}

// reportCSV writes the report as rows a spreadsheet opens: the periods, then the top lists
func reportCSV(report AdminReportResponse) [][]string {
	count := func(n int64) string { return strconv.FormatInt(n, 10) }

	rows := [][]string{{"period", "rides", "trips", "trips_completed", "driver_signups", "passenger_signups",
		"fees_confirmed", "fees_claimed", "fees_disputed", "driver_payments"}}

	for _, period := range append(append([]AdminReportPeriod{}, report.Periods...), report.Totals) {
		rows = append(rows, []string{period.Period, count(period.Rides), count(period.Trips), count(period.TripsCompleted),
			count(period.Signups.Driver), count(period.Signups.Passenger), count(period.Fees.Confirmed),
			count(period.Fees.Claimed), count(period.Fees.Disputed), count(period.DriverPayments)})
	}

	rows = append(rows, []string{}, []string{"top drivers", "name", "mobile", "rides", "trips"})
	for _, driver := range report.TopDrivers {
		rows = append(rows, []string{driver.DriverId, driver.Name, driver.Mobile, count(driver.Rides), count(driver.Trips)})
	}

	rows = append(rows, []string{}, []string{"top services", "name", "owner", "trips", "trips_completed", "passengers"})
	for _, service := range report.TopServices {
		rows = append(rows, []string{service.ServiceId, service.Name, service.OwnerName, count(service.Trips), count(service.Completed), count(service.Passengers)})
	}

	return rows
}

////////////////////////////// AGENTS //////////////////////////////

// agentColumns is an agent as the console lists them, the sums read by the row so a
// page of agents costs one query
const agentColumns = `users.id AS id,
	agent_profiles.code AS code,
	users.name AS name,
	COALESCE(users.mobile, '') AS mobile,
	agent_profiles.address AS address,
	user_roles.status AS status,
	users.created_at AS created_at,
	(SELECT COUNT(*) FROM agent_referrals WHERE agent_referrals.agent_id = users.id) AS referred,
	(SELECT COUNT(*) FROM agent_referrals WHERE agent_referrals.agent_id = users.id AND agent_referrals.status = 'registered') AS registered,
	COALESCE((SELECT SUM(amount) FROM agent_earnings WHERE agent_earnings.agent_id = users.id), 0) AS earned,
	COALESCE((SELECT SUM(amount) FROM agent_payments WHERE agent_payments.agent_id = users.id AND agent_payments.status = 'paid'), 0) AS paid,
	(SELECT COUNT(*) FROM agent_support_messages WHERE agent_support_messages.agent_id = users.id
		AND agent_support_messages.sender = 'agent' AND agent_support_messages.admin_read_at IS NULL) AS unread_support`

func agentsQuery(db *gorm.DB) *gorm.DB {
	return db.Table("users").
		Joins("JOIN user_roles ON user_roles.user_id = users.id AND user_roles.role = ?", constants.Role_Agent).
		Joins("JOIN agent_profiles ON agent_profiles.user_id = users.id")
}

func agentItemOf(item AgentItem) AgentItem {
	item.Due = item.Earned - item.Paid
	item.ReferralLink = constants.APP_BASE_URL + "a/" + item.Code

	return item
}

func getAgents(orgCtx *gin.Context, search, status string, page int) (agents []AgentItem, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := pageSizeOf(orgCtx)

	query := agentsQuery(database.DatabaseConn.Postgres.WithContext(ctx))

	if !utils.IsStringEmpty(status) {
		query = query.Where("user_roles.status = ?", status)
	}

	if !utils.IsStringEmpty(search) {
		term := utils.LikeTerm(search)
		query = query.Where("users.name ILIKE ? OR COALESCE(users.mobile, '') ILIKE ? OR agent_profiles.code ILIKE ?", term, term, term)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	var rows []AgentItem
	if err = query.Select(agentColumns).
		Order("users.created_at DESC, users.id").
		Limit(pageSize).Offset((page - 1) * pageSize).
		Scan(&rows).Error; err != nil {
		return
	}

	agents = make([]AgentItem, 0, len(rows))
	for _, row := range rows {
		agents = append(agents, agentItemOf(row))
	}

	return
}

func getAgent(orgCtx *gin.Context, agentId string) (detail AgentDetailResponse, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var row AgentItem
	if err = agentsQuery(db).Select(agentColumns).Where("users.id = ?", agentId).Take(&row).Error; err != nil {
		return
	}

	detail.AgentItem = agentItemOf(row)

	var profile postgress.AgentProfile
	if err = db.Where("user_id = ?", agentId).Take(&profile).Error; err != nil {
		return
	}
	detail.CreatedBy = profile.CreatedBy

	var byRole []struct {
		Role  string
		Total int64
	}
	if err = db.Table("agent_referrals").Select("role, COUNT(*) AS total").
		Where("agent_id = ? AND status = ?", agentId, constants.Agent_Referral_Registered).
		Group("role").Scan(&byRole).Error; err != nil {
		return
	}

	for _, entry := range byRole {
		switch entry.Role {
		case constants.Role_Driver:
			detail.Drivers = entry.Total
		case constants.Role_Passenger:
			detail.Passengers = entry.Total
		}
	}

	var cards int64
	db.Model(&postgress.UserIDCard{}).Where("user_id = ?", agentId).Count(&cards)
	detail.HasIDCard = cards > 0

	detail.Rates, err = getAgentRates(db, agentId)

	return
}

func ratesOf(rate postgress.AgentBonusRate) AgentRateValues {
	return AgentRateValues{
		RegistrationBonus: rate.RegistrationBonus, ActivityBonus: rate.ActivityBonus,
		PeriodDays: rate.PeriodDays, ActivityCap: rate.ActivityCap,
	}
}

// getAgentRates reads the rates for both roles: what everybody gets, what this agent
// was given in its place if anything, and what applies. agentId is empty for the
// rates everybody gets.
func getAgentRates(db *gorm.DB, agentId string) (items []AgentRateItem, err error) {
	var rows []postgress.AgentBonusRate
	if err = db.Where("agent_id IN (?, '')", agentId).Find(&rows).Error; err != nil {
		return
	}

	defaults := map[string]postgress.AgentBonusRate{}
	custom := map[string]postgress.AgentBonusRate{}
	for _, row := range rows {
		if row.AgentID == "" {
			defaults[row.Role] = row
		} else {
			custom[row.Role] = row
		}
	}

	items = []AgentRateItem{}
	for _, role := range constants.Agent_Bonus_Roles {
		item := AgentRateItem{Role: role, Default: ratesOf(defaults[role])}
		item.Effective = item.Default

		if own, ok := custom[role]; ok && agentId != "" {
			values := ratesOf(own)
			item.Custom = &values
			item.Effective = values
		}

		items = append(items, item)
	}

	return
}

func agentExists(db *gorm.DB, agentId string) bool {
	var found int64
	db.Model(&postgress.AgentProfile{}).Where("user_id = ?", agentId).Count(&found)

	return found > 0
}

// saveAgentRate writes the rate in one statement, so two consoles saving together
// leave one of them standing rather than a mixture
func saveAgentRate(orgCtx *gin.Context, adminId string, request SetAgentRateRequest) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if request.AgentId != "" && !agentExists(db, request.AgentId) {
		return notFoundError("Agent")
	}

	return db.Exec(`
		INSERT INTO agent_bonus_rates (agent_id, role, registration_bonus, activity_bonus, period_days, activity_cap, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (agent_id, role) DO UPDATE SET
			registration_bonus = EXCLUDED.registration_bonus, activity_bonus = EXCLUDED.activity_bonus,
			period_days = EXCLUDED.period_days, activity_cap = EXCLUDED.activity_cap,
			updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
		request.AgentId, request.Role, request.RegistrationBonus, request.ActivityBonus, request.PeriodDays, request.ActivityCap,
		adminId, time.Now()).Error
}

func removeAgentRate(orgCtx *gin.Context, agentId, role string) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	result := database.DatabaseConn.Postgres.WithContext(ctx).
		Where("agent_id = ? AND role = ?", agentId, role).Delete(&postgress.AgentBonusRate{})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return notFoundError("Custom rate")
	}

	return nil
}

// createAgentAccount makes the account, its agent role and profile and the ID card in
// one transaction. A number that already has an account gets the role added to it and
// keeps its own password.
func createAgentAccount(orgCtx *gin.Context, sessionId string, request CreateAgentRequest, front, back *multipart.FileHeader) (agentId, code string, existing bool, err error) {
	files := []string{}
	for _, header := range []*multipart.FileHeader{front, back} {
		path, saveErr := utils.SavePrivateImage(constants.Media_IDCard, header)
		if saveErr != nil {
			for _, file := range files {
				utils.DeletePrivateImage(file)
			}
			return "", "", false, saveErr
		}

		files = append(files, path)
	}

	defer func() {
		if err != nil {
			for _, file := range files {
				utils.DeletePrivateImage(file)
			}
		}
	}()

	hashed := ""
	if hashed, err = utils.HashPassword(sessionId, request.Password); err != nil {
		return
	}

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	adminId := orgCtx.GetString(constants.User_KEY)

	var replaced []string

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user postgress.User
		lookup := tx.Where("mobile = ?", request.Mobile).Take(&user).Error

		switch {
		case lookup == nil:
			existing = true
			agentId = user.ID

			if user.Status != constants.Status_Active || user.ParentID != nil {
				return conflictError("The account with this number is not in use, so it cannot be made an agent")
			}

			var held int64
			if err := tx.Model(&postgress.UserRole{}).Where("user_id = ? AND role = ?", user.ID, constants.Role_Agent).Count(&held).Error; err != nil {
				return err
			}
			if held > 0 {
				return conflictError(constants.Agent_Already_Exists)
			}
		case errors.Is(lookup, gorm.ErrRecordNotFound):
			mobile := request.Mobile
			agentId = database.GenerateUUID()

			if err := tx.Create(&postgress.User{
				ID: agentId, Name: request.Name, Mobile: &mobile, Gender: request.Gender, Password: hashed,
				Status: constants.Status_Active, AccountType: constants.AccountType_Standard, UpdateBy: adminId,
			}).Error; err != nil {
				return err
			}
		default:
			return lookup
		}

		if err := tx.Create(&postgress.UserRole{
			ID: database.GenerateUUID(), UserID: agentId, Role: constants.Role_Agent, Status: constants.Status_Active, UpdateBy: adminId,
		}).Error; err != nil {
			return err
		}

		var err error
		if code, err = database.CreateAgentProfile(tx, agentId, request.Address, adminId); err != nil {
			return err
		}

		replaced, err = database.SaveUserIDCard(tx, agentId, files[0], files[1])

		return err
	})

	// what the new card replaced goes only once the account is committed
	if err == nil {
		for _, file := range replaced {
			utils.DeletePrivateImage(file)
		}
	}

	return
}

func updateAgentProfile(orgCtx *gin.Context, agentId string, request UpdateAgentRequest) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if !agentExists(tx, agentId) {
			return notFoundError("Agent")
		}

		if request.Name != nil {
			if err := tx.Model(&postgress.User{}).Where("id = ?", agentId).
				Updates(map[string]interface{}{"name": *request.Name, "update_by": orgCtx.GetString(constants.User_KEY), "updated_at": time.Now()}).Error; err != nil {
				return err
			}
		}

		if request.Address != nil {
			return tx.Model(&postgress.AgentProfile{}).Where("user_id = ?", agentId).
				Updates(map[string]interface{}{"address": *request.Address, "updated_at": time.Now()}).Error
		}

		return nil
	})
}

// replaceAgentIDCard swaps the sides that were sent, the card is kept in the private
// folder and only ever opened through a signed link
func replaceAgentIDCard(orgCtx *gin.Context, sessionId, agentId string, front, back *multipart.FileHeader) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	if !agentExists(db, agentId) {
		return notFoundError("Agent")
	}

	saved := []string{}
	paths := [2]string{}
	for index, header := range []*multipart.FileHeader{front, back} {
		if header == nil {
			continue
		}

		path, saveErr := utils.SavePrivateImage(constants.Media_IDCard, header)
		if saveErr != nil {
			for _, file := range saved {
				utils.DeletePrivateImage(file)
			}
			return saveErr
		}

		paths[index] = path
		saved = append(saved, path)
	}

	var replaced []string
	err = db.Transaction(func(tx *gorm.DB) (e error) {
		replaced, e = database.SaveUserIDCard(tx, agentId, paths[0], paths[1])
		return
	})
	if err != nil {
		for _, file := range saved {
			utils.DeletePrivateImage(file)
		}
		return
	}

	for _, file := range replaced {
		utils.DeletePrivateImage(file)
	}

	return nil
}

func getAgentReferrals(orgCtx *gin.Context, agentId, role, status, search string, page int) (items []AgentReferralItem, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := pageSizeOf(orgCtx)

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("agent_referrals").
		Joins("JOIN agent_profiles ON agent_profiles.user_id = agent_referrals.agent_id").
		Joins("JOIN users AS agents ON agents.id = agent_referrals.agent_id").
		Joins("LEFT JOIN users AS people ON people.id = agent_referrals.user_id")

	if agentId != "" {
		query = query.Where("agent_referrals.agent_id = ?", agentId)
	}
	if role != "" {
		query = query.Where("agent_referrals.role = ?", role)
	}
	if status != "" {
		query = query.Where("agent_referrals.status = ?", status)
	}
	if !utils.IsStringEmpty(search) {
		term := utils.LikeTerm(search)
		query = query.Where("COALESCE(people.name, '') ILIKE ? OR COALESCE(people.mobile, '') ILIKE ? OR agents.name ILIKE ? OR agent_profiles.code ILIKE ?", term, term, term, term)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.
		Select(`agent_referrals.id AS id,
			agent_referrals.user_id AS user_id,
			COALESCE(people.name, 'Deleted account') AS name,
			COALESCE(people.mobile, '') AS mobile,
			agent_referrals.role AS role,
			agent_referrals.status AS status,
			agent_referrals.agent_id AS agent_id,
			agent_profiles.code AS agent_code,
			agents.name AS agent_name,
			COALESCE((SELECT SUM(amount) FROM agent_earnings WHERE agent_earnings.referral_id = agent_referrals.id), 0) AS earned,
			agent_referrals.created_at AS referred_at,
			agent_referrals.registered_at AS registered_at`).
		Order("agent_referrals.created_at DESC, agent_referrals.id").
		Limit(pageSize).Offset((page - 1) * pageSize).
		Scan(&items).Error

	return
}

func getAgentEarnings(orgCtx *gin.Context, agentId, kind string, page int) (items []AgentEarningItem, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := pageSizeOf(orgCtx)

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("agent_earnings").Where("agent_earnings.agent_id = ?", agentId)
	if kind != "" {
		query = query.Where("agent_earnings.kind = ?", kind)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.
		Select(`agent_earnings.id AS id, agent_earnings.kind AS kind, COALESCE(agent_earnings.role, '') AS role,
			agent_earnings.amount AS amount, agent_earnings.note AS note, agent_earnings.referral_id AS referral_id,
			COALESCE(people.name, '') AS referred_name, agent_earnings.created_by AS created_by,
			agent_earnings.created_at AS created_at`).
		Joins("LEFT JOIN agent_referrals ON agent_referrals.id = agent_earnings.referral_id").
		Joins("LEFT JOIN users AS people ON people.id = agent_referrals.user_id").
		Order("agent_earnings.created_at DESC, agent_earnings.id").
		Limit(pageSize).Offset((page - 1) * pageSize).
		Scan(&items).Error

	return
}

func getAgentPayments(orgCtx *gin.Context, agentId string, page int) (items []AgentPaymentItem, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := pageSizeOf(orgCtx)

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("agent_payments").Where("agent_id = ?", agentId)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.
		Select("id, amount, note, paid_on, status, recorded_by, voided_at, created_at").
		Order("paid_on DESC, created_at DESC, id").
		Limit(pageSize).Offset((page - 1) * pageSize).
		Scan(&items).Error

	return
}

// recordAgentPayment writes a payment unless it is more than the agent is owed. The
// agent's row is locked while the sum is read, so two payments made together cannot
// both fit inside what is due and leave it overpaid.
func recordAgentPayment(orgCtx *gin.Context, adminId string, request AgentPaymentRequest, paidOn time.Time) (paymentId string, due int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var profile postgress.AgentProfile
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", request.AgentId).Take(&profile).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return notFoundError("Agent")
			}
			return err
		}

		var owed struct{ Earned, Paid int64 }
		if err := tx.Raw(`SELECT
			COALESCE((SELECT SUM(amount) FROM agent_earnings WHERE agent_id = @agent), 0) AS earned,
			COALESCE((SELECT SUM(amount) FROM agent_payments WHERE agent_id = @agent AND status = @paid), 0) AS paid`,
			map[string]interface{}{"agent": request.AgentId, "paid": constants.Agent_Payment_Paid}).Scan(&owed).Error; err != nil {
			return err
		}

		due = owed.Earned - owed.Paid
		if request.Amount > due {
			return conflictError(fmt.Sprintf(constants.Agent_Overpayment, due))
		}

		paymentId = database.GenerateUUID()
		if err := tx.Create(&postgress.AgentPayment{
			ID: paymentId, AgentID: request.AgentId, Amount: request.Amount, Note: request.Note,
			PaidOn: paidOn, Status: constants.Agent_Payment_Paid, RecordedBy: adminId,
		}).Error; err != nil {
			return err
		}

		due -= request.Amount

		return nil
	})

	return
}

// voidAgentPayment takes back a payment recorded by mistake and says whose it was
func voidAgentPayment(orgCtx *gin.Context, adminId, paymentId string) (agentId string, amount int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var payment postgress.AgentPayment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", paymentId).Take(&payment).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return notFoundError("Payment")
			}
			return err
		}

		if payment.Status != constants.Agent_Payment_Paid {
			return conflictError(constants.Agent_Payment_Already_Voided)
		}

		agentId, amount = payment.AgentID, payment.Amount

		return tx.Model(&postgress.AgentPayment{}).Where("id = ?", paymentId).
			Updates(map[string]interface{}{"status": constants.Agent_Payment_Voided, "voided_by": adminId, "voided_at": time.Now()}).Error
	})

	return
}

func addAgentBonus(orgCtx *gin.Context, adminId string, request AgentBonusRequest) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	if !agentExists(db, request.AgentId) {
		return notFoundError("Agent")
	}

	return db.Create(&postgress.AgentEarning{
		ID: database.GenerateUUID(), AgentID: request.AgentId, Kind: constants.Agent_Earning_Manual,
		Amount: request.Amount, Note: request.Note, CreatedBy: adminId,
	}).Error
}

// agentsInbox lists the agents who have written, the ones with something unread
// first and each group by its newest message
func getAgentSupportThreads(orgCtx *gin.Context, search string, unreadOnly bool, page int) (threads []AgentSupportThreadItem, totalRows, unreadTotal int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := pageSizeOf(orgCtx)
	db := database.DatabaseConn.Postgres.WithContext(ctx)

	query := db.Table("agent_profiles").
		Joins("JOIN users ON users.id = agent_profiles.user_id").
		Joins(`JOIN LATERAL (SELECT body, sender, created_at FROM agent_support_messages
			WHERE agent_support_messages.agent_id = agent_profiles.user_id ORDER BY created_at DESC, id DESC LIMIT 1) AS last ON true`)

	if unreadOnly {
		query = query.Where(`EXISTS (SELECT 1 FROM agent_support_messages WHERE agent_id = agent_profiles.user_id AND sender = 'agent' AND admin_read_at IS NULL)`)
	}

	if !utils.IsStringEmpty(search) {
		term := utils.LikeTerm(search)
		query = query.Where("users.name ILIKE ? OR COALESCE(users.mobile, '') ILIKE ? OR agent_profiles.code ILIKE ?", term, term, term)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	if err = db.Model(&postgress.AgentSupportMessage{}).Where("sender = ? AND admin_read_at IS NULL", constants.Agent_Message_From_Agent).
		Count(&unreadTotal).Error; err != nil {
		return
	}

	err = query.
		Select(`agent_profiles.user_id AS agent_id, agent_profiles.code AS code, users.name AS name,
			COALESCE(users.mobile, '') AS mobile, last.body AS last_message, last.sender AS last_from, last.created_at AS last_at,
			(SELECT COUNT(*) FROM agent_support_messages WHERE agent_support_messages.agent_id = agent_profiles.user_id
				AND agent_support_messages.sender = 'agent' AND agent_support_messages.admin_read_at IS NULL) AS unread`).
		Order("unread DESC, last.created_at DESC").
		Limit(pageSize).Offset((page - 1) * pageSize).
		Scan(&threads).Error

	return
}

// getAgentSupportThread reads one page of a conversation, the newest page first and
// each page in the order it was written. Opening it marks what the agent wrote read,
// unless the console only wants to look.
func getAgentSupportThread(orgCtx *gin.Context, agentId string, page int, peek bool) (response AgentSupportThreadResponse, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := pageSizeOf(orgCtx)
	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var agent postgress.User
	if err = db.Where("id = ?", agentId).Take(&agent).Error; err != nil {
		return
	}
	if !agentExists(db, agentId) {
		return response, gorm.ErrRecordNotFound
	}

	response.AgentId, response.Name = agent.ID, agent.Name
	if agent.Mobile != nil {
		response.Mobile = *agent.Mobile
	}

	query := db.Table("agent_support_messages").Where("agent_support_messages.agent_id = ?", agentId)

	var totalRows int64
	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}
	response.PageMeta = PageMeta{TotalCount: totalRows, Page: page, Limit: pageSize}
	response.TotalPages = max(1, int(math.Ceil(float64(totalRows)/float64(pageSize))))

	var rows []struct {
		postgress.AgentSupportMessage
		SenderName string
	}
	if err = query.
		Select("agent_support_messages.*, COALESCE(senders.name, '') AS sender_name").
		Joins("LEFT JOIN users AS senders ON senders.id = agent_support_messages.sender_id").
		Order("agent_support_messages.created_at DESC, agent_support_messages.id DESC").
		Limit(pageSize).Offset((page - 1) * pageSize).
		Scan(&rows).Error; err != nil {
		return
	}

	response.Messages = make([]AgentSupportMessageItem, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		read := row.AdminReadAt != nil
		if row.Sender == constants.Agent_Message_From_Admin {
			read = row.AgentReadAt != nil
		}

		response.Messages = append(response.Messages, AgentSupportMessageItem{
			ID: row.ID, From: row.Sender, SenderName: row.SenderName, Body: row.Body, Read: read, CreatedAt: row.CreatedAt,
		})
	}

	if !peek {
		err = db.Model(&postgress.AgentSupportMessage{}).
			Where("agent_id = ? AND sender = ? AND admin_read_at IS NULL", agentId, constants.Agent_Message_From_Agent).
			Update("admin_read_at", time.Now()).Error
	}

	return
}

func createAgentSupportReply(orgCtx *gin.Context, adminId string, request AgentSupportReplyRequest) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if !agentExists(tx, request.AgentId) {
			return notFoundError("Agent")
		}

		now := time.Now()
		if err := tx.Create(&postgress.AgentSupportMessage{
			ID: database.GenerateUUID(), AgentID: request.AgentId, Sender: constants.Agent_Message_From_Admin,
			SenderID: adminId, Body: request.Message, AdminReadAt: &now,
		}).Error; err != nil {
			return err
		}

		// answering a conversation is reading it
		return tx.Model(&postgress.AgentSupportMessage{}).
			Where("agent_id = ? AND sender = ? AND admin_read_at IS NULL", request.AgentId, constants.Agent_Message_From_Agent).
			Update("admin_read_at", now).Error
	})
}

// markAgentSupport marks a conversation read, or its newest message from the agent
// unread so it is found again in the inbox
func markAgentSupport(orgCtx *gin.Context, agentId string, read bool) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if !agentExists(tx, agentId) {
			return notFoundError("Agent")
		}

		if read {
			return tx.Model(&postgress.AgentSupportMessage{}).
				Where("agent_id = ? AND sender = ? AND admin_read_at IS NULL", agentId, constants.Agent_Message_From_Agent).
				Update("admin_read_at", time.Now()).Error
		}

		result := tx.Exec(`UPDATE agent_support_messages SET admin_read_at = NULL WHERE id = (
			SELECT id FROM agent_support_messages WHERE agent_id = ? AND sender = ? ORDER BY created_at DESC, id DESC LIMIT 1)`,
			agentId, constants.Agent_Message_From_Agent)
		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected == 0 {
			return conflictError("This agent has not written anything")
		}

		return nil
	})
}

// idCardDocumentPrefix marks a signed document link as one side of an ID card, the rest
// being the owner and the side
const idCardDocumentPrefix = "idcard:"
