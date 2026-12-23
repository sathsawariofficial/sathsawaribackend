package ride

import (
	"context"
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

func CreateRide(ctx *gin.Context, sessionId string, request RideCreationRequest) (rideId, openURL string, err error) {
	logger.LogInfo("Request received in CreateRide", sessionId)

	vehicle, err := getVehicleById(ctx, request.VehicleId)
	if err != nil {
		logger.LogError(sessionId, "failed to get vehicle error: "+err.Error())
		err = errors.New(constants.Vehicle_Not_Found)
		return
	}
	if utils.IsStringEmpty(vehicle.ID) {
		logger.LogError(sessionId, "failed to get vehicle error")
		err = errors.New(constants.Vehicle_Not_Found)
		return
	}

	// a driver can only put a ride on a vehicle of their own
	if vehicle.DriverId != request.EXTDriverId {
		logger.LogError(sessionId, "the vehicle does not belong to the driver")
		err = errors.New(constants.Vehicle_Not_Found)
		return
	}

	// a vehicle registered before seats were recorded holds 0, ride share keeps
	// working on it exactly as before until its seats are set, and from then on no
	// ride may offer more seats than the vehicle has
	if vehicle.NumberOfSeats > 0 && request.NumberOfSeats > vehicle.NumberOfSeats {
		err = fmt.Errorf(constants.Ride_Seats_Exceed_Vehicle, vehicle.NumberOfSeats)
		logger.LogError(sessionId, err)
		return
	}

	// every ride the request lays down, the first one and each repeat of a series
	slots, err := rideSlots(request)
	if err != nil {
		logger.LogError(sessionId, "failed to lay out the rides error: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "ride dates")
		return
	}

	logger.LogDebug("rides to create", sessionId, fmt.Sprintf("recurring: %v, frequency: %d, period: %d, rides: %d", request.IsRecurring, request.Frequency, request.Period, len(slots)))

	// a series whose rides run into each other would need the vehicle twice at once
	if date, overlaps := seriesOverlap(slots); overlaps {
		err = fmt.Errorf(constants.Ride_Series_Overlap, date)
		logger.LogError(sessionId, err)
		return
	}

	// neither the driver, on whichever vehicle, nor the vehicle, whoever drives it, can
	// be on another ride or a shift trip at the time of any ride of the request, and a
	// clash on one date refuses the whole request
	if rideId, err = createRides(ctx, sessionId, request, vehicle.ID, slots); err != nil {
		return
	}

	if request.MakeTemplate {
		logger.LogInfo("make template", sessionId)
		template := mapRideToRideTemplateData(request, rideId, request.EXTDriverId, vehicle.ID)
		logger.LogDebug("template", sessionId, template)

		// the ride is already created, a template that fails to save must not keep the
		// ride's link or its notifications from going out
		if e := database.DatabaseConn.Postgres.Create(&template).Error; e != nil {
			logger.LogWarning(sessionId, "failed to create ride template error: "+e.Error())
		}
	}

	shortCode := utils.GenerateShortCode(rideId)
	openURL = utils.CreateOpenRideLink(constants.LIKE_TYPE_RIDE_URL, shortCode)
	redis.SetRedisValue(database.DatabaseConn.RedisConn, shortCode, rideId)

	// the agent who brought the driver earns for it, once for the request however many
	// rides a series laid down. It is a side effect and never fails the ride.
	if bonusErr := database.RecordAgentActivity(ctx, request.EXTDriverId, "", constants.Role_Driver, constants.Agent_Activity_Ride, rideId); bonusErr != nil {
		logger.LogError(sessionId, "failed to record the agent bonus error: "+bonusErr.Error())
	}

	utils.SendNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_RIDE_CREATED, request.EXTDriverId, constants.NOTIFICATION_TITLE_RIDE_CREATION, constants.NOTIFICATION_MESSAGE_RIDE_CREATION, nil)

	// passengers following a place the ride takes in hear about it, a recurring series
	// once, through its first ride, whose link opens the repeats as well
	places := append(append([]string{request.StartLocation}, request.RoutePoints...), request.EndLocation)
	go utils.NotifyPlaceSubscribers(sessionId, constants.Role_Passenger, constants.NOTIFICATION_TYPE_RIDE_PLACE_ALERT, places,
		constants.NOTIFICATION_TITLE_RIDE_PLACE_ALERT,
		fmt.Sprintf(constants.NOTIFICATION_MESSAGE_RIDE_PLACE_ALERT, request.StartLocation, request.EndLocation, utils.DisplayDateTime(request.StartDatetime)),
		openURL, map[string]string{constants.NOTIFICATION_KEY_RIDE_ID: rideId})

	logger.LogInfo("Response returned from CreateRide", sessionId)
	logger.LogDebug2("Response returned from CreateRide", sessionId, rideId)

	return
}

func GetFilteredRides(ctx *gin.Context, sessionId string, page int, startTime, endTime, searchLoc string) (rides []postgress.RideDetails, totalRows int64, err error) {
	logger.LogInfo("Request received in GetFilteredRides", sessionId)

	rides, totalRows, err = getFilteredRides(ctx, page, startTime, endTime, searchLoc)
	if err != nil {
		logger.LogError(sessionId, " get filtered rides error: "+err.Error())
		err = errors.New(constants.Unknown_Error)
		return
	}

	logger.LogInfo("Response returned from GetFilteredRides", sessionId)
	logger.LogDebug2("Response returned from GetFilteredRides", sessionId, fmt.Sprintf("rides: %v, total rows: %v", rides, totalRows))

	return
}

// get driver's ride based on status
func DriverRide(ctx *gin.Context, sessionId string, ride_status, driverId, startTime, endTime, startLoc, endLoc string) (totalPages int, rides []postgress.RideDetails, err error) {
	logger.LogInfo("Request received in DriverRide", sessionId)

	page, err := utils.GetPageNumber(ctx)
	if err != nil {
		logger.LogError(sessionId, "failed to get page number error: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "page")
		return
	}

	rides, totalPages, err = getAllRidesByDriver(ctx, page, driverId, startTime, endTime, startLoc, endLoc, ride_status)
	if err != nil {
		err = errors.New(constants.Unknown_Error)
		return
	}

	if len(rides) == 0 {
		logger.LogInfo(sessionId, "no rides found")
		err = errors.New(constants.Ride_Not_Found)
		return
	}

	logger.LogInfo("Response returned from DriverRide", sessionId)
	logger.LogDebug2("Response returned from DriverRide", sessionId, fmt.Sprintf("rides: %v, total rows: %v", rides, totalPages))

	return
}

func UpdateRide(orgCtx *gin.Context, sessionId, rideId string, request UpdateRideRequest) error {
	logger.LogInfo("Request received in UpdateRide", sessionId)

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

	// the row is held until the change commits, so a booking landing at the same time
	// either goes first and is seen by the guards below, or waits and finds the ride gone
	var ride postgress.Ride
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", rideId).First(&ride).Error; err != nil {
		tx.Rollback()
		logger.LogError(sessionId, err)
		return errors.New(constants.Ride_Not_Found)
	}

	// Archive and delete if ride is being deactivated
	if request.Status != nil && strings.EqualFold(*request.Status, constants.Ride_Status_InActive) {
		driverId := orgCtx.GetString(constants.User_KEY)
		if ride.DriverID != driverId {
			tx.Rollback()
			err := errors.New(constants.Operation_Not_Permitted)
			logger.LogError(sessionId, "driver is not the owner of this ride error: "+err.Error())
			return err
		}

		if blocked, _, message := checkRideDeletionGuards(ride, time.Now()); blocked {
			tx.Rollback()
			logger.LogError(sessionId, "ride cancellation blocked: "+message)
			return errors.New(message)
		}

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
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}

		if err := tx.Delete(&postgress.Ride{}, "id = ?", ride.ID).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}

		// the ride's chat goes with it
		endedChats, archiveErr := database.ArchiveRideChats(tx, []string{ride.ID}, constants.Chat_Archive_Cancelled)
		if archiveErr != nil {
			tx.Rollback()
			logger.LogError(sessionId, archiveErr)
			return errors.New(constants.General_Error)
		}

		if err := tx.Commit().Error; err != nil {
			logger.LogError(sessionId, err)
			return errors.New(constants.Unknown_Error)
		}

		database.PublishRideChatsEnded(sessionId, endedChats)

		err := redis.DeleteRedisValue(database.DatabaseConn.RedisConn, utils.GenerateShortCode(ride.ID))
		if err != nil {
			logger.LogError(sessionId, err)
		}

		logger.LogInfo("Response returned from UpdateRide", sessionId)
		return nil
	}

	// Normal updates, only ever by the driver who owns the ride
	if ride.DriverID != orgCtx.GetString(constants.User_KEY) {
		tx.Rollback()
		err := errors.New(constants.Operation_Not_Permitted)
		logger.LogError(sessionId, "driver is not the owner of this ride error: "+err.Error())
		return err
	}

	updates := map[string]interface{}{}

	// switching a ride off always goes through the guards and the archive above, so here
	// a status can only switch a closed ride back on, and an empty or repeated status
	// changes nothing
	if request.Status != nil && strings.EqualFold(*request.Status, constants.Ride_Status_Active) && !ride.IsActive {
		start, startErr := time.ParseInLocation(constants.DateTimeLayout, ride.StartDatetime, constants.Business_Location)
		end, endErr := time.ParseInLocation(constants.DateTimeLayout, ride.EstimatedEndDatetime, constants.Business_Location)
		if startErr != nil || endErr != nil {
			tx.Rollback()
			err := fmt.Errorf(constants.Invalid_Data, "ride dates")
			logger.LogError(sessionId, err)
			return err
		}

		// the worker closes a ride once it is over, and a ride that is over stays over
		if !end.After(time.Now()) {
			tx.Rollback()
			err := errors.New(constants.Ride_Has_Ended)
			logger.LogError(sessionId, err)
			return err
		}

		// whatever the driver or the vehicle took on while the ride was off keeps its time
		if err := database.LockShiftResources(tx, []string{ride.DriverID}, []string{ride.VehicleID}, nil); err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}

		clash, err := database.FindRideScheduleClash(tx, ride.DriverID, ride.VehicleID, []database.RideSlot{{Start: start, End: end}}, ride.ID)
		if err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}

		if clash != nil {
			tx.Rollback()
			err = errors.New(clash.RideMessage())
			logger.LogError(sessionId, err)
			return err
		}

		updates["is_active"] = true
	}

	edited := false
	fareChanged := request.Fare != nil && *request.Fare != ride.Fare
	if request.EditsRide() {
		var err error
		if edited, err = applyRideEdit(tx, sessionId, ride, request, updates); err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return err
		}
	}

	if request.NumberOfSeats > 0 {
		// a ride cannot drop below the seats already booked on it
		if request.NumberOfSeats < ride.SeatsTaken {
			tx.Rollback()
			err := fmt.Errorf(constants.Ride_Seats_Below_Booked, ride.SeatsTaken)
			logger.LogError(sessionId, err)
			return err
		}

		var vehicle postgress.Vehicle
		if err := tx.Where("id = ?", ride.VehicleID).Find(&vehicle).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}

		// the same capacity rule as creating a ride, skipped only while the vehicle
		// has no seat count recorded
		if vehicle.NumberOfSeats > 0 && request.NumberOfSeats > vehicle.NumberOfSeats {
			tx.Rollback()
			err := fmt.Errorf(constants.Ride_Seats_Exceed_Vehicle, vehicle.NumberOfSeats)
			logger.LogError(sessionId, err)
			return err
		}

		updates["number_of_seats"] = request.NumberOfSeats
	}

	if len(updates) > 0 {
		if err := tx.Model(&ride).Updates(updates).Error; err != nil {
			tx.Rollback()
			logger.LogError(sessionId, err)
			return errors.New(constants.General_Error)
		}
	}

	if err := tx.Commit().Error; err != nil {
		logger.LogError(sessionId, err)
		return errors.New(constants.Unknown_Error)
	}

	if edited && request.MovesRide() && ride.SeatsTaken > 0 {
		notifyRideChanged(orgCtx, sessionId, ride.ID, updates, ride)
	}

	if fareChanged && ride.SeatsTaken > 0 {
		notifyRideFareChanged(orgCtx, sessionId, ride, *request.Fare)
	}

	logger.LogInfo("Response returned from UpdateRide", sessionId)
	return nil
}

func BookSeatByDriver(ctx *gin.Context, sessionId string, request BookSeatRequest) (err error) {
	logger.LogInfo("Request returned from BookSeatByDriver", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	bookedRide, err := bookSeatByDriver(ctx, sessionId, driverId, request)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	logger.LogInfo("Response returned from BookSeatByDriver", sessionId)
	logger.LogDebug2("Response returned from BookSeatByDriver", sessionId, fmt.Sprintf("booked ride Id: %v", bookedRide.ID))

	return
}

func GetBookedSeats(ctx *gin.Context, sessionId, rideId string) (bookSeats []postgress.RidePassenger, err error) {
	logger.LogInfo("Request returned from GetBookedSeats", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	ride, err := getRideById(ctx, rideId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Ride_Not_Found)
		return
	}

	if ride.DriverID != driverId {
		err = errors.New(constants.Operation_Not_Permitted)
		logger.LogError(sessionId, "driver is not the owner of this ride error: "+err.Error())
		return
	}

	bookSeats, err = getBookedSeatsByRideId(ctx, rideId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the booked seats")
		return
	}

	logger.LogInfo("Response returned from GetBookedSeats", sessionId)
	logger.LogDebug2("Response returned from GetBookedSeats", sessionId, fmt.Sprintf("booked seats: %v", bookSeats))

	return
}

func UpdateBookedSeat(ctx *gin.Context, sessionId, ridePassengerId string) (err error) {
	logger.LogInfo("Request returned from UpdateBookedSeat", sessionId)

	err = updateStatusBookedSeatsById(ctx, ridePassengerId)
	if err != nil {
		logger.LogError(sessionId, "failed to cancel booked seat error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "cancel the seat")

		return
	}

	logger.LogInfo("Response returned from UpdateBookedSeat", sessionId)

	return
}

func GetRide(ctx *gin.Context, sessionId, rideId string) (ride postgress.RideDetails, childRides []postgress.RideDetails, err error) {
	logger.LogInfo("Request returned from GetRide", sessionId)
	logger.LogDebug("Request returned from GetRide", sessionId, rideId)

	ride, childRides, err = getRide(ctx, sessionId, rideId)
	if err != nil {
		logger.LogError(sessionId, err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = fmt.Errorf(constants.Not_Found, "ride")
			return
		}
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get ride")
		return
	}

	logger.LogInfo("Response returned from GetRide", sessionId)
	logger.LogDebug("Response returned from GetRide", sessionId, ride)

	return
}

func GetRideTemplates(ctx *gin.Context, sessionId string) (rideTemplates []postgress.RideTemplate, err error) {
	logger.LogInfo("Request returned from GetRideTemplates", sessionId)

	driverId := ctx.GetString(constants.User_KEY)
	logger.LogDebug("Request returned from GetRideTemplates", sessionId, driverId)

	rideTemplates, err = getRideTemplates(ctx, sessionId, driverId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get template")
		return
	}

	logger.LogInfo("Response returned from GetRideTemplates", sessionId)
	logger.LogDebug("Response returned from GetRideTemplates", sessionId, rideTemplates)

	return
}

func DeleteRideTemplate(ctx *gin.Context, sessionId, rideTemplateId string) (err error) {
	logger.LogInfo("Request returned from DeleteRideTemplate", sessionId)

	err = deleteRideTemplate(ctx, sessionId, ctx.GetString(constants.User_KEY), rideTemplateId)
	if err != nil {
		logger.LogError(sessionId, err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = errors.New(constants.Ride_Template_Not_Found)
			return
		}
		err = fmt.Errorf(constants.Failed_To_Do_Job, "delete template")
		return
	}

	logger.LogInfo("Response returned from DeleteRideTemplate", sessionId)

	return
}

// CancelRideSeries bulk-deletes a recurring ride series identified by
// rideId (either the series' root ride id, or any child's id, in which
// case it's resolved up to the true root). Each remaining ride in the
// series is evaluated against checkRideDeletionGuards; rides that pass are
// archived to DELRide and hard-deleted, rides that don't are reported back
// as skipped along with the reason.
func CancelRideSeries(orgCtx *gin.Context, sessionId, rideId string) (rootId string, deletedRides []postgress.Ride, skippedRides []SkippedRide, err error) {
	logger.LogInfo("Request received in CancelRideSeries", sessionId)

	driverId := orgCtx.GetString(constants.User_KEY)

	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	tx := database.DatabaseConn.Postgres.WithContext(ctx).Begin()

	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var anchor postgress.Ride
	if e := tx.Where("id = ?", rideId).Where("is_active = ?", true).First(&anchor).Error; e != nil {
		tx.Rollback()
		logger.LogError(sessionId, e)
		err = errors.New(constants.Ride_Not_Found)
		return
	}

	if anchor.DriverID != driverId {
		tx.Rollback()
		err = errors.New(constants.Operation_Not_Permitted)
		logger.LogError(sessionId, "driver is not the owner of this ride series error: "+err.Error())
		return
	}

	rootId = anchor.ID
	if !utils.IsStringEmpty(anchor.ParentRideId) {
		rootId = anchor.ParentRideId
	}

	seriesRides, e := getRideSeriesByRootId(tx, driverId, rootId)
	if e != nil {
		tx.Rollback()
		logger.LogError(sessionId, e)
		err = errors.New(constants.Unknown_Error)
		return
	}

	now := time.Now()
	for _, ride := range seriesRides {
		if blocked, reasonCode, message := checkRideDeletionGuards(ride, now); blocked {
			skippedRides = append(skippedRides, SkippedRide{Ride: ride, ReasonCode: reasonCode, Message: message})
			continue
		}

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

		if e := tx.Create(&delRide).Error; e != nil {
			tx.Rollback()
			logger.LogError(sessionId, e)
			err = errors.New(constants.General_Error)
			deletedRides = nil
			return
		}

		if e := tx.Delete(&postgress.Ride{}, "id = ?", ride.ID).Error; e != nil {
			tx.Rollback()
			logger.LogError(sessionId, e)
			err = errors.New(constants.General_Error)
			deletedRides = nil
			return
		}

		deletedRides = append(deletedRides, ride)
	}

	deletedIds := make([]string, 0, len(deletedRides))
	for _, ride := range deletedRides {
		deletedIds = append(deletedIds, ride.ID)
	}

	endedChats, e := database.ArchiveRideChats(tx, deletedIds, constants.Chat_Archive_Cancelled)
	if e != nil {
		tx.Rollback()
		logger.LogError(sessionId, e)
		err = errors.New(constants.General_Error)
		deletedRides = nil
		return
	}

	if e := tx.Commit().Error; e != nil {
		logger.LogError(sessionId, e)
		err = errors.New(constants.Unknown_Error)
		deletedRides = nil
		return
	}

	database.PublishRideChatsEnded(sessionId, endedChats)

	for _, ride := range deletedRides {
		if e := redis.DeleteRedisValue(database.DatabaseConn.RedisConn, utils.GenerateShortCode(ride.ID)); e != nil {
			logger.LogError(sessionId, e)
		}
	}

	logger.LogInfo("Response returned from CancelRideSeries", sessionId)
	logger.LogDebug2("Response returned from CancelRideSeries", sessionId, fmt.Sprintf("deleted: %d, skipped: %d", len(deletedRides), len(skippedRides)))

	return
}
