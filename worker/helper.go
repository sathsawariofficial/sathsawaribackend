package worker

import (
	"context"
	"encoding/json"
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
)

func closeActiveRides() {
	sessionId := constants.WROKER_SESSION
	logger.LogInfo("Request received in CloseActiveRides", sessionId)

	defer func() {
		if r := recover(); r != nil {
			logger.LogError(sessionId, fmt.Errorf("panic recovered: %v", r))
		}
	}()

	rides, err := getAllActiveRides()
	if err != nil {
		logger.LogError(sessionId, "failed to get ride error: "+err.Error())
		return
	}

	if len(rides) == 0 {
		logger.LogWarning(sessionId, "no ride found")
		return
	}

	pkt := time.FixedZone("PKT", 5*60*60)
	now := time.Now().In(pkt)

	for _, ride := range rides {
		endTime, err := time.ParseInLocation(
			"2006-01-02 15:04:05",
			strings.TrimSpace(ride.EstimatedEndDatetime),
			pkt,
		)
		if err != nil {
			logger.LogError(sessionId, fmt.Errorf("invalid datetime for ride %s: %v", ride.ID, err))
			continue
		}

		if !endTime.After(now) {
			logger.LogDebug2("closing ride", sessionId, ride.ID)

			// the ride and its chat close together: the conversation moves to the archive
			var endedChats []database.EndedRideChat
			if err := database.DatabaseConn.Postgres.Transaction(func(tx *gorm.DB) (e error) {
				if e = tx.Model(&postgress.Ride{}).Where("id = ?", ride.ID).Update("is_active", false).Error; e != nil {
					return
				}
				endedChats, e = database.ArchiveRideChats(tx, []string{ride.ID}, constants.Chat_Archive_Ended)
				return
			}); err != nil {
				logger.LogError(sessionId, err)
			} else {
				database.PublishRideChatsEnded(sessionId, endedChats)
			}

			err = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, utils.GenerateShortCode((ride.ID)))
			if err != nil {
				logger.LogError(sessionId, err)
			}
		}
	}
}

func closeActiveRideRequests() {
	sessionId := constants.WROKER_SESSION
	logger.LogInfo("Request received in CloseActiveRideRequests", sessionId)

	defer func() {
		if r := recover(); r != nil {
			logger.LogError(sessionId, fmt.Errorf("panic recovered: %v", r))
		}
	}()

	rideRequests, err := getAllActiveRideRequest()
	if err != nil {
		logger.LogError(sessionId, "failed to get ride request error: "+err.Error())
		return
	}

	if len(rideRequests) == 0 {
		logger.LogWarning(sessionId, "no ride request found")
		return
	}

	pkt := time.FixedZone("PKT", 5*60*60)
	now := time.Now().In(pkt)

	for _, request := range rideRequests {
		endTime, err := time.ParseInLocation(
			"2006-01-02 15:04:05",
			strings.TrimSpace(request.EstimatedEndDatetime),
			pkt,
		)
		if err != nil {
			logger.LogError(sessionId, fmt.Errorf("invalid datetime for ride request %s: %v", request.ID, err))
			continue
		}

		if !endTime.After(now) {
			logger.LogDebug2("closing ride request", sessionId, request.ID)

			if err := database.DatabaseConn.Postgres.
				Model(&postgress.RideRequest{}).
				Where("id = ?", request.ID).
				Update("is_active", false).Error; err != nil {
				logger.LogError(sessionId, err)
			}
		}
	}
}

func getAllActiveRides() (rides []postgress.Ride, err error) {
	err = database.DatabaseConn.Postgres.
		Where(`is_active = ?`, true).
		Find(&rides).Error

	return
}

func getAllActiveRideRequest() (requests []postgress.RideRequest, err error) {
	err = database.DatabaseConn.Postgres.
		Where(`is_active = ?`, true).
		Find(&requests).Error

	return
}

func getAllRecurringRides() (rides []postgress.Ride, err error) {
	err = database.DatabaseConn.Postgres.
		Table("rides r").
		Where("r.is_active = ?", true).
		Where("r.is_recurring = ?", true).

		// 4-hour window condition
		Where(`
			r.start_datetime::timestamp BETWEEN NOW() AND NOW() + INTERVAL '4 hours'
		`).

		// Avoid duplicates for today
		Where(`
			NOT EXISTS (
				SELECT 1 FROM rides r2
				WHERE r2.driver_id = r.driver_id
				AND DATE(r2.start_datetime::timestamp) = CURRENT_DATE
			)
		`).
		Find(&rides).Error

	return
}

func saveNotification(notification redis.NotificationRequest) (err error) {
	notifyReq := &postgress.NotificationRequest{
		ID:               database.GenerateUUID(),
		UserId:           notification.UserId,
		UserType:         notification.UserType,
		Title:            notification.Title,
		Message:          notification.Message,
		NotificationType: notification.NotificationType,
	}

	if notification.Data != nil {
		var bVal []byte
		bVal, err = json.Marshal(notification.Data)
		if err != nil {
			logger.LogError(notifyReq.ID, err)
			return
		}

		notifyReq.Data = string(bVal)
	}

	err = database.DatabaseConn.Postgres.Create(notifyReq).Error
	if err != nil {
		logger.LogError(constants.WROKER_SESSION, fmt.Sprintf("Error: %s, Data: %v", err.Error(), notification))
	}
	return
}

func processBroadcastBatch(ginCtx *gin.Context, sessionId string, batchSize int) {
	var requests []postgress.BroadcastNotificationRequests

	ctx, cancel := context.WithTimeout(
		ginCtx,
		time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
	)
	defer cancel()

	err := database.DatabaseConn.Postgres.
		WithContext(ctx).
		Where("user_type = ? AND processed = false AND (scheduled_at IS NULL OR scheduled_at <= ?)", constants.Role_Driver, time.Now()).
		Order("created_at asc").
		Limit(batchSize).
		Find(&requests).Error

	if err != nil {
		logger.LogError(sessionId, "failed to fetch broadcast requests: "+err.Error())
		return
	}

	if len(requests) == 0 {
		return
	}

	for _, req := range requests {
		processBroadcastRequest(ginCtx, sessionId, req)

		// mark as processed (IMPORTANT to avoid reprocessing every tick)
		database.DatabaseConn.Postgres.
			Model(&postgress.BroadcastNotificationRequests{}).
			Where("id = ?", req.ID).
			Update("processed", true)
	}
}

func processBroadcastRequest(ctx *gin.Context, sessionId string, req postgress.BroadcastNotificationRequests) {

	switch req.UserType {

	case constants.Role_Driver:
		sendDriverBroadcast(ctx, sessionId, req)

	default:
		logger.LogInfo("unimplemented user type in broadcast: "+fmt.Sprint(req.UserType), sessionId)
	}
}

func sendDriverBroadcast(ginCtx *gin.Context, sessionId string, req postgress.BroadcastNotificationRequests) {
	const driverBatchSize = 50
	offset := 0

	for {

		var drivers []postgress.UserAccount

		ctx, cancel := context.WithTimeout(
			ginCtx,
			time.Duration(configuration.ConfigurationData.Timeout)*time.Second,
		)

		// a broadcast to drivers goes to the accounts that hold an active driver
		// role, not to every working account: somebody who only rides is not a driver
		err := database.UserAccountQuery(database.DatabaseConn.Postgres.WithContext(ctx), constants.Role_Driver).
			Where(`users.status = ?`, constants.Status_Active).
			Where(`user_roles.status = ?`, constants.Status_Active).
			Order(`users.id`).
			Limit(driverBatchSize).
			Offset(offset).
			Scan(&drivers).Error

		cancel()

		if err != nil {
			logger.LogError(sessionId, "failed to fetch drivers: "+err.Error())
			return
		}

		if len(drivers) == 0 {
			break
		}

		for _, driver := range drivers {
			utils.SendNotification(
				ginCtx,
				sessionId,
				req.NotificationType,
				driver.ID,
				req.Title,
				req.Message,
				map[string]string{
					"driverId":                driver.ID,
					"title":                   req.Title,
					constants.SMS_KEY_MESSAGE: req.Message,
				},
			)
		}

		offset += driverBatchSize
	}
}

// runShiftSchedule is one tick of the shift scheduler. Every step is a set based
// statement, however many shifts there are, and every step is safe to run twice.
func runShiftSchedule(ginCtx *gin.Context, sessionId string) {
	logger.LogInfo("Request received in runShiftSchedule", sessionId)

	defer func() {
		if r := recover(); r != nil {
			logger.LogError(sessionId, fmt.Errorf("panic recovered: %v", r))
		}
	}()

	db := database.DatabaseConn.Postgres
	today := database.BusinessToday()

	// trips are written before finished shifts are retired, and a day back as well as
	// a day ahead, so the last trip of a shift is still recorded even if the worker
	// was down when it ran
	if err := database.MaterializeOccurrences(db,
		database.AddDays(today, -constants.Occurrence_Backfill_Days),
		database.AddDays(today, constants.Occurrence_Horizon_Days), ""); err != nil {
		logger.LogError(sessionId, "failed to write the upcoming trips error: "+err.Error())
	}

	if err := db.Model(&postgress.Shift{}).
		Where("status = ?", constants.Shift_Status_Active).
		Where("end_date <> ''").
		Where("end_date < ?", today).
		Update("status", constants.Shift_Status_Completed).Error; err != nil {
		logger.LogError(sessionId, "failed to retire the finished shifts error: "+err.Error())
	}

	// a seat nobody decided before the shift ended can no longer be given
	if err := db.Model(&postgress.ShiftJoinRequest{}).
		Where("status = ?", constants.Join_Request_Pending).
		Where("shift_id IN (SELECT id FROM shifts WHERE status <> ?)", constants.Shift_Status_Active).
		Updates(map[string]interface{}{"status": constants.Join_Request_Cancelled, "updated_at": time.Now()}).Error; err != nil {
		logger.LogError(sessionId, "failed to close the join requests of finished shifts error: "+err.Error())
	}

	warnEndingShifts(ginCtx, sessionId, today)

	closeOverdueTrips(ginCtx, sessionId)

	sendShiftReminders(ginCtx, sessionId)

	logger.LogInfo("Response returned from runShiftSchedule", sessionId)
}

// warnEndingShifts tells the owner of a term shift that it ends within the notice
// window. The warning is claimed on the shift row by the end date it was given for, so
// it is sent once however often this runs, and extending the shift, which moves the end
// date, arms it again for the new one.
func warnEndingShifts(ginCtx *gin.Context, sessionId, today string) {
	type endingShift struct {
		ID            string
		Name          string
		ServiceID     string
		ServiceName   string
		EndDate       string
		OccupiedSeats int
		OwnerID       string
	}

	var ending []endingShift

	if err := database.DatabaseConn.Postgres.Raw(`
		UPDATE shifts
		SET ending_notice_for = end_date
		WHERE term AND status = ?
		  AND end_date <> '' AND end_date >= ? AND end_date <= ?
		  AND ending_notice_for <> end_date
		RETURNING id, name, service_id, end_date, occupied_seats,
			COALESCE((SELECT name FROM pick_drop_services WHERE pick_drop_services.id = shifts.service_id), '') AS service_name,
			COALESCE((SELECT owner_driver_id FROM pick_drop_services WHERE pick_drop_services.id = shifts.service_id), '') AS owner_id`,
		constants.Shift_Status_Active, today, database.AddDays(today, constants.Shift_Ending_Notice_Days)).Scan(&ending).Error; err != nil {
		logger.LogError(sessionId, "failed to find the ending shifts error: "+err.Error())
		return
	}

	for _, shift := range ending {
		if shift.OwnerID == "" {
			continue
		}

		utils.SendUserNotification(ginCtx, sessionId, constants.NOTIFICATION_TYPE_SHIFT_ENDING, shift.OwnerID, constants.Role_Driver,
			constants.NOTIFICATION_TITLE_SHIFT_ENDING,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_ENDING, shiftLabel(shift.Name), shift.ServiceName, shift.EndDate, shift.OccupiedSeats),
			map[string]string{
				constants.NOTIFICATION_KEY_SHIFT_ID:   shift.ID,
				constants.NOTIFICATION_KEY_SERVICE_ID: shift.ServiceID,
			})
	}
}

// shiftLabel names a shift in a message, a shift with no name still reads as one.
func shiftLabel(name string) string {
	if strings.TrimSpace(name) == "" {
		return "unnamed shift"
	}

	return name
}

// closeOverdueTrips closes the trips still open two hours after their end time. A trip
// nobody started is missed. A trip its driver started but never brought to its last
// stop is completed for them, never sooner than two hours after they started it, so a
// driver who set off late is not cut short. Each trip is claimed by the update that
// closes it, so its owner hears about it once however often this runs.
func closeOverdueTrips(ginCtx *gin.Context, sessionId string) {
	grace := time.Duration(constants.Trip_Close_Grace_Minutes) * time.Minute
	cutoff := database.BusinessNow().Add(-grace).Format(constants.Minute_Datetime_Layout)

	type closedTrip struct {
		ID             string
		ShiftID        string
		ServiceID      string
		OwnerID        string
		DriverID       string
		DriverName     string
		ShiftName      string
		OccurrenceDate string
		StartTime      string
		EndTime        string
	}

	returning := `
		RETURNING id, shift_id, service_id, driver_id, driver_name, shift_name, occurrence_date, start_time, end_time,
			COALESCE((SELECT owner_driver_id FROM pick_drop_services WHERE pick_drop_services.id = shift_occurrences.service_id), '') AS owner_id`

	var missed []closedTrip
	if err := database.DatabaseConn.Postgres.Raw(`
		UPDATE shift_occurrences
		SET status = ?, updated_at = now()
		WHERE status = ? AND ends_at <= ?`+returning,
		constants.Occurrence_Status_Missed, constants.Occurrence_Status_Scheduled, cutoff).Scan(&missed).Error; err != nil {
		logger.LogError(sessionId, "failed to close the missed trips error: "+err.Error())
	}

	var abandoned []closedTrip
	if err := database.DatabaseConn.Postgres.Raw(`
		UPDATE shift_occurrences
		SET status = ?, completed_at = now(), auto_completed = true, updated_at = now()
		WHERE status = ? AND ends_at <= ? AND started_at <= ?`+returning,
		constants.Occurrence_Status_Completed, constants.Occurrence_Status_In_Transit, cutoff, time.Now().Add(-grace)).Scan(&abandoned).Error; err != nil {
		logger.LogError(sessionId, "failed to complete the abandoned trips error: "+err.Error())
	}

	tellOwners := func(trips []closedTrip, notificationType, title string, message func(closedTrip) string) {
		for _, trip := range trips {
			if trip.OwnerID == "" || trip.OwnerID == trip.DriverID {
				continue
			}

			utils.SendUserNotification(ginCtx, sessionId, notificationType, trip.OwnerID, constants.Role_Driver, title, message(trip), map[string]string{
				constants.NOTIFICATION_KEY_SHIFT_ID:        trip.ShiftID,
				constants.NOTIFICATION_KEY_SERVICE_ID:      trip.ServiceID,
				constants.NOTIFICATION_KEY_OCCURRENCE_DATE: trip.OccurrenceDate,
			})
		}
	}

	tellOwners(missed, constants.NOTIFICATION_TYPE_SHIFT_TRIP_MISSED, constants.NOTIFICATION_TITLE_SHIFT_TRIP_MISSED, func(trip closedTrip) string {
		return fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_TRIP_MISSED, shiftLabel(trip.ShiftName),
			database.WeekdayDate(trip.OccurrenceDate), trip.StartTime, trip.EndTime, trip.DriverName)
	})

	tellOwners(abandoned, constants.NOTIFICATION_TYPE_SHIFT_TRIP_COMPLETED, constants.NOTIFICATION_TITLE_SHIFT_TRIP_COMPLETED, func(trip closedTrip) string {
		return fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_TRIP_AUTO_COMPLETED, shiftLabel(trip.ShiftName),
			database.WeekdayDate(trip.OccurrenceDate), trip.DriverName)
	})

	if len(missed)+len(abandoned) > 0 {
		logger.LogDebug2("closed overdue trips", sessionId, fmt.Sprintf("missed: %d, auto completed: %d", len(missed), len(abandoned)))
	}
}

// sendShiftReminders tells the driver and every passenger travelling that a trip
// starts within fifteen minutes. Each reminder is claimed by an atomic update of its
// own row before it is sent, the driver's on the occurrence and each passenger's on
// their attendance, so a retried tick or a second worker finds nothing left to claim
// and nobody is ever reminded twice for one trip. An absent passenger is not reminded.
func sendShiftReminders(ginCtx *gin.Context, sessionId string) {
	now := database.BusinessNow()
	nowMinute := now.Format(constants.Minute_Datetime_Layout)
	soon := now.Add(time.Duration(constants.Shift_Reminder_Minutes) * time.Minute).Format(constants.Minute_Datetime_Layout)

	type driverReminder struct {
		ID             string
		ShiftID        string
		ServiceID      string
		DriverID       string
		ShiftName      string
		ServiceName    string
		OccurrenceDate string
		StartTime      string
		VehicleNumber  string
		Route          string
	}

	var drivers []driverReminder
	if err := database.DatabaseConn.Postgres.Raw(`
		UPDATE shift_occurrences
		SET driver_reminder_at = now()
		WHERE status = ?
		  AND starts_at > ?
		  AND starts_at <= ?
		  AND driver_reminder_at IS NULL
		RETURNING id, shift_id, service_id, driver_id, shift_name, service_name, occurrence_date, start_time, vehicle_number, route
	`, constants.Occurrence_Status_Scheduled, nowMinute, soon).Scan(&drivers).Error; err != nil {
		logger.LogError(sessionId, "failed to claim the driver reminders error: "+err.Error())
	}

	type passengerReminder struct {
		PassengerID    string
		Location       string
		LocationTime   string
		ShiftID        string
		ServiceID      string
		ShiftName      string
		ServiceName    string
		OccurrenceDate string
		StartTime      string
		DriverName     string
		VehicleNumber  string
	}

	var passengers []passengerReminder
	if err := database.DatabaseConn.Postgres.Raw(`
		UPDATE shift_attendances
		SET reminder_at = now()
		FROM shift_occurrences
		WHERE shift_occurrences.id = shift_attendances.occurrence_id
		  AND shift_occurrences.status = ?
		  AND shift_occurrences.starts_at > ?
		  AND shift_occurrences.starts_at <= ?
		  AND shift_attendances.status = ?
		  AND shift_attendances.reminder_at IS NULL
		RETURNING shift_attendances.passenger_id, shift_attendances.location, shift_attendances.location_time,
			shift_occurrences.shift_id, shift_occurrences.service_id, shift_occurrences.shift_name,
			shift_occurrences.service_name, shift_occurrences.occurrence_date, shift_occurrences.start_time,
			shift_occurrences.driver_name, shift_occurrences.vehicle_number
	`, constants.Occurrence_Status_Scheduled, nowMinute, soon, constants.Attendance_Present).Scan(&passengers).Error; err != nil {
		logger.LogError(sessionId, "failed to claim the passenger reminders error: "+err.Error())
	}

	reminderData := func(shiftId, serviceId, date string) map[string]string {
		return map[string]string{
			constants.NOTIFICATION_KEY_SHIFT_ID:        shiftId,
			constants.NOTIFICATION_KEY_SERVICE_ID:      serviceId,
			constants.NOTIFICATION_KEY_OCCURRENCE_DATE: date,
		}
	}

	for _, reminder := range drivers {
		var stops []struct {
			Location string `json:"location"`
		}

		firstStop := ""
		if err := json.Unmarshal([]byte(reminder.Route), &stops); err == nil && len(stops) > 0 {
			firstStop = stops[0].Location
		}

		message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_REMINDER_DRIVER,
			shiftLabel(reminder.ShiftName), reminder.ServiceName, reminder.StartTime, firstStop, reminder.VehicleNumber)

		utils.SendUserNotification(ginCtx, sessionId, constants.NOTIFICATION_TYPE_SHIFT_REMINDER, reminder.DriverID, constants.Role_Driver,
			constants.NOTIFICATION_TITLE_SHIFT_REMINDER, message, reminderData(reminder.ShiftID, reminder.ServiceID, reminder.OccurrenceDate))
	}

	for _, reminder := range passengers {
		message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SHIFT_REMINDER_RIDER,
			shiftLabel(reminder.ShiftName), reminder.ServiceName, reminder.StartTime,
			reminder.Location, reminder.LocationTime, reminder.DriverName, reminder.VehicleNumber)

		utils.SendUserNotification(ginCtx, sessionId, constants.NOTIFICATION_TYPE_SHIFT_REMINDER, reminder.PassengerID, constants.Role_Passenger,
			constants.NOTIFICATION_TITLE_SHIFT_REMINDER, message, reminderData(reminder.ShiftID, reminder.ServiceID, reminder.OccurrenceDate))
	}

	if len(drivers)+len(passengers) > 0 {
		logger.LogDebug2("sent shift reminders", sessionId, fmt.Sprintf("drivers: %d, passengers: %d", len(drivers), len(passengers)))
	}
}
