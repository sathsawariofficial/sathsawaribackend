package shift

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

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

// vehicleOwnerNotices tells the driver who brought a vehicle what happens to it on a
// shift, unless they are the one driving it or the one making the change.
func vehicleOwnerNotices(vehicle postgress.Vehicle, driverId, actorId, notificationType, title, message string) []notice {
	if utils.IsStringEmpty(vehicle.DriverId) || vehicle.DriverId == driverId || vehicle.DriverId == actorId {
		return nil
	}

	return []notice{driverNotice(vehicle.DriverId, notificationType, title, message)}
}

func shiftData(shiftId, serviceId string) map[string]string {
	return map[string]string{
		constants.NOTIFICATION_KEY_SHIFT_ID:   shiftId,
		constants.NOTIFICATION_KEY_SERVICE_ID: serviceId,
	}
}

func sendNotices(ctx *gin.Context, sessionId string, data map[string]string, notices []notice) {
	for _, item := range notices {
		utils.SendUserNotification(ctx, sessionId, item.Type, item.UserId, item.UserType, item.Title, item.Message, data)
	}
}

func displayName(name string) string {
	if utils.IsStringEmpty(strings.TrimSpace(name)) {
		return "unnamed shift"
	}

	return name
}

var weekdayNames = []string{"", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

// scheduleLabel describes when a shift runs for a person, "Mon, Wed, Fri from
// 2026-09-14 to 2026-12-31".
func scheduleLabel(days pq.Int64Array, startDate, endDate string) string {
	sorted := database.IntsFromArray(days)
	sort.Ints(sorted)

	names := make([]string, 0, len(sorted))
	for _, day := range sorted {
		if day >= constants.Day_Of_Week_Min_Value && day <= constants.Day_Of_Week_Max_Value {
			names = append(names, weekdayNames[day])
		}
	}

	label := strings.Join(names, ", ") + " from " + startDate
	if !utils.IsStringEmpty(endDate) {
		label += " to " + endDate
	}

	return label
}

func windowOf(shift postgress.Shift) database.ShiftWindow {
	return database.ShiftWindow{
		DaysOfWeek: database.IntsFromArray(shift.DaysOfWeek),
		StartDate:  shift.StartDate,
		EndDate:    shift.EndDate,
		StartTime:  shift.StartTime,
		EndTime:    shift.EndTime,
	}
}

func detailsWindow(details postgress.ShiftDetails) database.ShiftWindow {
	return database.ShiftWindow{
		DaysOfWeek: database.IntsFromArray(details.DaysOfWeek),
		StartDate:  details.StartDate,
		EndDate:    details.EndDate,
		StartTime:  details.StartTime,
		EndTime:    details.EndTime,
	}
}

// refuseNeverRuns refuses a schedule none of whose days fall between its start and end
// date: Saturdays only, from a Monday to the Tuesday after, is a shift with no trips.
func refuseNeverRuns(window database.ShiftWindow) error {
	if _, runs := database.FirstSharedDate(window, window); !runs {
		return utils.Refuse(constants.Shift_Never_Runs)
	}

	return nil
}

func sameDays(a, b pq.Int64Array) bool {
	if len(a) != len(b) {
		return false
	}

	set := map[int64]bool{}
	for _, day := range a {
		set[day] = true
	}

	for _, day := range b {
		if !set[day] {
			return false
		}
	}

	return true
}

// routeJSON freezes a route in the exact shape occurrences are written with, so a
// route rewritten by an edit reads back the same as one written by the scheduler.
func routeJSON(locations []postgress.ShiftLocation) string {
	stops := make([]ShiftLocationDetail, 0, len(locations))
	for _, location := range locations {
		stops = append(stops, ShiftLocationDetail{
			Sequence: location.Sequence,
			Location: location.Location,
			Lat:      location.Lat,
			Lng:      location.Lng,
			Time:     location.Time,
		})
	}

	encoded, err := json.Marshal(stops)
	if err != nil {
		return "[]"
	}

	return string(encoded)
}

func locationBySequence(locations []postgress.ShiftLocation, sequence int) postgress.ShiftLocation {
	for _, location := range locations {
		if location.Sequence == sequence {
			return location
		}
	}

	return postgress.ShiftLocation{}
}

// stopAt is the stop of a frozen route with this sequence number.
func stopAt(route []ShiftLocationDetail, sequence int) ShiftLocationDetail {
	for _, stop := range route {
		if stop.Sequence == sequence {
			return stop
		}
	}

	return ShiftLocationDetail{}
}

func buildLocations(shiftId string, route []utils.RouteLocation) []postgress.ShiftLocation {
	locations := make([]postgress.ShiftLocation, 0, len(route))
	for index, location := range route {
		locations = append(locations, postgress.ShiftLocation{
			ID:       database.GenerateUUID(),
			ShiftID:  shiftId,
			Sequence: index + 1,
			Location: location.Location,
			Lat:      location.Lat,
			Lng:      location.Lng,
			Time:     location.Time,
		})
	}

	return locations
}

func passengerNames(tx *gorm.DB, passengerIds []string) (names map[string]string, err error) {
	names = map[string]string{}

	if len(passengerIds) == 0 {
		return
	}

	var rows []postgress.User
	if err = tx.Model(&postgress.User{}).Select("id, name").Where("id IN ?", passengerIds).Find(&rows).Error; err != nil {
		return
	}

	for _, row := range rows {
		names[row.ID] = row.Name
	}

	return
}

// readAccount reads somebody in a role for the sake of a message about them. Not
// finding them is not an error: the notification simply goes out without their name.
func readAccount(tx *gorm.DB, userId, role string) (account postgress.UserAccount, err error) {
	account, err = database.GetUserAccount(tx.Statement.Context, userId, role)
	if isNotFound(err) {
		err = nil
	}

	return
}

func getOwnedActiveService(tx *gorm.DB, ownerId string) (service postgress.PickDropService, err error) {
	err = tx.Where("owner_driver_id = ?", ownerId).
		Where("status = ?", constants.Status_Active).
		First(&service).Error
	if isNotFound(err) {
		err = utils.Refuse(constants.Not_Service_Owner)
	}

	return
}

// lockOwnedShift takes a shift of the caller's own service for the rest of the
// transaction. Only the owner ever changes a shift, and only one change at a time.
func lockOwnedShift(tx *gorm.DB, ownerId, shiftId string, mustBeActive bool) (shift postgress.Shift, service postgress.PickDropService, err error) {
	if service, err = getOwnedActiveService(tx, ownerId); err != nil {
		return
	}

	err = forUpdate(tx).Where("id = ?", shiftId).Where("service_id = ?", service.ID).First(&shift).Error
	if isNotFound(err) {
		err = utils.Refuse(constants.Shift_Not_Found)
		return
	}
	if err != nil {
		return
	}

	if mustBeActive && shift.Status != constants.Shift_Status_Active {
		err = utils.Refuse(fmt.Sprintf(constants.Shift_Not_Active, shift.Status))
	}

	return
}

// checkDriverEligible allows the owner themselves or an approved driver of the
// service behind the wheel, nobody else. A member who joined with vehicles only
// belongs to the service but never drives its shifts.
func checkDriverEligible(tx *gorm.DB, service postgress.PickDropService, driverId string) (driver postgress.UserAccount, err error) {
	// they have to be somebody who drives, not merely somebody with a working
	// account: an account that only ever rides gets no further than here
	driver, err = database.GetActiveUserAccount(tx.Statement.Context, driverId, constants.Role_Driver)
	if isNotFound(err) {
		err = utils.Refuse(constants.Driver_Not_In_Service)
		return
	}
	if err != nil || driverId == service.OwnerDriverID {
		return
	}

	var membership postgress.PickDropDriver
	err = tx.Where("service_id = ?", service.ID).
		Where("driver_id = ?", driverId).
		Where("status = ?", constants.Membership_Status_Approved).
		First(&membership).Error
	if isNotFound(err) {
		err = utils.Refuse(constants.Driver_Not_In_Service)
		return
	}
	if err != nil {
		return
	}

	if membership.JoinType == constants.Join_Type_Vehicles {
		err = utils.Refuse(fmt.Sprintf(constants.Driver_Vehicles_Only, driver.Name))
	}

	return
}

// checkVehicleEligible allows a vehicle approved for the service that still exists and
// has a valid seat count. A vehicle of unknown size can never be put on a shift.
func checkVehicleEligible(tx *gorm.DB, serviceId, vehicleId string) (vehicle postgress.Vehicle, err error) {
	var approvedVehicles int64
	if err = tx.Model(&postgress.PickDropVehicle{}).
		Where("service_id = ?", serviceId).
		Where("vehicle_id = ?", vehicleId).
		Where("status = ?", constants.Membership_Status_Approved).
		Count(&approvedVehicles).Error; err != nil {
		return
	}

	if approvedVehicles == 0 {
		err = utils.Refuse(constants.Vehicle_Not_In_Service)
		return
	}

	err = tx.Where("id = ?", vehicleId).Where("status = ?", constants.Status_Active).First(&vehicle).Error
	if isNotFound(err) {
		err = utils.Refuse(constants.Vehicle_Not_In_Service)
		return
	}
	if err != nil {
		return
	}

	if vehicle.NumberOfSeats < constants.Number_Of_Seats_Min_Value {
		err = utils.Refuse(fmt.Sprintf(constants.Vehicle_Seats_Missing, vehicle.VehicleNumber))
	}

	return
}

// loadEligiblePassengers loads, in one query, the passengers that are approved members
// of the service with an active account, and refuses the first one that is not.
func loadEligiblePassengers(tx *gorm.DB, serviceId string, passengerIds []string) (passengers map[string]postgress.UserAccount, err error) {
	passengers = map[string]postgress.UserAccount{}

	if len(passengerIds) == 0 {
		return
	}

	var rows []postgress.UserAccount
	if err = database.UserAccountQuery(tx, constants.Role_Passenger).
		Joins("JOIN pick_drop_passengers ON pick_drop_passengers.passenger_id = users.id AND pick_drop_passengers.service_id = ? AND pick_drop_passengers.status = ?",
			serviceId, constants.Membership_Status_Approved).
		Where("users.id IN ?", passengerIds).
		Where("users.status = ?", constants.Status_Active).
		Where("user_roles.status = ?", constants.Status_Active).
		Scan(&rows).Error; err != nil {
		return
	}

	for _, row := range rows {
		passengers[row.ID] = row
	}

	for _, passengerId := range passengerIds {
		if _, found := passengers[passengerId]; !found {
			err = utils.Refuse(fmt.Sprintf(constants.Passenger_Not_In_Service, "Passenger "+passengerId))
			return
		}
	}

	return
}

// refuseDriverAsPassenger stops the person driving a shift from also occupying one of
// its passenger seats. One account can drive and ride now, so the two lists can name
// the same person, and nothing downstream would notice: they would take a seat off
// the count and be expected at a pickup point they are already driving past.
//
// The driver is the one this shift will actually have, changed or not, so adding
// passengers to an existing shift is checked against its current driver too.
func refuseDriverAsPassenger(tx *gorm.DB, driverId string, passengerIds []string) error {
	if driverId == "" {
		return nil
	}

	for _, passengerId := range passengerIds {
		if passengerId != driverId {
			continue
		}

		name := driverId
		if account, err := database.GetUserAccount(tx.Statement.Context, driverId, constants.Role_Driver); err == nil && account.Name != "" {
			name = account.Name
		}

		return utils.Refuse(fmt.Sprintf(constants.Driver_Cannot_Ride_Own_Shift, name))
	}

	return nil
}

// checkClashes refuses the first driver, vehicle or passenger already committed to an
// overlapping shift in any service, or to a ride.
//
// Rides are checked for the passengers as well as the driver. One account can drive
// and ride, so a passenger being seated here may be the driver of a carpool ride at
// the same hour, and they cannot be in two vehicles at once whichever seat they are
// in. Only a vehicle is exempt from that widening, since a vehicle is never a
// passenger.
func checkClashes(tx *gorm.DB, window database.ShiftWindow, driverIds, vehicleIds, passengerIds []string, excludeShiftId string) error {
	shiftClashes, err := database.FindShiftClashes(tx, window, driverIds, vehicleIds, passengerIds, excludeShiftId)
	if err != nil {
		return err
	}

	for _, ids := range [][]string{driverIds, vehicleIds, passengerIds} {
		for _, id := range ids {
			if clash, found := shiftClashes[id]; found {
				return utils.Refuse(clash.Message())
			}
		}
	}

	people := append(append([]string{}, driverIds...), passengerIds...)

	rideClashes, err := database.FindRideClashes(tx, window, people, vehicleIds)
	if err != nil {
		return err
	}

	for _, ids := range [][]string{people, vehicleIds} {
		for _, id := range ids {
			if clash, found := rideClashes[id]; found {
				return utils.Refuse(clash.Message())
			}
		}
	}

	return nil
}

// createShift writes a whole shift in one transaction. Every driver, vehicle and
// passenger involved is locked first, so the clash checks that follow cannot be raced
// by another assignment of the same people, and the seat count is checked against the
// vehicle and again by the database constraint.
func createShift(orgCtx *gin.Context, sessionId, ownerId string, request CreateShiftRequest) (result, returned shiftContext, err error) {
	logger.LogInfo("Request received in createShift", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	// the shift and its way back stand or fall together
	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var e error
		if result, e = createShiftIn(tx, ownerId, request, ""); e != nil {
			return e
		}

		if request.ReturnShift == nil {
			return nil
		}

		back := returnRequest(request)
		returned, e = createShiftIn(tx, ownerId, back, result.Shift.ID)
		return e
	})

	logger.LogInfo("Response returned from createShift", sessionId)

	return
}

// returnRequest turns a shift's request into the one of its way back: same driver,
// vehicle, days, dates and kind, the return route, and every passenger at the stop
// mirroring theirs.
func returnRequest(request CreateShiftRequest) CreateShiftRequest {
	stops := len(request.ReturnShift.Locations)
	passengers := make([]ShiftPassengerInput, 0, len(request.Passengers))
	for _, passenger := range request.Passengers {
		passengers = append(passengers, ShiftPassengerInput{
			PassengerId:      passenger.PassengerId,
			LocationSequence: stops + 1 - passenger.LocationSequence,
		})
	}

	return CreateShiftRequest{
		DriverId:   request.DriverId,
		VehicleId:  request.VehicleId,
		DaysOfWeek: request.DaysOfWeek,
		StartDate:  request.StartDate,
		EndDate:    request.EndDate,
		Locations:  request.ReturnShift.Locations,
		Passengers: passengers,
		Term:       request.Term,
	}
}

// createShiftIn builds one shift inside the caller's transaction. returnOf is the shift
// it is the way back for, empty for any other.
func createShiftIn(tx *gorm.DB, ownerId string, request CreateShiftRequest, returnOf string) (result shiftContext, err error) {
	service, e := getOwnedActiveService(tx, ownerId)
	if e != nil {
		return result, e
	}

	passengerIds := make([]string, 0, len(request.Passengers))
	for _, passenger := range request.Passengers {
		passengerIds = append(passengerIds, passenger.PassengerId)
	}

	if e = database.LockShiftResources(tx, []string{request.DriverId}, []string{request.VehicleId}, passengerIds); e != nil {
		return result, e
	}

	driver, e := checkDriverEligible(tx, service, request.DriverId)
	if e != nil {
		return result, e
	}

	vehicle, e := checkVehicleEligible(tx, service.ID, request.VehicleId)
	if e != nil {
		return result, e
	}

	passengers, e := loadEligiblePassengers(tx, service.ID, passengerIds)
	if e != nil {
		return result, e
	}

	if len(passengerIds) > vehicle.NumberOfSeats {
		return result, utils.Refuse(fmt.Sprintf(constants.Vehicle_Capacity_Exceeded, vehicle.VehicleNumber, vehicle.NumberOfSeats, len(passengerIds)))
	}

	window := database.ShiftWindow{
		DaysOfWeek: request.DaysOfWeek,
		StartDate:  request.StartDate,
		EndDate:    request.EndDate,
		StartTime:  request.Locations[0].Time,
		EndTime:    request.Locations[len(request.Locations)-1].Time,
	}

	if e = refuseNeverRuns(window); e != nil {
		return result, e
	}

	if e = refuseDriverAsPassenger(tx, request.DriverId, passengerIds); e != nil {
		return result, e
	}

	if e = checkClashes(tx, window, []string{request.DriverId}, []string{request.VehicleId}, passengerIds, ""); e != nil {
		return result, e
	}

	shift := postgress.Shift{
		ID:              database.GenerateUUID(),
		ServiceID:       service.ID,
		Name:            vehicle.VehicleNumber,
		DriverID:        request.DriverId,
		VehicleID:       request.VehicleId,
		DaysOfWeek:      database.IntArray(request.DaysOfWeek),
		StartDate:       request.StartDate,
		EndDate:         request.EndDate,
		StartTime:       window.StartTime,
		EndTime:         window.EndTime,
		SeatCapacity:    vehicle.NumberOfSeats,
		OccupiedSeats:   len(passengerIds),
		Status:          constants.Shift_Status_Active,
		Term:            request.Term,
		CreatedBy:       ownerId,
		ReturnOfShiftID: returnOf,
	}

	if e = tx.Create(&shift).Error; e != nil {
		return result, e
	}

	locations := buildLocations(shift.ID, request.Locations)
	if e = tx.Create(&locations).Error; e != nil {
		return result, e
	}

	now := time.Now()
	rows := make([]postgress.ShiftPassenger, 0, len(request.Passengers))
	names := map[string]string{}

	for _, passenger := range request.Passengers {
		rows = append(rows, postgress.ShiftPassenger{
			ID:               database.GenerateUUID(),
			ShiftID:          shift.ID,
			ServiceID:        service.ID,
			PassengerID:      passenger.PassengerId,
			LocationSequence: passenger.LocationSequence,
			Status:           constants.Shift_Passenger_Active,
			AddedBy:          ownerId,
			AddedAt:          now,
		})
		names[passenger.PassengerId] = passengers[passenger.PassengerId].Name
	}

	if len(rows) > 0 {
		if e = tx.Create(&rows).Error; e != nil {
			return result, e
		}
	}

	today := database.BusinessToday()
	if e = database.MaterializeOccurrences(tx, today, database.AddDays(today, constants.Occurrence_Horizon_Days), shift.ID); e != nil {
		return result, e
	}

	result = shiftContext{
		Shift:      shift,
		Service:    service,
		Driver:     driver,
		Vehicle:    vehicle,
		Locations:  locations,
		Passengers: rows,
		Names:      names,
	}

	return result, nil
}

// updateShift edits a shift and re-runs exactly the checks the change calls for: a new
// driver or vehicle has to be eligible and free, a new vehicle has to seat everybody
// already on the shift, and a new schedule is checked for the driver, the vehicle and
// every passenger. Trips already made keep what they froze, only trips still ahead
// follow the edit.
func updateShift(orgCtx *gin.Context, sessionId, ownerId string, request UpdateShiftRequest) (before, after shiftContext, err error) {
	logger.LogInfo("Request received in updateShift", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		shift, service, e := lockOwnedShift(tx, ownerId, request.ShiftId, true)
		if e != nil {
			return e
		}

		var locations []postgress.ShiftLocation
		if e = tx.Where("shift_id = ?", shift.ID).Order("sequence ASC").Find(&locations).Error; e != nil {
			return e
		}

		var passengers []postgress.ShiftPassenger
		if e = tx.Where("shift_id = ?", shift.ID).Where("status = ?", constants.Shift_Passenger_Active).Find(&passengers).Error; e != nil {
			return e
		}

		updated := shift

		if request.DriverId != nil {
			updated.DriverID = *request.DriverId
		}

		if request.VehicleId != nil {
			updated.VehicleID = *request.VehicleId
		}

		if request.DaysOfWeek != nil {
			updated.DaysOfWeek = database.IntArray(request.DaysOfWeek)
		}

		// a start date left as it was is fine even once it lies behind us, a running
		// shift keeps its history, a new one cannot be moved into the past
		if request.StartDate != nil && *request.StartDate != shift.StartDate {
			if *request.StartDate < database.BusinessToday() {
				return utils.Refuse(constants.Shift_In_The_Past)
			}
			updated.StartDate = *request.StartDate
		}

		if request.extendOnly {
			if !shift.Term {
				return utils.Refuse(constants.Not_A_Term_Shift)
			}

			if request.EndDate == nil || *request.EndDate <= shift.EndDate {
				return utils.Refuse(fmt.Sprintf(constants.Extend_Not_Later, shift.EndDate))
			}
		}

		if request.EndDate != nil {
			updated.EndDate = *request.EndDate

			if shift.Term {
				if e = validateTermEnd(updated.EndDate); e != nil {
					return utils.Refuse(e.Error())
				}
			}
		}

		if updated.EndDate != "" && updated.EndDate < updated.StartDate {
			return utils.Refuse(fmt.Sprintf(constants.Invalid_Data, "end date, it cannot be before the start date"))
		}

		if e = refuseNeverRuns(windowOf(updated)); e != nil {
			return e
		}

		newLocations := locations
		var restops map[string]int
		if request.Locations != nil {
			newLocations = buildLocations(shift.ID, request.Locations)

			if restops, e = followStops(passengers, locations, newLocations); e != nil {
				return e
			}

			updated.StartTime = newLocations[0].Time
			updated.EndTime = newLocations[len(newLocations)-1].Time
		}

		driverChanged := updated.DriverID != shift.DriverID
		vehicleChanged := updated.VehicleID != shift.VehicleID
		scheduleChanged := !sameDays(updated.DaysOfWeek, shift.DaysOfWeek) ||
			updated.StartDate != shift.StartDate ||
			updated.EndDate != shift.EndDate ||
			updated.StartTime != shift.StartTime ||
			updated.EndTime != shift.EndTime

		passengerIds := make([]string, 0, len(passengers))
		for _, passenger := range passengers {
			passengerIds = append(passengerIds, passenger.PassengerID)
		}

		if e = database.LockShiftResources(tx, []string{updated.DriverID}, []string{updated.VehicleID}, passengerIds); e != nil {
			return e
		}

		var driver postgress.UserAccount
		if driverChanged {
			if driver, e = checkDriverEligible(tx, service, updated.DriverID); e != nil {
				return e
			}
		} else if driver, e = readAccount(tx, updated.DriverID, constants.Role_Driver); e != nil {
			return e
		}

		var vehicle postgress.Vehicle
		if vehicleChanged {
			if vehicle, e = checkVehicleEligible(tx, service.ID, updated.VehicleID); e != nil {
				return e
			}

			if vehicle.NumberOfSeats < len(passengers) {
				return utils.Refuse(fmt.Sprintf(constants.Vehicle_Capacity_Exceeded, vehicle.VehicleNumber, vehicle.NumberOfSeats, len(passengers)))
			}

			updated.SeatCapacity = vehicle.NumberOfSeats
		} else if e = tx.Where("id = ?", updated.VehicleID).Take(&vehicle).Error; e != nil && !isNotFound(e) {
			return e
		}

		// a shift is named after its vehicle
		if !utils.IsStringEmpty(vehicle.VehicleNumber) {
			updated.Name = vehicle.VehicleNumber
		}

		// the vehicle taken off the shift, so its owner can be told
		previousVehicle := vehicle
		if vehicleChanged {
			previousVehicle = postgress.Vehicle{}
			if e = tx.Where("id = ?", shift.VehicleID).Take(&previousVehicle).Error; e != nil && !isNotFound(e) {
				return e
			}
		}

		var clashDrivers, clashVehicles, clashPassengers []string
		if driverChanged || scheduleChanged {
			clashDrivers = []string{updated.DriverID}
		}
		if vehicleChanged || scheduleChanged {
			clashVehicles = []string{updated.VehicleID}
		}
		if scheduleChanged {
			clashPassengers = passengerIds
		}

		// against every passenger the shift will have, not only the ones a schedule
		// change made us re-check, because the driver may be the one that changed
		if e = refuseDriverAsPassenger(tx, updated.DriverID, passengerIds); e != nil {
			return e
		}

		if e = checkClashes(tx, windowOf(updated), clashDrivers, clashVehicles, clashPassengers, shift.ID); e != nil {
			return e
		}

		// a trip under way is handed over, not left with a driver or vehicle that is gone:
		// a breakdown, a replacement van, a driver who cannot go on. Whoever takes it over
		// must not be on another trip under way.
		var liveTrips []postgress.ShiftOccurrence
		if driverChanged || vehicleChanged {
			if e = tx.Where("shift_id = ?", shift.ID).Where("status = ?", constants.Occurrence_Status_In_Transit).Find(&liveTrips).Error; e != nil {
				return e
			}
		}

		var liveRiders []string
		if len(liveTrips) > 0 {
			var busy postgress.ShiftOccurrence
			e = tx.Where("status = ?", constants.Occurrence_Status_In_Transit).
				Where("shift_id <> ?", shift.ID).
				Where("(driver_id = ? OR vehicle_id = ?)", updated.DriverID, updated.VehicleID).
				First(&busy).Error
			if e == nil {
				name := driver.Name
				if busy.VehicleID == updated.VehicleID && vehicleChanged {
					name = vehicle.VehicleNumber
				}
				return utils.Refuse(fmt.Sprintf(constants.Replacement_Busy, name))
			}
			if !isNotFound(e) {
				return e
			}

			if e = tx.Model(&postgress.ShiftAttendance{}).
				Where("occurrence_id IN ?", occurrenceIds(liveTrips)).
				Where("status <> ?", constants.Attendance_Absent).
				Pluck("passenger_id", &liveRiders).Error; e != nil {
				return e
			}
		}

		if e = tx.Model(&postgress.Shift{}).Where("id = ?", shift.ID).Updates(map[string]interface{}{
			"name":          updated.Name,
			"driver_id":     updated.DriverID,
			"vehicle_id":    updated.VehicleID,
			"days_of_week":  updated.DaysOfWeek,
			"start_date":    updated.StartDate,
			"end_date":      updated.EndDate,
			"start_time":    updated.StartTime,
			"end_time":      updated.EndTime,
			"seat_capacity": updated.SeatCapacity,
		}).Error; e != nil {
			return e
		}

		if request.Locations != nil {
			if e = tx.Where("shift_id = ?", shift.ID).Delete(&postgress.ShiftLocation{}).Error; e != nil {
				return e
			}

			if e = tx.Create(&newLocations).Error; e != nil {
				return e
			}

			if e = moveToStops(tx, shift.ID, restops); e != nil {
				return e
			}

			for index := range passengers {
				if sequence, moved := restops[passengers[index].PassengerID]; moved {
					passengers[index].LocationSequence = sequence
				}
			}
		}

		if e = syncUpcomingOccurrences(tx, updated, newLocations, service, driver, vehicle); e != nil {
			return e
		}

		names, e := passengerNames(tx, passengerIds)
		if e != nil {
			return e
		}

		before = shiftContext{Shift: shift, Service: service, Vehicle: previousVehicle, Locations: locations, Passengers: passengers, Names: names}
		after = shiftContext{Shift: updated, Service: service, Driver: driver, Vehicle: vehicle, Locations: newLocations, Passengers: passengers, Names: names,
			LiveTrip: len(liveTrips) > 0, LiveRiders: liveRiders}

		return nil
	})

	logger.LogInfo("Response returned from updateShift", sessionId)

	return
}

// followStops works out where each passenger boards on a new route. A passenger keeps
// their place, not their stop number: whoever boarded at DHA still boards at DHA when a
// stop before it is added or taken away. A place a route visits more than once is
// matched visit for visit. A passenger whose place the new route no longer visits
// refuses the edit, the owner moves them first. It returns the passengers whose stop
// number changes, with the new one.
func followStops(passengers []postgress.ShiftPassenger, before, after []postgress.ShiftLocation) (map[string]int, error) {
	visit := func(route []postgress.ShiftLocation, sequence int) (string, int) {
		place, nth := "", 0
		for _, stop := range route {
			if stop.Sequence == sequence {
				place = utils.NormalizePlace(stop.Location)
			}
		}
		for _, stop := range route {
			if stop.Sequence <= sequence && utils.NormalizePlace(stop.Location) == place {
				nth++
			}
		}
		return place, nth
	}

	restops := map[string]int{}
	dropped := map[string]int{}
	var droppedOrder []string

	for _, passenger := range passengers {
		place, nth := visit(before, passenger.LocationSequence)

		found := 0
		for _, stop := range after {
			if utils.NormalizePlace(stop.Location) == place {
				if nth--; nth == 0 {
					found = stop.Sequence
					break
				}
			}
		}

		if found == 0 {
			name := locationBySequence(before, passenger.LocationSequence).Location
			if dropped[name] == 0 {
				droppedOrder = append(droppedOrder, name)
			}
			dropped[name]++
			continue
		}

		if found != passenger.LocationSequence {
			restops[passenger.PassengerID] = found
		}
	}

	if len(droppedOrder) > 0 {
		name := droppedOrder[0]
		return nil, utils.Refuse(fmt.Sprintf(constants.Passenger_Stop_Dropped, dropped[name], name))
	}

	return restops, nil
}

// moveToStops writes the new stop numbers onto the passengers and onto their trips
// still to come, so the trips pick up the stop's place and time from the new route. A
// trip under way keeps the route it started with, and so the stops it started with.
func moveToStops(tx *gorm.DB, shiftId string, restops map[string]int) error {
	now := time.Now()
	nowMinute := database.BusinessNowMinute()

	for passengerId, sequence := range restops {
		if err := tx.Model(&postgress.ShiftPassenger{}).
			Where("shift_id = ? AND passenger_id = ? AND status = ?", shiftId, passengerId, constants.Shift_Passenger_Active).
			Updates(map[string]interface{}{"location_sequence": sequence, "updated_at": now}).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			UPDATE shift_attendances SET location_sequence = ?, updated_at = ?
			WHERE shift_id = ? AND passenger_id = ?
			  AND occurrence_id IN (SELECT id FROM shift_occurrences WHERE shift_id = ? AND status = ? AND starts_at > ?)
		`, sequence, now, shiftId, passengerId, shiftId, constants.Occurrence_Status_Scheduled, nowMinute).Error; err != nil {
			return err
		}
	}

	return nil
}

// syncUpcomingOccurrences brings the trips still ahead in line with an edited shift.
// A trip on a day the shift no longer runs is dropped, the rest take the new times,
// driver, vehicle and route, and trips that have started are never touched, a trip
// its driver started early included.
func syncUpcomingOccurrences(tx *gorm.DB, shift postgress.Shift, locations []postgress.ShiftLocation, service postgress.PickDropService, driver postgress.UserAccount, vehicle postgress.Vehicle) error {
	now := database.BusinessNowMinute()

	var stale []string
	if err := tx.Model(&postgress.ShiftOccurrence{}).
		Where("shift_id = ?", shift.ID).
		Where("status = ?", constants.Occurrence_Status_Scheduled).
		Where("starts_at > ?", now).
		Where(`NOT (
			EXTRACT(ISODOW FROM occurrence_date::date)::int = ANY(?::integer[])
			AND occurrence_date >= ?
			AND (? = '' OR occurrence_date <= ?)
		)`, shift.DaysOfWeek, shift.StartDate, shift.EndDate, shift.EndDate).
		Pluck("id", &stale).Error; err != nil {
		return err
	}

	if len(stale) > 0 {
		if err := tx.Where("occurrence_id IN ?", stale).Delete(&postgress.ShiftAttendance{}).Error; err != nil {
			return err
		}

		if err := tx.Where("id IN ?", stale).Delete(&postgress.ShiftOccurrence{}).Error; err != nil {
			return err
		}
	}

	if err := tx.Exec(`
		UPDATE shift_occurrences
		SET start_time = ?, end_time = ?,
			starts_at = occurrence_date || ' ' || ?, ends_at = occurrence_date || ' ' || ?,
			driver_id = ?, vehicle_id = ?,
			shift_name = ?, service_name = ?, driver_name = ?, driver_mobile = ?, vehicle_number = ?,
			route = ?, updated_at = ?
		WHERE shift_id = ? AND status = ? AND starts_at > ?
	`,
		shift.StartTime, shift.EndTime,
		shift.StartTime, shift.EndTime,
		shift.DriverID, shift.VehicleID,
		shift.Name, service.Name, driver.Name, driver.Mobile, vehicle.VehicleNumber,
		routeJSON(locations), time.Now(),
		shift.ID, constants.Occurrence_Status_Scheduled, now,
	).Error; err != nil {
		return err
	}

	if err := tx.Exec(`
		UPDATE shift_attendances
		SET location = shift_locations.location, location_time = shift_locations.time, updated_at = ?
		FROM shift_occurrences, shift_locations
		WHERE shift_occurrences.id = shift_attendances.occurrence_id
		  AND shift_occurrences.shift_id = ?
		  AND shift_occurrences.status = ?
		  AND shift_occurrences.starts_at > ?
		  AND shift_locations.shift_id = shift_occurrences.shift_id
		  AND shift_locations.sequence = shift_attendances.location_sequence
	`, time.Now(), shift.ID, constants.Occurrence_Status_Scheduled, now).Error; err != nil {
		return err
	}

	// a trip under way, or one that is due but its driver has not started, goes to the
	// new driver and vehicle too. Its route and times stay as they were frozen.
	if err := tx.Exec(`
		UPDATE shift_occurrences
		SET driver_id = ?, vehicle_id = ?,
			driver_name = ?, driver_mobile = ?, vehicle_number = ?, updated_at = ?
		WHERE shift_id = ?
		  AND (status = ? OR (status = ? AND starts_at <= ?))
	`,
		shift.DriverID, shift.VehicleID,
		driver.Name, driver.Mobile, vehicle.VehicleNumber, time.Now(),
		shift.ID, constants.Occurrence_Status_In_Transit, constants.Occurrence_Status_Scheduled, now,
	).Error; err != nil {
		return err
	}

	today := database.BusinessToday()

	return database.MaterializeOccurrences(tx, today, database.AddDays(today, constants.Occurrence_Horizon_Days), shift.ID)
}

func occurrenceIds(trips []postgress.ShiftOccurrence) []string {
	ids := make([]string, 0, len(trips))
	for _, trip := range trips {
		ids = append(ids, trip.ID)
	}

	return ids
}

// updateShiftPassengers applies additions, moves and removals as one change. The seat
// check is made against the count once everything lands, so a removal frees the seat
// an addition in the same call needs. A removed passenger's row is kept as history,
// and the passenger who takes their seat gets a row, and attendance, of their own.
func updateShiftPassengers(orgCtx *gin.Context, sessionId, ownerId string, request UpdateShiftPassengersRequest) (change passengerChange, err error) {
	logger.LogInfo("Request received in updateShiftPassengers", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return applyPassengerChange(tx, ownerId, request, &change)
	})

	logger.LogInfo("Response returned from updateShiftPassengers", sessionId)

	return
}

// applyPassengerChange is the body of a passenger change, run inside the caller's
// transaction so an approved join request can be written in the same one.
func applyPassengerChange(tx *gorm.DB, ownerId string, request UpdateShiftPassengersRequest, change *passengerChange) error {
	shift, service, e := lockOwnedShift(tx, ownerId, request.ShiftId, true)
	if e != nil {
		return e
	}

	var locations []postgress.ShiftLocation
	if e = tx.Where("shift_id = ?", shift.ID).Order("sequence ASC").Find(&locations).Error; e != nil {
		return e
	}

	var current []postgress.ShiftPassenger
	if e = tx.Where("shift_id = ?", shift.ID).Where("status = ?", constants.Shift_Passenger_Active).Find(&current).Error; e != nil {
		return e
	}

	onShift := map[string]postgress.ShiftPassenger{}
	for _, row := range current {
		onShift[row.PassengerID] = row
	}

	for _, passengerId := range request.Remove {
		if _, found := onShift[passengerId]; !found {
			return utils.Refuse(fmt.Sprintf(constants.Passenger_Not_On_Shift, passengerId))
		}
	}

	for _, move := range request.Move {
		if _, found := onShift[move.PassengerId]; !found {
			return utils.Refuse(fmt.Sprintf(constants.Passenger_Not_On_Shift, move.PassengerId))
		}

		if move.LocationSequence > len(locations) {
			return utils.Refuse(fmt.Sprintf(constants.Invalid_Data, fmt.Sprintf("location sequence of passenger %s, the route has %d stop(s)", move.PassengerId, len(locations))))
		}
	}

	addIds := make([]string, 0, len(request.Add))
	for _, add := range request.Add {
		if _, found := onShift[add.PassengerId]; found {
			return utils.Refuse(fmt.Sprintf(constants.Passenger_Already_On, "Passenger "+add.PassengerId))
		}

		if add.LocationSequence > len(locations) {
			return utils.Refuse(fmt.Sprintf(constants.Invalid_Data, fmt.Sprintf("location sequence of passenger %s, the route has %d stop(s)", add.PassengerId, len(locations))))
		}

		addIds = append(addIds, add.PassengerId)
	}

	if e = database.LockShiftResources(tx, nil, nil, addIds); e != nil {
		return e
	}

	passengers, e := loadEligiblePassengers(tx, service.ID, addIds)
	if e != nil {
		return e
	}

	finalCount := len(current) - len(request.Remove) + len(request.Add)
	if finalCount > shift.SeatCapacity {
		return utils.Refuse(fmt.Sprintf(constants.Vehicle_Capacity_Exceeded, vehicleNumberOf(tx, shift.VehicleID), shift.SeatCapacity, finalCount))
	}

	if len(addIds) > 0 {
		if e = refuseDriverAsPassenger(tx, shift.DriverID, addIds); e != nil {
			return e
		}

		if e = checkClashes(tx, windowOf(shift), nil, nil, addIds, shift.ID); e != nil {
			return e
		}
	}

	now := time.Now()
	nowMinute := database.BusinessNowMinute()

	if len(request.Remove) > 0 {
		if e = tx.Model(&postgress.ShiftPassenger{}).
			Where("shift_id = ?", shift.ID).
			Where("status = ?", constants.Shift_Passenger_Active).
			Where("passenger_id IN ?", request.Remove).
			Updates(map[string]interface{}{
				"status":         constants.Shift_Passenger_Removed,
				"removed_by":     ownerId,
				"removed_at":     &now,
				"removal_reason": constants.Removal_Reason_Owner,
			}).Error; e != nil {
			return e
		}

		if e = database.DeleteUpcomingAttendance(tx, []string{shift.ID}, request.Remove); e != nil {
			return e
		}

		for _, passengerId := range request.Remove {
			change.Removed = append(change.Removed, onShift[passengerId])
		}
	}

	for _, move := range request.Move {
		stop := locationBySequence(locations, move.LocationSequence)
		row := onShift[move.PassengerId]

		if e = tx.Model(&postgress.ShiftPassenger{}).Where("id = ?", row.ID).Update("location_sequence", move.LocationSequence).Error; e != nil {
			return e
		}

		if e = tx.Exec(`
			UPDATE shift_attendances
			SET location_sequence = ?, location = ?, location_time = ?, updated_at = ?
			WHERE shift_id = ?
			  AND passenger_id = ?
			  AND occurrence_id IN (SELECT id FROM shift_occurrences WHERE shift_id = ? AND status = ? AND starts_at > ?)
		`, move.LocationSequence, stop.Location, stop.Time, now, shift.ID, move.PassengerId, shift.ID, constants.Occurrence_Status_Scheduled, nowMinute).Error; e != nil {
			return e
		}

		row.LocationSequence = move.LocationSequence
		change.Moved = append(change.Moved, row)
	}

	if len(request.Add) > 0 {
		rows := make([]postgress.ShiftPassenger, 0, len(request.Add))
		for _, add := range request.Add {
			rows = append(rows, postgress.ShiftPassenger{
				ID:               database.GenerateUUID(),
				ShiftID:          shift.ID,
				ServiceID:        service.ID,
				PassengerID:      add.PassengerId,
				LocationSequence: add.LocationSequence,
				Status:           constants.Shift_Passenger_Active,
				AddedBy:          ownerId,
				AddedAt:          now,
			})
		}

		if e = tx.Create(&rows).Error; e != nil {
			return e
		}
		change.Added = rows

		// trips already written ahead pick the new passengers up straight away
		if e = database.FillOccurrenceAttendance(tx, database.BusinessToday(), "9999-12-31", shift.ID); e != nil {
			return e
		}
	}

	if e = database.SyncOccupiedSeats(tx, []string{shift.ID}); e != nil {
		return e
	}

	if e = tx.Where("id = ?", shift.ID).First(&shift).Error; e != nil {
		return e
	}

	lookup := append(append([]string{}, request.Remove...), addIds...)
	for _, move := range request.Move {
		lookup = append(lookup, move.PassengerId)
	}

	names, e := passengerNames(tx, lookup)
	if e != nil {
		return e
	}

	for passengerId, passenger := range passengers {
		names[passengerId] = passenger.Name
	}

	var driver postgress.UserAccount
	if driver, e = readAccount(tx, shift.DriverID, constants.Role_Driver); e != nil {
		return e
	}

	var vehicle postgress.Vehicle
	if e = tx.Where("id = ?", shift.VehicleID).Take(&vehicle).Error; e != nil && !isNotFound(e) {
		return e
	}

	change.shiftContext = shiftContext{
		Shift:     shift,
		Service:   service,
		Driver:    driver,
		Vehicle:   vehicle,
		Locations: locations,
		Names:     names,
	}

	return nil
}

func vehicleNumberOf(tx *gorm.DB, vehicleId string) string {
	var vehicle postgress.Vehicle
	if err := tx.Select("vehicle_number").Where("id = ?", vehicleId).Take(&vehicle).Error; err != nil {
		return ""
	}

	return vehicle.VehicleNumber
}

// deleteShift archives a shift with its route and hard deletes it, the pattern rides
// follow. Trips still ahead go with it. Trips already made, their attendance and the
// shift passenger rows stay, the rows marked removed, which is what keeps travel
// history and passenger history true after the shift is gone. A trip under way is
// left for its driver to finish.
func deleteShift(orgCtx *gin.Context, sessionId, ownerId, shiftId string) (result shiftContext, err error) {
	logger.LogInfo("Request received in deleteShift", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		shift, service, e := lockOwnedShift(tx, ownerId, shiftId, false)
		if e != nil {
			return e
		}

		// its riders are on the road, a shift is only deleted once that trip ends. The
		// shift row is held, and starting a trip takes it too, so none can start meanwhile
		var underWay int64
		if e = tx.Model(&postgress.ShiftOccurrence{}).
			Where("shift_id = ?", shift.ID).
			Where("status = ?", constants.Occurrence_Status_In_Transit).
			Count(&underWay).Error; e != nil {
			return e
		}
		if underWay > 0 {
			return utils.Refuse(constants.Shift_Trip_Under_Way)
		}

		var locations []postgress.ShiftLocation
		if e = tx.Where("shift_id = ?", shift.ID).Order("sequence ASC").Find(&locations).Error; e != nil {
			return e
		}

		var passengers []postgress.ShiftPassenger
		if e = tx.Where("shift_id = ?", shift.ID).Where("status = ?", constants.Shift_Passenger_Active).Find(&passengers).Error; e != nil {
			return e
		}

		now := time.Now()

		if e = tx.Create(&postgress.DELShift{
			ID:              shift.ID,
			ServiceID:       shift.ServiceID,
			Name:            shift.Name,
			DriverID:        shift.DriverID,
			VehicleID:       shift.VehicleID,
			DaysOfWeek:      shift.DaysOfWeek,
			StartDate:       shift.StartDate,
			EndDate:         shift.EndDate,
			StartTime:       shift.StartTime,
			EndTime:         shift.EndTime,
			SeatCapacity:    shift.SeatCapacity,
			OccupiedSeats:   shift.OccupiedSeats,
			Status:          shift.Status,
			ReturnOfShiftID: shift.ReturnOfShiftID,
			CreatedBy:       shift.CreatedBy,
			DeletedBy:       ownerId,
			DeletedAt:       now,
			CreatedAt:       shift.CreatedAt,
			UpdatedAt:       now,
		}).Error; e != nil {
			return e
		}

		if len(locations) > 0 {
			archived := make([]postgress.DELShiftLocation, 0, len(locations))
			for _, location := range locations {
				archived = append(archived, postgress.DELShiftLocation{
					ID:        location.ID,
					ShiftID:   location.ShiftID,
					Sequence:  location.Sequence,
					Location:  location.Location,
					Lat:       location.Lat,
					Lng:       location.Lng,
					Time:      location.Time,
					CreatedAt: location.CreatedAt,
				})
			}

			if e = tx.Create(&archived).Error; e != nil {
				return e
			}
		}

		var upcoming []string
		if e = tx.Model(&postgress.ShiftOccurrence{}).
			Where("shift_id = ?", shift.ID).
			Where("status = ?", constants.Occurrence_Status_Scheduled).
			Where("starts_at > ?", database.BusinessNowMinute()).
			Pluck("id", &upcoming).Error; e != nil {
			return e
		}

		if len(upcoming) > 0 {
			if e = tx.Where("occurrence_id IN ?", upcoming).Delete(&postgress.ShiftAttendance{}).Error; e != nil {
				return e
			}

			if e = tx.Where("id IN ?", upcoming).Delete(&postgress.ShiftOccurrence{}).Error; e != nil {
				return e
			}
		}

		if e = tx.Model(&postgress.ShiftPassenger{}).
			Where("shift_id = ?", shift.ID).
			Where("status = ?", constants.Shift_Passenger_Active).
			Updates(map[string]interface{}{
				"status":         constants.Shift_Passenger_Removed,
				"removed_by":     ownerId,
				"removed_at":     &now,
				"removal_reason": constants.Removal_Reason_Shift_Deleted,
			}).Error; e != nil {
			return e
		}

		if e = tx.Model(&postgress.ShiftJoinRequest{}).
			Where("shift_id = ?", shift.ID).
			Where("status = ?", constants.Join_Request_Pending).
			Updates(map[string]interface{}{"status": constants.Join_Request_Cancelled, "updated_at": now}).Error; e != nil {
			return e
		}

		if e = tx.Where("shift_id = ?", shift.ID).Delete(&postgress.ShiftLocation{}).Error; e != nil {
			return e
		}

		if e = tx.Where("id = ?", shift.ID).Delete(&postgress.Shift{}).Error; e != nil {
			return e
		}

		// a way back must not point at a shift that is gone
		if e = tx.Model(&postgress.Shift{}).Where("return_of_shift_id = ?", shift.ID).Update("return_of_shift_id", "").Error; e != nil {
			return e
		}

		var vehicle postgress.Vehicle
		if e = tx.Where("id = ?", shift.VehicleID).Take(&vehicle).Error; e != nil && !isNotFound(e) {
			return e
		}

		result = shiftContext{Shift: shift, Service: service, Vehicle: vehicle, Locations: locations, Passengers: passengers}

		return nil
	})

	logger.LogInfo("Response returned from deleteShift", sessionId)

	return
}

func shiftJoins(db *gorm.DB) *gorm.DB {
	return db.Table("shifts").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = shifts.service_id").
		Joins("LEFT JOIN users AS drivers ON drivers.id = shifts.driver_id").
		Joins("LEFT JOIN vehicles ON vehicles.id = shifts.vehicle_id").
		Joins("LEFT JOIN users AS vehicle_owners ON vehicle_owners.id = vehicles.driver_id")
}

const shiftColumns = `
	shifts.id,
	shifts.name,
	shifts.service_id,
	COALESCE(pick_drop_services.name, '') AS service_name,
	COALESCE(pick_drop_services.owner_driver_id, '') AS owner_driver_id,
	shifts.driver_id,
	COALESCE(drivers.name, '') AS driver_name,
	COALESCE(drivers.mobile, '') AS driver_mobile,
	(COALESCE(drivers.status, '') <> 'active' OR NOT EXISTS (
		SELECT 1 FROM user_roles WHERE user_roles.user_id = shifts.driver_id AND user_roles.role = 'driver' AND user_roles.status = 'active'
	)) AS driver_suspended,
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
	shifts.term,
	shifts.return_of_shift_id,
	shifts.created_at,
	shifts.updated_at`

func getShiftDetails(db *gorm.DB, shiftId string) (details postgress.ShiftDetails, err error) {
	err = shiftJoins(db).Select(shiftColumns).Where("shifts.id = ?", shiftId).Take(&details).Error
	return
}

func getShiftRoute(db *gorm.DB, shiftId string) (locations []postgress.ShiftLocation, err error) {
	err = db.Where("shift_id = ?", shiftId).Order("sequence ASC").Find(&locations).Error
	return
}

func getActiveShiftPassengers(db *gorm.DB, shiftId string) (passengers []postgress.ShiftPassengerDetails, err error) {
	err = db.Table("shift_passengers").
		Select(`
			shift_passengers.id,
			shift_passengers.shift_id,
			shift_passengers.passenger_id,
			COALESCE(passengers.name, '') AS passenger_name,
			COALESCE(passengers.mobile, passenger_parents.mobile, '') AS passenger_mobile,
			shift_passengers.location_sequence,
			shift_passengers.status,
			shift_passengers.added_at
		`).
		Joins("LEFT JOIN users AS passengers ON passengers.id = shift_passengers.passenger_id").
		Joins("LEFT JOIN users AS passenger_parents ON passenger_parents.id = passengers.parent_id").
		Where("shift_passengers.shift_id = ?", shiftId).
		Where("shift_passengers.status = ?", constants.Shift_Passenger_Active).
		Order("shift_passengers.location_sequence ASC, passenger_name ASC").
		Find(&passengers).Error

	return
}

// loadShiftView reads a shift with its route, its passengers and one page of its
// announcements.
func loadShiftView(orgCtx *gin.Context, shiftId string, announcementPage int) (view shiftView, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if view.Details, err = getShiftDetails(db, shiftId); err != nil {
		return
	}

	if view.Locations, err = getShiftRoute(db, shiftId); err != nil {
		return
	}

	if view.Passengers, err = getActiveShiftPassengers(db, shiftId); err != nil {
		return
	}

	view.Announcements, view.TotalAnnouncements, err = getAnnouncements(db, shiftId, announcementPage)

	return
}

// mayReadShift allows a shift's owner, its driver and the owner of its vehicle.
func mayReadShift(details postgress.ShiftDetails, userId string) bool {
	return details.OwnerDriverID == userId || details.DriverID == userId || details.VehicleOwnerID == userId
}

func onShift(passengers []postgress.ShiftPassengerDetails, passengerId string) bool {
	for _, passenger := range passengers {
		if passenger.PassengerID == passengerId {
			return true
		}
	}

	return false
}

func applyShiftListFilter(query *gorm.DB, filter shiftListFilter) *gorm.DB {
	if filter.Status != constants.Shift_Status_All {
		query = query.Where("shifts.status = ?", filter.Status)
	}

	if filter.DayOfWeek > 0 {
		query = query.Where("? = ANY(shifts.days_of_week)", filter.DayOfWeek)
	}

	switch filter.Term {
	case "true":
		query = query.Where("shifts.term")
	case "false":
		query = query.Where("NOT shifts.term")
	}

	if !utils.IsStringEmpty(filter.Search) {
		term := utils.LikeTerm(filter.Search)
		query = query.Where(`(
			shifts.name ILIKE ?
			OR vehicles.vehicle_number ILIKE ?
			OR EXISTS (SELECT 1 FROM shift_locations WHERE shift_locations.shift_id = shifts.id AND shift_locations.location ILIKE ?)
		)`, term, term, term)
	}

	// the same time window as the ride search: trips starting at or after the start
	// time and over by the end time
	if !utils.IsStringEmpty(filter.StartTime) {
		query = query.Where("shifts.start_time >= ?", filter.StartTime)
	}

	if !utils.IsStringEmpty(filter.EndTime) {
		query = query.Where("shifts.end_time <= ?", filter.EndTime)
	}

	return query
}

// listShifts pages through the shifts one scope may see: a service, a driver, or a
// passenger.
func listShifts(orgCtx *gin.Context, scope func(*gorm.DB) *gorm.DB, filter shiftListFilter, page int) (shifts []postgress.ShiftDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	query := applyShiftListFilter(scope(shiftJoins(database.DatabaseConn.Postgres.WithContext(ctx))), filter)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(shiftColumns).
		Order("shifts.start_time ASC, shifts.created_at DESC, shifts.id").
		Limit(limit).
		Offset(offset).
		Find(&shifts).Error

	return
}

// getShiftHistory lists every shift the service ever had, live, completed and deleted,
// the deleted ones read back from their archive.
func getShiftHistory(orgCtx *gin.Context, serviceId string, page int) (shifts []postgress.ShiftHistoryDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	params := map[string]interface{}{
		"service": serviceId,
		"deleted": constants.Shift_Status_Deleted,
		"limit":   limit,
		"offset":  offset,
	}

	history := `
		SELECT shifts.id, shifts.name,
			COALESCE(drivers.name, '') AS driver_name,
			COALESCE(vehicles.vehicle_number, '') AS vehicle_number,
			shifts.days_of_week, shifts.start_date, shifts.end_date, shifts.start_time, shifts.end_time,
			shifts.status, shifts.created_at, NULL::timestamptz AS deleted_at
		FROM shifts
		LEFT JOIN users AS drivers ON drivers.id = shifts.driver_id
		LEFT JOIN vehicles ON vehicles.id = shifts.vehicle_id
		WHERE shifts.service_id = @service
		UNION ALL
		SELECT del_shifts.id, del_shifts.name,
			COALESCE(drivers.name, del_drivers.name, ''),
			COALESCE(vehicles.vehicle_number, ''),
			del_shifts.days_of_week, del_shifts.start_date, del_shifts.end_date, del_shifts.start_time, del_shifts.end_time,
			@deleted, del_shifts.created_at, del_shifts.deleted_at
		FROM del_shifts
		LEFT JOIN users AS drivers ON drivers.id = del_shifts.driver_id
		LEFT JOIN del_users AS del_drivers ON del_drivers.id = del_shifts.driver_id
		LEFT JOIN vehicles ON vehicles.id = del_shifts.vehicle_id
		WHERE del_shifts.service_id = @service`

	if err = db.Raw("SELECT COUNT(*) FROM ("+history+") history", params).Scan(&totalRows).Error; err != nil {
		return
	}

	err = db.Raw("SELECT * FROM ("+history+") history ORDER BY history.created_at DESC LIMIT @limit OFFSET @offset", params).Scan(&shifts).Error

	return
}

// getPassengerHistory lists who travelled on the service's shifts. It is read from the
// shift passenger rows, which are never deleted, and from the membership rows, which
// are never reused, so a passenger who left, a passenger who was replaced and a shift
// that was deleted all stay on it. The joined date is the approval of the membership
// the passenger held when they were put on the shift.
func getPassengerHistory(orgCtx *gin.Context, serviceId, passengerId string, page int) (history []postgress.ShiftParticipationDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	params := map[string]interface{}{
		"service":   serviceId,
		"passenger": passengerId,
		"deleted":   constants.Shift_Status_Deleted,
		"present":   constants.Attendance_Present,
		"absent":    constants.Attendance_Absent,
		"travelled": []string{constants.Occurrence_Status_In_Transit, constants.Occurrence_Status_Completed},
		"members":   []string{constants.Membership_Status_Approved, constants.Membership_Status_Left, constants.Membership_Status_Removed, constants.Membership_Status_Closed},
		"limit":     limit,
		"offset":    offset,
	}

	where := "WHERE shift_passengers.service_id = @service"
	if !utils.IsStringEmpty(passengerId) {
		where += " AND shift_passengers.passenger_id = @passenger"
	}

	if err = db.Raw("SELECT COUNT(*) FROM shift_passengers "+where, params).Scan(&totalRows).Error; err != nil {
		return
	}

	err = db.Raw(`
		SELECT
			shift_passengers.id,
			shift_passengers.shift_id,
			COALESCE(shifts.name, del_shifts.name, '') AS shift_name,
			CASE WHEN shifts.id IS NOT NULL THEN shifts.status WHEN del_shifts.id IS NOT NULL THEN @deleted ELSE '' END AS shift_status,
			shift_passengers.passenger_id,
			COALESCE(passengers.name, del_passengers.name, '') AS passenger_name,
			COALESCE(passengers.mobile, passenger_parents.mobile, '') AS passenger_mobile,
			shift_passengers.location_sequence,
			shift_passengers.status,
			shift_passengers.removal_reason,
			(
				SELECT MAX(pick_drop_passengers.decided_at) FROM pick_drop_passengers
				WHERE pick_drop_passengers.service_id = shift_passengers.service_id
				  AND pick_drop_passengers.passenger_id = shift_passengers.passenger_id
				  AND pick_drop_passengers.status IN @members
				  AND pick_drop_passengers.decided_at <= shift_passengers.added_at
			) AS joined_service_at,
			shift_passengers.added_at,
			shift_passengers.removed_at,
			(
				SELECT COUNT(*) FROM shift_attendances
				JOIN shift_occurrences ON shift_occurrences.id = shift_attendances.occurrence_id
				WHERE shift_attendances.shift_id = shift_passengers.shift_id
				  AND shift_attendances.passenger_id = shift_passengers.passenger_id
				  AND shift_attendances.status = @present
				  AND shift_occurrences.status IN @travelled
			) AS trips_present,
			(
				SELECT COUNT(*) FROM shift_attendances
				JOIN shift_occurrences ON shift_occurrences.id = shift_attendances.occurrence_id
				WHERE shift_attendances.shift_id = shift_passengers.shift_id
				  AND shift_attendances.passenger_id = shift_passengers.passenger_id
				  AND shift_attendances.status = @absent
				  AND shift_occurrences.status IN @travelled
			) AS trips_absent
		FROM shift_passengers
		LEFT JOIN shifts ON shifts.id = shift_passengers.shift_id
		LEFT JOIN del_shifts ON del_shifts.id = shift_passengers.shift_id
		LEFT JOIN users AS passengers ON passengers.id = shift_passengers.passenger_id
		LEFT JOIN users AS passenger_parents ON passenger_parents.id = passengers.parent_id
		LEFT JOIN del_users AS del_passengers ON del_passengers.id = shift_passengers.passenger_id
		`+where+`
		ORDER BY shift_passengers.added_at DESC
		LIMIT @limit OFFSET @offset`, params).Scan(&history).Error

	return
}

// tripColumns describes a trip the way every trip list and a trip's own page show it.
// The next stop is the next one somebody travels from, read with the counts so a list
// costs one query however many trips are on it.
const tripColumns = `
	shift_occurrences.id,
	shift_occurrences.shift_id,
	shift_occurrences.service_id,
	shift_occurrences.shift_name,
	shift_occurrences.service_name,
	shift_occurrences.occurrence_date,
	shift_occurrences.start_time,
	shift_occurrences.end_time,
	shift_occurrences.driver_id,
	shift_occurrences.driver_name,
	shift_occurrences.driver_mobile,
	shift_occurrences.vehicle_number,
	shift_occurrences.route,
	shift_occurrences.status,
	shift_occurrences.started_at,
	shift_occurrences.completed_at,
	shift_occurrences.auto_completed,
	shift_occurrences.reached_sequence,
	(SELECT MIN(travelling.location_sequence) FROM shift_attendances AS travelling
		WHERE travelling.occurrence_id = shift_occurrences.id AND travelling.status = ?
		  AND travelling.location_sequence > shift_occurrences.reached_sequence) AS next_sequence,
	(SELECT COUNT(*) FROM shift_attendances AS counted
		WHERE counted.occurrence_id = shift_occurrences.id AND counted.status = ?) AS present_count,
	(SELECT COUNT(*) FROM shift_attendances AS counted
		WHERE counted.occurrence_id = shift_occurrences.id AND counted.status = ?) AS absent_count`

// tripQuery starts reading trips. A passenger's trips are read through their own
// attendance, which is what puts a trip on their list, and carry their stop and rating.
func tripQuery(db *gorm.DB, passengerId string) *gorm.DB {
	query := db.Table("shift_occurrences")

	if utils.IsStringEmpty(passengerId) {
		return query
	}

	return query.
		Joins("JOIN shift_attendances ON shift_attendances.occurrence_id = shift_occurrences.id AND shift_attendances.passenger_id = ?", passengerId).
		Joins(`LEFT JOIN driver_ratings ON driver_ratings.trip_id = shift_occurrences.id
			AND driver_ratings.source = ? AND driver_ratings.passenger_id = shift_attendances.passenger_id`, constants.Rating_Source_Shift)
}

func selectTrips(query *gorm.DB, passengerId string) *gorm.DB {
	columns := tripColumns
	if !utils.IsStringEmpty(passengerId) {
		columns += `,
			shift_attendances.location_sequence,
			shift_attendances.location,
			shift_attendances.location_time,
			shift_attendances.status AS attendance,
			COALESCE(driver_ratings.rating, 0) AS my_rating`
	}

	return query.Select(columns, constants.Attendance_Present, constants.Attendance_Present, constants.Attendance_Absent)
}

// listTrips pages through the trips one scope may see: a service, a driver, or a
// passenger. A day's trips read in the order they run, and so do the trips still to
// come and the ones under way, finished trips read newest first. Without a day a list
// stops where the scheduler has written trips up to, a week ahead; a later day is
// written on the spot when it is asked for, the same as marking attendance for it.
func listTrips(orgCtx *gin.Context, scope func(*gorm.DB) *gorm.DB, passengerId string, filter tripFilter, page int) (trips []postgress.ShiftTripDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	horizon := database.AddDays(database.BusinessToday(), constants.Occurrence_Horizon_Days)

	if filter.Date > horizon {
		if err = database.MaterializeOccurrences(db, filter.Date, filter.Date, ""); err != nil {
			return
		}
	}

	query := scope(tripQuery(db, passengerId))

	if filter.Status != constants.Shift_Status_All {
		query = query.Where("shift_occurrences.status = ?", filter.Status)
	}

	if !utils.IsStringEmpty(filter.ShiftId) {
		query = query.Where("shift_occurrences.shift_id = ?", filter.ShiftId)
	}

	order := "shift_occurrences.starts_at DESC"
	if !utils.IsStringEmpty(filter.Date) {
		query = query.Where("shift_occurrences.occurrence_date = ?", filter.Date)
		order = "shift_occurrences.starts_at ASC"
	} else {
		query = query.Where("shift_occurrences.occurrence_date <= ?", horizon)

		if filter.Status == constants.Occurrence_Status_Scheduled || filter.Status == constants.Occurrence_Status_In_Transit {
			order = "shift_occurrences.starts_at ASC"
		}
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = selectTrips(query, passengerId).
		Order(order + ", shift_occurrences.shift_name ASC, shift_occurrences.id ASC").
		Limit(limit).
		Offset(offset).
		Find(&trips).Error

	return
}

func getOccurrence(db *gorm.DB, shiftId, date string) (occurrence postgress.ShiftOccurrence, found bool, err error) {
	err = db.Where("shift_id = ?", shiftId).Where("occurrence_date = ?", date).First(&occurrence).Error
	if isNotFound(err) {
		return occurrence, false, nil
	}

	return occurrence, err == nil, err
}

func getOccurrenceAttendance(db *gorm.DB, occurrenceId string) (attendance []postgress.ShiftAttendanceDetails, err error) {
	err = db.Table("shift_attendances").
		Select(`
			shift_attendances.passenger_id,
			COALESCE(passengers.name, del_passengers.name, '') AS passenger_name,
			COALESCE(passengers.mobile, passenger_parents.mobile, '') AS passenger_mobile,
			shift_attendances.location_sequence,
			shift_attendances.location,
			shift_attendances.location_time,
			shift_attendances.status,
			shift_attendances.marked_at,
			shift_attendances.marked_by
		`).
		Joins("LEFT JOIN users AS passengers ON passengers.id = shift_attendances.passenger_id").
		Joins("LEFT JOIN users AS passenger_parents ON passenger_parents.id = passengers.parent_id").
		Joins("LEFT JOIN del_users AS del_passengers ON del_passengers.id = shift_attendances.passenger_id").
		Where("shift_attendances.occurrence_id = ?", occurrenceId).
		Order("shift_attendances.location_sequence ASC, passenger_name ASC").
		Find(&attendance).Error

	return
}

func getServiceOwner(db *gorm.DB, serviceId string) (ownerId string, err error) {
	var service postgress.PickDropService
	if err = db.Select("owner_driver_id").Where("id = ?", serviceId).Take(&service).Error; err != nil {
		return
	}

	return service.OwnerDriverID, nil
}

// markAttendance records a passenger's absence, or their return, for one trip. The
// trip is written ahead on the spot if the scheduler has not reached it yet, so an
// absence can be marked days in advance. Only a trip that has not started can change.
func markAttendance(orgCtx *gin.Context, sessionId, passengerId string, request MarkAttendanceRequest) (change attendanceChange, err error) {
	logger.LogInfo("Request received in markAttendance", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var shift postgress.Shift
		if e := tx.Where("id = ?", request.ShiftId).Where("status = ?", constants.Shift_Status_Active).First(&shift).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Shift_Not_Found)
			}
			return e
		}

		var seat postgress.ShiftPassenger
		if e := tx.Where("shift_id = ?", shift.ID).
			Where("passenger_id = ?", passengerId).
			Where("status = ?", constants.Shift_Passenger_Active).
			First(&seat).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Not_Shift_Passenger)
			}
			return e
		}

		if !database.OccursOn(windowOf(shift), request.Date) {
			return utils.Refuse(fmt.Sprintf(constants.Not_An_Occurrence, request.Date))
		}

		if request.Date+" "+shift.StartTime <= database.BusinessNowMinute() {
			return utils.Refuse(constants.Occurrence_Started)
		}

		if request.Date > database.AddDays(database.BusinessToday(), constants.Attendance_Horizon_Days) {
			return utils.Refuse(fmt.Sprintf(constants.Attendance_Too_Far_Ahead, constants.Attendance_Horizon_Days))
		}

		if e := database.MaterializeOccurrences(tx, request.Date, request.Date, shift.ID); e != nil {
			return e
		}

		// shared with the driver starting the trip, who takes it for update, so an
		// absence is either marked before the trip starts or refused after
		if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("shift_id = ?", shift.ID).
			Where("occurrence_date = ?", request.Date).
			First(&change.Occurrence).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(fmt.Sprintf(constants.Not_An_Occurrence, request.Date))
			}
			return e
		}

		if change.Occurrence.Status != constants.Occurrence_Status_Scheduled {
			return utils.Refuse(constants.Occurrence_Started)
		}

		if e := forUpdate(tx).
			Where("occurrence_id = ?", change.Occurrence.ID).
			Where("passenger_id = ?", passengerId).
			First(&change.Attendance).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Not_Shift_Passenger)
			}
			return e
		}

		if change.Attendance.Status == request.Status {
			return nil
		}

		now := time.Now()
		if e := tx.Model(&postgress.ShiftAttendance{}).Where("id = ?", change.Attendance.ID).Updates(map[string]interface{}{
			"status":    request.Status,
			"marked_at": &now,
			"marked_by": constants.Attendance_Marked_By_Passenger,
		}).Error; e != nil {
			return e
		}

		change.Changed = true
		change.Attendance.Status = request.Status

		ownerId, e := getServiceOwner(tx, shift.ServiceID)
		if e != nil {
			return e
		}
		change.OwnerId = ownerId

		names, e := passengerNames(tx, []string{passengerId})
		if e != nil {
			return e
		}
		change.PassengerName = names[passengerId]

		return nil
	})

	logger.LogInfo("Response returned from markAttendance", sessionId)

	return
}

// driverMarkAttendance lets the driver of one trip mark some of its passengers absent,
// or travelling again: ahead of the day, or while the trip is under way, for the one
// who is not at their stop. A stop whose passengers are all absent may then be gone
// past. Once the trip is over its attendance is history and stays as it is. The call
// is all or nothing: a passenger who is not on the trip refuses the whole of it.
func driverMarkAttendance(orgCtx *gin.Context, sessionId, driverId string, request DriverAttendanceRequest) (change driverAttendanceChange, err error) {
	logger.LogInfo("Request received in driverMarkAttendance", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	change.Status = request.Status

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, found, e := getOccurrence(tx, request.ShiftId, request.Date)
		if e != nil {
			return e
		}

		if !found {
			if request.Date < database.BusinessToday() {
				return utils.Refuse(fmt.Sprintf(constants.Not_An_Occurrence, request.Date))
			}

			if request.Date > database.AddDays(database.BusinessToday(), constants.Attendance_Horizon_Days) {
				return utils.Refuse(fmt.Sprintf(constants.Attendance_Too_Far_Ahead, constants.Attendance_Horizon_Days))
			}

			if e = database.MaterializeOccurrences(tx, request.Date, request.Date, request.ShiftId); e != nil {
				return e
			}
		}

		// shared with starting the trip and reaching a stop, which take it for update,
		// so a stop is never gone past on an absence that is still being written
		if e = tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("shift_id = ?", request.ShiftId).
			Where("occurrence_date = ?", request.Date).
			First(&change.Occurrence).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(fmt.Sprintf(constants.Not_An_Occurrence, request.Date))
			}
			return e
		}

		if change.Occurrence.DriverID != driverId {
			return utils.Refuse(constants.Not_Shift_Driver)
		}

		switch change.Occurrence.Status {
		case constants.Occurrence_Status_Completed:
			return utils.Refuse(constants.Trip_Completed)
		case constants.Occurrence_Status_Missed:
			return utils.Refuse(constants.Trip_Missed)
		}

		var rows []postgress.ShiftAttendance
		if e = forUpdate(tx).
			Where("occurrence_id = ?", change.Occurrence.ID).
			Where("passenger_id IN ?", request.PassengerIds).
			Order("id ASC").
			Find(&rows).Error; e != nil {
			return e
		}

		if len(rows) != len(request.PassengerIds) {
			onTrip := map[string]bool{}
			for _, row := range rows {
				onTrip[row.PassengerID] = true
			}

			missing := []string{}
			for _, passengerId := range request.PassengerIds {
				if !onTrip[passengerId] {
					missing = append(missing, passengerId)
				}
			}

			return utils.Refuse(fmt.Sprintf(constants.Not_On_Trip, strings.Join(missing, ", ")))
		}

		// under way, nobody can be put back on at a stop the van has already gone past
		if request.Status == constants.Attendance_Present && change.Occurrence.Status == constants.Occurrence_Status_In_Transit {
			var skipped []postgress.ShiftOccurrenceStop
			if e = tx.Where("occurrence_id = ?", change.Occurrence.ID).
				Where("status = ?", constants.Stop_Status_Skipped).
				Find(&skipped).Error; e != nil {
				return e
			}

			for _, stop := range skipped {
				for _, row := range rows {
					if row.LocationSequence == stop.Sequence && row.Status != request.Status {
						return utils.Refuse(fmt.Sprintf(constants.Stop_Gone_Past, stop.Sequence, stop.Location))
					}
				}
			}
		}

		changedIds := []string{}
		for _, row := range rows {
			if row.Status != request.Status {
				row.Status = request.Status
				change.Changed = append(change.Changed, row)
				changedIds = append(changedIds, row.ID)
			}
		}

		if len(changedIds) == 0 {
			return nil
		}

		now := time.Now()
		if e = tx.Model(&postgress.ShiftAttendance{}).Where("id IN ?", changedIds).Updates(map[string]interface{}{
			"status":     request.Status,
			"marked_at":  &now,
			"marked_by":  constants.Attendance_Marked_By_Driver,
			"updated_at": now,
		}).Error; e != nil {
			return e
		}

		if change.OwnerId, e = getServiceOwner(tx, change.Occurrence.ServiceID); e != nil && !isNotFound(e) {
			return e
		}

		userIds := []string{driverId}
		for _, row := range change.Changed {
			userIds = append(userIds, row.PassengerID)
		}

		if change.Names, e = passengerNames(tx, userIds); e != nil {
			return e
		}
		change.DriverName = change.Names[driverId]

		return nil
	})

	logger.LogInfo("Response returned from driverMarkAttendance", sessionId)

	return
}

// mayReadTrip allows the owner of the trip's service, the driver of that day and the
// owner of the vehicle it ran in.
func mayReadTrip(db *gorm.DB, userId string, occurrence postgress.ShiftOccurrence) (bool, error) {
	if occurrence.DriverID == userId {
		return true, nil
	}

	var allowed int64
	err := db.Raw(`
		SELECT
			(SELECT COUNT(*) FROM pick_drop_services WHERE id = ? AND owner_driver_id = ?) +
			(SELECT COUNT(*) FROM vehicles WHERE id = ? AND driver_id = ?)
	`, occurrence.ServiceID, userId, occurrence.VehicleID, userId).Scan(&allowed).Error

	return allowed > 0, err
}

// tripView reads one trip with every stop, who travels from each and how far its
// driver has got, and the shift's announcements. Its owner, its driver and the owner
// of its vehicle may read it, and its passengers, who see the others' names but not
// their numbers. A day the scheduler has not reached yet is written on the spot, the
// same as marking attendance for it would.
func tripView(orgCtx *gin.Context, userId, shiftId, date string, asPassenger bool) (resp TripDetailResponse, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	occurrence, found, err := getOccurrence(db, shiftId, date)
	if err != nil {
		return
	}

	if !found && date >= database.BusinessToday() {
		if err = database.MaterializeOccurrences(db, date, date, shiftId); err != nil {
			return
		}

		if occurrence, found, err = getOccurrence(db, shiftId, date); err != nil {
			return
		}
	}

	if !found {
		err = utils.Refuse(fmt.Sprintf(constants.Not_An_Occurrence, date))
		return
	}

	passengerId := ""
	if asPassenger {
		passengerId = userId
	} else {
		allowed, e := mayReadTrip(db, userId, occurrence)
		if e != nil {
			err = e
			return
		}

		if !allowed {
			err = utils.Refuse(constants.Operation_Not_Permitted)
			return
		}
	}

	var summary postgress.ShiftTripDetails
	if e := selectTrips(tripQuery(db, passengerId), passengerId).
		Where("shift_occurrences.id = ?", occurrence.ID).
		Take(&summary).Error; e != nil {
		if isNotFound(e) {
			err = utils.Refuse(constants.Not_Shift_Passenger)
			return
		}
		err = e
		return
	}

	attendance, err := getOccurrenceAttendance(db, occurrence.ID)
	if err != nil {
		return
	}

	var stops []postgress.ShiftOccurrenceStop
	if err = db.Where("occurrence_id = ?", occurrence.ID).Order("sequence ASC").Find(&stops).Error; err != nil {
		return
	}

	announcements, totalAnnouncements, err := getAnnouncements(db, occurrence.ShiftID, 1)
	if err != nil {
		return
	}

	resp = tripDetailResp(summary, attendance, stops, announcements, totalAnnouncements, userId, asPassenger)

	return
}

// loadTripAudience reads who travels on a trip, in the order of their stops, and who
// owns its service: everything the notifications about it need.
func loadTripAudience(tx *gorm.DB, change *tripChange) error {
	change.Route = parseRoute(change.Occurrence.Route)

	if err := tx.Where("occurrence_id = ?", change.Occurrence.ID).
		Where("status = ?", constants.Attendance_Present).
		Order("location_sequence ASC").
		Find(&change.Travelling).Error; err != nil {
		return err
	}

	ownerId, err := getServiceOwner(tx, change.Occurrence.ServiceID)
	if err != nil && !isNotFound(err) {
		return err
	}
	change.OwnerId = ownerId

	return nil
}

// startTrip puts the shift's trip that is due under way. A trip is due from an hour
// before its start time until the scheduler closes it, two hours after its end, which
// can make it tomorrow's just before midnight. Only the driver of that trip starts it,
// and a driver, a vehicle and a shift are only ever on one trip at a time.
func startTrip(orgCtx *gin.Context, sessionId, driverId string, request StartTripRequest) (change tripChange, err error) {
	logger.LogInfo("Request received in startTrip", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// shared with the owner editing or deleting the shift, which take it for
		// update: the trip starts either before the change, which then leaves it
		// alone as a trip under way, or after it, as the change left it
		var shift postgress.Shift
		if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("id = ?", request.ShiftId).
			Where("status = ?", constants.Shift_Status_Active).
			First(&shift).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Shift_Not_Found)
			}
			return e
		}

		now := database.BusinessNow()
		today := now.Format(constants.Date_Layout)

		if e := database.MaterializeOccurrences(tx, today, database.AddDays(today, 1), shift.ID); e != nil {
			return e
		}

		if e := database.LockShiftResources(tx, []string{driverId}, []string{shift.VehicleID}, nil); e != nil {
			return e
		}

		latest := now.Add(time.Duration(constants.Trip_Start_Early_Minutes) * time.Minute).Format(constants.Minute_Datetime_Layout)
		closed := now.Add(-time.Duration(constants.Trip_Close_Grace_Minutes) * time.Minute).Format(constants.Minute_Datetime_Layout)

		if e := forUpdate(tx).
			Where("shift_id = ?", shift.ID).
			Where("status = ?", constants.Occurrence_Status_Scheduled).
			Where("starts_at <= ?", latest).
			Where("ends_at > ?", closed).
			Order("starts_at ASC").
			First(&change.Occurrence).Error; e != nil {
			if isNotFound(e) {
				return whyNoTripDue(tx, shift.ID, latest)
			}
			return e
		}

		if change.Occurrence.DriverID != driverId {
			return utils.Refuse(constants.Not_Shift_Driver)
		}

		var busy postgress.ShiftOccurrence
		e := tx.Where("status = ?", constants.Occurrence_Status_In_Transit).
			Where("(driver_id = ? OR vehicle_id = ? OR shift_id = ?)", driverId, change.Occurrence.VehicleID, shift.ID).
			First(&busy).Error
		if e == nil {
			if busy.DriverID == driverId {
				return utils.Refuse(fmt.Sprintf(constants.Trip_Driver_Busy, displayName(busy.ShiftName)))
			}
			return utils.Refuse(fmt.Sprintf(constants.Trip_Vehicle_Busy, busy.VehicleNumber, displayName(busy.ShiftName)))
		}
		if !isNotFound(e) {
			return e
		}

		started := time.Now()
		if e = tx.Model(&postgress.ShiftOccurrence{}).Where("id = ?", change.Occurrence.ID).Updates(map[string]interface{}{
			"status":     constants.Occurrence_Status_In_Transit,
			"started_at": &started,
			"updated_at": started,
		}).Error; e != nil {
			return e
		}

		change.Occurrence.Status = constants.Occurrence_Status_In_Transit
		change.Occurrence.StartedAt = &started
		change.At = started

		return loadTripAudience(tx, &change)
	})

	logger.LogInfo("Response returned from startTrip", sessionId)

	return
}

// whyNoTripDue says why a shift has no trip to start: today's trip is already under
// way, finished or closed as missed, or the next one is not due yet.
func whyNoTripDue(tx *gorm.DB, shiftId, latest string) error {
	today := database.BusinessToday()

	var last postgress.ShiftOccurrence
	err := tx.Where("shift_id = ?", shiftId).Where("starts_at <= ?", latest).Order("starts_at DESC").First(&last).Error
	if err != nil && !isNotFound(err) {
		return err
	}

	if err == nil && last.OccurrenceDate >= today {
		switch last.Status {
		case constants.Occurrence_Status_In_Transit:
			return utils.Refuse(constants.Trip_In_Transit)
		case constants.Occurrence_Status_Completed:
			return utils.Refuse(constants.Trip_Completed)
		default:
			return utils.Refuse(constants.Trip_Missed)
		}
	}

	var next postgress.ShiftOccurrence
	if err = tx.Where("shift_id = ?", shiftId).
		Where("status = ?", constants.Occurrence_Status_Scheduled).
		Where("starts_at > ?", latest).
		Order("starts_at ASC").
		First(&next).Error; err != nil {
		if isNotFound(err) {
			return utils.Refuse(fmt.Sprintf(constants.Not_An_Occurrence, today))
		}
		return err
	}

	from := next.StartsAt
	if startsAt, e := time.ParseInLocation(constants.Minute_Datetime_Layout, next.StartsAt, constants.Business_Location); e == nil {
		opens := startsAt.Add(-time.Duration(constants.Trip_Start_Early_Minutes) * time.Minute)

		from = opens.Format(constants.Clock_Layout)
		if day := opens.Format(constants.Date_Layout); day != today {
			from = database.WeekdayDate(day) + " " + from
		}
	}

	return utils.Refuse(fmt.Sprintf(constants.Trip_Too_Early, from))
}

// whyNotUnderWay says why a stop cannot be marked on a shift with no trip under way:
// today's trip has not been started, or is already finished or closed as missed.
func whyNotUnderWay(tx *gorm.DB, shiftId string) error {
	var trip postgress.ShiftOccurrence
	err := tx.Where("shift_id = ?", shiftId).Where("occurrence_date = ?", database.BusinessToday()).First(&trip).Error
	if err != nil && !isNotFound(err) {
		return err
	}

	switch trip.Status {
	case constants.Occurrence_Status_Completed:
		return utils.Refuse(constants.Trip_Completed)
	case constants.Occurrence_Status_Missed:
		return utils.Refuse(constants.Trip_Missed)
	default:
		return utils.Refuse(constants.Trip_Not_Started)
	}
}

// reachStop marks a stop of the trip under way reached. A trip only moves forward, in
// the order of its route: a stop nobody travels from that day may be gone past, and is
// kept as skipped, but a stop somebody is waiting at has to be reached before any stop
// after it. Reaching the last stop completes the trip.
func reachStop(orgCtx *gin.Context, sessionId, driverId string, request ReachStopRequest) (change tripChange, err error) {
	logger.LogInfo("Request received in reachStop", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := forUpdate(tx).
			Where("shift_id = ?", request.ShiftId).
			Where("status = ?", constants.Occurrence_Status_In_Transit).
			First(&change.Occurrence).Error; e != nil {
			if isNotFound(e) {
				return whyNotUnderWay(tx, request.ShiftId)
			}
			return e
		}

		if change.Occurrence.DriverID != driverId {
			return utils.Refuse(constants.Not_Shift_Driver)
		}

		if e := loadTripAudience(tx, &change); e != nil {
			return e
		}

		stops := len(change.Route)
		if request.Sequence > stops {
			return utils.Refuse(fmt.Sprintf(constants.Invalid_Data, fmt.Sprintf("sequence, the route has %d stop(s)", stops)))
		}

		if request.Sequence <= change.Occurrence.ReachedSequence {
			return utils.Refuse(fmt.Sprintf(constants.Stop_Already_Passed, request.Sequence))
		}

		waiting := map[int]int{}
		for _, passenger := range change.Travelling {
			waiting[passenger.LocationSequence]++
		}

		now := time.Now()
		rows := make([]postgress.ShiftOccurrenceStop, 0, request.Sequence-change.Occurrence.ReachedSequence)

		for sequence := change.Occurrence.ReachedSequence + 1; sequence <= request.Sequence; sequence++ {
			stop := stopAt(change.Route, sequence)

			status := constants.Stop_Status_Reached
			if sequence < request.Sequence {
				if waiting[sequence] > 0 {
					return utils.Refuse(fmt.Sprintf(constants.Stop_Has_Passengers, sequence, stop.Location, waiting[sequence]))
				}
				status = constants.Stop_Status_Skipped
			}

			rows = append(rows, postgress.ShiftOccurrenceStop{
				ID:           database.GenerateUUID(),
				OccurrenceID: change.Occurrence.ID,
				ShiftID:      change.Occurrence.ShiftID,
				Sequence:     sequence,
				Location:     stop.Location,
				Status:       status,
				ReachedAt:    now,
			})
		}

		if e := tx.Create(&rows).Error; e != nil {
			return e
		}

		updates := map[string]interface{}{
			"reached_sequence": request.Sequence,
			"updated_at":       now,
		}

		change.Reached = request.Sequence
		change.Completed = request.Sequence == stops
		change.At = now
		change.Occurrence.ReachedSequence = request.Sequence

		if change.Completed {
			updates["status"] = constants.Occurrence_Status_Completed
			updates["completed_at"] = &now
			change.Occurrence.Status = constants.Occurrence_Status_Completed
			change.Occurrence.CompletedAt = &now
		}

		return tx.Model(&postgress.ShiftOccurrence{}).Where("id = ?", change.Occurrence.ID).Updates(updates).Error
	})

	logger.LogInfo("Response returned from reachStop", sessionId)

	return
}

// createAnnouncement keeps what the owner or the driver of a shift tells everybody on
// it, and works out who hears it: every passenger on the shift, and the driver when
// the owner speaks or the owner when the driver does, unless they are one person.
func createAnnouncement(orgCtx *gin.Context, sessionId, userId string, request AnnouncementRequest) (result announcementResult, err error) {
	logger.LogInfo("Request received in createAnnouncement", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var shift postgress.Shift
		if e := tx.Where("id = ?", request.ShiftId).First(&shift).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Shift_Not_Found)
			}
			return e
		}

		var service postgress.PickDropService
		if e := tx.Where("id = ?", shift.ServiceID).First(&service).Error; e != nil {
			return e
		}

		role, other := constants.Service_Role_Owner, shift.DriverID
		switch userId {
		case service.OwnerDriverID:
		case shift.DriverID:
			role, other = constants.Service_Role_Driver, service.OwnerDriverID
		default:
			return utils.Refuse(constants.Not_Shift_Announcer)
		}

		if shift.Status != constants.Shift_Status_Active {
			return utils.Refuse(fmt.Sprintf(constants.Shift_Not_Active, shift.Status))
		}

		var passengerIds []string
		if e := tx.Model(&postgress.ShiftPassenger{}).
			Where("shift_id = ?", shift.ID).
			Where("status = ?", constants.Shift_Passenger_Active).
			Pluck("passenger_id", &passengerIds).Error; e != nil {
			return e
		}

		author, e := readAccount(tx, userId, constants.Role_Driver)
		if e != nil {
			return e
		}

		name := displayName(shift.Name)
		message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_ANNOUNCEMENT_DRIVER, author.Name, name, request.Message)
		if role == constants.Service_Role_Owner {
			message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_ANNOUNCEMENT_OWNER, author.Name, service.Name, name, request.Message)
		}

		for _, passengerId := range passengerIds {
			result.Recipients = append(result.Recipients, passengerNotice(passengerId,
				constants.NOTIFICATION_TYPE_SHIFT_ANNOUNCEMENT, constants.NOTIFICATION_TITLE_SHIFT_ANNOUNCEMENT, message))
		}

		if !utils.IsStringEmpty(other) && other != userId {
			result.Recipients = append(result.Recipients, driverNotice(other,
				constants.NOTIFICATION_TYPE_SHIFT_ANNOUNCEMENT, constants.NOTIFICATION_TITLE_SHIFT_ANNOUNCEMENT, message))
		}

		result.Announcement = postgress.ShiftAnnouncement{
			ID:         database.GenerateUUID(),
			ShiftID:    shift.ID,
			ServiceID:  shift.ServiceID,
			AuthorID:   userId,
			AuthorRole: role,
			Message:    request.Message,
			Recipients: len(result.Recipients),
		}

		return tx.Create(&result.Announcement).Error
	})

	logger.LogInfo("Response returned from createAnnouncement", sessionId)

	return
}

// getAnnouncements pages through what was announced on a shift, newest first.
func getAnnouncements(db *gorm.DB, shiftId string, page int) (announcements []postgress.ShiftAnnouncementDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	query := db.Table("shift_announcements").Where("shift_announcements.shift_id = ?", shiftId)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Select(`
			shift_announcements.id,
			shift_announcements.shift_id,
			shift_announcements.message,
			shift_announcements.author_id,
			COALESCE(authors.name, del_authors.name, '') AS author_name,
			shift_announcements.author_role,
			shift_announcements.created_at
		`).
		Joins("LEFT JOIN users AS authors ON authors.id = shift_announcements.author_id").
		Joins("LEFT JOIN del_users AS del_authors ON del_authors.id = shift_announcements.author_id").
		Order("shift_announcements.created_at DESC, shift_announcements.id DESC").
		Limit(limit).
		Offset(offset).
		Find(&announcements).Error

	return
}

func createShiftRequest(orgCtx *gin.Context, sessionId, passengerId string, request ShiftRequestInput) (requestId string, err error) {
	logger.LogInfo("Request received in createShiftRequest", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, e := database.GetActiveUserAccount(tx.Statement.Context, passengerId, constants.Role_Passenger); e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Passenger_Not_Found)
			}
			return e
		}

		if !utils.IsStringEmpty(request.ServiceId) {
			var service postgress.PickDropService
			if e := tx.Where("id = ?", request.ServiceId).Where("status = ?", constants.Status_Active).First(&service).Error; e != nil {
				if isNotFound(e) {
					return utils.Refuse(constants.Service_Not_Found)
				}
				return e
			}
		}

		// a passenger keeps a handful of requests on the board, not a flood of them;
		// the lock settles requests posted at the same moment one after the other
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "shift:request:"+passengerId).Error; e != nil {
			return e
		}

		var open int64
		if e := tx.Model(&postgress.ShiftRequest{}).Where("passenger_id = ?", passengerId).Count(&open).Error; e != nil {
			return e
		}

		if open >= constants.Shift_Requests_Max_Open {
			return utils.Refuse(fmt.Sprintf(constants.Shift_Requests_Limit, constants.Shift_Requests_Max_Open))
		}

		points := utils.RoutePoints(request.Locations)

		row := postgress.ShiftRequest{
			ID:            database.GenerateUUID(),
			PassengerID:   passengerId,
			ServiceID:     request.ServiceId,
			ContactNumber: request.ContactNumber,
			Note:          request.Note,
			DaysOfWeek:    database.IntArray(request.DaysOfWeek),
			StartTime:     request.Locations[0].Time,
			EndTime:       request.Locations[len(request.Locations)-1].Time,
			StartLocation: points[0],
			EndLocation:   points[len(points)-1],
			RoutePoints:   pq.StringArray(points),
		}

		if e := tx.Create(&row).Error; e != nil {
			return e
		}
		requestId = row.ID

		locations := make([]postgress.ShiftRequestLocation, 0, len(request.Locations))
		for index, location := range request.Locations {
			locations = append(locations, postgress.ShiftRequestLocation{
				ID:             database.GenerateUUID(),
				ShiftRequestID: row.ID,
				Sequence:       index + 1,
				Location:       location.Location,
				Lat:            location.Lat,
				Lng:            location.Lng,
				Time:           location.Time,
			})
		}

		return tx.Create(&locations).Error
	})

	logger.LogInfo("Response returned from createShiftRequest", sessionId)

	return
}

// getShiftRequests is both a passenger's own list and the owners' search, matching
// places along the whole requested route the way the ride request search does.
func getShiftRequests(orgCtx *gin.Context, scope func(*gorm.DB) *gorm.DB, filter shiftRequestSearch, page int) (
	requests []postgress.ShiftRequestDetails,
	locations []postgress.ShiftRequestLocation,
	totalRows int64,
	err error,
) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	query := scope(db.Table("shift_requests").
		Joins("LEFT JOIN users AS passengers ON passengers.id = shift_requests.passenger_id").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = shift_requests.service_id"))

	if !utils.IsStringEmpty(filter.Search) {
		term := utils.LikeTerm(filter.Search)
		query = query.Where(`(
			shift_requests.start_location ILIKE ?
			OR shift_requests.end_location ILIKE ?
			OR EXISTS (SELECT 1 FROM unnest(shift_requests.route_points) AS point WHERE point ILIKE ?)
		)`, term, term, term)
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

	if err = query.Select(`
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
		Limit(limit).
		Offset(offset).
		Find(&requests).Error; err != nil {
		return
	}

	if len(requests) == 0 {
		return
	}

	requestIds := make([]string, 0, len(requests))
	for _, request := range requests {
		requestIds = append(requestIds, request.ID)
	}

	err = db.Where("shift_request_id IN ?", requestIds).
		Order("shift_request_id ASC, sequence ASC").
		Find(&locations).Error

	return
}

func deleteShiftRequest(orgCtx *gin.Context, sessionId, passengerId, requestId string) (err error) {
	logger.LogInfo("Request received in deleteShiftRequest", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row postgress.ShiftRequest
		if e := forUpdate(tx).Where("id = ?", requestId).Where("passenger_id = ?", passengerId).First(&row).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Request_Not_Found)
			}
			return e
		}

		return database.ArchiveShiftRequests(tx, []postgress.ShiftRequest{row}, []string{row.ID}, passengerId)
	})

	logger.LogInfo("Response returned from deleteShiftRequest", sessionId)

	return
}

// checkTripRateable returns the occurrence of the shift on that date when the passenger
// was on it and travelled, and it has started, by its driver or by the clock, and
// refuses otherwise. The occurrence is read rather than the shift, so a trip stays
// rateable after its shift is deleted.
func checkTripRateable(orgCtx *gin.Context, passengerId, shiftId, date string) (occurrence postgress.ShiftOccurrence, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if err = db.Where("shift_id = ?", shiftId).Where("occurrence_date = ?", date).First(&occurrence).Error; err != nil {
		if isNotFound(err) {
			return occurrence, utils.Refuse(fmt.Sprintf(constants.Not_An_Occurrence, date))
		}
		return
	}

	if occurrence.Status == constants.Occurrence_Status_Scheduled && occurrence.StartsAt > database.BusinessNowMinute() {
		return occurrence, utils.Refuse(constants.Rating_Trip_Not_Started)
	}

	var attendance postgress.ShiftAttendance
	if err = db.Where("occurrence_id = ?", occurrence.ID).Where("passenger_id = ?", passengerId).First(&attendance).Error; err != nil {
		if isNotFound(err) {
			return occurrence, utils.Refuse(constants.Not_Shift_Passenger)
		}
		return
	}
	if attendance.Status != constants.Attendance_Present {
		return occurrence, utils.Refuse(constants.Rating_Not_Travelled)
	}

	return
}

func notifyShiftCreated(ctx *gin.Context, sessionId, actorId string, result shiftContext) {
	name := displayName(result.Shift.Name)
	schedule := scheduleLabel(result.Shift.DaysOfWeek, result.Shift.StartDate, result.Shift.EndDate)

	var notices []notice

	if result.Shift.DriverID != actorId {
		notices = append(notices, driverNotice(result.Shift.DriverID, constants.NOTIFICATION_TYPE_SHIFT_ASSIGNED, constants.NOTIFICATION_TITLE_SHIFT_ASSIGNED,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_DRIVER_ASSIGNED, name, result.Service.Name, schedule,
				result.Shift.StartTime, result.Shift.EndTime, result.Vehicle.VehicleNumber)))
	}

	for _, passenger := range result.Passengers {
		stop := locationBySequence(result.Locations, passenger.LocationSequence)
		notices = append(notices, passengerNotice(passenger.PassengerID, constants.NOTIFICATION_TYPE_SHIFT_CREATED, constants.NOTIFICATION_TITLE_SHIFT_CREATED,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_PASSENGER_ADDED, name, result.Service.Name, schedule,
				stop.Location, stop.Time, result.Driver.Name, result.Vehicle.VehicleNumber)))
	}

	notices = append(notices, vehicleOwnerNotices(result.Vehicle, result.Shift.DriverID, actorId,
		constants.NOTIFICATION_TYPE_SHIFT_ASSIGNED, constants.NOTIFICATION_TITLE_SHIFT_ASSIGNED,
		fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_VEHICLE_ASSIGNED, result.Vehicle.VehicleNumber, name, result.Service.Name, schedule,
			result.Shift.StartTime, result.Shift.EndTime, result.Driver.Name))...)

	sendNotices(ctx, sessionId, shiftData(result.Shift.ID, result.Service.ID), notices)
}

func notifyShiftUpdated(ctx *gin.Context, sessionId, actorId string, before, after shiftContext) {
	name := displayName(after.Shift.Name)
	schedule := scheduleLabel(after.Shift.DaysOfWeek, after.Shift.StartDate, after.Shift.EndDate)
	updated := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_UPDATED, name, after.Service.Name, schedule,
		after.Shift.StartTime, after.Shift.EndTime, after.Driver.Name, after.Vehicle.VehicleNumber)

	var notices []notice

	if before.Shift.DriverID != after.Shift.DriverID {
		if before.Shift.DriverID != actorId {
			notices = append(notices, driverNotice(before.Shift.DriverID, constants.NOTIFICATION_TYPE_SHIFT_ASSIGNED, constants.NOTIFICATION_TITLE_SHIFT_ASSIGNED,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_DRIVER_UNASSIGNED, name, after.Service.Name)))
		}

		if after.Shift.DriverID != actorId {
			notices = append(notices, driverNotice(after.Shift.DriverID, constants.NOTIFICATION_TYPE_SHIFT_ASSIGNED, constants.NOTIFICATION_TITLE_SHIFT_ASSIGNED,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_DRIVER_ASSIGNED, name, after.Service.Name, schedule,
					after.Shift.StartTime, after.Shift.EndTime, after.Vehicle.VehicleNumber)))
		}
	} else if after.Shift.DriverID != actorId {
		notices = append(notices, driverNotice(after.Shift.DriverID, constants.NOTIFICATION_TYPE_SHIFT_UPDATED, constants.NOTIFICATION_TITLE_SHIFT_UPDATED, updated))
	}

	for _, passenger := range after.Passengers {
		notices = append(notices, passengerNotice(passenger.PassengerID, constants.NOTIFICATION_TYPE_SHIFT_UPDATED, constants.NOTIFICATION_TITLE_SHIFT_UPDATED, updated))
	}

	if before.Vehicle.ID != after.Vehicle.ID {
		notices = append(notices, vehicleOwnerNotices(before.Vehicle, before.Shift.DriverID, actorId,
			constants.NOTIFICATION_TYPE_SHIFT_ASSIGNED, constants.NOTIFICATION_TITLE_SHIFT_ASSIGNED,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_VEHICLE_UNASSIGNED, before.Vehicle.VehicleNumber, displayName(before.Shift.Name), after.Service.Name))...)

		notices = append(notices, vehicleOwnerNotices(after.Vehicle, after.Shift.DriverID, actorId,
			constants.NOTIFICATION_TYPE_SHIFT_ASSIGNED, constants.NOTIFICATION_TITLE_SHIFT_ASSIGNED,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_VEHICLE_ASSIGNED, after.Vehicle.VehicleNumber, name, after.Service.Name, schedule,
				after.Shift.StartTime, after.Shift.EndTime, after.Driver.Name))...)
	} else {
		notices = append(notices, vehicleOwnerNotices(after.Vehicle, after.Shift.DriverID, actorId,
			constants.NOTIFICATION_TYPE_SHIFT_UPDATED, constants.NOTIFICATION_TITLE_SHIFT_UPDATED, updated)...)
	}

	// a trip under way was handed over: the new driver is told to carry on, the old
	// one that it is no longer theirs, and the people travelling who is driving now
	if after.LiveTrip {
		if before.Shift.DriverID != after.Shift.DriverID {
			if after.Shift.DriverID != actorId {
				notices = append(notices, driverNotice(after.Shift.DriverID, constants.NOTIFICATION_TYPE_SHIFT_ASSIGNED, constants.NOTIFICATION_TITLE_TRIP_TAKEOVER,
					fmt.Sprintf(constants.NOTIFICATION_MESSAGE_TRIP_TAKEOVER, name, after.Service.Name, after.Vehicle.VehicleNumber)))
			}

			if before.Shift.DriverID != actorId {
				notices = append(notices, driverNotice(before.Shift.DriverID, constants.NOTIFICATION_TYPE_SHIFT_ASSIGNED, constants.NOTIFICATION_TITLE_SHIFT_ASSIGNED,
					fmt.Sprintf(constants.NOTIFICATION_MESSAGE_TRIP_RELEASED, name, after.Service.Name)))
			}
		}

		for _, passengerId := range after.LiveRiders {
			notices = append(notices, passengerNotice(passengerId, constants.NOTIFICATION_TYPE_SHIFT_UPDATED, constants.NOTIFICATION_TITLE_TRIP_HANDED_OVER,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_TRIP_HANDED_OVER, name, after.Service.Name, after.Driver.Name, after.Driver.Mobile, after.Vehicle.VehicleNumber)))
		}
	}

	sendNotices(ctx, sessionId, shiftData(after.Shift.ID, after.Service.ID), notices)
}

func notifyPassengersChanged(ctx *gin.Context, sessionId, actorId string, change passengerChange) {
	name := displayName(change.Shift.Name)
	schedule := scheduleLabel(change.Shift.DaysOfWeek, change.Shift.StartDate, change.Shift.EndDate)
	notificationType := constants.NOTIFICATION_TYPE_SHIFT_PASSENGER
	title := constants.NOTIFICATION_TITLE_SHIFT_PASSENGER

	var notices []notice

	for _, passenger := range change.Added {
		stop := locationBySequence(change.Locations, passenger.LocationSequence)
		notices = append(notices, passengerNotice(passenger.PassengerID, notificationType, title,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_PASSENGER_ADDED, name, change.Service.Name, schedule,
				stop.Location, stop.Time, change.Driver.Name, change.Vehicle.VehicleNumber)))
	}

	for _, passenger := range change.Removed {
		notices = append(notices, passengerNotice(passenger.PassengerID, notificationType, title,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_PASSENGER_REMOVED, name, change.Service.Name)))
	}

	for _, passenger := range change.Moved {
		stop := locationBySequence(change.Locations, passenger.LocationSequence)
		notices = append(notices, passengerNotice(passenger.PassengerID, notificationType, title,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_PASSENGER_MOVED, name, change.Service.Name, stop.Location, stop.Time)))
	}

	if change.Shift.DriverID != actorId {
		notices = append(notices, driverNotice(change.Shift.DriverID, notificationType, title,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_PASSENGERS_CHANGE, name, change.Service.Name,
				change.Shift.OccupiedSeats, change.Shift.SeatCapacity)))
	}

	sendNotices(ctx, sessionId, shiftData(change.Shift.ID, change.Service.ID), notices)
}

func notifyShiftDeleted(ctx *gin.Context, sessionId, actorId string, result shiftContext) {
	message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_DELETED, displayName(result.Shift.Name), result.Service.Name)
	notificationType := constants.NOTIFICATION_TYPE_SHIFT_DELETED
	title := constants.NOTIFICATION_TITLE_SHIFT_DELETED

	var notices []notice

	if result.Shift.DriverID != actorId {
		notices = append(notices, driverNotice(result.Shift.DriverID, notificationType, title, message))
	}

	for _, passenger := range result.Passengers {
		notices = append(notices, passengerNotice(passenger.PassengerID, notificationType, title, message))
	}

	notices = append(notices, vehicleOwnerNotices(result.Vehicle, result.Shift.DriverID, actorId, notificationType, title, message)...)

	sendNotices(ctx, sessionId, shiftData(result.Shift.ID, result.Service.ID), notices)
}

// notifyAttendance tells the driver of that trip and the owner, once each even when
// they are the same person.
func notifyAttendance(ctx *gin.Context, sessionId string, change attendanceChange) {
	if !change.Changed {
		return
	}

	template := constants.NOTIFICATION_MESSAGE_SHIFT_ABSENT
	if change.Attendance.Status == constants.Attendance_Present {
		template = constants.NOTIFICATION_MESSAGE_SHIFT_PRESENT
	}

	message := fmt.Sprintf(template, change.PassengerName, displayName(change.Occurrence.ShiftName),
		database.WeekdayDate(change.Occurrence.OccurrenceDate), change.Attendance.Location, change.Attendance.LocationTime)

	data := shiftData(change.Occurrence.ShiftID, change.Occurrence.ServiceID)
	data[constants.NOTIFICATION_KEY_OCCURRENCE_DATE] = change.Occurrence.OccurrenceDate

	var notices []notice
	seen := map[string]bool{}

	for _, recipient := range []string{change.Occurrence.DriverID, change.OwnerId} {
		if utils.IsStringEmpty(recipient) || seen[recipient] {
			continue
		}
		seen[recipient] = true

		notices = append(notices, driverNotice(recipient, constants.NOTIFICATION_TYPE_SHIFT_ABSENCE, constants.NOTIFICATION_TITLE_SHIFT_ABSENCE, message))
	}

	sendNotices(ctx, sessionId, data, notices)
}

// notifyDriverAttendance tells each passenger the driver marked, and the owner once
// with everybody's names, unless the owner is the driver.
func notifyDriverAttendance(ctx *gin.Context, sessionId string, change driverAttendanceChange) {
	if len(change.Changed) == 0 {
		return
	}

	occurrence := change.Occurrence
	shiftName := displayName(occurrence.ShiftName)
	date := database.WeekdayDate(occurrence.OccurrenceDate)

	riderTemplate, ownerTemplate := constants.NOTIFICATION_MESSAGE_SHIFT_MARKED_ABSENT, constants.NOTIFICATION_MESSAGE_SHIFT_DRIVER_ABSENT
	if change.Status == constants.Attendance_Present {
		riderTemplate, ownerTemplate = constants.NOTIFICATION_MESSAGE_SHIFT_MARKED_PRESENT, constants.NOTIFICATION_MESSAGE_SHIFT_DRIVER_PRESENT
	}

	var notices []notice
	names := make([]string, 0, len(change.Changed))

	for _, row := range change.Changed {
		names = append(names, change.Names[row.PassengerID])
		notices = append(notices, passengerNotice(row.PassengerID, constants.NOTIFICATION_TYPE_SHIFT_ABSENCE, constants.NOTIFICATION_TITLE_SHIFT_ABSENCE,
			fmt.Sprintf(riderTemplate, change.DriverName, shiftName, date, row.Location, row.LocationTime)))
	}

	if !utils.IsStringEmpty(change.OwnerId) && change.OwnerId != occurrence.DriverID {
		notices = append(notices, driverNotice(change.OwnerId, constants.NOTIFICATION_TYPE_SHIFT_ABSENCE, constants.NOTIFICATION_TITLE_SHIFT_ABSENCE,
			fmt.Sprintf(ownerTemplate, change.DriverName, len(change.Changed), shiftName, date, strings.Join(names, ", "))))
	}

	sendNotices(ctx, sessionId, tripData(occurrence, 0), notices)
}

// tripData is what every notification about a trip carries, and the stop it is about.
func tripData(occurrence postgress.ShiftOccurrence, sequence int) map[string]string {
	data := shiftData(occurrence.ShiftID, occurrence.ServiceID)
	data[constants.NOTIFICATION_KEY_OCCURRENCE_DATE] = occurrence.OccurrenceDate

	if sequence > 0 {
		data[constants.NOTIFICATION_KEY_STOP_SEQUENCE] = strconv.Itoa(sequence)
	}

	return data
}

// nextStopAfter is the next stop somebody travels from, 0 when nobody is left.
func nextStopAfter(travelling []postgress.ShiftAttendance, after int) int {
	next := 0
	for _, passenger := range travelling {
		if passenger.LocationSequence > after && (next == 0 || passenger.LocationSequence < next) {
			next = passenger.LocationSequence
		}
	}

	return next
}

func clockOf(at time.Time) string {
	return at.In(constants.Business_Location).Format(constants.Clock_Layout)
}

// notifyTripStarted tells everybody travelling that the trip is under way, the ones at
// the first stop the driver heads for that they are next instead, and the owner.
func notifyTripStarted(ctx *gin.Context, sessionId string, change tripChange) {
	occurrence := change.Occurrence
	name := displayName(occurrence.ShiftName)
	next := nextStopAfter(change.Travelling, 0)

	var started, coming []notice

	for _, passenger := range change.Travelling {
		if passenger.LocationSequence == next {
			coming = append(coming, passengerNotice(passenger.PassengerID, constants.NOTIFICATION_TYPE_SHIFT_STOP_NEXT, constants.NOTIFICATION_TITLE_SHIFT_STOP_NEXT,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_TRIP_STARTED_NEXT, occurrence.DriverName, name, passenger.Location, occurrence.VehicleNumber)))
			continue
		}

		started = append(started, passengerNotice(passenger.PassengerID, constants.NOTIFICATION_TYPE_SHIFT_TRIP_STARTED, constants.NOTIFICATION_TITLE_SHIFT_TRIP_STARTED,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_TRIP_STARTED, occurrence.DriverName, name, occurrence.VehicleNumber, passenger.Location, passenger.LocationTime)))
	}

	if !utils.IsStringEmpty(change.OwnerId) && change.OwnerId != occurrence.DriverID {
		started = append(started, driverNotice(change.OwnerId, constants.NOTIFICATION_TYPE_SHIFT_TRIP_STARTED, constants.NOTIFICATION_TITLE_SHIFT_TRIP_STARTED,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_TRIP_STARTED_OWNER, occurrence.DriverName, name,
				database.WeekdayDate(occurrence.OccurrenceDate), clockOf(change.At))))
	}

	sendNotices(ctx, sessionId, tripData(occurrence, 0), started)
	sendNotices(ctx, sessionId, tripData(occurrence, next), coming)
}

// notifyStopReached tells the passengers of the stop just reached that the driver is
// there, the passengers of the next stop somebody travels from that they are next, and
// the owner once the trip is over.
func notifyStopReached(ctx *gin.Context, sessionId string, change tripChange) {
	occurrence := change.Occurrence
	name := displayName(occurrence.ShiftName)
	reached := stopAt(change.Route, change.Reached)

	next := 0
	if !change.Completed {
		next = nextStopAfter(change.Travelling, change.Reached)
	}

	var arrived, coming []notice

	for _, passenger := range change.Travelling {
		switch passenger.LocationSequence {
		case change.Reached:
			arrived = append(arrived, passengerNotice(passenger.PassengerID, constants.NOTIFICATION_TYPE_SHIFT_STOP_REACHED, constants.NOTIFICATION_TITLE_SHIFT_STOP_REACHED,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_STOP_REACHED, occurrence.DriverName, reached.Location, name, occurrence.VehicleNumber)))
		case next:
			coming = append(coming, passengerNotice(passenger.PassengerID, constants.NOTIFICATION_TYPE_SHIFT_STOP_NEXT, constants.NOTIFICATION_TITLE_SHIFT_STOP_NEXT,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_STOP_NEXT, occurrence.DriverName, reached.Location, passenger.Location, name, occurrence.VehicleNumber)))
		}
	}

	sendNotices(ctx, sessionId, tripData(occurrence, change.Reached), arrived)
	sendNotices(ctx, sessionId, tripData(occurrence, next), coming)

	if change.Completed && !utils.IsStringEmpty(change.OwnerId) && change.OwnerId != occurrence.DriverID {
		sendNotices(ctx, sessionId, tripData(occurrence, 0), []notice{
			driverNotice(change.OwnerId, constants.NOTIFICATION_TYPE_SHIFT_TRIP_COMPLETED, constants.NOTIFICATION_TITLE_SHIFT_TRIP_COMPLETED,
				fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_TRIP_COMPLETED, occurrence.DriverName, name,
					database.WeekdayDate(occurrence.OccurrenceDate), clockOf(change.At))),
		})
	}
}

func notifyAnnouncement(ctx *gin.Context, sessionId string, result announcementResult) {
	data := shiftData(result.Announcement.ShiftID, result.Announcement.ServiceID)
	data[constants.NOTIFICATION_KEY_ANNOUNCEMENT_ID] = result.Announcement.ID

	sendNotices(ctx, sessionId, data, result.Recipients)
}

// publishShareLink makes a shift's or a shift request's link open it and returns the
// link. The code is the same one every time for the same id, redis only remembers which
// id it stands for. A link that cannot be saved is not given out, the shift or request
// it belongs to is already made and must not fail over it.
func publishShareLink(sessionId, urlType, id string) string {
	code := utils.GenerateShortCode(id)

	if err := redis.SetRedisValue(database.DatabaseConn.RedisConn, shareKey(urlType, code), id); err != nil {
		logger.LogError(sessionId, "failed to save the share link error: "+err.Error())
		return ""
	}

	return utils.CreateOpenRideLink(urlType, code)
}

// shareKey keeps a shift's codes apart from a shift request's and from a ride's, so
// opening one kind of link at another kind's address can never touch the other's.
func shareKey(urlType, code string) string {
	return urlType + ":" + code
}

func retractShareLink(sessionId, urlType, id string) {
	if err := redis.DeleteRedisValue(database.DatabaseConn.RedisConn, shareKey(urlType, utils.GenerateShortCode(id))); err != nil {
		logger.LogError(sessionId, "failed to remove the share link error: "+err.Error())
	}
}

// resolveShareLink gives the id a code stands for if that shift or request is still
// there, and takes the code away if it is not. A shift ended by the clock, or a request
// gone with its passenger's account, never went through the calls that remove a link,
// this is where their links stop.
func resolveShareLink(orgCtx *gin.Context, sessionId, code string, isShift bool) (id string, err error) {
	urlType := constants.LIKE_TYPE_SHIFT_REQUEST_URL
	if isShift {
		urlType = constants.LIKE_TYPE_SHIFT_URL
	}

	if id, err = redis.GetRedisValue(database.DatabaseConn.RedisConn, shareKey(urlType, code)); err != nil || utils.IsStringEmpty(id) {
		return "", nil
	}

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var found string
	if isShift {
		err = db.Model(&postgress.Shift{}).Where("id = ?", id).Where("status = ?", constants.Shift_Status_Active).Limit(1).Pluck("id", &found).Error
	} else {
		err = db.Model(&postgress.ShiftRequest{}).Where("id = ?", id).Limit(1).Pluck("id", &found).Error
	}
	if err != nil {
		return "", err
	}

	if found == "" {
		retractShareLink(sessionId, urlType, id)
	}

	return found, nil
}

////////////////////////////// PASSENGER BROWSING //////////////////////////////

// isServiceMember is whether the passenger belongs to the service, approved.
func isServiceMember(db *gorm.DB, serviceId, passengerId string) (bool, error) {
	var count int64
	err := db.Model(&postgress.PickDropPassenger{}).
		Where("service_id = ?", serviceId).
		Where("passenger_id = ?", passengerId).
		Where("status = ?", constants.Membership_Status_Approved).
		Count(&count).Error

	return count > 0, err
}

// passengerStanding says which of the shifts the passenger is on and which they have a
// request waiting on.
func passengerStanding(orgCtx *gin.Context, passengerId string, shiftIds []string) (riding, pending map[string]bool, err error) {
	riding, pending = map[string]bool{}, map[string]bool{}

	if len(shiftIds) == 0 {
		return
	}

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var onIds []string
	if err = db.Model(&postgress.ShiftPassenger{}).
		Where("passenger_id = ?", passengerId).
		Where("status = ?", constants.Shift_Passenger_Active).
		Where("shift_id IN ?", shiftIds).
		Pluck("shift_id", &onIds).Error; err != nil {
		return
	}

	var waitingIds []string
	if err = db.Model(&postgress.ShiftJoinRequest{}).
		Where("passenger_id = ?", passengerId).
		Where("status = ?", constants.Join_Request_Pending).
		Where("shift_id IN ?", shiftIds).
		Pluck("shift_id", &waitingIds).Error; err != nil {
		return
	}

	for _, id := range onIds {
		riding[id] = true
	}

	for _, id := range waitingIds {
		pending[id] = true
	}

	return
}

// markStanding tells a passenger how they stand with a shift, and what they may do.
func markStanding(summary *ShiftSummary, riding, pending bool) {
	switch {
	case riding:
		summary.MyStatus = "on_shift"
	case pending:
		summary.MyStatus = "request_pending"
	}

	summary.CanRequestSeat = !riding && !pending && summary.Term &&
		summary.Status == constants.Shift_Status_Active && summary.Seats.RemainingSeats > 0

	// the driver's number is for the people riding with them
	if !riding {
		summary.DriverMobile = ""
	}
}

////////////////////////////// JOIN REQUESTS //////////////////////////////

type joinContext struct {
	Request   postgress.ShiftJoinRequest
	Shift     postgress.Shift
	Service   postgress.PickDropService
	Stop      postgress.ShiftLocation
	Passenger string
}

// createShiftJoin writes a passenger's request for a seat on a term shift. The shift row
// is held while it is written, so two requests cannot both pass a check the other is
// changing, and the seat is checked again when the owner approves it.
func createShiftJoin(orgCtx *gin.Context, sessionId, passengerId string, request ShiftJoinInput) (result joinContext, err error) {
	logger.LogInfo("Request received in createShiftJoin", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var shift postgress.Shift
		e := forUpdate(tx).Where("id = ?", request.ShiftId).First(&shift).Error
		if isNotFound(e) {
			return utils.Refuse(constants.Shift_Not_Found)
		}
		if e != nil {
			return e
		}

		member, e := isServiceMember(tx, shift.ServiceID, passengerId)
		if e != nil {
			return e
		}
		if !member {
			// a shift of a service they are not in does not exist as far as they know
			return utils.Refuse(constants.Shift_Not_Found)
		}

		if shift.Status != constants.Shift_Status_Active {
			return utils.Refuse(fmt.Sprintf(constants.Shift_Not_Active, shift.Status))
		}

		if !shift.Term {
			return utils.Refuse(constants.Not_A_Term_Shift)
		}

		var locations []postgress.ShiftLocation
		if e = tx.Where("shift_id = ?", shift.ID).Order("sequence ASC").Find(&locations).Error; e != nil {
			return e
		}

		if request.LocationSequence > len(locations) {
			return utils.Refuse(fmt.Sprintf(constants.Invalid_Data, fmt.Sprintf("location sequence, the route has %d stop(s)", len(locations))))
		}

		var riding int64
		if e = tx.Model(&postgress.ShiftPassenger{}).
			Where("shift_id = ?", shift.ID).
			Where("passenger_id = ?", passengerId).
			Where("status = ?", constants.Shift_Passenger_Active).
			Count(&riding).Error; e != nil {
			return e
		}
		if riding > 0 {
			return utils.Refuse(fmt.Sprintf(constants.Passenger_Already_On, "You are"))
		}

		var waiting int64
		if e = tx.Model(&postgress.ShiftJoinRequest{}).
			Where("shift_id = ?", shift.ID).
			Where("passenger_id = ?", passengerId).
			Where("status = ?", constants.Join_Request_Pending).
			Count(&waiting).Error; e != nil {
			return e
		}
		if waiting > 0 {
			return utils.Refuse(constants.Join_Already_Pending)
		}

		if shift.OccupiedSeats >= shift.SeatCapacity {
			return utils.Refuse(constants.Join_Shift_Full)
		}

		// a driver cannot take a seat on the shift they drive
		if e = refuseDriverAsPassenger(tx, shift.DriverID, []string{passengerId}); e != nil {
			return e
		}

		var service postgress.PickDropService
		if e = tx.Where("id = ?", shift.ServiceID).First(&service).Error; e != nil {
			return e
		}

		now := time.Now()
		row := postgress.ShiftJoinRequest{
			ID:               database.GenerateUUID(),
			ShiftID:          shift.ID,
			ServiceID:        shift.ServiceID,
			PassengerID:      passengerId,
			LocationSequence: request.LocationSequence,
			Note:             request.Note,
			Status:           constants.Join_Request_Pending,
			RequestedAt:      now,
		}

		if e = tx.Create(&row).Error; e != nil {
			return e
		}

		names, e := passengerNames(tx, []string{passengerId})
		if e != nil {
			return e
		}

		result = joinContext{
			Request:   row,
			Shift:     shift,
			Service:   service,
			Stop:      locationBySequence(locations, request.LocationSequence),
			Passenger: names[passengerId],
		}

		return nil
	})

	logger.LogInfo("Response returned from createShiftJoin", sessionId)

	return
}

// withdrawShiftJoin takes back a request nobody has decided yet.
func withdrawShiftJoin(orgCtx *gin.Context, sessionId, passengerId, requestId string) (err error) {
	logger.LogInfo("Request received in withdrawShiftJoin", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row postgress.ShiftJoinRequest
		e := forUpdate(tx).Where("id = ?", requestId).Where("passenger_id = ?", passengerId).First(&row).Error
		if isNotFound(e) {
			return utils.Refuse(constants.Join_Request_Not_Found)
		}
		if e != nil {
			return e
		}

		if row.Status != constants.Join_Request_Pending {
			return utils.Refuse(fmt.Sprintf(constants.Join_Request_Decided, row.Status))
		}

		return tx.Model(&row).Updates(map[string]interface{}{
			"status":     constants.Join_Request_Withdrawn,
			"decided_at": time.Now(),
			"decided_by": passengerId,
		}).Error
	})

	logger.LogInfo("Response returned from withdrawShiftJoin", sessionId)

	return
}

// getShiftJoins pages through join requests within a scope: a passenger's own, or
// those of the owner's service.
func getShiftJoins(orgCtx *gin.Context, scope func(*gorm.DB) *gorm.DB, status string, page int) (rows []postgress.ShiftJoinRequestDetails, totalRows int64, err error) {
	limit, offset := pageBounds(page)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	query := scope(database.DatabaseConn.Postgres.WithContext(ctx).Table("shift_join_requests").
		Joins("JOIN shifts ON shifts.id = shift_join_requests.shift_id").
		Joins("LEFT JOIN pick_drop_services ON pick_drop_services.id = shift_join_requests.service_id").
		Joins("LEFT JOIN users AS passengers ON passengers.id = shift_join_requests.passenger_id").
		Joins("LEFT JOIN users AS passenger_parents ON passenger_parents.id = passengers.parent_id").
		Joins("LEFT JOIN shift_locations ON shift_locations.shift_id = shift_join_requests.shift_id AND shift_locations.sequence = shift_join_requests.location_sequence"))

	if status != constants.Shift_Status_All {
		query = query.Where("shift_join_requests.status = ?", status)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	order := "shift_join_requests.requested_at DESC"
	if status == constants.Join_Request_Pending {
		order = "shift_join_requests.requested_at ASC"
	}

	err = query.Select(`
			shift_join_requests.id,
			shift_join_requests.shift_id,
			shifts.name AS shift_name,
			shifts.status AS shift_status,
			shift_join_requests.service_id,
			COALESCE(pick_drop_services.name, '') AS service_name,
			shift_join_requests.passenger_id,
			COALESCE(passengers.name, '') AS passenger_name,
			COALESCE(passengers.mobile, passenger_parents.mobile, '') AS passenger_mobile,
			shift_join_requests.location_sequence,
			COALESCE(shift_locations.location, '') AS location,
			COALESCE(shift_locations.time, '') AS location_time,
			shift_join_requests.note,
			shift_join_requests.status,
			shifts.seat_capacity,
			shifts.occupied_seats,
			shift_join_requests.requested_at,
			shift_join_requests.decided_at,
			shift_join_requests.decision_note`).
		Order(order).
		Limit(limit).
		Offset(offset).
		Scan(&rows).Error

	return
}

// decidedJoin is what a decision leaves behind for its notifications: the passenger
// change an approval made, or the shift a rejection was about.
type decidedJoin struct {
	Approved bool
	Change   passengerChange
	Request  postgress.ShiftJoinRequest
	Shift    postgress.Shift
	Service  postgress.PickDropService
	Reason   string
}

// decideShiftJoin approves or rejects one request. An approval puts the passenger on the
// shift through the very code the owner's own add uses, in the same transaction, so a
// seat that cannot be given, a clash, a full vehicle, refuses the approval and leaves
// the request waiting.
func decideShiftJoin(orgCtx *gin.Context, sessionId, ownerId string, decision ShiftJoinDecision) (result decidedJoin, err error) {
	logger.LogInfo("Request received in decideShiftJoin", sessionId)

	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		service, e := getOwnedActiveService(tx, ownerId)
		if e != nil {
			return e
		}

		var row postgress.ShiftJoinRequest
		e = forUpdate(tx).Where("id = ?", decision.RequestId).Where("service_id = ?", service.ID).First(&row).Error
		if isNotFound(e) {
			return utils.Refuse(constants.Join_Request_Not_Found)
		}
		if e != nil {
			return e
		}

		if row.Status != constants.Join_Request_Pending {
			return utils.Refuse(fmt.Sprintf(constants.Join_Request_Decided, row.Status))
		}

		now := time.Now()
		update := map[string]interface{}{
			"decided_by":    ownerId,
			"decided_at":    &now,
			"decision_note": decision.Reason,
		}

		result = decidedJoin{Approved: decision.Approve, Request: row, Service: service, Reason: decision.Reason}

		if decision.Approve {
			update["status"] = constants.Join_Request_Approved

			if e = applyPassengerChange(tx, ownerId, UpdateShiftPassengersRequest{
				ShiftId: row.ShiftID,
				Add:     []ShiftPassengerInput{{PassengerId: row.PassengerID, LocationSequence: row.LocationSequence}},
			}, &result.Change); e != nil {
				return e
			}

			result.Shift = result.Change.Shift
		} else {
			update["status"] = constants.Join_Request_Rejected

			if e = tx.Where("id = ?", row.ShiftID).First(&result.Shift).Error; e != nil {
				return e
			}
		}

		return tx.Model(&postgress.ShiftJoinRequest{}).Where("id = ?", row.ID).Updates(update).Error
	})

	logger.LogInfo("Response returned from decideShiftJoin", sessionId)

	return
}

////////////////////////////// TERM SHIFT NOTIFICATIONS //////////////////////////////

func notifyShiftExtended(ctx *gin.Context, sessionId, actorId string, before, after shiftContext) {
	name := displayName(after.Shift.Name)
	message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_EXTENDED, name, after.Service.Name, after.Shift.EndDate, before.Shift.EndDate)

	var notices []notice

	if after.Shift.DriverID != actorId {
		notices = append(notices, driverNotice(after.Shift.DriverID, constants.NOTIFICATION_TYPE_SHIFT_UPDATED, constants.NOTIFICATION_TITLE_SHIFT_EXTENDED, message))
	}

	for _, passenger := range after.Passengers {
		notices = append(notices, passengerNotice(passenger.PassengerID, constants.NOTIFICATION_TYPE_SHIFT_UPDATED, constants.NOTIFICATION_TITLE_SHIFT_EXTENDED, message))
	}

	notices = append(notices, vehicleOwnerNotices(after.Vehicle, after.Shift.DriverID, actorId,
		constants.NOTIFICATION_TYPE_SHIFT_UPDATED, constants.NOTIFICATION_TITLE_SHIFT_EXTENDED, message)...)

	sendNotices(ctx, sessionId, shiftData(after.Shift.ID, after.Service.ID), notices)
}

func notifyJoinRequested(ctx *gin.Context, sessionId string, result joinContext) {
	owner := driverNotice(result.Service.OwnerDriverID, constants.NOTIFICATION_TYPE_SHIFT_JOIN_REQUEST, constants.NOTIFICATION_TITLE_SHIFT_JOIN_REQUEST,
		fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_JOIN_REQUEST, displayName(result.Passenger), displayName(result.Shift.Name),
			result.Service.Name, result.Stop.Location, result.Stop.Time))

	sendNotices(ctx, sessionId, shiftData(result.Shift.ID, result.Service.ID), []notice{owner})
}

// notifyJoinDecided tells the passenger a request was declined. An approval is told by
// the passenger change itself, the same message an owner's own add sends.
func notifyJoinDecided(ctx *gin.Context, sessionId, actorId string, decided decidedJoin) {
	if decided.Approved {
		notifyPassengersChanged(ctx, sessionId, actorId, decided.Change)
		return
	}

	message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_JOIN_REJECTED, displayName(decided.Shift.Name), decided.Service.Name)
	if !utils.IsStringEmpty(decided.Reason) {
		message += " " + decided.Reason
	}

	sendNotices(ctx, sessionId, shiftData(decided.Shift.ID, decided.Service.ID), []notice{
		passengerNotice(decided.Request.PassengerID, constants.NOTIFICATION_TYPE_SHIFT_JOIN_DECISION, constants.NOTIFICATION_TITLE_SHIFT_JOIN_DECISION, message),
	})
}

////////////////////////////// CHAT //////////////////////////////

// createShiftFromPoll builds the shift, and its way back when asked, in one
// transaction with closing the poll and tying the shift to the poll's group, so a poll
// makes at most one shift however often it is asked.
func createShiftFromPoll(orgCtx *gin.Context, ownerId string, request CreateShiftFromPollRequest) (result, returned shiftContext, posted pollPost, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		service, e := getOwnedActiveService(tx, ownerId)
		if e != nil {
			return e
		}

		var poll postgress.ChatPoll
		if e = forUpdate(tx).Where("id = ?", request.PollId).Take(&poll).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Chat_Poll_Not_Found)
			}
			return e
		}

		if e = tx.Where("id = ? AND service_id = ? AND status = ?", poll.GroupID, service.ID, constants.Chat_Group_Status_Active).
			Take(&posted.Group).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Chat_Poll_Not_Found)
			}
			return e
		}

		// a shift since deleted leaves the poll free to make another
		if !utils.IsStringEmpty(poll.ShiftID) {
			var count int64
			if e = tx.Model(&postgress.Shift{}).Where("id = ?", poll.ShiftID).Count(&count).Error; e != nil {
				return e
			}
			if count > 0 {
				return utils.Refuse(constants.Chat_Poll_Has_Shift)
			}
		}

		createRequest, e := requestFromPoll(tx, poll, request)
		if e != nil {
			return e
		}

		if result, e = createShiftIn(tx, ownerId, createRequest, ""); e != nil {
			return e
		}

		links := []postgress.ChatGroupShift{{GroupID: poll.GroupID, ShiftID: result.Shift.ID, CreatedBy: ownerId}}

		if createRequest.ReturnShift != nil {
			if returned, e = createShiftIn(tx, ownerId, returnRequest(createRequest), result.Shift.ID); e != nil {
				return e
			}
			links = append(links, postgress.ChatGroupShift{GroupID: poll.GroupID, ShiftID: returned.Shift.ID, CreatedBy: ownerId})
		}

		if e = tx.Create(&links).Error; e != nil {
			return e
		}

		now := time.Now()
		updates := map[string]interface{}{"shift_id": result.Shift.ID, "status": constants.Chat_Poll_Closed, "updated_at": now}
		if poll.ClosedAt == nil {
			updates["closed_at"] = &now
		}
		if e = tx.Model(&postgress.ChatPoll{}).Where("id = ?", poll.ID).Updates(updates).Error; e != nil {
			return e
		}

		posted.Message = chatSystemMessage(poll.GroupID, fmt.Sprintf(constants.Chat_System_Shift_Created, result.Shift.Name, poll.Question),
			map[string]string{constants.NOTIFICATION_KEY_SHIFT_ID: result.Shift.ID, constants.NOTIFICATION_KEY_POLL_ID: poll.ID})

		return database.PostChatMessage(tx, &posted.Message)
	})

	return
}

// requestFromPoll is the poll written out as the request for a new shift, and checked
// like one.
func requestFromPoll(tx *gorm.DB, poll postgress.ChatPoll, request CreateShiftFromPollRequest) (created CreateShiftRequest, err error) {
	driverId := request.DriverId
	if utils.IsStringEmpty(driverId) {
		driverId = poll.DriverID
	}
	if utils.IsStringEmpty(driverId) {
		return created, utils.Refuse(constants.Chat_Poll_No_Driver)
	}

	var options []postgress.ChatPollOption
	if err = tx.Where("poll_id = ?", poll.ID).Order("time, position").Find(&options).Error; err != nil {
		return
	}

	votes, err := database.ChatPollVotes(tx, poll.ID)
	if err != nil {
		return
	}

	type stop struct {
		optionId string
		location utils.RouteLocation
	}

	stops := make([]stop, 0, len(options)+len(request.ExtraStops))
	for _, option := range options {
		stops = append(stops, stop{optionId: option.ID, location: utils.RouteLocation{Location: option.Text, Lat: option.Lat, Lng: option.Lng, Time: option.Time}})
	}
	for _, location := range request.ExtraStops {
		stops = append(stops, stop{location: location})
	}
	sort.SliceStable(stops, func(i, j int) bool { return stops[i].location.Time < stops[j].location.Time })

	created = CreateShiftRequest{
		DriverId:    driverId,
		VehicleId:   poll.VehicleID,
		DaysOfWeek:  request.DaysOfWeek,
		StartDate:   request.StartDate,
		EndDate:     request.EndDate,
		Term:        request.Term,
		ReturnShift: request.ReturnShift,
		Locations:   make([]utils.RouteLocation, 0, len(stops)),
		Passengers:  []ShiftPassengerInput{},
	}

	sequences := map[string]int{}
	for index, item := range stops {
		created.Locations = append(created.Locations, item.location)
		if item.optionId != "" {
			sequences[item.optionId] = index + 1
		}
	}

	excluded := map[string]bool{}
	for _, id := range request.ExcludePassengerIds {
		excluded[id] = true
	}

	for _, vote := range votes {
		if !excluded[vote.UserID] {
			created.Passengers = append(created.Passengers, ShiftPassengerInput{PassengerId: vote.UserID, LocationSequence: sequences[vote.OptionID]})
		}
	}

	if e := ValidateCreateShift(&created); e != nil {
		return created, utils.Refuse(e.Error())
	}

	return created, nil
}

func chatSystemMessage(groupId, body string, data map[string]string) postgress.ChatMessage {
	encoded, err := json.Marshal(data)
	if err != nil {
		logger.LogError(constants.DEFAULT_SESSION, err)
	}

	return postgress.ChatMessage{
		GroupID: groupId,
		Kind:    constants.Chat_Message_System,
		Body:    body,
		Data:    string(encoded),
	}
}

const chatPostTimeout = 3 * time.Second

// tellChatGroups says how a trip is going in every group the shift is tied to. It
// comes after the trip has moved and its own notifications have gone, and a failure
// here is only logged: the chat must never stand between a driver and their trip.
func tellChatGroups(sessionId string, occurrence postgress.ShiftOccurrence, sequence int, body string, skipPush map[string]bool) {
	defer func() {
		if r := recover(); r != nil {
			logger.LogError(sessionId, fmt.Errorf("panic recovered: %v", r))
		}
	}()

	// the driver is waiting on this request, the chat gets a few seconds and no more
	ctx, cancel := context.WithTimeout(context.Background(), chatPostTimeout)
	defer cancel()
	db := database.DatabaseConn.Postgres.WithContext(ctx)

	groups, err := database.ActiveChatGroupsOfShift(db, occurrence.ShiftID)
	if err != nil {
		logger.LogError(sessionId, "failed to read the chat groups of the shift error: "+err.Error())
		return
	}

	for _, group := range groups {
		message := chatSystemMessage(group.ID, body, tripData(occurrence, sequence))
		if err = db.Transaction(func(tx *gorm.DB) error {
			return database.PostChatMessage(tx, &message)
		}); err != nil {
			logger.LogError(sessionId, "failed to post the trip to the chat error: "+err.Error())
			continue
		}

		utils.DeliverChatMessage(sessionId, group, message, "", body, skipPush)
	}
}

// tellChatTripStarted and tellChatStopReached push only those in the group who did not
// just get the trip's own notification.
func tellChatTripStarted(sessionId string, change tripChange) {
	occurrence := change.Occurrence

	first := nextStopAfter(change.Travelling, 0)
	if first == 0 {
		first = 1
	}
	stop := stopAt(change.Route, first)

	skip := map[string]bool{occurrence.DriverID: true, change.OwnerId: true}
	for _, passenger := range change.Travelling {
		skip[passenger.PassengerID] = true
	}

	tellChatGroups(sessionId, occurrence, 0,
		fmt.Sprintf(constants.Chat_System_Trip_Started, occurrence.DriverName, displayName(occurrence.ShiftName), stop.Location, stop.Time), skip)
}

func tellChatStopReached(sessionId string, change tripChange) {
	occurrence := change.Occurrence
	reached := stopAt(change.Route, change.Reached)

	next := 0
	if !change.Completed {
		next = nextStopAfter(change.Travelling, change.Reached)
		if next == 0 {
			next = change.Reached + 1
		}
	}

	body := fmt.Sprintf(constants.Chat_System_Stop_Reached, occurrence.DriverName, reached.Location)
	if next > 0 {
		body = fmt.Sprintf(constants.Chat_System_Stop_Next, occurrence.DriverName, reached.Location, stopAt(change.Route, next).Location)
	}
	if change.Completed {
		body += ". " + fmt.Sprintf(constants.Chat_System_Trip_Done, displayName(occurrence.ShiftName))
	}

	skip := map[string]bool{occurrence.DriverID: true, change.OwnerId: true}
	for _, passenger := range change.Travelling {
		if passenger.LocationSequence == change.Reached || (!change.Completed && passenger.LocationSequence == next) {
			skip[passenger.PassengerID] = true
		}
	}

	tellChatGroups(sessionId, occurrence, change.Reached, body, skip)
}

// sharingUntil is when a trip under way stops being followed.
func sharingUntil(occurrence postgress.ShiftOccurrence) (until time.Time, err error) {
	start, err := time.ParseInLocation(constants.Minute_Datetime_Layout, occurrence.StartsAt, constants.Business_Location)
	if err != nil {
		return
	}

	if until, err = time.ParseInLocation(constants.Minute_Datetime_Layout, occurrence.EndsAt, constants.Business_Location); err != nil {
		return
	}

	if occurrence.StartedAt != nil {
		if late := occurrence.StartedAt.Add(until.Sub(start)); late.After(until) {
			until = late
		}
	}

	return until.Add(time.Duration(constants.Trip_Location_Grace_Minutes) * time.Minute).In(constants.Business_Location), nil
}

// tripFollowers is who may follow a trip besides its driver: the owner of the service,
// the owner of the vehicle and every passenger on it, absent for the day or not.
func tripFollowers(db *gorm.DB, occurrence postgress.ShiftOccurrence) (userIds []string, err error) {
	err = db.Raw(`
		SELECT passenger_id FROM shift_attendances WHERE occurrence_id = ?
		UNION SELECT owner_driver_id FROM pick_drop_services WHERE id = ?
		UNION SELECT driver_id FROM vehicles WHERE id = ?
	`, occurrence.ID, occurrence.ServiceID, occurrence.VehicleID).Scan(&userIds).Error

	followers := userIds[:0]
	for _, userId := range userIds {
		if userId != occurrence.DriverID && !utils.IsStringEmpty(userId) {
			followers = append(followers, userId)
		}
	}

	return followers, err
}

// lastTripLocation is where the trip's driver of the moment last was, nil when nothing
// has come from their phone.
func lastTripLocation(sessionId string, occurrence postgress.ShiftOccurrence) *TripLocation {
	value, err := redis.GetRedisValue(database.DatabaseConn.RedisConn, redis.TRIP_LOCATION_KEY+occurrence.ID)
	if err != nil {
		return nil
	}

	var stored storedTripLocation
	if err = json.Unmarshal([]byte(value), &stored); err != nil {
		logger.LogError(sessionId, err)
		return nil
	}

	if stored.DriverId != occurrence.DriverID {
		return nil
	}

	return &stored.Location
}

// shareTripLocation keeps a point from the driver of the trip under way and sends it to
// everybody following. A point older than the one already kept is dropped.
func shareTripLocation(orgCtx *gin.Context, sessionId, driverId string, request TripLocationRequest) (resp TripLocationResponse, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var occurrence postgress.ShiftOccurrence
	if err = db.Where("driver_id = ?", driverId).
		Where("status = ?", constants.Occurrence_Status_In_Transit).
		First(&occurrence).Error; err != nil {
		if isNotFound(err) {
			err = utils.Refuse(constants.Location_Not_Shared)
		}
		return
	}

	until, err := sharingUntil(occurrence)
	if err != nil {
		return
	}

	if !time.Now().Before(until) {
		err = utils.Refuse(constants.Location_Not_Shared)
		return
	}

	resp = TripLocationResponse{
		ShiftId:      occurrence.ShiftID,
		Date:         occurrence.OccurrenceDate,
		Status:       occurrence.Status,
		Sharing:      true,
		SharingUntil: &until,
	}

	point := TripLocation{
		Latitude:   *request.Latitude,
		Longitude:  *request.Longitude,
		Accuracy:   request.Accuracy,
		SpeedKmh:   math.Round(request.Speed*constants.Kmh_Per_Knot*10) / 10,
		Bearing:    request.Bearing,
		RecordedAt: time.Unix(request.Timestamp, 0).In(constants.Business_Location),
	}

	if last := lastTripLocation(sessionId, occurrence); last != nil && point.RecordedAt.Before(last.RecordedAt) {
		resp.Location = last
		return
	}

	encoded, err := json.Marshal(storedTripLocation{DriverId: driverId, Location: point})
	if err != nil {
		return
	}

	if err = redis.SetRedisValueTTL(database.DatabaseConn.RedisConn, redis.TRIP_LOCATION_KEY+occurrence.ID,
		string(encoded), time.Duration(constants.Trip_Location_TTL_Hours)*time.Hour); err != nil {
		return
	}

	resp.Location = &point

	followers, err := tripFollowers(db, occurrence)
	if err != nil {
		return
	}

	utils.PublishChatEvent(sessionId, followers, constants.Chat_Event_Trip_Location, resp)

	return
}

// tripLocationView is what a follower of one trip sees of where it is.
func tripLocationView(orgCtx *gin.Context, sessionId, userId, shiftId, date string, asPassenger bool) (resp TripLocationResponse, err error) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	occurrence, found, err := getOccurrence(db, shiftId, date)
	if err != nil {
		return
	}

	if !found {
		err = utils.Refuse(fmt.Sprintf(constants.Not_An_Occurrence, date))
		return
	}

	if asPassenger {
		var seats int64
		if err = db.Model(&postgress.ShiftAttendance{}).
			Where("occurrence_id = ? AND passenger_id = ?", occurrence.ID, userId).
			Count(&seats).Error; err != nil {
			return
		}

		if seats == 0 {
			err = utils.Refuse(constants.Not_Shift_Passenger)
			return
		}
	} else {
		allowed, e := mayReadTrip(db, userId, occurrence)
		if e != nil {
			err = e
			return
		}

		if !allowed {
			err = utils.Refuse(constants.Operation_Not_Permitted)
			return
		}
	}

	resp = TripLocationResponse{ShiftId: occurrence.ShiftID, Date: occurrence.OccurrenceDate, Status: occurrence.Status}

	if occurrence.Status != constants.Occurrence_Status_In_Transit {
		return
	}

	until, err := sharingUntil(occurrence)
	if err != nil {
		return
	}

	if time.Now().Before(until) {
		resp.Sharing = true
		resp.SharingUntil = &until
		resp.Location = lastTripLocation(sessionId, occurrence)
	}

	return
}

// endTripLocation forgets where a finished trip's driver was and tells those following
// it that there is nothing more to follow.
func endTripLocation(orgCtx *gin.Context, sessionId string, occurrence postgress.ShiftOccurrence) {
	ctx, cancel := withTimeout(orgCtx)
	defer cancel()

	if err := redis.DeleteRedisValue(database.DatabaseConn.RedisConn, redis.TRIP_LOCATION_KEY+occurrence.ID); err != nil {
		logger.LogError(sessionId, err)
	}

	followers, err := tripFollowers(database.DatabaseConn.Postgres.WithContext(ctx), occurrence)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	utils.PublishChatEvent(sessionId, followers, constants.Chat_Event_Trip_Ended, TripLocationResponse{
		ShiftId: occurrence.ShiftID,
		Date:    occurrence.OccurrenceDate,
		Status:  occurrence.Status,
	})
}
