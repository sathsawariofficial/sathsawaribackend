package pickdrop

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
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// a request still waiting and a membership already granted are both open, a driver,
// a passenger or a vehicle may hold at most one of either at any time
var openStatuses = []string{constants.Membership_Status_Pending, constants.Membership_Status_Approved}

func withTimeout(orgCtx *gin.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
}

func isNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

func pageBounds(page int) (limit, offset int) {
	limit = configuration.ConfigurationData.PageSize
	offset = (page - 1) * limit
	return
}

func forUpdate(tx *gorm.DB) *gorm.DB {
	return tx.Clauses(clause.Locking{Strength: "UPDATE"})
}

func driverNotice(driverId, notificationType, title, message string) notice {
	return notice{UserId: driverId, UserType: constants.Role_Driver, Type: notificationType, Title: title, Message: message}
}

func passengerNotice(passengerId, notificationType, title, message string) notice {
	return notice{UserId: passengerId, UserType: constants.Role_Passenger, Type: notificationType, Title: title, Message: message}
}

func sendNotices(ctx *gin.Context, sessionId, serviceId string, notices []notice) {
	for _, item := range notices {
		data := map[string]string{constants.NOTIFICATION_KEY_SERVICE_ID: serviceId}
		for key, value := range item.Data {
			data[key] = value
		}

		utils.SendUserNotification(ctx, sessionId, item.Type, item.UserId, item.UserType, item.Title, item.Message, data)
	}
}

// requireOwnedService is the gate of every owner api: the caller has to run an active
// service, and only the one they run is ever touched.
func requireOwnedService(ctx *gin.Context, sessionId, driverId string) (service postgress.PickDropService, err error) {
	service, err = database.GetActiveServiceByOwner(ctx, driverId)
	if err == nil {
		return
	}

	if isNotFound(err) {
		err = errors.New(constants.Not_Service_Owner)
	} else {
		logger.LogError(sessionId, "failed to read the service error: "+err.Error())
		err = errors.New(constants.Unknown_Error)
	}
	logger.LogError(sessionId, err)

	return
}

// requireHistoryService is the gate of the owner apis that read what already happened:
// a service id names one they own or owned, in any state, and without one it is their
// active service or the last one they ran.
func requireHistoryService(ctx *gin.Context, sessionId, driverId, serviceId string) (service postgress.PickDropService, err error) {
	service, err = database.GetHistoryServiceByOwner(ctx, driverId, serviceId)
	if err == nil {
		return
	}

	if isNotFound(err) {
		err = errors.New(constants.Not_Service_Owner)
	} else {
		logger.LogError(sessionId, "failed to read the service error: "+err.Error())
		err = errors.New(constants.Unknown_Error)
	}
	logger.LogError(sessionId, err)

	return
}

// lockActiveDriver takes the account's row for the rest of the transaction. Every
// change to who a driver belongs to goes through this, so two of them for the same
// driver run one after the other and the one membership rule cannot be raced.
//
// The lock is on the account, because that is the row two requests would race over,
// and the driver role is then checked separately: somebody who only rides must not
// get through here just because their account is fine.
func lockActiveDriver(tx *gorm.DB, driverId string) (postgress.UserAccount, error) {
	return lockActiveAccount(tx, driverId, constants.Role_Driver, constants.Driver_Not_Found)
}

func lockActivePassenger(tx *gorm.DB, passengerId string) (postgress.UserAccount, error) {
	return lockActiveAccount(tx, passengerId, constants.Role_Passenger, constants.Passenger_Not_Found)
}

func lockActiveAccount(tx *gorm.DB, userId, role, refusal string) (account postgress.UserAccount, err error) {
	var user postgress.User
	if err = forUpdate(tx).
		Where("id = ?", userId).
		Where("status = ?", constants.Status_Active).
		First(&user).Error; err != nil {
		if isNotFound(err) {
			err = utils.Refuse(refusal)
		}

		return
	}

	if account, err = database.GetActiveUserAccount(tx.Statement.Context, userId, role); err != nil {
		if isNotFound(err) {
			err = utils.Refuse(refusal)
		}
	}

	return
}

func lockOwnedService(tx *gorm.DB, ownerId string) (service postgress.PickDropService, err error) {
	err = forUpdate(tx).
		Where("owner_driver_id = ?", ownerId).
		Where("status = ?", constants.Status_Active).
		First(&service).Error
	if isNotFound(err) {
		err = utils.Refuse(constants.Not_Service_Owner)
	}

	return
}

func getActiveService(tx *gorm.DB, serviceId string) (service postgress.PickDropService, err error) {
	err = tx.Where("id = ?", serviceId).
		Where("status = ?", constants.Status_Active).
		First(&service).Error
	if isNotFound(err) {
		err = utils.Refuse(constants.Service_Not_Found)
	}

	return
}

// checkDriverIsFree enforces that a driver belongs to one service at most, as its
// owner or as a member, and that one open request is the most they can hold.
func checkDriverIsFree(tx *gorm.DB, driverId string) error {
	var owned int64
	if err := tx.Model(&postgress.PickDropService{}).
		Where("owner_driver_id = ?", driverId).
		Where("status = ?", constants.Status_Active).
		Count(&owned).Error; err != nil {
		return err
	}

	if owned > 0 {
		return utils.Refuse(constants.Already_Owns_Service)
	}

	var open postgress.PickDropDriver
	err := tx.Where("driver_id = ?", driverId).Where("status IN ?", openStatuses).First(&open).Error
	if isNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if open.Status == constants.Membership_Status_Pending {
		return utils.Refuse(constants.Pending_Service_Request)
	}

	return utils.Refuse(constants.Already_In_Service)
}

// checkPassengerFreeInService enforces one open membership per passenger per
// service: a passenger cannot ask to join, or hold two waiting requests against,
// the same service twice. Unlike a driver, a passenger is free to belong to several
// services at once, the thing that cannot overlap is which shift they are on, and
// that is checked separately when a shift is built, against the passenger's
// schedule everywhere, not against any one service.
func checkPassengerFreeInService(tx *gorm.DB, passengerId, serviceId string) error {
	var open postgress.PickDropPassenger
	err := tx.Where("passenger_id = ?", passengerId).
		Where("service_id = ?", serviceId).
		Where("status IN ?", openStatuses).
		First(&open).Error
	if isNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if open.Status == constants.Membership_Status_Pending {
		return utils.Refuse(constants.Pending_Service_Request)
	}

	return utils.Refuse(constants.Already_In_Service)
}

// loadOfferableVehicles loads, in one query, the vehicles a driver really owns and
// has not already offered to a service. Seats are not required to offer a vehicle,
// only to put it on a shift.
func loadOfferableVehicles(tx *gorm.DB, driverId string, vehicleIds []string) (vehicles []postgress.Vehicle, err error) {
	if len(vehicleIds) == 0 {
		return
	}

	if err = tx.Where("id IN ?", vehicleIds).
		Where("driver_id = ?", driverId).
		Where("status = ?", constants.Status_Active).
		Find(&vehicles).Error; err != nil {
		return
	}

	if len(vehicles) != len(vehicleIds) {
		err = utils.Refuse(constants.Vehicle_Not_Found)
		return
	}

	var offered []postgress.PickDropVehicle
	if err = tx.Where("vehicle_id IN ?", vehicleIds).Where("status IN ?", openStatuses).Find(&offered).Error; err != nil {
		return
	}

	for _, offer := range offered {
		for _, vehicle := range vehicles {
			if vehicle.ID == offer.VehicleID {
				err = utils.Refuse(fmt.Sprintf(constants.Vehicle_Already_In_Service, vehicle.VehicleNumber))
				return
			}
		}
	}

	return
}

func insertVehicleOffers(tx *gorm.DB, serviceId, driverId string, vehicles []postgress.Vehicle, status, decidedBy string) error {
	if len(vehicles) == 0 {
		return nil
	}

	now := time.Now()
	rows := make([]postgress.PickDropVehicle, 0, len(vehicles))

	for _, vehicle := range vehicles {
		row := postgress.PickDropVehicle{
			ID:          database.GenerateUUID(),
			ServiceID:   serviceId,
			VehicleID:   vehicle.ID,
			DriverID:    driverId,
			Status:      status,
			RequestedAt: now,
		}

		if status == constants.Membership_Status_Approved {
			row.DecidedBy = decidedBy
			row.DecidedAt = &now
		}

		rows = append(rows, row)
	}

	return tx.Create(&rows).Error
}

// joinLabel is how a driver's way of joining reads in a notification.
func joinLabel(joinType string) string {
	if joinType == constants.Join_Type_Vehicles {
		return "vehicle provider, with vehicles only"
	}

	return constants.Request_Type_Driver
}

func vehicleNumber(tx *gorm.DB, vehicleId string) string {
	var vehicle postgress.Vehicle
	if err := tx.Select("vehicle_number").Where("id = ?", vehicleId).Take(&vehicle).Error; err != nil {
		return ""
	}

	return vehicle.VehicleNumber
}

// createService enables Pick & Drop for a driver: the service, with the driver as its
// one owner, and the vehicles they chose, already approved since they are the owner's.
func createService(orgCtx *gin.Context, sessionId, driverId string, request EnableServiceRequest) (serviceId string, err error) {
	logger.LogInfo("Request received in createService", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, e := lockActiveDriver(tx, driverId); e != nil {
			return e
		}

		if e := checkDriverIsFree(tx, driverId); e != nil {
			return e
		}

		if e := refuseTakenServiceName(tx, request.Name, ""); e != nil {
			return e
		}

		vehicles, e := loadOfferableVehicles(tx, driverId, request.VehicleIds)
		if e != nil {
			return e
		}

		service := postgress.PickDropService{
			ID:            database.GenerateUUID(),
			Name:          request.Name,
			Description:   request.Description,
			OwnerDriverID: driverId,
			Status:        constants.Status_Active,
		}
		service.ShareCode = utils.GenerateShortCode(service.ID)

		if e = tx.Create(&service).Error; e != nil {
			return e
		}
		serviceId = service.ID

		// every service starts with one advertisement
		if _, e = insertAdvertisement(tx, service.ID, driverId, request.Advertisement); e != nil {
			return e
		}

		return insertVehicleOffers(tx, service.ID, driverId, vehicles, constants.Membership_Status_Approved, driverId)
	})

	logger.LogInfo("Response returned from createService", sessionId)

	return
}

func getServiceDetails(db *gorm.DB, serviceId string) (details postgress.PickDropServiceDetails, err error) {
	err = db.Table("pick_drop_services").
		Select(`
			pick_drop_services.id,
			pick_drop_services.name,
			pick_drop_services.description,
			pick_drop_services.owner_driver_id,
			COALESCE(drivers.name, '') AS owner_name,
			COALESCE(drivers.mobile, '') AS owner_mobile,
			pick_drop_services.status,
			pick_drop_services.share_code,
			pick_drop_services.created_at
		`).
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_services.owner_driver_id").
		Where("pick_drop_services.id = ?", serviceId).
		Take(&details).Error

	return
}

// getServiceCounts counts everything an owner's dashboard shows in one round trip.
func getServiceCounts(db *gorm.DB, serviceId string) (counts serviceCountsRow, err error) {
	err = db.Raw(`
		SELECT
			(SELECT COUNT(*) FROM pick_drop_drivers
				WHERE service_id = @service AND status = @approved AND join_type = @driverJoin) AS approved_drivers,
			(SELECT COUNT(*) FROM pick_drop_drivers
				WHERE service_id = @service AND status = @approved AND join_type = @vehiclesJoin) AS approved_vehicle_owners,
			(SELECT COUNT(*) FROM pick_drop_vehicles
				JOIN vehicles ON vehicles.id = pick_drop_vehicles.vehicle_id AND vehicles.status = @active
				WHERE pick_drop_vehicles.service_id = @service AND pick_drop_vehicles.status = @approved) AS approved_vehicles,
			(SELECT COUNT(*) FROM pick_drop_vehicles
				JOIN vehicles ON vehicles.id = pick_drop_vehicles.vehicle_id AND vehicles.status = @active
					AND vehicles.number_of_seats > 0
				WHERE pick_drop_vehicles.service_id = @service AND pick_drop_vehicles.status = @approved) AS seated_vehicles,
			(SELECT COUNT(*) FROM pick_drop_passengers
				WHERE service_id = @service AND status = @approved) AS approved_passengers,
			(SELECT COUNT(*) FROM pick_drop_drivers WHERE service_id = @service AND status = @pending)
				+ (SELECT COUNT(*) FROM pick_drop_vehicles WHERE service_id = @service AND status = @pending)
				+ (SELECT COUNT(*) FROM pick_drop_passengers WHERE service_id = @service AND status = @pending) AS pending_requests,
			(SELECT COUNT(*) FROM shifts
				WHERE service_id = @service AND status = @active) AS active_shifts,
			(SELECT COUNT(*) FROM pick_drop_advertisements
				WHERE service_id = @service) AS advertisements
	`, map[string]interface{}{
		"service":      serviceId,
		"approved":     constants.Membership_Status_Approved,
		"pending":      constants.Membership_Status_Pending,
		"active":       constants.Status_Active,
		"driverJoin":   constants.Join_Type_Driver,
		"vehiclesJoin": constants.Join_Type_Vehicles,
	}).Scan(&counts).Error

	return
}

// countApprovedVehicles is the number the advertisement limit is worked out from:
// vehicles approved for the service that still exist and have their seats set. A
// vehicle with no seat count cannot carry a shift, so it earns no advertisements.
func countApprovedVehicles(tx *gorm.DB, serviceId string) (count int64, err error) {
	err = tx.Table("pick_drop_vehicles").
		Joins("JOIN vehicles ON vehicles.id = pick_drop_vehicles.vehicle_id AND vehicles.status = ? AND vehicles.number_of_seats > 0", constants.Status_Active).
		Where("pick_drop_vehicles.service_id = ?", serviceId).
		Where("pick_drop_vehicles.status = ?", constants.Membership_Status_Approved).
		Count(&count).Error

	return
}

func vehicleJoins(db *gorm.DB) *gorm.DB {
	return db.Table("pick_drop_vehicles").
		Joins("LEFT JOIN vehicles ON vehicles.id = pick_drop_vehicles.vehicle_id").
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_vehicles.driver_id")
}

const vehicleColumns = `
	pick_drop_vehicles.id,
	pick_drop_vehicles.service_id,
	pick_drop_vehicles.vehicle_id,
	COALESCE(vehicles.vehicle_number, '') AS vehicle_number,
	COALESCE(vehicles.vehicle_info, '') AS vehicle_info,
	COALESCE(vehicles.number_of_seats, 0) AS number_of_seats,
	COALESCE(vehicles.has_ac, false) AS has_ac,
	COALESCE(vehicles.has_heating, false) AS has_heating,
	pick_drop_vehicles.driver_id,
	COALESCE(drivers.name, '') AS driver_name,
	COALESCE(drivers.mobile, '') AS driver_mobile,
	CASE
		WHEN pick_drop_vehicles.driver_id = (
			SELECT pick_drop_services.owner_driver_id FROM pick_drop_services
			WHERE pick_drop_services.id = pick_drop_vehicles.service_id
		) THEN '` + constants.Service_Role_Owner + `'
		ELSE COALESCE((
			SELECT pick_drop_drivers.join_type FROM pick_drop_drivers
			WHERE pick_drop_drivers.service_id = pick_drop_vehicles.service_id
			  AND pick_drop_drivers.driver_id = pick_drop_vehicles.driver_id
			ORDER BY pick_drop_drivers.requested_at DESC
			LIMIT 1
		), '` + constants.Join_Type_Driver + `')
	END AS owner_join_type,
	pick_drop_vehicles.status,
	pick_drop_vehicles.requested_at,
	pick_drop_vehicles.decided_at,
	pick_drop_vehicles.ended_at,
	(SELECT COUNT(*) FROM shifts WHERE shifts.vehicle_id = pick_drop_vehicles.vehicle_id AND shifts.status = ?) AS active_shifts`

func getDriverVehicleOffers(db *gorm.DB, serviceId string, driverIds []string) (vehicles []postgress.PickDropVehicleDetails, err error) {
	if len(driverIds) == 0 {
		return
	}

	err = vehicleJoins(db).
		Select(vehicleColumns, constants.Shift_Status_Active).
		Where("pick_drop_vehicles.service_id = ?", serviceId).
		Where("pick_drop_vehicles.driver_id IN ?", driverIds).
		Order("pick_drop_vehicles.requested_at DESC").
		Find(&vehicles).Error

	return
}

// getMyService works out what Pick & Drop is to a driver: the service they own, the
// one they belong to or are waiting on, or nothing.
func getMyService(orgCtx *gin.Context, driverId string) (data myServiceData, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	data.Role = constants.Service_Role_None

	if err = db.Where("owner_driver_id = ?", driverId).Where("status <> ?", constants.Status_Active).
		Order("created_at DESC").Limit(constants.Past_Services_Listed).Find(&data.PastServices).Error; err != nil {
		return
	}

	var owned postgress.PickDropService
	err = db.Where("owner_driver_id = ?", driverId).Where("status = ?", constants.Status_Active).First(&owned).Error
	if err == nil {
		var details postgress.PickDropServiceDetails
		if details, err = getServiceDetails(db, owned.ID); err != nil {
			return
		}

		var counts serviceCountsRow
		if counts, err = getServiceCounts(db, owned.ID); err != nil {
			return
		}

		data.Role = constants.Service_Role_Owner
		data.Service = &details
		data.Counts = &counts
		return
	}

	if !isNotFound(err) {
		return
	}

	var membership postgress.PickDropDriver
	err = db.Where("driver_id = ?", driverId).Where("status IN ?", openStatuses).First(&membership).Error
	if isNotFound(err) {
		data.Cooldowns, err = getDriverCooldowns(db, driverId)
		return
	}
	if err != nil {
		return
	}

	var details postgress.PickDropServiceDetails
	if details, err = getServiceDetails(db, membership.ServiceID); err != nil {
		return
	}

	data.Role = constants.Service_Role_Driver
	data.Service = &details
	data.Membership = &membership
	data.Vehicles, err = getDriverVehicleOffers(db, membership.ServiceID, []string{driverId})

	return
}

// getDriverCooldowns lists the services that turned this driver down or removed them
// and cannot be asked again yet, latest decision per service, so a driver who belongs
// nowhere can see where they stand and from when.
func getDriverCooldowns(db *gorm.DB, driverId string) (cooldowns []driverCooldown, err error) {
	var rows []struct {
		ServiceID   string
		ServiceName string
		Status      string
		DecidedAt   *time.Time
		EndedAt     *time.Time
	}
	if err = db.Table("pick_drop_drivers").
		Select("pick_drop_drivers.service_id, pick_drop_services.name AS service_name, pick_drop_drivers.status, "+
			"pick_drop_drivers.decided_at, pick_drop_drivers.ended_at").
		Joins("JOIN pick_drop_services ON pick_drop_services.id = pick_drop_drivers.service_id AND pick_drop_services.status = ?", constants.Status_Active).
		Where("pick_drop_drivers.driver_id = ?", driverId).
		Where("pick_drop_drivers.status IN ?", []string{constants.Membership_Status_Rejected, constants.Membership_Status_Removed}).
		Order("COALESCE(pick_drop_drivers.ended_at, pick_drop_drivers.decided_at) DESC").
		Scan(&rows).Error; err != nil {
		return
	}

	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.ServiceID] {
			continue
		}
		seen[row.ServiceID] = true

		if until := rejoinFrom(row.Status, row.DecidedAt, row.EndedAt); until != nil && time.Now().Before(*until) {
			cooldowns = append(cooldowns, driverCooldown{ServiceId: row.ServiceID, ServiceName: row.ServiceName,
				Status: row.Status, Until: *until})
		}
	}

	return
}

// disableService switches a service off. It refuses while shifts are still active,
// people are counting on those. Everybody still in or waiting at the door is let go,
// the advertisements are archived, and nothing else is deleted.
func disableService(orgCtx *gin.Context, sessionId, ownerId string) (service postgress.PickDropService, notices []notice, err error) {
	logger.LogInfo("Request received in disableService", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var e error
		if service, e = lockOwnedService(tx, ownerId); e != nil {
			return e
		}

		var activeShifts int64
		if e = tx.Model(&postgress.Shift{}).
			Where("service_id = ?", service.ID).
			Where("status = ?", constants.Shift_Status_Active).
			Count(&activeShifts).Error; e != nil {
			return e
		}

		if activeShifts > 0 {
			return utils.Refuse(fmt.Sprintf(constants.Service_Has_Active_Shifts, activeShifts))
		}

		var drivers []postgress.PickDropDriver
		if e = tx.Where("service_id = ?", service.ID).Where("status IN ?", openStatuses).Find(&drivers).Error; e != nil {
			return e
		}

		var passengers []postgress.PickDropPassenger
		if e = tx.Where("service_id = ?", service.ID).Where("status IN ?", openStatuses).Find(&passengers).Error; e != nil {
			return e
		}

		now := time.Now()

		for _, model := range []interface{}{&postgress.PickDropDriver{}, &postgress.PickDropVehicle{}, &postgress.PickDropPassenger{}} {
			if e = tx.Model(model).
				Where("service_id = ?", service.ID).
				Where("status IN ?", openStatuses).
				Updates(map[string]interface{}{
					"status":   constants.Membership_Status_Closed,
					"ended_by": ownerId,
					"ended_at": &now,
				}).Error; e != nil {
				return e
			}
		}

		var ads []postgress.PickDropAdvertisement
		if e = tx.Where("service_id = ?", service.ID).Find(&ads).Error; e != nil {
			return e
		}

		if e = archiveAdvertisements(tx, ads, ownerId); e != nil {
			return e
		}

		if e = tx.Model(&postgress.PickDropService{}).
			Where("id = ?", service.ID).
			Updates(map[string]interface{}{
				"status":      constants.Status_InActive,
				"disabled_at": &now,
			}).Error; e != nil {
			return e
		}

		message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_CLOSED, service.Name)
		for _, driver := range drivers {
			notices = append(notices, driverNotice(driver.DriverID, constants.NOTIFICATION_TYPE_PICKDROP_UPDATE, constants.NOTIFICATION_TITLE_PICKDROP_UPDATE, message))
		}
		for _, passenger := range passengers {
			notices = append(notices, passengerNotice(passenger.PassengerID, constants.NOTIFICATION_TYPE_PICKDROP_UPDATE, constants.NOTIFICATION_TITLE_PICKDROP_UPDATE, message))
		}

		return nil
	})

	logger.LogInfo("Response returned from disableService", sessionId)

	return
}

// renameService gives the owner's active service a new name. Nothing else about it
// changes, and members are not notified, a name is not something they are waiting on.
func renameService(orgCtx *gin.Context, sessionId, ownerId, name string) (err error) {
	logger.LogInfo("Request received in renameService", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		service, e := lockOwnedService(tx, ownerId)
		if e != nil {
			return e
		}

		if e = refuseTakenServiceName(tx, name, service.ID); e != nil {
			return e
		}

		return tx.Model(&postgress.PickDropService{}).
			Where("id = ?", service.ID).
			Update("name", name).Error
	})

	logger.LogInfo("Response returned from renameService", sessionId)

	return
}

// archiveAdvertisements copies advertisements and their locations into the archive
// and hard deletes the originals, the pattern rides already follow.
func archiveAdvertisements(tx *gorm.DB, ads []postgress.PickDropAdvertisement, deletedBy string) error {
	if len(ads) == 0 {
		return nil
	}

	adIds := make([]string, 0, len(ads))
	archived := make([]postgress.DELPickDropAdvertisement, 0, len(ads))

	for _, ad := range ads {
		adIds = append(adIds, ad.ID)
		archived = append(archived, postgress.DELPickDropAdvertisement{
			ID:            ad.ID,
			ServiceID:     ad.ServiceID,
			Title:         ad.Title,
			Description:   ad.Description,
			Fare:          ad.Fare,
			DaysOfWeek:    ad.DaysOfWeek,
			StartTime:     ad.StartTime,
			EndTime:       ad.EndTime,
			StartLocation: ad.StartLocation,
			EndLocation:   ad.EndLocation,
			RoutePoints:   ad.RoutePoints,
			CreatedBy:     ad.CreatedBy,
			DeletedBy:     deletedBy,
			CreatedAt:     ad.CreatedAt,
			UpdatedAt:     time.Now(),
		})
	}

	var locations []postgress.PickDropAdvertisementLocation
	if err := tx.Where("advertisement_id IN ?", adIds).Find(&locations).Error; err != nil {
		return err
	}

	if err := tx.Create(&archived).Error; err != nil {
		return err
	}

	if len(locations) > 0 {
		archivedLocations := make([]postgress.DELPickDropAdvertisementLocation, 0, len(locations))
		for _, location := range locations {
			archivedLocations = append(archivedLocations, postgress.DELPickDropAdvertisementLocation{
				ID:              location.ID,
				AdvertisementID: location.AdvertisementID,
				Sequence:        location.Sequence,
				Location:        location.Location,
				Lat:             location.Lat,
				Lng:             location.Lng,
				Time:            location.Time,
				CreatedAt:       location.CreatedAt,
			})
		}

		if err := tx.Create(&archivedLocations).Error; err != nil {
			return err
		}
	}

	if err := tx.Where("advertisement_id IN ?", adIds).Delete(&postgress.PickDropAdvertisementLocation{}).Error; err != nil {
		return err
	}

	return tx.Where("id IN ?", adIds).Delete(&postgress.PickDropAdvertisement{}).Error
}

// searchServices shows the services somebody could ask to join, with their size and
// the caller's own standing in each, counted as subselects rather than a query per row.
func searchServices(orgCtx *gin.Context, userId, search string, page int) (services []postgress.PickDropServiceDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	base := database.DatabaseConn.Postgres.WithContext(ctx).
		Table("pick_drop_services").
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_services.owner_driver_id").
		Where("pick_drop_services.status = ?", constants.Status_Active)

	if !utils.IsStringEmpty(search) {
		base = base.Where("pick_drop_services.name ILIKE ?", utils.LikeTerm(search))
	}

	if err = base.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	// one endpoint serves both kinds of token, so the caller's id is looked for as the
	// owner, as a driver member and as a passenger member
	err = base.
		Select(`
			pick_drop_services.id,
			pick_drop_services.name,
			pick_drop_services.description,
			pick_drop_services.owner_driver_id,
			COALESCE(drivers.name, '') AS owner_name,
			pick_drop_services.status,
			(SELECT COUNT(*) FROM pick_drop_drivers d WHERE d.service_id = pick_drop_services.id AND d.status = ?) AS driver_count,
			(SELECT COUNT(*) FROM pick_drop_vehicles v WHERE v.service_id = pick_drop_services.id AND v.status = ?) AS vehicle_count,
			(SELECT COUNT(*) FROM pick_drop_passengers p WHERE p.service_id = pick_drop_services.id AND p.status = ?) AS passenger_count,
			COALESCE(
				CASE WHEN pick_drop_services.owner_driver_id = ? THEN 'owner' END,
				(SELECT d.status FROM pick_drop_drivers d WHERE d.service_id = pick_drop_services.id AND d.driver_id = ? AND d.status IN ? LIMIT 1),
				(SELECT p.status FROM pick_drop_passengers p WHERE p.service_id = pick_drop_services.id AND p.passenger_id = ? AND p.status IN ? LIMIT 1),
				''
			) AS my_status,
			pick_drop_services.share_code,
			pick_drop_services.created_at
		`,
			constants.Membership_Status_Approved,
			constants.Membership_Status_Approved,
			constants.Membership_Status_Approved,
			userId,
			userId, openStatuses,
			userId, openStatuses,
		).
		Order("pick_drop_services.created_at DESC, pick_drop_services.id").
		Limit(limit).
		Offset(offset).
		Find(&services).Error

	return
}

func addOwnerVehicles(orgCtx *gin.Context, sessionId, ownerId string, vehicleIds []string) (err error) {
	logger.LogInfo("Request received in addOwnerVehicles", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		service, e := lockOwnedService(tx, ownerId)
		if e != nil {
			return e
		}

		vehicles, e := loadOfferableVehicles(tx, ownerId, vehicleIds)
		if e != nil {
			return e
		}

		return insertVehicleOffers(tx, service.ID, ownerId, vehicles, constants.Membership_Status_Approved, ownerId)
	})

	logger.LogInfo("Response returned from addOwnerVehicles", sessionId)

	return
}

// removeServiceVehicle takes a vehicle out of the service. It is refused while the
// vehicle is still on an active shift, a shift without its vehicle strands people.
func removeServiceVehicle(orgCtx *gin.Context, sessionId, ownerId, vehicleId string) (service postgress.PickDropService, notices []notice, err error) {
	logger.LogInfo("Request received in removeServiceVehicle", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var e error
		if service, e = lockOwnedService(tx, ownerId); e != nil {
			return e
		}

		var row postgress.PickDropVehicle
		if e = forUpdate(tx).
			Where("service_id = ?", service.ID).
			Where("vehicle_id = ?", vehicleId).
			Where("status = ?", constants.Membership_Status_Approved).
			First(&row).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Vehicle_Not_In_Service)
			}
			return e
		}

		_, vehicleShifts, e := database.CountActiveShiftAssignments(tx, "", []string{vehicleId})
		if e != nil {
			return e
		}

		if vehicleShifts > 0 {
			return utils.Refuse(fmt.Sprintf(constants.On_Active_Shifts, "This vehicle is", vehicleShifts))
		}

		now := time.Now()
		if e = tx.Model(&postgress.PickDropVehicle{}).
			Where("id = ?", row.ID).
			Updates(map[string]interface{}{
				"status":   constants.Membership_Status_Removed,
				"ended_by": ownerId,
				"ended_at": &now,
			}).Error; e != nil {
			return e
		}

		if row.DriverID != ownerId {
			notices = append(notices, driverNotice(row.DriverID, constants.NOTIFICATION_TYPE_PICKDROP_DECISION, constants.NOTIFICATION_TITLE_PICKDROP_DECISION,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_REMOVED, vehicleNumber(tx, vehicleId), service.Name)))
		}

		return nil
	})

	logger.LogInfo("Response returned from removeServiceVehicle", sessionId)

	return
}

func requestJoinAsDriver(orgCtx *gin.Context, sessionId, driverId string, request DriverJoinRequest) (service postgress.PickDropService, requestId string, notices []notice, err error) {
	logger.LogInfo("Request received in requestJoinAsDriver", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		driver, e := lockActiveDriver(tx, driverId)
		if e != nil {
			return e
		}

		if service, e = getActiveService(tx, request.ServiceId); e != nil {
			return e
		}

		if e = checkDriverIsFree(tx, driverId); e != nil {
			return e
		}

		if e = checkRejoinCooldown(tx, &postgress.PickDropDriver{}, "driver_id", driverId, request.ServiceId); e != nil {
			return e
		}

		vehicles, e := loadOfferableVehicles(tx, driverId, request.VehicleIds)
		if e != nil {
			return e
		}

		membership := postgress.PickDropDriver{
			ID:          database.GenerateUUID(),
			ServiceID:   service.ID,
			DriverID:    driverId,
			JoinType:    request.JoinType,
			Status:      constants.Membership_Status_Pending,
			RequestedAt: time.Now(),
		}

		if e = tx.Create(&membership).Error; e != nil {
			return e
		}
		requestId = membership.ID

		if e = insertVehicleOffers(tx, service.ID, driverId, vehicles, constants.Membership_Status_Pending, ""); e != nil {
			return e
		}

		notices = append(notices, driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_REQUEST, constants.NOTIFICATION_TITLE_PICKDROP_REQUEST,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_JOIN_REQUEST, driver.Name, service.Name, joinLabel(request.JoinType))))

		return nil
	})

	logger.LogInfo("Response returned from requestJoinAsDriver", sessionId)

	return
}

// offerVehicles lets a driver who belongs to a service, or is waiting to, offer more
// vehicles later. Each still needs the owner's approval.
func offerVehicles(orgCtx *gin.Context, sessionId, driverId string, vehicleIds []string) (service postgress.PickDropService, notices []notice, err error) {
	logger.LogInfo("Request received in offerVehicles", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		driver, e := lockActiveDriver(tx, driverId)
		if e != nil {
			return e
		}

		var membership postgress.PickDropDriver
		if e = tx.Where("driver_id = ?", driverId).Where("status IN ?", openStatuses).First(&membership).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Not_Service_Member)
			}
			return e
		}

		if service, e = getActiveService(tx, membership.ServiceID); e != nil {
			return e
		}

		vehicles, e := loadOfferableVehicles(tx, driverId, vehicleIds)
		if e != nil {
			return e
		}

		if e = insertVehicleOffers(tx, service.ID, driverId, vehicles, constants.Membership_Status_Pending, ""); e != nil {
			return e
		}

		notices = append(notices, driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_REQUEST, constants.NOTIFICATION_TITLE_PICKDROP_REQUEST,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_OFFER, driver.Name, len(vehicles), service.Name)))

		return nil
	})

	logger.LogInfo("Response returned from offerVehicles", sessionId)

	return
}

// withdrawVehicle takes back a vehicle offer, or an approved vehicle that no active
// shift depends on. A request to join with vehicles only that is still waiting means
// nothing without a vehicle, so taking its last one back withdraws the request with
// it, and requestWithdrawn says so.
func withdrawVehicle(orgCtx *gin.Context, sessionId, driverId, vehicleId string) (
	service postgress.PickDropService, requestWithdrawn bool, notices []notice, err error) {
	logger.LogInfo("Request received in withdrawVehicle", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		driver, e := lockActiveDriver(tx, driverId)
		if e != nil {
			return e
		}

		var row postgress.PickDropVehicle
		if e = forUpdate(tx).
			Where("vehicle_id = ?", vehicleId).
			Where("driver_id = ?", driverId).
			Where("status IN ?", openStatuses).
			First(&row).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Vehicle_Not_In_Service)
			}
			return e
		}

		// a driver who joined with vehicles only belongs to the service through them, so
		// a member keeps at least one and leaves the service to take the last one out.
		// The membership is locked so an owner deciding the request at the same moment
		// waits for this to finish, and then finds it withdrawn.
		var membership postgress.PickDropDriver
		if e = forUpdate(tx).Where("service_id = ?", row.ServiceID).
			Where("driver_id = ?", driverId).
			Where("status IN ?", openStatuses).
			First(&membership).Error; e != nil && !isNotFound(e) {
			return e
		}

		if membership.JoinType == constants.Join_Type_Vehicles {
			var others int64
			if e = tx.Model(&postgress.PickDropVehicle{}).
				Where("service_id = ?", row.ServiceID).
				Where("driver_id = ?", driverId).
				Where("status IN ?", openStatuses).
				Where("id <> ?", row.ID).
				Count(&others).Error; e != nil {
				return e
			}

			if others == 0 {
				if membership.Status != constants.Membership_Status_Pending {
					return utils.Refuse(constants.Last_Vehicle_Of_Vehicles_Member)
				}

				requestWithdrawn = true
			}
		}

		status := constants.Membership_Status_Withdrawn
		if row.Status == constants.Membership_Status_Approved {
			_, vehicleShifts, e := database.CountActiveShiftAssignments(tx, "", []string{vehicleId})
			if e != nil {
				return e
			}

			if vehicleShifts > 0 {
				return utils.Refuse(fmt.Sprintf(constants.On_Active_Shifts, "This vehicle is", vehicleShifts))
			}

			status = constants.Membership_Status_Left
		}

		now := time.Now()
		if e = tx.Model(&postgress.PickDropVehicle{}).
			Where("id = ?", row.ID).
			Updates(map[string]interface{}{
				"status":   status,
				"ended_by": driverId,
				"ended_at": &now,
			}).Error; e != nil {
			return e
		}

		if requestWithdrawn {
			if e = tx.Model(&postgress.PickDropDriver{}).
				Where("id = ?", membership.ID).
				Updates(map[string]interface{}{
					"status":   constants.Membership_Status_Withdrawn,
					"ended_by": driverId,
					"ended_at": &now,
				}).Error; e != nil {
				return e
			}
		}

		if e = tx.Where("id = ?", row.ServiceID).First(&service).Error; e != nil {
			return e
		}

		if requestWithdrawn {
			notices = append(notices, driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_UPDATE, constants.NOTIFICATION_TITLE_PICKDROP_UPDATE,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_WITHDRAWN, driver.Name, service.Name)))
		}

		if status == constants.Membership_Status_Left && service.OwnerDriverID != driverId {
			notices = append(notices, driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_UPDATE, constants.NOTIFICATION_TITLE_PICKDROP_UPDATE,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_LEFT, driver.Name, vehicleNumber(tx, vehicleId), service.Name)))
		}

		return nil
	})

	logger.LogInfo("Response returned from withdrawVehicle", sessionId)

	return
}

// leaveAsDriver withdraws a waiting request or leaves a service. A driver cannot be
// swapped off a shift automatically, so leaving is refused while they, or a vehicle
// they lent, are still on an active shift. The owner cannot leave at all.
func leaveAsDriver(orgCtx *gin.Context, sessionId, driverId string) (service postgress.PickDropService, notices []notice, err error) {
	logger.LogInfo("Request received in leaveAsDriver", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		driver, e := lockActiveDriver(tx, driverId)
		if e != nil {
			return e
		}

		var owned int64
		if e = tx.Model(&postgress.PickDropService{}).
			Where("owner_driver_id = ?", driverId).
			Where("status = ?", constants.Status_Active).
			Count(&owned).Error; e != nil {
			return e
		}

		if owned > 0 {
			return utils.Refuse(constants.Owner_Cannot_Leave)
		}

		var membership postgress.PickDropDriver
		if e = forUpdate(tx).Where("driver_id = ?", driverId).Where("status IN ?", openStatuses).First(&membership).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Not_Service_Member)
			}
			return e
		}

		if e = tx.Where("id = ?", membership.ServiceID).First(&service).Error; e != nil {
			return e
		}

		message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_WITHDRAWN, driver.Name, service.Name)

		if membership.Status == constants.Membership_Status_Approved {
			var vehicleIds []string
			if e = tx.Model(&postgress.PickDropVehicle{}).
				Where("service_id = ?", service.ID).
				Where("driver_id = ?", driverId).
				Where("status = ?", constants.Membership_Status_Approved).
				Pluck("vehicle_id", &vehicleIds).Error; e != nil {
				return e
			}

			driverShifts, vehicleShifts, e := database.CountActiveShiftAssignments(tx, driverId, vehicleIds)
			if e != nil {
				return e
			}

			if driverShifts > 0 {
				return utils.Refuse(fmt.Sprintf(constants.On_Active_Shifts, "You are", driverShifts))
			}

			if vehicleShifts > 0 {
				return utils.Refuse(fmt.Sprintf(constants.On_Active_Shifts, "One of your vehicles is", vehicleShifts))
			}

			message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_LEFT, driver.Name, service.Name)
		}

		if e = database.EndOpenMemberships(tx, &postgress.PickDropDriver{}, "driver_id", driverId, driverId); e != nil {
			return e
		}

		if e = database.EndOpenMemberships(tx, &postgress.PickDropVehicle{}, "driver_id", driverId, driverId); e != nil {
			return e
		}

		notices = append(notices, driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_UPDATE, constants.NOTIFICATION_TITLE_PICKDROP_UPDATE, message))

		return nil
	})

	logger.LogInfo("Response returned from leaveAsDriver", sessionId)

	return
}

func requestJoinAsPassenger(orgCtx *gin.Context, sessionId, passengerId string, request PassengerJoinRequest) (service postgress.PickDropService, requestId string, notices []notice, err error) {
	logger.LogInfo("Request received in requestJoinAsPassenger", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		passenger, e := lockActivePassenger(tx, passengerId)
		if e != nil {
			return e
		}

		if service, e = getActiveService(tx, request.ServiceId); e != nil {
			return e
		}

		if e = checkPassengerFreeInService(tx, passengerId, request.ServiceId); e != nil {
			return e
		}

		if e = checkRejoinCooldown(tx, &postgress.PickDropPassenger{}, "passenger_id", passengerId, request.ServiceId); e != nil {
			return e
		}

		membership := postgress.PickDropPassenger{
			ID:          database.GenerateUUID(),
			ServiceID:   service.ID,
			PassengerID: passengerId,
			Status:      constants.Membership_Status_Pending,
			RequestedAt: time.Now(),
		}

		if e = tx.Create(&membership).Error; e != nil {
			return e
		}
		requestId = membership.ID

		notices = append(notices, driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_REQUEST, constants.NOTIFICATION_TITLE_PICKDROP_REQUEST,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_JOIN_REQUEST, passenger.Name, service.Name, constants.Request_Type_Passenger)))

		return nil
	})

	logger.LogInfo("Response returned from requestJoinAsPassenger", sessionId)

	return
}

// getPassengerMemberships reads every Pick & Drop service a passenger currently
// belongs to or is waiting on, and any that turned them down or removed them within
// the rejoin cooldown. A passenger may hold several at once now, so unlike a
// driver's membership this is a list, most recently requested first.
func getPassengerMemberships(orgCtx *gin.Context, passengerId string) (data []passengerMembershipData, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	// open memberships, plus a turn down or removal still inside its cooldown so the
	// passenger can see what happened and when they may ask again
	var memberships []postgress.PickDropPassenger
	if err = db.Where("passenger_id = ?", passengerId).
		Where("status IN ?", append([]string{constants.Membership_Status_Rejected, constants.Membership_Status_Removed}, openStatuses...)).
		Order("requested_at DESC").
		Find(&memberships).Error; err != nil {
		return
	}

	seen := map[string]bool{}
	for _, membership := range memberships {
		if membership.Status == constants.Membership_Status_Pending || membership.Status == constants.Membership_Status_Approved {
			seen[membership.ServiceID] = true
		}
	}

	for _, membership := range memberships {
		var until *time.Time
		if membership.Status == constants.Membership_Status_Rejected || membership.Status == constants.Membership_Status_Removed {
			if seen[membership.ServiceID] {
				continue
			}
			if until = rejoinFrom(membership.Status, membership.DecidedAt, membership.EndedAt); until == nil || !time.Now().Before(*until) {
				continue
			}
			seen[membership.ServiceID] = true
		}

		details, e := getServiceDetails(db, membership.ServiceID)
		if e != nil {
			err = e
			return
		}

		row := membership
		data = append(data, passengerMembershipData{
			Role:          constants.Service_Role_Passenger,
			Service:       &details,
			Membership:    &row,
			RejoinAllowed: until,
		})
	}

	return
}

// endedPassengerStatus is the status a passenger's own membership row ends at: a
// request still waiting is withdrawn, one already approved is left. The same split
// EndOpenMemberships does for every open row of a person at once.
func endedPassengerStatus(current string) string {
	if current == constants.Membership_Status_Approved {
		return constants.Membership_Status_Left
	}

	return constants.Membership_Status_Withdrawn
}

// leaveAsPassenger withdraws a waiting request or leaves one service, named by
// serviceId now that a passenger may belong to several at once. A passenger comes
// off their active shifts automatically and their seats go back to the owner, which
// is how removing a passenger already worked, so leaving is never blocked.
func leaveAsPassenger(orgCtx *gin.Context, sessionId, passengerId, serviceId string) (service postgress.PickDropService, notices []notice, err error) {
	logger.LogInfo("Request received in leaveAsPassenger", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		passenger, e := lockActivePassenger(tx, passengerId)
		if e != nil {
			return e
		}

		var membership postgress.PickDropPassenger
		if e = forUpdate(tx).
			Where("passenger_id = ?", passengerId).
			Where("service_id = ?", serviceId).
			Where("status IN ?", openStatuses).
			First(&membership).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Not_Service_Member)
			}
			return e
		}

		if e = tx.Where("id = ?", membership.ServiceID).First(&service).Error; e != nil {
			return e
		}

		message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_WITHDRAWN, passenger.Name, service.Name)

		if membership.Status == constants.Membership_Status_Approved {
			if _, e = database.RemovePassengerFromActiveShifts(tx, passengerId, service.ID, constants.Removal_Reason_Left_Service, passengerId); e != nil {
				return e
			}

			message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_LEFT, passenger.Name, service.Name)
		}

		// only the membership just located, this one service, is ended: a passenger
		// may hold others open and leaving one must not touch the rest
		now := time.Now()
		if e = tx.Model(&postgress.PickDropPassenger{}).
			Where("id = ?", membership.ID).
			Updates(map[string]interface{}{
				"status":   endedPassengerStatus(membership.Status),
				"ended_by": passengerId,
				"ended_at": &now,
			}).Error; e != nil {
			return e
		}

		notices = append(notices, driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_UPDATE, constants.NOTIFICATION_TITLE_PICKDROP_UPDATE, message))

		return nil
	})

	logger.LogInfo("Response returned from leaveAsPassenger", sessionId)

	return
}

// applyStatusFilter narrows a request list to one status. No status means the
// requests still waiting, which is what an owner opens the list for.
func applyStatusFilter(query *gorm.DB, column, status string) *gorm.DB {
	switch status {
	case "":
		return query.Where(column+" = ?", constants.Membership_Status_Pending)
	case constants.Membership_Status_All:
		return query
	default:
		return query.Where(column+" = ?", status)
	}
}

func driverRequestJoins(db *gorm.DB) *gorm.DB {
	return db.Table("pick_drop_drivers").
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_drivers.driver_id").
		Joins("LEFT JOIN driver_profiles ON driver_profiles.user_id = drivers.id")
}

const driverRequestColumns = `
	pick_drop_drivers.id,
	pick_drop_drivers.service_id,
	pick_drop_drivers.driver_id,
	COALESCE(drivers.name, '') AS driver_name,
	COALESCE(drivers.mobile, '') AS driver_mobile,
	COALESCE(driver_profiles.rating, '') AS rating,
	pick_drop_drivers.join_type,
	pick_drop_drivers.status,
	pick_drop_drivers.requested_at,
	pick_drop_drivers.decided_at,
	pick_drop_drivers.ended_at`

func passengerRequestJoins(db *gorm.DB) *gorm.DB {
	return db.Table("pick_drop_passengers").
		Joins("LEFT JOIN users AS passengers ON passengers.id = pick_drop_passengers.passenger_id").
		Joins("LEFT JOIN users AS passenger_parents ON passenger_parents.id = passengers.parent_id")
}

const passengerRequestColumns = `
	pick_drop_passengers.id,
	pick_drop_passengers.service_id,
	pick_drop_passengers.passenger_id,
	COALESCE(passengers.name, '') AS passenger_name,
	COALESCE(passengers.mobile, passenger_parents.mobile, '') AS passenger_mobile,
	COALESCE(passengers.gender, '') AS gender,
	pick_drop_passengers.status,
	pick_drop_passengers.requested_at,
	pick_drop_passengers.decided_at,
	pick_drop_passengers.ended_at,
	(SELECT COUNT(*) FROM shift_passengers
		JOIN shifts ON shifts.id = shift_passengers.shift_id AND shifts.status = ?
		WHERE shift_passengers.passenger_id = pick_drop_passengers.passenger_id
		  AND shift_passengers.status = ?) AS active_shifts`

// getDriverRequests reads one page of driver requests and, in one more query, every
// vehicle those drivers offered to the service.
func getDriverRequests(orgCtx *gin.Context, serviceId, status string, page int) (rows []postgress.PickDropDriverDetails, vehicles []postgress.PickDropVehicleDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	query := applyStatusFilter(driverRequestJoins(db).Where("pick_drop_drivers.service_id = ?", serviceId), "pick_drop_drivers.status", status)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	if err = query.Select(driverRequestColumns).
		Order("pick_drop_drivers.requested_at DESC, pick_drop_drivers.id").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error; err != nil {
		return
	}

	driverIds := make([]string, 0, len(rows))
	for _, row := range rows {
		driverIds = append(driverIds, row.DriverID)
	}

	vehicles, err = getDriverVehicleOffers(db, serviceId, driverIds)

	return
}

func getVehicleRequests(orgCtx *gin.Context, serviceId, status string, page int) (rows []postgress.PickDropVehicleDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	query := applyStatusFilter(vehicleJoins(database.DatabaseConn.Postgres.WithContext(ctx)).
		Where("pick_drop_vehicles.service_id = ?", serviceId), "pick_drop_vehicles.status", status)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(vehicleColumns, constants.Shift_Status_Active).
		Order("pick_drop_vehicles.requested_at DESC, pick_drop_vehicles.id").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error

	return
}

func getPassengerRequests(orgCtx *gin.Context, serviceId, status string, page int) (rows []postgress.PickDropPassengerDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	query := applyStatusFilter(passengerRequestJoins(database.DatabaseConn.Postgres.WithContext(ctx)).
		Where("pick_drop_passengers.service_id = ?", serviceId), "pick_drop_passengers.status", status)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(passengerRequestColumns, constants.Shift_Status_Active, constants.Shift_Passenger_Active).
		Order("pick_drop_passengers.requested_at DESC, pick_drop_passengers.id").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error

	return
}

func getDriverRequest(orgCtx *gin.Context, serviceId, requestId string) (row postgress.PickDropDriverDetails, vehicles []postgress.PickDropVehicleDetails, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if err = driverRequestJoins(db).
		Select(driverRequestColumns).
		Where("pick_drop_drivers.service_id = ?", serviceId).
		Where("pick_drop_drivers.id = ?", requestId).
		Take(&row).Error; err != nil {
		return
	}

	vehicles, err = getDriverVehicleOffers(db, serviceId, []string{row.DriverID})

	return
}

func getVehicleRequest(orgCtx *gin.Context, serviceId, requestId string) (row postgress.PickDropVehicleDetails, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = vehicleJoins(database.DatabaseConn.Postgres.WithContext(ctx)).
		Select(vehicleColumns, constants.Shift_Status_Active).
		Where("pick_drop_vehicles.service_id = ?", serviceId).
		Where("pick_drop_vehicles.id = ?", requestId).
		Take(&row).Error

	return
}

func getPassengerRequest(orgCtx *gin.Context, serviceId, requestId string) (
	row postgress.PickDropPassengerDetails,
	days []postgress.PassengerAvailability,
	locations []postgress.PassengerAvailabilityLocation,
	err error,
) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if err = passengerRequestJoins(db).
		Select(passengerRequestColumns, constants.Shift_Status_Active, constants.Shift_Passenger_Active).
		Where("pick_drop_passengers.service_id = ?", serviceId).
		Where("pick_drop_passengers.id = ?", requestId).
		Take(&row).Error; err != nil {
		return
	}

	days, locations, err = getWeeklyDemand(db, []string{row.PassengerID})

	return
}

// getWeeklyDemand reads the weekly availability of a whole page of passengers in two
// queries, never one per passenger.
func getWeeklyDemand(db *gorm.DB, passengerIds []string) (days []postgress.PassengerAvailability, locations []postgress.PassengerAvailabilityLocation, err error) {
	if len(passengerIds) == 0 {
		return
	}

	if err = db.Where("passenger_id IN ?", passengerIds).
		Order("day_of_week ASC").
		Find(&days).Error; err != nil {
		return
	}

	err = db.Where("passenger_id IN ?", passengerIds).
		Order("day_of_week ASC, sequence ASC").
		Find(&locations).Error

	return
}

// decideDriverRequest applies one decision on a driver request in its own
// transaction, with the request row locked so two owners' devices cannot decide it
// twice.
func decideDriverRequest(orgCtx *gin.Context, service postgress.PickDropService, ownerId, requestId, action string) (notices []notice, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row postgress.PickDropDriver
		if e := forUpdate(tx).Where("id = ?", requestId).Where("service_id = ?", service.ID).First(&row).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Request_Not_Found)
			}
			return e
		}

		now := time.Now()
		title := constants.NOTIFICATION_TITLE_PICKDROP_DECISION
		notificationType := constants.NOTIFICATION_TYPE_PICKDROP_DECISION

		switch action {
		case constants.Request_Action_Approve:
			if row.Status != constants.Membership_Status_Pending {
				return utils.Refuse(fmt.Sprintf(constants.Request_Already_Decided, row.Status))
			}

			if _, e := lockActiveDriver(tx, row.DriverID); e != nil {
				return e
			}

			// joining with vehicles only means nothing without a vehicle still on offer
			if row.JoinType == constants.Join_Type_Vehicles {
				var offered int64
				if e := tx.Model(&postgress.PickDropVehicle{}).
					Where("service_id = ?", service.ID).
					Where("driver_id = ?", row.DriverID).
					Where("status IN ?", openStatuses).
					Count(&offered).Error; e != nil {
					return e
				}

				if offered == 0 {
					return utils.Refuse(constants.Vehicles_Join_Needs_Vehicle)
				}
			}

			if e := tx.Model(&postgress.PickDropDriver{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
				"status":     constants.Membership_Status_Approved,
				"decided_by": ownerId,
				"decided_at": &now,
			}).Error; e != nil {
				return e
			}

			notices = append(notices, driverNotice(row.DriverID, notificationType, title, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_APPROVED, service.Name)))

		case constants.Request_Action_Reject:
			if row.Status != constants.Membership_Status_Pending {
				return utils.Refuse(fmt.Sprintf(constants.Request_Already_Decided, row.Status))
			}

			for _, model := range []interface{}{&postgress.PickDropDriver{}, &postgress.PickDropVehicle{}} {
				query := tx.Model(model).Where("status = ?", constants.Membership_Status_Pending)
				if _, isDriver := model.(*postgress.PickDropDriver); isDriver {
					query = query.Where("id = ?", row.ID)
				} else {
					query = query.Where("service_id = ?", service.ID).Where("driver_id = ?", row.DriverID)
				}

				if e := query.Updates(map[string]interface{}{
					"status":     constants.Membership_Status_Rejected,
					"decided_by": ownerId,
					"decided_at": &now,
				}).Error; e != nil {
					return e
				}
			}

			notices = append(notices, driverNotice(row.DriverID, notificationType, title, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_REJECTED, service.Name)))

		case constants.Request_Action_Remove:
			if row.Status != constants.Membership_Status_Approved {
				return utils.Refuse(constants.Only_Approved_Removable)
			}

			var vehicleIds []string
			if e := tx.Model(&postgress.PickDropVehicle{}).
				Where("service_id = ?", service.ID).
				Where("driver_id = ?", row.DriverID).
				Where("status = ?", constants.Membership_Status_Approved).
				Pluck("vehicle_id", &vehicleIds).Error; e != nil {
				return e
			}

			driverShifts, vehicleShifts, e := database.CountActiveShiftAssignments(tx, row.DriverID, vehicleIds)
			if e != nil {
				return e
			}

			if driverShifts > 0 {
				return utils.Refuse(fmt.Sprintf(constants.On_Active_Shifts, "This driver is", driverShifts))
			}

			if vehicleShifts > 0 {
				return utils.Refuse(fmt.Sprintf(constants.On_Active_Shifts, "A vehicle of this driver is", vehicleShifts))
			}

			removal := func() map[string]interface{} {
				return map[string]interface{}{
					"status":   constants.Membership_Status_Removed,
					"ended_by": ownerId,
					"ended_at": &now,
				}
			}

			if e = tx.Model(&postgress.PickDropDriver{}).Where("id = ?", row.ID).Updates(removal()).Error; e != nil {
				return e
			}

			if e = tx.Model(&postgress.PickDropVehicle{}).
				Where("service_id = ?", service.ID).
				Where("driver_id = ?", row.DriverID).
				Where("status IN ?", openStatuses).
				Updates(removal()).Error; e != nil {
				return e
			}

			notices = append(notices, driverNotice(row.DriverID, notificationType, title, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_REMOVED, service.Name)))
		}

		return nil
	})

	return
}

// decideVehicleRequest applies one decision on a vehicle offer. A vehicle can only be
// approved once its driver is, the owner decides on the person before their vehicle.
func decideVehicleRequest(orgCtx *gin.Context, service postgress.PickDropService, ownerId, requestId, action string) (notices []notice, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row postgress.PickDropVehicle
		if e := forUpdate(tx).Where("id = ?", requestId).Where("service_id = ?", service.ID).First(&row).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Request_Not_Found)
			}
			return e
		}

		number := vehicleNumber(tx, row.VehicleID)
		now := time.Now()
		title := constants.NOTIFICATION_TITLE_PICKDROP_DECISION
		notificationType := constants.NOTIFICATION_TYPE_PICKDROP_DECISION

		var message string

		switch action {
		case constants.Request_Action_Approve:
			if row.Status != constants.Membership_Status_Pending {
				return utils.Refuse(fmt.Sprintf(constants.Request_Already_Decided, row.Status))
			}

			var vehicle postgress.Vehicle
			if e := tx.Where("id = ?", row.VehicleID).Where("status = ?", constants.Status_Active).First(&vehicle).Error; e != nil {
				if isNotFound(e) {
					return utils.Refuse(constants.Vehicle_Not_Found)
				}
				return e
			}

			var approvedDriver int64
			if e := tx.Model(&postgress.PickDropDriver{}).
				Where("service_id = ?", service.ID).
				Where("driver_id = ?", row.DriverID).
				Where("status = ?", constants.Membership_Status_Approved).
				Count(&approvedDriver).Error; e != nil {
				return e
			}

			if approvedDriver == 0 && row.DriverID != service.OwnerDriverID {
				return utils.Refuse(fmt.Sprintf(constants.Vehicle_Driver_Not_Approved, number))
			}

			if e := tx.Model(&postgress.PickDropVehicle{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
				"status":     constants.Membership_Status_Approved,
				"decided_by": ownerId,
				"decided_at": &now,
			}).Error; e != nil {
				return e
			}

			message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_APPROVED, number, service.Name)

		case constants.Request_Action_Reject:
			if row.Status != constants.Membership_Status_Pending {
				return utils.Refuse(fmt.Sprintf(constants.Request_Already_Decided, row.Status))
			}

			if e := tx.Model(&postgress.PickDropVehicle{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
				"status":     constants.Membership_Status_Rejected,
				"decided_by": ownerId,
				"decided_at": &now,
			}).Error; e != nil {
				return e
			}

			message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_REJECTED, number, service.Name)

		case constants.Request_Action_Remove:
			if row.Status != constants.Membership_Status_Approved {
				return utils.Refuse(constants.Only_Approved_Removable)
			}

			_, vehicleShifts, e := database.CountActiveShiftAssignments(tx, "", []string{row.VehicleID})
			if e != nil {
				return e
			}

			if vehicleShifts > 0 {
				return utils.Refuse(fmt.Sprintf(constants.On_Active_Shifts, "This vehicle is", vehicleShifts))
			}

			if e = tx.Model(&postgress.PickDropVehicle{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
				"status":   constants.Membership_Status_Removed,
				"ended_by": ownerId,
				"ended_at": &now,
			}).Error; e != nil {
				return e
			}

			message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_VEHICLE_REMOVED, number, service.Name)
		}

		if row.DriverID != ownerId {
			notices = append(notices, driverNotice(row.DriverID, notificationType, title, message))
		}

		return nil
	})

	return
}

// decidePassengerRequest applies one decision on a passenger request. Removing an
// approved passenger takes them off their active shifts in the same transaction.
func decidePassengerRequest(orgCtx *gin.Context, service postgress.PickDropService, ownerId, requestId, action string) (notices []notice, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row postgress.PickDropPassenger
		if e := forUpdate(tx).Where("id = ?", requestId).Where("service_id = ?", service.ID).First(&row).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Request_Not_Found)
			}
			return e
		}

		now := time.Now()
		title := constants.NOTIFICATION_TITLE_PICKDROP_DECISION
		notificationType := constants.NOTIFICATION_TYPE_PICKDROP_DECISION

		switch action {
		case constants.Request_Action_Approve, constants.Request_Action_Reject:
			if row.Status != constants.Membership_Status_Pending {
				return utils.Refuse(fmt.Sprintf(constants.Request_Already_Decided, row.Status))
			}

			status := constants.Membership_Status_Rejected
			message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_REJECTED, service.Name)

			if action == constants.Request_Action_Approve {
				if _, e := lockActivePassenger(tx, row.PassengerID); e != nil {
					return e
				}

				status = constants.Membership_Status_Approved
				message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_APPROVED, service.Name)
			}

			if e := tx.Model(&postgress.PickDropPassenger{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
				"status":     status,
				"decided_by": ownerId,
				"decided_at": &now,
			}).Error; e != nil {
				return e
			}

			notices = append(notices, passengerNotice(row.PassengerID, notificationType, title, message))

		case constants.Request_Action_Remove:
			if row.Status != constants.Membership_Status_Approved {
				return utils.Refuse(constants.Only_Approved_Removable)
			}

			if _, e := database.RemovePassengerFromActiveShifts(tx, row.PassengerID, service.ID, constants.Removal_Reason_Removed_Service, ownerId); e != nil {
				return e
			}

			if e := tx.Model(&postgress.PickDropPassenger{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
				"status":   constants.Membership_Status_Removed,
				"ended_by": ownerId,
				"ended_at": &now,
			}).Error; e != nil {
				return e
			}

			notices = append(notices, passengerNotice(row.PassengerID, notificationType, title, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PICKDROP_REMOVED, service.Name)))
		}

		return nil
	})

	return
}

// getAvailableDrivers lists who can drive a shift: the owner first, then every
// approved driver, each with how many active shifts they already drive. A member who
// joined with vehicles only is never listed, they do not drive.
func getAvailableDrivers(orgCtx *gin.Context, service postgress.PickDropService, page int) (rows []postgress.AvailableDriverDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	params := map[string]interface{}{
		"owner":      service.OwnerDriverID,
		"service":    service.ID,
		"active":     constants.Status_Active,
		"approved":   constants.Membership_Status_Approved,
		"driverJoin": constants.Join_Type_Driver,
		"driverRole": constants.Role_Driver,
		"limit":      limit,
		"offset":     offset,
	}

	available := `
		SELECT drivers.id AS driver_id, drivers.name AS driver_name, COALESCE(drivers.mobile, '') AS driver_mobile, COALESCE(driver_profiles.rating, '') AS rating,
			true AS is_owner, pick_drop_services.created_at AS joined_at
		FROM users AS drivers
		JOIN user_roles ON user_roles.user_id = drivers.id AND user_roles.role = @driverRole AND user_roles.status = @active
		LEFT JOIN driver_profiles ON driver_profiles.user_id = drivers.id
		JOIN pick_drop_services ON pick_drop_services.id = @service
		WHERE drivers.id = @owner AND drivers.status = @active
		UNION ALL
		SELECT drivers.id, drivers.name, COALESCE(drivers.mobile, ''), COALESCE(driver_profiles.rating, ''),
			false, pick_drop_drivers.decided_at
		FROM pick_drop_drivers
		JOIN users AS drivers ON drivers.id = pick_drop_drivers.driver_id
		JOIN user_roles ON user_roles.user_id = drivers.id AND user_roles.role = @driverRole AND user_roles.status = @active
		LEFT JOIN driver_profiles ON driver_profiles.user_id = drivers.id
		WHERE pick_drop_drivers.service_id = @service
		  AND pick_drop_drivers.status = @approved
		  AND pick_drop_drivers.join_type = @driverJoin
		  AND drivers.status = @active`

	if err = db.Raw("SELECT COUNT(*) FROM ("+available+") available", params).Scan(&totalRows).Error; err != nil {
		return
	}

	err = db.Raw(`
		SELECT available.*,
			(SELECT COUNT(*) FROM shifts WHERE shifts.driver_id = available.driver_id AND shifts.status = @active) AS active_shifts
		FROM (`+available+`) available
		ORDER BY available.is_owner DESC, available.driver_name ASC
		LIMIT @limit OFFSET @offset`, params).Scan(&rows).Error

	return
}

func getAvailableVehicles(orgCtx *gin.Context, serviceId string, page int) (rows []postgress.PickDropVehicleDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	query := vehicleJoins(database.DatabaseConn.Postgres.WithContext(ctx)).
		Where("pick_drop_vehicles.service_id = ?", serviceId).
		Where("pick_drop_vehicles.status = ?", constants.Membership_Status_Approved).
		Where("vehicles.status = ?", constants.Status_Active)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(vehicleColumns, constants.Shift_Status_Active).
		Order("vehicles.vehicle_number ASC, vehicles.id").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error

	return
}

// getAvailablePassengers lists the approved passengers with their weekly demand. A
// day filter keeps only the passengers who need the service on that day.
func getAvailablePassengers(orgCtx *gin.Context, serviceId string, dayOfWeek, page int) (
	rows []postgress.PickDropPassengerDetails,
	days []postgress.PassengerAvailability,
	locations []postgress.PassengerAvailabilityLocation,
	totalRows int64,
	err error,
) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	query := passengerRequestJoins(db).
		Where("pick_drop_passengers.service_id = ?", serviceId).
		Where("pick_drop_passengers.status = ?", constants.Membership_Status_Approved).
		Where("passengers.status = ?", constants.Status_Active)

	if dayOfWeek > 0 {
		query = query.Where(`EXISTS (
			SELECT 1 FROM passenger_availabilities
			WHERE passenger_availabilities.passenger_id = pick_drop_passengers.passenger_id
			  AND passenger_availabilities.day_of_week = ?
			  AND passenger_availabilities.is_required = true
		)`, dayOfWeek)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	if err = query.Select(passengerRequestColumns, constants.Shift_Status_Active, constants.Shift_Passenger_Active).
		Order("passengers.name ASC, passengers.id").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error; err != nil {
		return
	}

	passengerIds := make([]string, 0, len(rows))
	for _, row := range rows {
		passengerIds = append(passengerIds, row.PassengerID)
	}

	days, locations, err = getWeeklyDemand(db, passengerIds)

	return
}

// findConflicts checks a whole page of drivers, vehicles or passengers against a
// planned schedule at once: overlapping shifts in any service, and for drivers and
// vehicles overlapping rides too.
func findConflicts(orgCtx *gin.Context, filter AvailabilityFilter, driverIds, vehicleIds, passengerIds []string) (conflicts map[string]database.ShiftClash, err error) {
	conflicts = map[string]database.ShiftClash{}

	if !filter.Enabled() {
		return
	}

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	window := database.ShiftWindow{
		DaysOfWeek: filter.DaysOfWeek,
		StartDate:  filter.StartDate,
		EndDate:    filter.EndDate,
		StartTime:  filter.StartTime,
		EndTime:    filter.EndTime,
	}

	if conflicts, err = database.FindShiftClashes(db, window, driverIds, vehicleIds, passengerIds, filter.ExcludeShiftId); err != nil {
		return
	}

	rides, err := database.FindRideClashes(db, window, driverIds, vehicleIds)
	if err != nil {
		return
	}

	for id, clash := range rides {
		if _, known := conflicts[id]; !known {
			conflicts[id] = clash
		}
	}

	return
}

// insertAdvertisement writes an advertisement and its route preview, the limit is
// the caller's to check.
func insertAdvertisement(tx *gorm.DB, serviceId, ownerId string, request AdvertisementRequest) (adId string, err error) {
	points := utils.RoutePoints(request.Locations)

	ad := postgress.PickDropAdvertisement{
		ID:            database.GenerateUUID(),
		ServiceID:     serviceId,
		Title:         request.Title,
		Description:   request.Description,
		Fare:          request.Fare,
		DaysOfWeek:    database.IntArray(request.DaysOfWeek),
		StartTime:     request.StartTime,
		EndTime:       request.EndTime,
		StartLocation: points[0],
		EndLocation:   points[len(points)-1],
		RoutePoints:   pq.StringArray(points),
		CreatedBy:     ownerId,
	}
	ad.ShareCode = utils.GenerateShortCode(ad.ID)

	if err = tx.Create(&ad).Error; err != nil {
		return
	}
	adId = ad.ID

	locations := make([]postgress.PickDropAdvertisementLocation, 0, len(request.Locations))
	for index, location := range request.Locations {
		locations = append(locations, postgress.PickDropAdvertisementLocation{
			ID:              database.GenerateUUID(),
			AdvertisementID: ad.ID,
			Sequence:        index + 1,
			Location:        location.Location,
			Lat:             location.Lat,
			Lng:             location.Lng,
			Time:            location.Time,
		})
	}

	err = tx.Create(&locations).Error
	return
}

// createAdvertisement writes an advertisement once the service still has room for
// one. The limit is two per approved vehicle, worked out inside the transaction with
// the service row locked, so two advertisements created at once cannot both squeeze
// into the last place.
func createAdvertisement(orgCtx *gin.Context, sessionId, ownerId string, request AdvertisementRequest) (adId string, err error) {
	logger.LogInfo("Request received in createAdvertisement", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		service, e := lockOwnedService(tx, ownerId)
		if e != nil {
			return e
		}

		approvedVehicles, e := countApprovedVehicles(tx, service.ID)
		if e != nil {
			return e
		}

		limit := approvedVehicles * int64(constants.Advertisements_Per_Vehicle)

		var existing int64
		if e = tx.Model(&postgress.PickDropAdvertisement{}).Where("service_id = ?", service.ID).Count(&existing).Error; e != nil {
			return e
		}

		if existing >= limit {
			return utils.Refuse(fmt.Sprintf(constants.Advertisement_Limit, approvedVehicles, limit))
		}

		adId, e = insertAdvertisement(tx, service.ID, ownerId, request)
		return e
	})

	logger.LogInfo("Response returned from createAdvertisement", sessionId)

	return
}

// queryAdvertisements is both the owner's list and the public search. Only
// advertisements of active services are ever shown, and the locations of the whole
// page come back in one more query.
func queryAdvertisements(orgCtx *gin.Context, serviceId string, filter AdvertisementSearch, page int) (
	ads []postgress.AdvertisementDetails,
	locations []postgress.PickDropAdvertisementLocation,
	totalRows int64,
	err error,
) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	query := db.Table("pick_drop_advertisements").
		Joins("JOIN pick_drop_services ON pick_drop_services.id = pick_drop_advertisements.service_id AND pick_drop_services.status = ?", constants.Status_Active).
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_services.owner_driver_id")

	order := "pick_drop_advertisements.start_time ASC, pick_drop_advertisements.created_at DESC"

	if !utils.IsStringEmpty(serviceId) {
		query = query.Where("pick_drop_advertisements.service_id = ?", serviceId)
		order = "pick_drop_advertisements.created_at DESC"
	}

	if !utils.IsStringEmpty(filter.Search) {
		term := utils.LikeTerm(filter.Search)
		query = query.Where(`(
			pick_drop_advertisements.start_location ILIKE ?
			OR pick_drop_advertisements.end_location ILIKE ?
			OR EXISTS (SELECT 1 FROM unnest(pick_drop_advertisements.route_points) AS point WHERE point ILIKE ?)
		)`, term, term, term)
	}

	if filter.DayOfWeek > 0 {
		query = query.Where("? = ANY(pick_drop_advertisements.days_of_week)", filter.DayOfWeek)
	}

	if !utils.IsStringEmpty(filter.StartTime) {
		query = query.Where("pick_drop_advertisements.start_time >= ?", filter.StartTime)
	}

	if !utils.IsStringEmpty(filter.EndTime) {
		query = query.Where("pick_drop_advertisements.end_time <= ?", filter.EndTime)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	if err = query.Select(`
			pick_drop_advertisements.id,
			pick_drop_advertisements.service_id,
			pick_drop_services.name AS service_name,
			pick_drop_services.owner_driver_id,
			COALESCE(drivers.name, '') AS owner_name,
			COALESCE(drivers.mobile, '') AS owner_mobile,
			pick_drop_advertisements.title,
			pick_drop_advertisements.description,
			pick_drop_advertisements.fare,
			pick_drop_advertisements.days_of_week,
			pick_drop_advertisements.start_time,
			pick_drop_advertisements.end_time,
			pick_drop_advertisements.share_code,
			(SELECT COUNT(*) FROM pick_drop_vehicles
				JOIN vehicles ON vehicles.id = pick_drop_vehicles.vehicle_id AND vehicles.status = ?
				WHERE pick_drop_vehicles.service_id = pick_drop_advertisements.service_id
				  AND pick_drop_vehicles.status = ?) AS vehicle_count,
			pick_drop_advertisements.created_at
		`, constants.Status_Active, constants.Membership_Status_Approved).
		Order(order).
		Limit(limit).
		Offset(offset).
		Find(&ads).Error; err != nil {
		return
	}

	if len(ads) == 0 {
		return
	}

	adIds := make([]string, 0, len(ads))
	for _, ad := range ads {
		adIds = append(adIds, ad.ID)
	}

	err = db.Where("advertisement_id IN ?", adIds).
		Order("advertisement_id ASC, sequence ASC").
		Find(&locations).Error

	return
}

func deleteAdvertisement(orgCtx *gin.Context, sessionId, ownerId, adId string) (err error) {
	logger.LogInfo("Request received in deleteAdvertisement", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		service, e := lockOwnedService(tx, ownerId)
		if e != nil {
			return e
		}

		var ad postgress.PickDropAdvertisement
		if e = forUpdate(tx).Where("id = ?", adId).Where("service_id = ?", service.ID).First(&ad).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Advertisement_Not_Found)
			}
			return e
		}

		return archiveAdvertisements(tx, []postgress.PickDropAdvertisement{ad}, ownerId)
	})

	logger.LogInfo("Response returned from deleteAdvertisement", sessionId)

	return
}

// refuseTakenServiceName refuses a name another active service already goes by,
// ignoring case and spacing: passengers find and choose a service by its name, so two
// live services with one name cannot be told apart. The name is locked for the rest of
// the transaction, so two owners claiming it at once are settled one after the other.
func refuseTakenServiceName(tx *gorm.DB, name, exceptId string) error {
	key := strings.ToLower(utils.CleanName(name))

	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "pickdrop:name:"+key).Error; err != nil {
		return err
	}

	var taken int64
	if err := tx.Model(&postgress.PickDropService{}).
		Where("LOWER(REGEXP_REPLACE(TRIM(name), '\\s+', ' ', 'g')) = ?", key).
		Where("status = ?", constants.Status_Active).
		Where("id <> ?", exceptId).
		Count(&taken).Error; err != nil {
		return err
	}

	if taken > 0 {
		return utils.Refuse(fmt.Sprintf(constants.Service_Name_Taken, utils.CleanName(name)))
	}

	return nil
}

// checkRejoinCooldown keeps a driver or passenger the owner turned down or removed
// from asking the same service again straight away: the owner decided, and a request
// sent again the next minute only makes them decide again. Other services are not
// affected, and somebody who left on their own may come back whenever they like.
// model is the membership table (PickDropDriver or PickDropPassenger) and column the
// member's id column in it.
func checkRejoinCooldown(tx *gorm.DB, model interface{}, column, memberId, serviceId string) error {
	var last struct {
		Status    string
		DecidedAt *time.Time
		EndedAt   *time.Time
	}
	err := tx.Model(model).
		Select("status, decided_at, ended_at").
		Where(column+" = ? AND service_id = ?", memberId, serviceId).
		Where("status IN ?", []string{constants.Membership_Status_Rejected, constants.Membership_Status_Removed}).
		Order("COALESCE(ended_at, decided_at) DESC").
		Take(&last).Error
	if isNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if until := rejoinFrom(last.Status, last.DecidedAt, last.EndedAt); until != nil && time.Now().Before(*until) {
		return utils.Refuse(fmt.Sprintf(constants.Rejoin_Cooldown, last.Status,
			until.In(constants.Business_Location).Format(constants.Date_Layout)))
	}

	return nil
}

// rejoinFrom is when somebody turned down or removed may ask the same service again,
// nil when nothing holds them back.
func rejoinFrom(status string, decidedAt, endedAt *time.Time) *time.Time {
	decided := decidedAt
	if status == constants.Membership_Status_Removed && endedAt != nil {
		decided = endedAt
	}
	if decided == nil {
		return nil
	}

	until := decided.Add(time.Duration(constants.Rejoin_Cooldown_Days) * 24 * time.Hour)
	return &until
}

////////////////////////////// fees and driver payments //////////////////////////////

// memberStatuses are the memberships that were approved at some point, whatever ended
// them since: the ones a passenger owes a fee under, and a driver can be paid under.
var memberStatuses = []string{
	constants.Membership_Status_Approved,
	constants.Membership_Status_Left,
	constants.Membership_Status_Removed,
	constants.Membership_Status_Closed,
}

func currentMonth() string {
	return database.BusinessNow().Format(constants.Month_Layout)
}

func monthStart(month string) time.Time {
	start, _ := time.ParseInLocation(constants.Month_Layout, month, constants.Business_Location)
	return start
}

func addMonths(month string, months int) string {
	return monthStart(month).AddDate(0, months, 0).Format(constants.Month_Layout)
}

func monthOf(at time.Time) string {
	return at.In(constants.Business_Location).Format(constants.Month_Layout)
}

// monthLabel is a month as a notification says it, October 2026.
func monthLabel(month string) string {
	return monthStart(month).Format("January 2006")
}

// rupees is an amount as a notification says it, Rs 12,500.
func rupees(amount int64) string {
	return utils.Rupees(amount)
}

func paidOnLabel(at time.Time) string {
	return at.In(constants.Business_Location).Format("2 Jan 2006")
}

// feeStatus is where a month stands: no fee set and nothing paid is no fee, nothing paid
// is pending, less than a fee that is set is partial, anything else is paid. Pending and
// partial are exactly the months with something outstanding. Disputed payments are
// never counted in paid. feeRosterSelect says the same in SQL, the two have to agree.
func feeStatus(fee, paid int64) string {
	switch {
	case fee == 0 && paid == 0:
		return constants.Fee_Month_No_Fee
	case paid == 0:
		return constants.Fee_Month_Pending
	case fee > 0 && paid < fee:
		return constants.Fee_Month_Partial
	default:
		return constants.Fee_Month_Paid
	}
}

func feeAmounts(fee, confirmed, claimed, disputed int64) FeeAmounts {
	paid := confirmed + claimed

	var outstanding int64
	if fee > paid {
		outstanding = fee - paid
	}

	return FeeAmounts{
		Fee:         fee,
		Paid:        paid,
		Confirmed:   confirmed,
		Unconfirmed: claimed,
		Disputed:    disputed,
		Outstanding: outstanding,
		Status:      feeStatus(fee, paid),
	}
}

func feeNotice(passengerId, title, message, month, paymentId string) notice {
	item := passengerNotice(passengerId, constants.NOTIFICATION_TYPE_PICKDROP_FEE, title, message)
	item.Data = map[string]string{constants.NOTIFICATION_KEY_MONTH: month}
	if paymentId != "" {
		item.Data[constants.NOTIFICATION_KEY_PAYMENT_ID] = paymentId
	}

	return item
}

// memberDuring keeps the memberships that were in force at some point between start
// and end: approved before the end, and not ended before the start.
func memberDuring(query *gorm.DB, start, end time.Time) *gorm.DB {
	return query.Where("status IN ?", memberStatuses).
		Where("decided_at IS NOT NULL").
		Where("decided_at < ?", end).
		Where("(ended_at IS NULL OR ended_at >= ?)", start)
}

// checkFeeMonth refuses a month the passenger did not belong to the service in. A
// current member can also pay the month after this one, ahead of time, which needs no
// rule of its own: their membership is still open then.
func checkFeeMonth(tx *gorm.DB, serviceId, passengerId, name, month string) error {
	if limit := addMonths(currentMonth(), 1); month > limit {
		return utils.Refuse(fmt.Sprintf(constants.Fee_Month_Too_Far, monthLabel(limit)))
	}

	start := monthStart(month)

	var count int64
	if err := memberDuring(tx.Model(&postgress.PickDropPassenger{}), start, start.AddDate(0, 1, 0)).
		Where("service_id = ?", serviceId).
		Where("passenger_id = ?", passengerId).
		Count(&count).Error; err != nil {
		return err
	}

	if count == 0 {
		return utils.Refuse(fmt.Sprintf(constants.Fee_Month_Not_Member, name, monthLabel(month)))
	}

	return nil
}

// recordFeePayment is a passenger telling the owner they paid toward a month. It is
// written as claimed and is never changed by the passenger again. recordedBy is the
// parent when a parent pays for a sub account.
func recordFeePayment(orgCtx *gin.Context, sessionId, passengerId, recordedBy string, request FeePaymentRequest) (
	service postgress.PickDropService, paymentId string, notices []notice, err error) {
	logger.LogInfo("Request received in recordFeePayment", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		passenger, e := database.GetActiveUserAccount(tx.Statement.Context, passengerId, constants.Role_Passenger)
		if e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Passenger_Not_Found)
			}
			return e
		}

		if service, e = getActiveService(tx, request.ServiceId); e != nil {
			return e
		}

		if e = checkFeeMonth(tx, service.ID, passengerId, passenger.Name, request.Month); e != nil {
			return e
		}

		payment := postgress.PickDropFeePayment{
			ID:           database.GenerateUUID(),
			ServiceID:    service.ID,
			Month:        request.Month,
			PassengerID:  passengerId,
			Amount:       request.Amount,
			PaidAt:       request.paidAt,
			Note:         request.Note,
			Status:       constants.Fee_Status_Claimed,
			RecordedBy:   recordedBy,
			RecorderRole: constants.Payment_Recorder_Passenger,
		}

		if e = tx.Create(&payment).Error; e != nil {
			return e
		}
		paymentId = payment.ID

		item := driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_FEE, constants.NOTIFICATION_TITLE_FEE_PAID,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_FEE_PAID, passenger.Name, rupees(payment.Amount), monthLabel(payment.Month)))
		item.Data = map[string]string{constants.NOTIFICATION_KEY_MONTH: payment.Month, constants.NOTIFICATION_KEY_PAYMENT_ID: payment.ID}
		notices = append(notices, item)

		return nil
	})

	logger.LogInfo("Response returned from recordFeePayment", sessionId)

	return
}

// recordOwnerFeePayment is the owner writing down a payment a passenger made to them.
// The owner saw the money, so it is confirmed from the start.
func recordOwnerFeePayment(orgCtx *gin.Context, sessionId string, service postgress.PickDropService, ownerId string, request OwnerFeePaymentRequest) (
	paymentId string, notices []notice, err error) {
	logger.LogInfo("Request received in recordOwnerFeePayment", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		passenger, e := database.GetUserAccount(tx.Statement.Context, request.PassengerId, constants.Role_Passenger)
		if e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Passenger_Not_Found)
			}
			return e
		}

		if e = checkFeeMonth(tx, service.ID, request.PassengerId, passenger.Name, request.Month); e != nil {
			return e
		}

		now := time.Now()
		payment := postgress.PickDropFeePayment{
			ID:           database.GenerateUUID(),
			ServiceID:    service.ID,
			Month:        request.Month,
			PassengerID:  request.PassengerId,
			Amount:       request.Amount,
			PaidAt:       request.paidAt,
			Note:         request.Note,
			Status:       constants.Fee_Status_Confirmed,
			RecordedBy:   ownerId,
			RecorderRole: constants.Payment_Recorder_Owner,
			DecidedBy:    ownerId,
			DecidedAt:    &now,
		}

		if e = tx.Create(&payment).Error; e != nil {
			return e
		}
		paymentId = payment.ID

		notices = append(notices, feeNotice(payment.PassengerID, constants.NOTIFICATION_TITLE_FEE_RECORDED,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_FEE_RECORDED, service.Name, rupees(payment.Amount), monthLabel(payment.Month)),
			payment.Month, payment.ID))

		return nil
	})

	logger.LogInfo("Response returned from recordOwnerFeePayment", sessionId)

	return
}

// decideFeePayment confirms or disputes one payment of the owner's service. A claim
// can go either way, a disputed payment can still be confirmed when the money turns
// up, and a confirmed one is final.
func decideFeePayment(orgCtx *gin.Context, service postgress.PickDropService, ownerId string, decision FeeDecision) (notices []notice, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var payment postgress.PickDropFeePayment
		if e := forUpdate(tx).Where("id = ?", decision.PaymentId).Where("service_id = ?", service.ID).First(&payment).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Payment_Not_Found)
			}
			return e
		}

		if payment.Status == constants.Fee_Status_Withdrawn {
			return utils.Refuse(constants.Payment_Withdrawn)
		}

		status := constants.Fee_Status_Confirmed
		title := constants.NOTIFICATION_TITLE_FEE_CONFIRMED
		message := constants.NOTIFICATION_MESSAGE_FEE_CONFIRMED

		switch decision.Action {
		case constants.Fee_Action_Confirm:
			if payment.Status == constants.Fee_Status_Confirmed {
				return utils.Refuse(fmt.Sprintf(constants.Payment_Already_Decided, payment.Status))
			}
		default:
			if payment.Status != constants.Fee_Status_Claimed {
				return utils.Refuse(fmt.Sprintf(constants.Payment_Already_Decided, payment.Status))
			}

			status = constants.Fee_Status_Disputed
			title = constants.NOTIFICATION_TITLE_FEE_DISPUTED
			message = constants.NOTIFICATION_MESSAGE_FEE_DISPUTED
		}

		now := time.Now()
		if e := tx.Model(&postgress.PickDropFeePayment{}).Where("id = ?", payment.ID).Updates(map[string]interface{}{
			"status":        status,
			"decided_by":    ownerId,
			"decided_at":    &now,
			"decision_note": decision.Note,
		}).Error; e != nil {
			return e
		}

		message = fmt.Sprintf(message, service.Name, rupees(payment.Amount), monthLabel(payment.Month))
		if decision.Note != "" {
			message += " " + decision.Note
		}

		notices = append(notices, feeNotice(payment.PassengerID, title, message, payment.Month, payment.ID))

		return nil
	})

	return
}

// withdrawFeePayment is a passenger taking back a payment they said they made, while
// it is still claimed and the owner has not answered it. Once the owner confirms or
// disputes it, it stays; one the owner wrote down was confirmed from the start. The
// row stays, withdrawn, and the owner is told.
func withdrawFeePayment(orgCtx *gin.Context, sessionId, passengerId, paymentId string) (
	service postgress.PickDropService, notices []notice, err error) {
	logger.LogInfo("Request received in withdrawFeePayment", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var payment postgress.PickDropFeePayment
		if e := forUpdate(tx).Where("id = ?", paymentId).Where("passenger_id = ?", passengerId).First(&payment).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Payment_Not_Found)
			}
			return e
		}

		switch payment.Status {
		case constants.Fee_Status_Withdrawn:
			return utils.Refuse(constants.Payment_Withdrawn)
		case constants.Fee_Status_Claimed:
		default:
			return utils.Refuse(fmt.Sprintf(constants.Payment_Not_Withdrawable, payment.Status))
		}

		if e := tx.Model(&postgress.PickDropFeePayment{}).Where("id = ?", payment.ID).
			Update("status", constants.Fee_Status_Withdrawn).Error; e != nil {
			return e
		}

		if e := tx.Where("id = ?", payment.ServiceID).First(&service).Error; e != nil {
			return e
		}

		passenger, e := database.GetUserById(tx.Statement.Context, passengerId)
		if e != nil {
			return e
		}

		item := driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_FEE, constants.NOTIFICATION_TITLE_FEE_WITHDRAWN,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_FEE_WITHDRAWN, passenger.Name, rupees(payment.Amount), monthLabel(payment.Month)))
		item.Data = map[string]string{constants.NOTIFICATION_KEY_MONTH: payment.Month, constants.NOTIFICATION_KEY_PAYMENT_ID: payment.ID}
		notices = append(notices, item)

		return nil
	})

	logger.LogInfo("Response returned from withdrawFeePayment", sessionId)

	return
}

// setFees writes the monthly fee of several passengers from one month on, all of them
// or none. Each has to be, or have been, a passenger of the service. Setting a fee
// again from the same month replaces it.
func setFees(orgCtx *gin.Context, sessionId string, service postgress.PickDropService, ownerId string, request SetFeesRequest) (err error) {
	logger.LogInfo("Request received in setFees", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	passengerIds := make([]string, 0, len(request.Fees))
	for _, fee := range request.Fees {
		passengerIds = append(passengerIds, fee.PassengerId)
	}

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var members []string
		if e := tx.Model(&postgress.PickDropPassenger{}).
			Where("service_id = ?", service.ID).
			Where("passenger_id IN ?", passengerIds).
			Where("status IN ?", memberStatuses).
			Where("decided_at IS NOT NULL").
			Distinct().
			Pluck("passenger_id", &members).Error; e != nil {
			return e
		}

		known := make(map[string]bool, len(members))
		for _, id := range members {
			known[id] = true
		}

		for _, id := range passengerIds {
			if !known[id] {
				name := id
				if user, e := database.GetUserById(tx.Statement.Context, id); e == nil {
					name = user.Name
				}

				return utils.Refuse(fmt.Sprintf(constants.Fee_Passenger_Never_Member, name))
			}
		}

		now := time.Now()
		rows := make([]postgress.PickDropPassengerFee, 0, len(request.Fees))
		for _, fee := range request.Fees {
			rows = append(rows, postgress.PickDropPassengerFee{
				ID:          database.GenerateUUID(),
				ServiceID:   service.ID,
				PassengerID: fee.PassengerId,
				FromMonth:   request.FromMonth,
				Amount:      fee.Amount,
				SetBy:       ownerId,
				CreatedAt:   now,
				UpdatedAt:   now,
			})
		}

		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "service_id"}, {Name: "passenger_id"}, {Name: "from_month"}},
			DoUpdates: clause.AssignmentColumns([]string{"amount", "set_by", "updated_at"}),
		}).Create(&rows).Error
	})

	logger.LogInfo("Response returned from setFees", sessionId)

	return
}

// feeRosterSelect is one month of a service as one query: everybody who belonged to
// it at any point of the month and anybody who paid toward the month, each with the
// fee in force that month and what they paid, split by where each payment stands. A
// passenger deleted since keeps their archived name. status follows feeStatus. A
// withdrawn payment counts nowhere, as if it had never been made.
const feeRosterSelect = `
	WITH roster AS (
		SELECT passenger_id FROM pick_drop_passengers
		WHERE service_id = @service
		  AND status IN @members
		  AND decided_at IS NOT NULL
		  AND decided_at < @end
		  AND (ended_at IS NULL OR ended_at >= @start)
		UNION
		SELECT passenger_id FROM pick_drop_fee_payments
		WHERE service_id = @service AND month = @month AND status <> @withdrawn
	),
	fees AS (
		SELECT DISTINCT ON (passenger_id) passenger_id, amount
		FROM pick_drop_passenger_fees
		WHERE service_id = @service AND from_month <= @month
		ORDER BY passenger_id, from_month DESC
	),
	paid AS (
		SELECT passenger_id,
			COALESCE(SUM(amount) FILTER (WHERE status = @confirmed), 0) AS confirmed_amount,
			COALESCE(SUM(amount) FILTER (WHERE status = @claimed), 0) AS claimed_amount,
			COALESCE(SUM(amount) FILTER (WHERE status = @disputed), 0) AS disputed_amount,
			COUNT(*) FILTER (WHERE status = @claimed) AS awaiting_count,
			MAX(paid_at) FILTER (WHERE status <> @disputed) AS last_paid_at
		FROM pick_drop_fee_payments
		WHERE service_id = @service AND month = @month AND status <> @withdrawn
		GROUP BY passenger_id
	),
	amounts AS (
		SELECT
			roster.passenger_id,
			COALESCE(passengers.name, del_passengers.name, '') AS passenger_name,
			COALESCE(passengers.mobile, passenger_parents.mobile, '') AS passenger_mobile,
			passengers.id IS NULL AS is_deleted,
			COALESCE(fees.amount, 0) AS fee,
			COALESCE(paid.confirmed_amount, 0) AS confirmed_amount,
			COALESCE(paid.claimed_amount, 0) AS claimed_amount,
			COALESCE(paid.disputed_amount, 0) AS disputed_amount,
			COALESCE(paid.awaiting_count, 0) AS awaiting_count,
			paid.last_paid_at
		FROM roster
		LEFT JOIN fees ON fees.passenger_id = roster.passenger_id
		LEFT JOIN paid ON paid.passenger_id = roster.passenger_id
		LEFT JOIN users AS passengers ON passengers.id = roster.passenger_id
		LEFT JOIN users AS passenger_parents ON passenger_parents.id = passengers.parent_id
		LEFT JOIN del_users AS del_passengers ON del_passengers.id = roster.passenger_id
	)
	SELECT amounts.*,
		CASE
			WHEN fee = 0 AND confirmed_amount + claimed_amount = 0 THEN @noFee
			WHEN confirmed_amount + claimed_amount = 0 THEN @pending
			WHEN fee > 0 AND confirmed_amount + claimed_amount < fee THEN @partial
			ELSE @paid
		END AS status
	FROM amounts`

func feeRosterParams(serviceId string, filter FeeRosterFilter) map[string]interface{} {
	start := monthStart(filter.Month)

	return map[string]interface{}{
		"service":   serviceId,
		"month":     filter.Month,
		"start":     start,
		"end":       start.AddDate(0, 1, 0),
		"members":   memberStatuses,
		"confirmed": constants.Fee_Status_Confirmed,
		"claimed":   constants.Fee_Status_Claimed,
		"disputed":  constants.Fee_Status_Disputed,
		"withdrawn": constants.Fee_Status_Withdrawn,
		"paid":      constants.Fee_Month_Paid,
		"partial":   constants.Fee_Month_Partial,
		"pending":   constants.Fee_Month_Pending,
		"noFee":     constants.Fee_Month_No_Fee,
		"status":    filter.Status,
		"search":    utils.LikeTerm(filter.Search),
	}
}

// feeRosterMatch is the condition the filter puts on a month's rows.
func feeRosterMatch(filter FeeRosterFilter) string {
	match := "TRUE"

	switch filter.Status {
	case constants.Fee_Month_Unconfirmed:
		match = "awaiting_count > 0"
	case constants.Fee_Month_Paid, constants.Fee_Month_Partial, constants.Fee_Month_Pending, constants.Fee_Month_No_Fee:
		match = "status = @status"
	}

	if filter.Search != "" {
		match += " AND passenger_name ILIKE @search"
	}

	return match
}

// getFeeRoster reads one page of a month, the totals of the whole month and, in one
// more query, every payment toward the month of the passengers on the page.
func getFeeRoster(orgCtx *gin.Context, serviceId string, filter FeeRosterFilter, page int) (
	rows []postgress.FeeRosterDetails, payments []postgress.FeePaymentDetails, totals feeRosterTotalsRow, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	params := feeRosterParams(serviceId, filter)
	params["limit"] = limit
	params["offset"] = offset
	match := feeRosterMatch(filter)

	if totals, err = getFeeRosterTotals(db, params, match); err != nil {
		return
	}

	if err = db.Raw(`SELECT * FROM (`+feeRosterSelect+`) AS months WHERE `+match+`
		ORDER BY passenger_name, passenger_id LIMIT @limit OFFSET @offset`, params).Scan(&rows).Error; err != nil {
		return
	}

	passengerIds := make([]string, 0, len(rows))
	for _, row := range rows {
		passengerIds = append(passengerIds, row.PassengerID)
	}

	payments, err = getFeePayments(db, serviceId, passengerIds, []string{filter.Month})

	return
}

// getFeeRosterTotals adds up a whole month of a service, how many passengers stand
// where and what was expected, paid and is still owed. matching counts the rows the
// filter's condition leaves, TRUE when there is no filter.
func getFeeRosterTotals(db *gorm.DB, params map[string]interface{}, match string) (totals feeRosterTotalsRow, err error) {
	err = db.Raw(`
		SELECT
			COUNT(*) AS passengers,
			COUNT(*) FILTER (WHERE `+match+`) AS matching,
			COUNT(*) FILTER (WHERE status = @paid) AS paid,
			COUNT(*) FILTER (WHERE status = @partial) AS partial,
			COUNT(*) FILTER (WHERE status = @pending) AS pending,
			COUNT(*) FILTER (WHERE status = @noFee) AS no_fee,
			COUNT(*) FILTER (WHERE awaiting_count > 0) AS unconfirmed,
			COALESCE(SUM(fee), 0) AS expected,
			COALESCE(SUM(confirmed_amount), 0) AS confirmed,
			COALESCE(SUM(claimed_amount), 0) AS claimed,
			COALESCE(SUM(GREATEST(fee - confirmed_amount - claimed_amount, 0)), 0) AS outstanding,
			COUNT(*) FILTER (WHERE fee - confirmed_amount - claimed_amount > 0) AS owing
		FROM (`+feeRosterSelect+`) AS months`, params).Scan(&totals).Error

	return
}

// getFeePayments reads the payments of some passengers toward some months, oldest
// first, each with the name of whoever wrote it down. Withdrawn ones are left out.
func getFeePayments(db *gorm.DB, serviceId string, passengerIds, months []string) (payments []postgress.FeePaymentDetails, err error) {
	if len(passengerIds) == 0 || len(months) == 0 {
		return
	}

	err = db.Table("pick_drop_fee_payments").
		Joins("LEFT JOIN users AS recorders ON recorders.id = pick_drop_fee_payments.recorded_by").
		Joins("LEFT JOIN del_users AS del_recorders ON del_recorders.id = pick_drop_fee_payments.recorded_by").
		Select(`
			pick_drop_fee_payments.id,
			pick_drop_fee_payments.service_id,
			pick_drop_fee_payments.month,
			pick_drop_fee_payments.passenger_id,
			pick_drop_fee_payments.amount,
			pick_drop_fee_payments.paid_at,
			pick_drop_fee_payments.note,
			pick_drop_fee_payments.status,
			pick_drop_fee_payments.recorded_by,
			pick_drop_fee_payments.recorder_role,
			COALESCE(recorders.name, del_recorders.name, '') AS recorder_name,
			pick_drop_fee_payments.decided_at,
			pick_drop_fee_payments.decision_note,
			pick_drop_fee_payments.created_at`).
		Where("pick_drop_fee_payments.service_id = ?", serviceId).
		Where("pick_drop_fee_payments.passenger_id IN ?", passengerIds).
		Where("pick_drop_fee_payments.month IN ?", months).
		Where("pick_drop_fee_payments.status <> ?", constants.Fee_Status_Withdrawn).
		Order("pick_drop_fee_payments.paid_at, pick_drop_fee_payments.created_at").
		Find(&payments).Error

	return
}

// remindFees pushes every passenger still owing for a month, partly or wholly, once in
// a while at most. Passengers deleted since are left alone. The cooldown is taken
// before anything is read, so two taps cannot both go through, and given back when
// the reminder could not be worked out.
func remindFees(orgCtx *gin.Context, sessionId string, service postgress.PickDropService, month string) (notices []notice, err error) {
	logger.LogInfo("Request received in remindFees", sessionId)

	key := feeReminderKey(service.ID, month)
	count, err := redis.IncrementWithTTL(database.DatabaseConn.RedisConn, key, constants.Fee_Reminder_Cooldown_Hours*time.Hour)
	if err != nil {
		return
	}

	if count > 1 {
		err = utils.Refuse(fmt.Sprintf(constants.Fee_Reminder_Too_Soon, monthLabel(month), constants.Fee_Reminder_Cooldown_Hours))
		return
	}

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	params := feeRosterParams(service.ID, FeeRosterFilter{Month: month})

	var rows []postgress.FeeRosterDetails
	if err = database.DatabaseConn.Postgres.WithContext(ctx).Raw(`SELECT * FROM (`+feeRosterSelect+`) AS months
		WHERE status IN (@pending, @partial) AND NOT is_deleted`, params).Scan(&rows).Error; err != nil {
		if e := redis.DeleteRedisValue(database.DatabaseConn.RedisConn, key); e != nil {
			logger.LogError(sessionId, e)
		}
		return
	}

	for _, row := range rows {
		message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_FEE_REMINDER, service.Name, monthLabel(month))
		if amounts := feeAmounts(row.Fee, row.ConfirmedAmount, row.ClaimedAmount, row.DisputedAmount); amounts.Outstanding > 0 {
			message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_FEE_REMINDER_PARTIAL, rupees(amounts.Outstanding), service.Name, monthLabel(month))
		}

		notices = append(notices, feeNotice(row.PassengerID, constants.NOTIFICATION_TITLE_FEE_REMINDER, message, month, ""))
	}

	logger.LogInfo("Response returned from remindFees", sessionId)

	return
}

// getPassengerFees reads one passenger's months in a service, newest first: every
// month they belonged to it up to this one, and every month paid toward, the month
// ahead included. Months are few, a dozen a year, so all of them are worked out for
// the summary and only the page's payments are read. neverMember is the refusal for
// somebody with neither a membership nor a payment there.
func getPassengerFees(orgCtx *gin.Context, service postgress.PickDropService, passengerId, neverMember string, page int) (data passengerFeesData, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	data.Service = service
	data.Passenger = passengerId

	var memberships []postgress.PickDropPassenger
	if err = db.Where("service_id = ?", service.ID).
		Where("passenger_id = ?", passengerId).
		Where("status IN ?", memberStatuses).
		Where("decided_at IS NOT NULL").
		Find(&memberships).Error; err != nil {
		return
	}

	var paidMonths []feeMonthRow
	if err = db.Raw(`
		SELECT month,
			COALESCE(SUM(amount) FILTER (WHERE status = @confirmed), 0) AS confirmed,
			COALESCE(SUM(amount) FILTER (WHERE status = @claimed), 0) AS claimed,
			COALESCE(SUM(amount) FILTER (WHERE status = @disputed), 0) AS disputed
		FROM pick_drop_fee_payments
		WHERE service_id = @service AND passenger_id = @passenger AND status <> @withdrawn
		GROUP BY month`, map[string]interface{}{
		"service":   service.ID,
		"passenger": passengerId,
		"confirmed": constants.Fee_Status_Confirmed,
		"claimed":   constants.Fee_Status_Claimed,
		"disputed":  constants.Fee_Status_Disputed,
		"withdrawn": constants.Fee_Status_Withdrawn,
	}).Scan(&paidMonths).Error; err != nil {
		return
	}

	if len(memberships) == 0 && len(paidMonths) == 0 {
		err = utils.Refuse(neverMember)
		return
	}

	var fees []postgress.PickDropPassengerFee
	if err = db.Where("service_id = ?", service.ID).
		Where("passenger_id = ?", passengerId).
		Order("from_month").
		Find(&fees).Error; err != nil {
		return
	}

	if err = db.Raw(`SELECT COALESCE((SELECT name FROM users WHERE id = ?), (SELECT name FROM del_users WHERE id = ?), '')`,
		passengerId, passengerId).Scan(&data.Name).Error; err != nil {
		return
	}

	now := currentMonth()
	months := map[string]*feeMonth{}
	for _, membership := range memberships {
		last := now
		if membership.EndedAt != nil && monthOf(*membership.EndedAt) < now {
			last = monthOf(*membership.EndedAt)
		}

		for month := monthOf(*membership.DecidedAt); month <= last; month = addMonths(month, 1) {
			months[month] = &feeMonth{Month: month}
		}
	}

	for _, row := range paidMonths {
		if months[row.Month] == nil {
			months[row.Month] = &feeMonth{Month: row.Month}
		}
		months[row.Month].Confirmed = row.Confirmed
		months[row.Month].Claimed = row.Claimed
		months[row.Month].Disputed = row.Disputed
	}

	for _, month := range months {
		// fees come oldest first, the last one starting by this month is in force
		for _, fee := range fees {
			if fee.FromMonth > month.Month {
				break
			}
			month.Fee = fee.Amount
		}

		data.Months = append(data.Months, *month)
	}

	sort.Slice(data.Months, func(i, j int) bool { return data.Months[i].Month > data.Months[j].Month })

	data.TotalRows = int64(len(data.Months))
	if offset < len(data.Months) {
		data.Page = data.Months[offset:min(offset+limit, len(data.Months))]
	}

	pageMonths := make([]string, 0, len(data.Page))
	for _, month := range data.Page {
		pageMonths = append(pageMonths, month.Month)
	}

	data.Payments, err = getFeePayments(db, service.ID, []string{passengerId}, pageMonths)

	return
}

// getPassengerService finds a service a passenger reads their fees in: any service,
// in any state, since what was paid to one that has closed stays readable.
func getPassengerService(orgCtx *gin.Context, serviceId string) (service postgress.PickDropService, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Where("id = ?", serviceId).First(&service).Error
	if isNotFound(err) {
		err = utils.Refuse(constants.Service_Not_Found)
	}

	return
}

// recordDriverPayment is the owner writing down a payment they made to a driver who
// is, or was, a driver of their service.
func recordDriverPayment(orgCtx *gin.Context, sessionId string, service postgress.PickDropService, ownerId string, request DriverPaymentRequest) (
	paymentId string, notices []notice, err error) {
	logger.LogInfo("Request received in recordDriverPayment", sessionId)

	if request.DriverId == ownerId {
		err = utils.Refuse(constants.Payment_To_Self)
		return
	}

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if _, err = database.GetUserAccount(ctx, request.DriverId, constants.Role_Driver); err != nil {
		if isNotFound(err) {
			err = utils.Refuse(constants.Driver_Not_Found)
		}
		return
	}

	var count int64
	if err = db.Model(&postgress.PickDropDriver{}).
		Where("service_id = ?", service.ID).
		Where("driver_id = ?", request.DriverId).
		Where("status IN ?", memberStatuses).
		Where("decided_at IS NOT NULL").
		Count(&count).Error; err != nil {
		return
	}

	if count == 0 {
		err = utils.Refuse(constants.Payment_Driver_Not_Member)
		return
	}

	payment := postgress.PickDropDriverPayment{
		ID:              database.GenerateUUID(),
		ServiceID:       service.ID,
		DriverID:        request.DriverId,
		Amount:          request.Amount,
		PaidAt:          request.paidAt,
		Note:            request.Note,
		RecordedBy:      ownerId,
		Acknowledgement: constants.Payment_Ack_Pending,
	}

	if err = db.Create(&payment).Error; err != nil {
		return
	}
	paymentId = payment.ID

	item := driverNotice(payment.DriverID, constants.NOTIFICATION_TYPE_PICKDROP_DRIVER_PAYMENT, constants.NOTIFICATION_TITLE_DRIVER_PAID,
		fmt.Sprintf(constants.NOTIFICATION_MESSAGE_DRIVER_PAID, service.Name, rupees(payment.Amount), paidOnLabel(payment.PaidAt)))
	item.Data = map[string]string{constants.NOTIFICATION_KEY_PAYMENT_ID: payment.ID}
	notices = append(notices, item)

	logger.LogInfo("Response returned from recordDriverPayment", sessionId)

	return
}

// getDriverPayments reads one page of driver payments, of one service for its owner or
// of one driver across every service they were paid by, and the totals of everything
// the filter leaves. Withdrawn ones are left out.
func getDriverPayments(orgCtx *gin.Context, serviceId, driverId string, filter DriverPaymentFilter, page int) (
	rows []postgress.DriverPaymentDetails, totals driverPaymentTotalsRow, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("pick_drop_driver_payments").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = pick_drop_driver_payments.service_id").
		Joins("LEFT JOIN users AS drivers ON drivers.id = pick_drop_driver_payments.driver_id").
		Joins("LEFT JOIN del_users AS del_drivers ON del_drivers.id = pick_drop_driver_payments.driver_id").
		Where("pick_drop_driver_payments.acknowledgement <> ?", constants.Payment_Ack_Withdrawn)

	if serviceId != "" {
		query = query.Where("pick_drop_driver_payments.service_id = ?", serviceId)
	}

	if driverId != "" {
		query = query.Where("pick_drop_driver_payments.driver_id = ?", driverId)
	}

	if filter.Acknowledgement != constants.Payment_Ack_All {
		query = query.Where("pick_drop_driver_payments.acknowledgement = ?", filter.Acknowledgement)
	}

	if filter.StartDate != "" {
		start, _ := utils.ParseBusinessDate(filter.StartDate, "start date")
		query = query.Where("pick_drop_driver_payments.paid_at >= ?", start)
	}

	if filter.EndDate != "" {
		end, _ := utils.ParseBusinessDate(filter.EndDate, "end date")
		query = query.Where("pick_drop_driver_payments.paid_at < ?", end.AddDate(0, 0, 1))
	}

	if err = query.Session(&gorm.Session{}).Select(`
		COUNT(*) AS payments,
		COALESCE(SUM(pick_drop_driver_payments.amount), 0) AS total,
		COALESCE(SUM(pick_drop_driver_payments.amount) FILTER (WHERE pick_drop_driver_payments.acknowledgement = ?), 0) AS received,
		COALESCE(SUM(pick_drop_driver_payments.amount) FILTER (WHERE pick_drop_driver_payments.acknowledgement = ?), 0) AS not_received,
		COALESCE(SUM(pick_drop_driver_payments.amount) FILTER (WHERE pick_drop_driver_payments.acknowledgement = ?), 0) AS pending`,
		constants.Payment_Ack_Received, constants.Payment_Ack_Not_Received, constants.Payment_Ack_Pending).
		Scan(&totals).Error; err != nil {
		return
	}

	err = query.Select(`
			pick_drop_driver_payments.id,
			pick_drop_driver_payments.service_id,
			COALESCE(pick_drop_services.name, '') AS service_name,
			pick_drop_driver_payments.driver_id,
			COALESCE(drivers.name, del_drivers.name, '') AS driver_name,
			COALESCE(drivers.mobile, '') AS driver_mobile,
			pick_drop_driver_payments.amount,
			pick_drop_driver_payments.paid_at,
			pick_drop_driver_payments.note,
			pick_drop_driver_payments.acknowledgement,
			pick_drop_driver_payments.acknowledged_at,
			pick_drop_driver_payments.acknowledgement_note,
			pick_drop_driver_payments.created_at`).
		Order("pick_drop_driver_payments.paid_at DESC, pick_drop_driver_payments.created_at DESC, pick_drop_driver_payments.id").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error

	return
}

// acknowledgePayment is a driver saying whether a payment the owner recorded reached
// them. Not received can turn into received when the money turns up, received is
// final, and saying the same thing twice is refused rather than pushing the owner again.
func acknowledgePayment(orgCtx *gin.Context, sessionId, driverId string, request AcknowledgePaymentRequest) (
	service postgress.PickDropService, notices []notice, err error) {
	logger.LogInfo("Request received in acknowledgePayment", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var payment postgress.PickDropDriverPayment
		if e := forUpdate(tx).Where("id = ?", request.PaymentId).Where("driver_id = ?", driverId).First(&payment).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Payment_Not_Found)
			}
			return e
		}

		switch payment.Acknowledgement {
		case constants.Payment_Ack_Withdrawn:
			return utils.Refuse(constants.Payment_Withdrawn)
		case constants.Payment_Ack_Received:
			return utils.Refuse(constants.Payment_Already_Received)
		case constants.Payment_Ack_Not_Received:
			if request.Acknowledgement == constants.Payment_Ack_Not_Received {
				return utils.Refuse(constants.Payment_Already_Missing)
			}
		}

		now := time.Now()
		if e := tx.Model(&postgress.PickDropDriverPayment{}).Where("id = ?", payment.ID).Updates(map[string]interface{}{
			"acknowledgement":      request.Acknowledgement,
			"acknowledged_at":      &now,
			"acknowledgement_note": request.Note,
		}).Error; e != nil {
			return e
		}

		if e := tx.Where("id = ?", payment.ServiceID).First(&service).Error; e != nil {
			return e
		}

		driver, e := database.GetUserById(tx.Statement.Context, driverId)
		if e != nil {
			return e
		}

		title := constants.NOTIFICATION_TITLE_PAYMENT_RECEIVED
		message := constants.NOTIFICATION_MESSAGE_PAYMENT_RECEIVED
		if request.Acknowledgement == constants.Payment_Ack_Not_Received {
			title = constants.NOTIFICATION_TITLE_PAYMENT_MISSING
			message = constants.NOTIFICATION_MESSAGE_PAYMENT_MISSING
		}

		message = fmt.Sprintf(message, driver.Name, rupees(payment.Amount), paidOnLabel(payment.PaidAt))
		if request.Note != "" {
			message += " " + request.Note
		}

		item := driverNotice(service.OwnerDriverID, constants.NOTIFICATION_TYPE_PICKDROP_DRIVER_PAYMENT, title, message)
		item.Data = map[string]string{constants.NOTIFICATION_KEY_PAYMENT_ID: payment.ID}
		notices = append(notices, item)

		return nil
	})

	logger.LogInfo("Response returned from acknowledgePayment", sessionId)

	return
}

// withdrawDriverPayment is the owner taking back a payment they recorded to a driver,
// while the driver has not answered it. Once the driver says received or not received,
// it stays. The row stays, withdrawn, and the driver is told.
func withdrawDriverPayment(orgCtx *gin.Context, sessionId, ownerId, paymentId string) (
	service postgress.PickDropService, notices []notice, err error) {
	logger.LogInfo("Request received in withdrawDriverPayment", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var payment postgress.PickDropDriverPayment
		if e := forUpdate(tx).Where("id = ?", paymentId).Where("recorded_by = ?", ownerId).First(&payment).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Payment_Not_Found)
			}
			return e
		}

		switch payment.Acknowledgement {
		case constants.Payment_Ack_Withdrawn:
			return utils.Refuse(constants.Payment_Withdrawn)
		case constants.Payment_Ack_Received:
			return utils.Refuse(fmt.Sprintf(constants.Payment_Not_Withdrawable, "received"))
		case constants.Payment_Ack_Not_Received:
			return utils.Refuse(fmt.Sprintf(constants.Payment_Not_Withdrawable, "marked not received"))
		}

		if e := tx.Model(&postgress.PickDropDriverPayment{}).Where("id = ?", payment.ID).
			Update("acknowledgement", constants.Payment_Ack_Withdrawn).Error; e != nil {
			return e
		}

		if e := tx.Where("id = ?", payment.ServiceID).First(&service).Error; e != nil {
			return e
		}

		item := driverNotice(payment.DriverID, constants.NOTIFICATION_TYPE_PICKDROP_DRIVER_PAYMENT, constants.NOTIFICATION_TITLE_PAYMENT_WITHDRAWN,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_PAYMENT_WITHDRAWN, service.Name, rupees(payment.Amount), paidOnLabel(payment.PaidAt)))
		item.Data = map[string]string{constants.NOTIFICATION_KEY_PAYMENT_ID: payment.ID}
		notices = append(notices, item)

		return nil
	})

	logger.LogInfo("Response returned from withdrawDriverPayment", sessionId)

	return
}

// getOwnerDashboard reads everything the owner's dashboard shows: the members, then
// every other count in one query, this month's fees through the same roster the Fees
// screen adds up, the trips under way and the next one to start.
func getOwnerDashboard(orgCtx *gin.Context, service postgress.PickDropService) (data ownerDashboardData, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	now := database.BusinessNow()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, constants.Business_Location)

	data.Service = service
	data.Today = now.Format(constants.Date_Layout)
	data.Month = now.Format(constants.Month_Layout)
	nowMinute := now.Format(constants.Minute_Datetime_Layout)

	if data.Members, err = getServiceCounts(db, service.ID); err != nil {
		return
	}

	if err = db.Raw(`
		SELECT
			(SELECT COUNT(*) FROM pick_drop_drivers WHERE service_id = @service AND status = @pending) AS pending_drivers,
			(SELECT COUNT(*) FROM pick_drop_vehicles WHERE service_id = @service AND status = @pending) AS pending_vehicles,
			(SELECT COUNT(*) FROM pick_drop_passengers WHERE service_id = @service AND status = @pending) AS pending_passengers,
			(SELECT COALESCE(SUM(seat_capacity), 0) FROM shifts WHERE service_id = @service AND status = @active) AS seat_capacity,
			(SELECT COALESCE(SUM(occupied_seats), 0) FROM shifts WHERE service_id = @service AND status = @active) AS occupied_seats,
			(SELECT COUNT(*) FROM shift_occurrences WHERE service_id = @service AND occurrence_date = @today) AS trips_today,
			(SELECT COUNT(*) FROM shift_occurrences WHERE service_id = @service AND occurrence_date = @today
				AND status = @scheduled) AS scheduled_today,
			(SELECT COUNT(*) FROM shift_occurrences WHERE service_id = @service AND occurrence_date = @today
				AND status = @scheduled AND starts_at <= @now) AS not_started_today,
			(SELECT COUNT(*) FROM shift_occurrences WHERE service_id = @service AND occurrence_date = @today
				AND status = @inTransit) AS in_transit_today,
			(SELECT COUNT(*) FROM shift_occurrences WHERE service_id = @service AND occurrence_date = @today
				AND status = @completed) AS completed_today,
			(SELECT COUNT(*) FROM shift_occurrences WHERE service_id = @service AND occurrence_date = @today
				AND status = @missed) AS missed_today,
			(SELECT COUNT(DISTINCT shift_attendances.passenger_id) FROM shift_attendances JOIN shift_occurrences ON shift_occurrences.id = shift_attendances.occurrence_id
				WHERE shift_occurrences.service_id = @service AND shift_occurrences.occurrence_date = @today
				AND shift_attendances.status = @present) AS passengers_travelling,
			(SELECT COUNT(DISTINCT shift_attendances.passenger_id) FROM shift_attendances JOIN shift_occurrences ON shift_occurrences.id = shift_attendances.occurrence_id
				WHERE shift_occurrences.service_id = @service AND shift_occurrences.occurrence_date = @today
				AND shift_attendances.status = @absent) AS passengers_absent,
			(SELECT COUNT(*) FROM shift_occurrences WHERE service_id = @service AND status = @completed
				AND occurrence_date >= @trendStart AND occurrence_date <= @today) AS completed_recent,
			(SELECT COUNT(*) FROM shift_occurrences WHERE service_id = @service AND status = @completed AND auto_completed
				AND occurrence_date >= @trendStart AND occurrence_date <= @today) AS auto_completed_recent,
			(SELECT COUNT(*) FROM shift_occurrences WHERE service_id = @service AND status = @missed
				AND occurrence_date >= @trendStart AND occurrence_date <= @today) AS missed_recent,
			(SELECT COUNT(*) FROM pick_drop_driver_payments WHERE service_id = @service AND acknowledgement <> @withdrawn
				AND paid_at >= @monthTime AND paid_at < @nextMonthTime) AS payouts,
			(SELECT COALESCE(SUM(amount), 0) FROM pick_drop_driver_payments WHERE service_id = @service
				AND acknowledgement <> @withdrawn AND paid_at >= @monthTime AND paid_at < @nextMonthTime) AS paid_out,
			(SELECT COALESCE(SUM(amount), 0) FROM pick_drop_driver_payments WHERE service_id = @service
				AND acknowledgement = @ackReceived AND paid_at >= @monthTime AND paid_at < @nextMonthTime) AS payout_received,
			(SELECT COALESCE(SUM(amount), 0) FROM pick_drop_driver_payments WHERE service_id = @service
				AND acknowledgement = @ackNotReceived AND paid_at >= @monthTime AND paid_at < @nextMonthTime) AS payout_not_received,
			(SELECT COALESCE(SUM(amount), 0) FROM pick_drop_driver_payments WHERE service_id = @service
				AND acknowledgement = @ackPending AND paid_at >= @monthTime AND paid_at < @nextMonthTime) AS payout_pending,
			(SELECT COUNT(*) FROM pick_drop_driver_payments WHERE service_id = @service
				AND acknowledgement = @ackNotReceived) AS open_not_received,
			(SELECT COALESCE(ROUND(AVG(driver_ratings.rating)::numeric, 1), 0) FROM driver_ratings
				JOIN shift_occurrences ON shift_occurrences.id = driver_ratings.trip_id
				WHERE driver_ratings.source = @shiftSource AND shift_occurrences.service_id = @service
				AND driver_ratings.created_at >= @since) AS rating_average,
			(SELECT COUNT(*) FROM driver_ratings
				JOIN shift_occurrences ON shift_occurrences.id = driver_ratings.trip_id
				WHERE driver_ratings.source = @shiftSource AND shift_occurrences.service_id = @service
				AND driver_ratings.created_at >= @since) AS rating_count
	`, map[string]interface{}{
		"service":        service.ID,
		"pending":        constants.Membership_Status_Pending,
		"active":         constants.Shift_Status_Active,
		"today":          data.Today,
		"now":            nowMinute,
		"scheduled":      constants.Occurrence_Status_Scheduled,
		"inTransit":      constants.Occurrence_Status_In_Transit,
		"completed":      constants.Occurrence_Status_Completed,
		"missed":         constants.Occurrence_Status_Missed,
		"present":        constants.Attendance_Present,
		"absent":         constants.Attendance_Absent,
		"trendStart":     database.AddDays(data.Today, 1-constants.Dashboard_Trend_Days),
		"monthTime":      monthStart,
		"nextMonthTime":  monthStart.AddDate(0, 1, 0),
		"withdrawn":      constants.Payment_Ack_Withdrawn,
		"ackReceived":    constants.Payment_Ack_Received,
		"ackNotReceived": constants.Payment_Ack_Not_Received,
		"ackPending":     constants.Payment_Ack_Pending,
		"shiftSource":    constants.Rating_Source_Shift,
		"since":          now.AddDate(0, 0, -constants.Dashboard_Rating_Days),
	}).Scan(&data.Counts).Error; err != nil {
		return
	}

	if data.Fees, err = getFeeRosterTotals(db, feeRosterParams(service.ID, FeeRosterFilter{Month: data.Month}), "TRUE"); err != nil {
		return
	}

	if err = db.Where("service_id = ?", service.ID).
		Where("status = ?", constants.Occurrence_Status_In_Transit).
		Order("started_at, id").
		Limit(constants.Dashboard_On_The_Road).
		Find(&data.OnTheRoad).Error; err != nil {
		return
	}

	if err = db.Where("service_id = ?", service.ID).
		Where("occurrence_date = ?", data.Today).
		Where("status = ?", constants.Occurrence_Status_Scheduled).
		Where("starts_at <= ?", nowMinute).
		Order("starts_at, id").
		Limit(constants.Dashboard_On_The_Road).
		Find(&data.LateTrips).Error; err != nil {
		return
	}

	if _, e := redis.GetRedisValue(database.DatabaseConn.RedisConn, feeReminderKey(service.ID, data.Month)); e == nil {
		data.RemindedRecently = true
	}

	var next []postgress.ShiftOccurrence
	if err = db.Where("service_id = ?", service.ID).
		Where("status = ?", constants.Occurrence_Status_Scheduled).
		Where("starts_at > ?", nowMinute).
		Order("starts_at, id").
		Limit(1).
		Find(&next).Error; err != nil {
		return
	}
	if len(next) > 0 {
		data.NextTrip = &next[0]
	}

	return
}

// feeReminderKey holds the cooldown of a month's reminder for one service.
func feeReminderKey(serviceId, month string) string {
	return fmt.Sprintf("pickdrop:fee_reminder:%s:%s", serviceId, month)
}

// routeStopCount is how many stops a trip's frozen route has.
func routeStopCount(route string) int {
	var stops []struct {
		Sequence int `json:"sequence"`
	}
	if err := json.Unmarshal([]byte(route), &stops); err != nil {
		return 0
	}

	return len(stops)
}

// findOfferedAdvertisementByCode finds the advertisement a share link belongs to while
// it still exists and its service is offered.
func findOfferedAdvertisementByCode(orgCtx *gin.Context, shareCode string) (adId string, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).
		Table("pick_drop_advertisements").
		Joins("JOIN pick_drop_services ON pick_drop_services.id = pick_drop_advertisements.service_id AND pick_drop_services.status = ?", constants.Status_Active).
		Where("pick_drop_advertisements.share_code = ?", shareCode).
		Limit(1).
		Pluck("pick_drop_advertisements.id", &adId).Error

	return
}

// findOfferedServiceByCode finds the service a share link belongs to while its owner
// offers it. A disabled service finds nothing, and finds itself again if it is ever
// offered again, the code is never taken away from it.
func findOfferedServiceByCode(orgCtx *gin.Context, shareCode string) (serviceId string, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.PickDropService{}).
		Where("share_code = ?", shareCode).
		Where("status = ?", constants.Status_Active).
		Limit(1).
		Pluck("id", &serviceId).Error

	return
}
