package admin

import (
	"errors"
	"fmt"
	"mime/multipart"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func LoginAdmin(ctx *gin.Context, sessionId string, request AdminLoginRequest) (token string, admin postgress.UserAccount, err error) {
	logger.LogInfo("Request returned from LoginAdmin", sessionId)

	if utils.LoginLocked(sessionId, request.Username) {
		logger.LogError(sessionId, "admin login locked for "+request.Username)
		err = utils.ErrTooManyAttempts
		return
	}

	admin, err = getAdmin(ctx, request.Username)
	if err != nil || utils.IsStringEmpty(admin.ID) {
		if err != nil {
			logger.LogError(sessionId, err)
		}
		utils.RecordLoginFailure(sessionId, request.Username)
		err = errors.New(constants.Invalid_Credentials)
		return
	}

	token, err = loginTokenCreation(sessionId, request, admin)
	if err != nil {
		logger.LogError(sessionId, err)
		utils.RecordLoginFailure(sessionId, request.Username)
		err = errors.New(constants.Invalid_Credentials)
		return
	}

	utils.ClearLoginFailures(request.Username)

	logger.LogInfo("Response returned from LoginAdmin", sessionId)

	return
}

func GetDrivers(ctx *gin.Context, sessionId string, filter DriverFilter, page int) (drivers []AdminDriverRow, totalRows int64, err error) {
	logger.LogInfo("Request received in GetDrivers", sessionId)

	return getAllDriversWithVehicles(ctx, filter, page)
}

func GetDriver(ctx *gin.Context, sessionId, driverId string) (detail AdminDriverDetailResponse, err error) {
	logger.LogInfo("Request received in GetDriver", sessionId)

	detail, err = getDriverDetail(ctx, driverId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = notFoundError("Driver")
	}

	return
}

func UpdateDriver(ctx *gin.Context, sessionId, driverId string, request UpdateDriverRequest) (changes []string, err error) {
	logger.LogInfo("Request received in UpdateDriver", sessionId)

	return updateDriverAccount(ctx, driverId, request)
}

func GetVehicles(ctx *gin.Context, sessionId string, filter VehicleFilter, page int) (vehicles []adminVehicleRow, totalRows int64, err error) {
	logger.LogInfo("Request received in GetVehicles", sessionId)

	return getAllVehicles(ctx, filter, page)
}

func UpdateVehicleStatus(ctx *gin.Context, sessionId, vehicleId string, request UpdateVehicleStatusRequest) (err error) {
	logger.LogInfo("Request received in UpdateVehicleStatus", sessionId)

	_, err = setVehicleStatus(ctx, vehicleId, request.Status)

	return
}

func GetRides(ctx *gin.Context, sessionId string, filter RideFilter, page int) (rides []adminRideRow, totalRows int64, err error) {
	logger.LogInfo("Request received in GetRides", sessionId)

	return getAllRides(ctx, filter, page)
}

func GetRide(ctx *gin.Context, sessionId, rideId string) (ride adminRideRow, bookings []AdminRideBooking, err error) {
	logger.LogInfo("Request received in GetRide", sessionId)

	ride, bookings, err = getRideById(ctx, rideId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = notFoundError("Ride")
	}

	return
}

// CancelRide cancels the ride and then tells the riders, returning how many it told
func CancelRide(ctx *gin.Context, sessionId, rideId string, request CancelRideRequest) (told int, err error) {
	logger.LogInfo("Request received in CancelRide", sessionId)

	ride, riders, _, err := cancelRide(ctx, sessionId, rideId)
	if err != nil {
		return
	}

	notifyRideCancelled(ctx, sessionId, ride, riders, request.Reason)

	return len(riders), nil
}

func DeleteDriver(ctx *gin.Context, sessionId, driverId string) (err error) {
	logger.LogInfo("Request received in DeleteDriver", sessionId)

	adminId := ctx.GetString(constants.User_KEY)
	logger.LogDebug("Driver to be deleted by admin", sessionId, driverId)

	driver, err := database.GetDriverById(ctx, driverId)
	if err != nil {
		logger.LogError(sessionId, "error failed to get driver: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "find driver")
		return
	}
	if utils.IsStringEmpty(driver.ID) {
		err = fmt.Errorf(constants.Failed_To_Do_Job, "find driver")
		logger.LogError(sessionId, err)
		return
	}

	if strings.EqualFold(driver.Status, constants.Status_InActive) {
		err = fmt.Errorf(constants.Failed_To_Do_Job, "driver, as it is already deleted")
		logger.LogError(sessionId, "error failed to delete driver: "+err.Error())
		return
	}

	// the admin removes the role, and the shared helper takes the account with it only
	// when driving was the last thing this person did here
	_, err = database.DeleteDriver(ctx, driver, adminId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "finish operation"))
		return
	}

	logger.LogInfo("Response returned from DeleteDriver", sessionId)

	return
}

func CreateAdminBroadcastRequest(ctx *gin.Context, sessionId string, request AdminBroadcastRequest) (err error) {
	logger.LogInfo("Request received in CreateAdminBroadcastRequest", sessionId)

	err = createAdminBroadcast(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, " create broadcast request: "+err.Error())
		var coded adminError
		if !errors.As(err, &coded) {
			err = errors.New(constants.Unknown_Error)
		}
		return
	}

	logger.LogInfo("Response returned from CreateAdminBroadcastRequest", sessionId)

	return
}

func CreateAnnouncement(ctx *gin.Context, sessionId string, request AnnouncementRequest) (err error) {
	logger.LogInfo("Request received in CreateAnnouncement", sessionId)

	err = createAnnouncement(ctx, sessionId, request)
	if err != nil {
		logger.LogError(sessionId, " create broadcast request: "+err.Error())
		var coded adminError
		if !errors.As(err, &coded) {
			err = errors.New(constants.Unknown_Error)
		}
		return
	}

	logger.LogInfo("Response returned from CreateAnnouncement", sessionId)

	return
}

func GetApprochRequest(ctx *gin.Context, sessionId string, filter ApprochFilter, page int) (approches []ApprochInfo, totalRows int64, err error) {
	logger.LogInfo("Request received in GetApprochRequest", sessionId)

	return getApprochRequests(ctx, sessionId, filter, page)
}

func HandleApproch(ctx *gin.Context, sessionId, approchId string, request HandleApprochRequest) error {
	logger.LogInfo("Request received in HandleApproch", sessionId)

	return markApprochHandled(ctx, approchId, request)
}

func ConvertApproch(ctx *gin.Context, sessionId, approchId string) (string, error) {
	logger.LogInfo("Request received in ConvertApproch", sessionId)

	return convertApproch(ctx, approchId)
}

// GetPlatformOverview is the admin's first screen: how much of everything exists and
// how much of it is live.
func GetPlatformOverview(ctx *gin.Context, sessionId string) (overview postgress.PlatformOverview, err error) {
	logger.LogInfo("Request received in GetPlatformOverview", sessionId)

	overview, err = getPlatformOverview(ctx, sessionId)
	if err != nil {
		logger.LogError(sessionId, "failed to get the overview error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the overview")
		return
	}

	logger.LogInfo("Response returned from GetPlatformOverview", sessionId)

	return
}

func GetPassengers(ctx *gin.Context, sessionId, search, status string, page int) (passengers []postgress.UserAccount, totalRows int64, err error) {
	logger.LogInfo("Request received in GetPassengers", sessionId)

	passengers, totalRows, err = getAllPassengers(ctx, sessionId, search, status, page)
	if err != nil {
		logger.LogError(sessionId, "failed to get the passengers error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the passengers")
		return
	}

	logger.LogInfo("Response returned from GetPassengers", sessionId)

	return
}

// GetPassengerProfile is one passenger account. Pick & Drop is run by each service's
// owner and is not managed from the admin, so the profile carries the account only.
func GetPassengerProfile(ctx *gin.Context, sessionId, passengerId string) (passenger postgress.UserAccount, err error) {
	logger.LogInfo("Request received in GetPassengerProfile", sessionId)

	passenger, err = getPassengerById(ctx, passengerId)
	if err != nil {
		logger.LogError(sessionId, "failed to get the passenger error: "+err.Error())
		err = errors.New(constants.Passenger_Not_Found)
		return
	}

	logger.LogInfo("Response returned from GetPassengerProfile", sessionId)

	return
}

// UpdatePassengerStatus is the softer moderation tool: an account switched off
// cannot log in or be seated, but nothing it was part of is destroyed.
func UpdatePassengerStatus(ctx *gin.Context, sessionId, adminId, passengerId, status string) (err error) {
	logger.LogInfo("Request received in UpdatePassengerStatus", sessionId)

	if _, err = getPassengerById(ctx, passengerId); err != nil {
		logger.LogError(sessionId, "failed to get the passenger error: "+err.Error())
		err = errors.New(constants.Passenger_Not_Found)
		return
	}

	notices, err := updatePassengerStatus(ctx, sessionId, passengerId, status, adminId)
	if err != nil {
		logger.LogError(sessionId, "failed to update the passenger error: "+err.Error())
		err = fmt.Errorf(constants.Update_Failed, "passenger")
		return
	}

	utils.SendOwnerNotices(ctx, sessionId, notices)

	logger.LogInfo("Response returned from UpdatePassengerStatus", sessionId)

	return
}

// DeletePassenger removes an account for good. The shared helper takes it off its
// active shifts, ends its Pick & Drop membership and archives its availability and
// shift requests, so nothing anywhere is left pointing at somebody who no longer exists.
func DeletePassenger(ctx *gin.Context, sessionId, adminId, passengerId string) (err error) {
	logger.LogInfo("Request received in DeletePassenger", sessionId)

	passenger, err := getPassengerById(ctx, passengerId)
	if err != nil {
		logger.LogError(sessionId, "failed to get the passenger error: "+err.Error())
		err = errors.New(constants.Passenger_Not_Found)
		return
	}

	if _, err = database.DeletePassenger(ctx, passenger, adminId); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "passenger"))
		return
	}

	logger.LogInfo("Response returned from DeletePassenger", sessionId)

	return
}

func UpdateDriverStatus(ctx *gin.Context, sessionId, adminId, driverId, status string) (err error) {
	logger.LogInfo("Request received in UpdateDriverStatus", sessionId)

	driver, err := database.GetDriverById(ctx, driverId)
	if err != nil || utils.IsStringEmpty(driver.ID) {
		logger.LogError(sessionId, "failed to get the driver error")
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	notices, onHold, err := updateDriverStatus(ctx, sessionId, driverId, status, adminId)
	if err != nil {
		logger.LogError(sessionId, "failed to update the driver error: "+err.Error())
		err = fmt.Errorf(constants.Update_Failed, "driver")
		return
	}

	utils.SendOwnerNotices(ctx, sessionId, notices)
	utils.NotifyRidesOnHold(ctx, sessionId, onHold)

	logger.LogInfo("Response returned from UpdateDriverStatus", sessionId)

	return
}

////////////////////////////// PICK & DROP OVERSIGHT //////////////////////////////

func GetPickDropServices(ctx *gin.Context, sessionId, search, status string, page int) (services []postgress.PickDropServiceDetails, totalRows int64, err error) {
	logger.LogInfo("Request received in GetPickDropServices", sessionId)

	if services, totalRows, err = getAllPickDropServices(ctx, search, status, page); err != nil {
		logger.LogError(sessionId, "failed to get the services error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the services")
		return
	}

	logger.LogInfo("Response returned from GetPickDropServices", sessionId)

	return
}

func GetPickDropServiceDetail(ctx *gin.Context, sessionId, serviceId string) (
	service postgress.PickDropServiceDetails,
	counts pickDropServiceCountsRow,
	shifts []postgress.ShiftDetails,
	err error,
) {
	logger.LogInfo("Request received in GetPickDropServiceDetail", sessionId)

	service, counts, shifts, err = getPickDropServiceAdminDetail(ctx, serviceId)
	if err != nil || utils.IsStringEmpty(service.ID) {
		logger.LogError(sessionId, "failed to get the service error")
		err = errors.New(constants.Service_Not_Found)
		return
	}

	logger.LogInfo("Response returned from GetPickDropServiceDetail", sessionId)

	return
}

func GetShifts(ctx *gin.Context, sessionId string, filter adminShiftFilter, page int) (shifts []postgress.ShiftDetails, totalRows int64, err error) {
	logger.LogInfo("Request received in GetShifts", sessionId)

	if shifts, totalRows, err = listShiftsAdmin(ctx, filter, page); err != nil {
		logger.LogError(sessionId, "failed to get the shifts error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shifts")
		return
	}

	logger.LogInfo("Response returned from GetShifts", sessionId)

	return
}

func GetShiftRequests(ctx *gin.Context, sessionId string, filter adminShiftFilter, page int) (requests []postgress.ShiftRequestDetails, totalRows int64, err error) {
	logger.LogInfo("Request received in GetShiftRequests", sessionId)

	if requests, totalRows, err = listShiftRequestsAdmin(ctx, filter, page); err != nil {
		logger.LogError(sessionId, "failed to get the shift requests error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the shift requests")
		return
	}

	logger.LogInfo("Response returned from GetShiftRequests", sessionId)

	return
}

func GetAdvertisements(ctx *gin.Context, sessionId, search string, page int) (ads []postgress.AdvertisementDetails, totalRows int64, err error) {
	logger.LogInfo("Request received in GetAdvertisements", sessionId)

	if ads, totalRows, err = listAdvertisementsAdmin(ctx, search, page); err != nil {
		logger.LogError(sessionId, "failed to get the advertisements error: "+err.Error())
		err = fmt.Errorf(constants.Failed_To_Do_Job, "get the advertisements")
		return
	}

	logger.LogInfo("Response returned from GetAdvertisements", sessionId)

	return
}

////////////////////////////// VERIFICATION //////////////////////////////

// GetVerifications lists the verification requests of drivers, the ones still waiting
// unless the console asks for another status.
func GetVerifications(ctx *gin.Context, sessionId, status, kind string, page int) (resp utils.APIResponse, err error) {
	logger.LogInfo("Request received in GetVerifications", sessionId)

	rows, totalRows, err := database.GetVerificationRequests(ctx, constants.Role_Driver, status, kind, page, pageSizeOf(ctx))
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the verification requests"))
		return
	}

	logger.LogInfo("Response returned from GetVerifications", sessionId)

	return verificationsResp(rows, listMeta(ctx, totalRows)), nil
}

// DecideVerification approves, rejects or revokes a verification request, and tells
// the driver once it has committed.
func DecideVerification(ctx *gin.Context, sessionId, adminId, requestId string, request VerificationDecisionRequest) (err error) {
	logger.LogInfo("Request received in DecideVerification", sessionId)

	decided, err := database.DecideVerificationRequest(ctx, adminId, requestId, request.Action, request.Note)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "verification"))
		return
	}

	message := ""
	switch request.Action {
	case constants.Verification_Action_Approve:
		message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_VERIFICATION_APPROVED, decided.Role)
	case constants.Verification_Action_Reject:
		message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_VERIFICATION_REJECTED, request.Note)
	case constants.Verification_Action_Revoke:
		message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_VERIFICATION_REVOKED, request.Note)
	}

	utils.SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_VERIFICATION, decided.UserID, decided.Role,
		constants.NOTIFICATION_TITLE_VERIFICATION, message,
		map[string]string{
			constants.NOTIFICATION_KEY_REQUEST_ID: decided.ID,
			constants.NOTIFICATION_KEY_STATUS:     decided.Status,
		})

	logger.LogInfo("Response returned from DecideVerification", sessionId)

	return
}

////////////////////////////// ADMIN ACCOUNTS, AUDIT, COMPLAINTS, SETTINGS //////////////////////////////

func adminLogin(admin postgress.UserAccount) AdminLogin {
	return AdminLogin{
		ID:          admin.ID,
		Name:        admin.Name,
		Username:    admin.Username,
		Mobile:      admin.Mobile,
		Role:        admin.AdminRole,
		Status:      effectiveStatus(admin.Status, admin.RoleStatus),
		Permissions: constants.AdminPermissions(admin.AdminRole),
	}
}

func GetAdminMe(ctx *gin.Context, sessionId, adminId string) (me AdminLogin, err error) {
	logger.LogInfo("Request received in GetAdminMe", sessionId)

	admin, err := getAdminById(ctx, adminId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Admin_Role_Not_Found)
		return
	}

	me = adminLogin(admin)
	me.LastLoginAt = lastLoginOf(ctx, adminId)

	return me, nil
}

func GetAdmins(ctx *gin.Context, sessionId, search, role, status string, page int) (admins []AdminAccountItem, totalRows int64, err error) {
	logger.LogInfo("Request received in GetAdmins", sessionId)

	return getAdminAccounts(ctx, search, role, status, page)
}

func CreateAdmin(ctx *gin.Context, sessionId string, request CreateAdminRequest) (adminId string, err error) {
	logger.LogInfo("Request received in CreateAdmin", sessionId)

	adminId, err = createAdminAccount(ctx, sessionId, request)
	if err != nil {
		var coded adminError
		if errors.As(err, &coded) {
			return
		}
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "admin"))
	}

	return
}

// refuseSelfChange keeps an admin from locking themselves out: nobody changes their
// own role or status, or removes themselves, so there is always at least the admin
// who is doing it left to undo a mistake.
func refuseSelfChange(adminId, targetId string) error {
	if adminId == targetId {
		return errors.New(constants.Admin_Last_Super)
	}

	return nil
}

func UpdateAdmin(ctx *gin.Context, sessionId, adminId, targetId string, request UpdateAdminRequest) (err error) {
	logger.LogInfo("Request received in UpdateAdmin", sessionId)

	if request.Role != nil || request.Status != nil {
		if err = refuseSelfChange(adminId, targetId); err != nil {
			return
		}
	}

	if _, err = getAdminAccount(ctx, targetId); err != nil {
		logger.LogError(sessionId, err)
		return errors.New(constants.Admin_Role_Not_Found)
	}

	if err = updateAdminAccount(ctx, targetId, request); err != nil {
		logger.LogError(sessionId, err)
		var coded adminError
		if errors.As(err, &coded) {
			return coded
		}
		return fmt.Errorf(constants.Update_Failed, "admin")
	}

	// what they may do has changed, so they sign in again to see it
	if (request.Role != nil) || (request.Status != nil && *request.Status == constants.Status_InActive) {
		endAdminSession(sessionId, targetId)
	}

	return
}

func ResetAdminPassword(ctx *gin.Context, sessionId, targetId string, request ResetAdminPasswordRequest) (err error) {
	logger.LogInfo("Request received in ResetAdminPassword", sessionId)

	if _, err = getAdminAccount(ctx, targetId); err != nil {
		logger.LogError(sessionId, err)
		return errors.New(constants.Admin_Role_Not_Found)
	}

	if err = setAdminPassword(ctx, sessionId, targetId, request.NewPassword); err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Update_Failed, "password")
	}

	endAdminSession(sessionId, targetId)

	return
}

// ChangeOwnPassword needs the current password, so a stolen session alone cannot take
// the account over. Other sessions of the same admin are signed out, this one stays.
func ChangeOwnPassword(ctx *gin.Context, sessionId, adminId string, request ChangeOwnPasswordRequest) (err error) {
	logger.LogInfo("Request received in ChangeOwnPassword", sessionId)

	admin, err := getAdminById(ctx, adminId)
	if err != nil {
		logger.LogError(sessionId, err)
		return errors.New(constants.Admin_Role_Not_Found)
	}

	if utils.ComparePassword(admin.Password, request.CurrentPassword) != nil {
		return errors.New(constants.Admin_Current_Password)
	}

	if err = setAdminPassword(ctx, sessionId, adminId, request.NewPassword); err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Update_Failed, "password")
	}

	return
}

func DeleteAdmin(ctx *gin.Context, sessionId, adminId, targetId string) (err error) {
	logger.LogInfo("Request received in DeleteAdmin", sessionId)

	if err = refuseSelfChange(adminId, targetId); err != nil {
		return
	}

	if _, err = getAdminAccount(ctx, targetId); err != nil {
		logger.LogError(sessionId, err)
		return errors.New(constants.Admin_Role_Not_Found)
	}

	if err = removeAdminRole(ctx, targetId); err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.DELETE_Failed, "admin")
	}

	endAdminSession(sessionId, targetId)

	return
}

func GetAuditLog(ctx *gin.Context, sessionId string, filter AuditFilter, page int) (entries []postgress.AuditLogDetails, totalRows int64, err error) {
	logger.LogInfo("Request received in GetAuditLog", sessionId)

	return getAuditEntries(ctx, filter, page)
}

func GetComplaints(ctx *gin.Context, sessionId, adminId string, filter ComplaintFilter, page int) (complaints []postgress.ComplaintDetails, totalRows int64, err error) {
	logger.LogInfo("Request received in GetComplaints", sessionId)

	return getComplaints(ctx, adminId, filter, page)
}

func GetComplaintDetail(ctx *gin.Context, sessionId, complaintId string) (complaint postgress.ComplaintDetails, thread []postgress.ComplaintMessageDetails, err error) {
	logger.LogInfo("Request received in GetComplaintDetail", sessionId)

	complaint, thread, err = getComplaint(ctx, complaintId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Complaint_Not_Found)
	}

	return
}

func UpdateComplaint(ctx *gin.Context, sessionId, complaintId string, request UpdateComplaintRequest) (err error) {
	logger.LogInfo("Request received in UpdateComplaint", sessionId)

	if _, _, err = getComplaint(ctx, complaintId); err != nil {
		return errors.New(constants.Complaint_Not_Found)
	}

	if request.AssignedTo != nil && *request.AssignedTo != "" && !isActiveAdmin(ctx, *request.AssignedTo) {
		return errors.New(constants.Admin_Role_Not_Found)
	}

	if err = updateComplaint(ctx, complaintId, request); err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Update_Failed, "complaint")
	}

	return
}

// AddComplaintMessage writes an internal note, or a reply, which the user is told about
func AddComplaintMessage(ctx *gin.Context, sessionId, complaintId, kind string, request ComplaintBodyRequest) (err error) {
	logger.LogInfo("Request received in AddComplaintMessage", sessionId)

	complaint, _, err := getComplaint(ctx, complaintId)
	if err != nil {
		return errors.New(constants.Complaint_Not_Found)
	}

	if err = addComplaintMessage(ctx, complaintId, kind, request.Body); err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Creation_Failed, "message")
	}

	if kind == constants.Complaint_Msg_Reply {
		body := []rune(request.Body)
		if len(body) > 120 {
			body = append(body[:120], '…')
		}

		utils.SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_COMPLAINT_REPLY, complaint.UserID, complaint.Role,
			"Reply to your complaint", string(body), map[string]string{"complaintId": complaintId})
	}

	return
}

func GetSettings(ctx *gin.Context, sessionId string) (values map[string]any, err error) {
	logger.LogInfo("Request received in GetSettings", sessionId)

	values, err = database.GetAppSettings(ctx)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Unable_To_Do_Job, "read the settings")
	}

	return
}

// UpdateSettings saves the sent settings and returns what each one was, for the audit
func UpdateSettings(ctx *gin.Context, sessionId string, values map[string]any) (changes string, err error) {
	logger.LogInfo("Request received in UpdateSettings", sessionId)

	before, err := database.GetAppSettings(ctx)
	if err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf(constants.Unable_To_Do_Job, "read the settings")
	}

	if err = saveSettings(ctx, values); err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf(constants.Update_Failed, "settings")
	}

	parts := []string{}
	for key, value := range values {
		parts = append(parts, fmt.Sprintf("%s: %v -> %v", key, before[key], value))
	}
	sort.Strings(parts)

	return strings.Join(parts, "; "), nil
}

func GetBroadcastHistory(ctx *gin.Context, sessionId, kind string, page int) (items []postgress.BroadcastHistoryItem, totalRows int64, err error) {
	logger.LogInfo("Request received in GetBroadcastHistory", sessionId)

	return getBroadcastHistory(ctx, kind, page)
}

func UpdateAnnouncement(ctx *gin.Context, sessionId, announcementId string, request UpdateAnnouncementRequest) (err error) {
	rows, err := updateAnnouncement(ctx, announcementId, request)
	if err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Update_Failed, "announcement")
	}
	if rows == 0 {
		return errors.New(constants.Announcement_Not_Found)
	}

	return
}

func DeleteAnnouncement(ctx *gin.Context, sessionId, announcementId string) (err error) {
	rows, err := deleteAnnouncement(ctx, announcementId)
	if err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.DELETE_Failed, "announcement")
	}
	if rows == 0 {
		return errors.New(constants.Announcement_Not_Found)
	}

	return
}

// DeleteBroadcast only cancels a push that has not gone out. One already sent is in
// people's notification lists and nothing here can take it back.
func DeleteBroadcast(ctx *gin.Context, sessionId, broadcastId string) (err error) {
	rows, err := deleteBroadcast(ctx, broadcastId)
	if err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.DELETE_Failed, "broadcast")
	}
	if rows == 0 {
		return errors.New(constants.Broadcast_Already_Sent)
	}

	return
}

////////////////////////////// ONE SHIFT, FINANCE, REPORTS, REVIEWS, USERS //////////////////////////////

func GetShiftDetail(ctx *gin.Context, sessionId, shiftId string) (detail AdminShiftDetailResponse, err error) {
	logger.LogInfo("Request received in GetShiftDetail", sessionId)

	detail, err = getShiftDetail(ctx, shiftId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = notFoundError("Shift")
	}

	return
}

func GetFeePayments(ctx *gin.Context, sessionId string, filter FinanceFilter, page int) (payments []AdminFeePayment, totals AdminFeeTotals, totalRows int64, err error) {
	logger.LogInfo("Request received in GetFeePayments", sessionId)

	return getFeePayments(ctx, filter, page)
}

func GetDriverPayments(ctx *gin.Context, sessionId string, filter FinanceFilter, page int) (payments []AdminDriverPayment, totals AdminDriverPaymentTotals, totalRows int64, err error) {
	logger.LogInfo("Request received in GetDriverPayments", sessionId)

	return getDriverPayments(ctx, filter, page)
}

func GetReport(ctx *gin.Context, sessionId string, filter ReportFilter) (report AdminReportResponse, err error) {
	logger.LogInfo("Request received in GetReport", sessionId)

	return buildReport(ctx, filter)
}

func GetReviews(ctx *gin.Context, sessionId string, filter ReviewFilter, page int) (reviews []AdminReviewItem, totalRows int64, err error) {
	logger.LogInfo("Request received in GetReviews", sessionId)

	return getAdminReviews(ctx, filter, page)
}

func HideReview(ctx *gin.Context, sessionId, reviewId string, hidden bool) error {
	logger.LogInfo("Request received in HideReview", sessionId)

	return setReviewHidden(ctx, reviewId, hidden)
}

func GetRideRequests(ctx *gin.Context, sessionId, search, active string, page int) ([]AdminRideRequestItem, int64, error) {
	logger.LogInfo("Request received in GetRideRequests", sessionId)

	return getAdminRideRequests(ctx, search, active, page)
}

func GetBookings(ctx *gin.Context, sessionId, search, rideId string, page int) ([]AdminBookingItem, int64, error) {
	logger.LogInfo("Request received in GetBookings", sessionId)

	return getAdminBookings(ctx, search, rideId, page)
}

func GetUserView(ctx *gin.Context, sessionId, userId string) (view AdminUserView, err error) {
	logger.LogInfo("Request received in GetUserView", sessionId)

	view, err = getUserView(ctx, userId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = notFoundError("User")
	}

	return
}

////////////////////////////// AGENTS //////////////////////////////

// CreateAgent makes the agent account. When the console chose no password one is made
// and returned, and it is only ever returned here.
func CreateAgent(ctx *gin.Context, sessionId string, request CreateAgentRequest, front, back *multipart.FileHeader) (response CreateAgentResponse, err error) {
	logger.LogInfo("Request received in CreateAgent", sessionId)

	generated := ""
	if request.Password == "" {
		generated = generateTemporaryPassword()
		request.Password = generated
	}

	agentId, _, existing, err := createAgentAccount(ctx, sessionId, request, front, back)
	if err != nil {
		var coded adminError
		if errors.As(err, &coded) {
			return
		}

		logger.LogError(sessionId, err)
		if err.Error() == constants.Image_Invalid || strings.HasPrefix(err.Error(), "The picture") || err.Error() == constants.Image_Required {
			return
		}

		return response, fmt.Errorf(constants.Creation_Failed, "agent")
	}

	detail, err := getAgent(ctx, agentId)
	if err != nil {
		logger.LogError(sessionId, err)
		return response, fmt.Errorf(constants.Creation_Failed, "agent")
	}

	response.AgentItem = detail.AgentItem
	response.AddedToExisting = existing
	if !existing {
		response.TemporaryPassword = generated
	}

	return
}

func GetAgents(ctx *gin.Context, sessionId, search, status string, page int) (response AgentsResponse, err error) {
	logger.LogInfo("Request received in GetAgents", sessionId)

	agents, totalRows, err := getAgents(ctx, search, status, page)
	if err != nil {
		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	return AgentsResponse{PageMeta: listMeta(ctx, totalRows), Agents: agents}, nil
}

func GetAgent(ctx *gin.Context, sessionId, agentId string) (detail AgentDetailResponse, err error) {
	logger.LogInfo("Request received in GetAgent", sessionId)

	detail, err = getAgent(ctx, agentId)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = notFoundError("Agent")
	}

	return
}

// SetAgentStatus blocks or restores an agent. Blocking switches the agent role off,
// which every agent route checks on every request, and ends their session so nothing
// is pushed to their phone either. What they already earned stays theirs.
func SetAgentStatus(ctx *gin.Context, sessionId, agentId, status string) (err error) {
	logger.LogInfo("Request received in SetAgentStatus", sessionId)

	db := database.DatabaseConn.Postgres
	if !agentExists(db, agentId) {
		return notFoundError("Agent")
	}

	err = withRoleStatus(ctx, agentId, constants.Role_Agent, status, ctx.GetString(constants.User_KEY), func(tx *gorm.DB) error { return nil })
	if err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Update_Failed, "agent")
	}

	if status == constants.Status_InActive {
		var user postgress.User
		if db.Select("mobile").Where("id = ?", agentId).Take(&user).Error == nil && user.Mobile != nil {
			utils.EndUserSessions(ctx, sessionId, *user.Mobile)
		}
	}

	return nil
}

func GetAgentRates(ctx *gin.Context, sessionId, agentId string) (response AgentRatesResponse, err error) {
	logger.LogInfo("Request received in GetAgentRates", sessionId)

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	if agentId != "" && !agentExists(db, agentId) {
		return response, notFoundError("Agent")
	}

	rates, err := getAgentRates(db, agentId)
	if err != nil {
		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	return AgentRatesResponse{AgentId: agentId, Rates: rates}, nil
}

func RecordAgentPayment(ctx *gin.Context, sessionId string, request AgentPaymentRequest, paidOn time.Time) (paymentId string, due int64, err error) {
	logger.LogInfo("Request received in RecordAgentPayment", sessionId)

	if paymentId, due, err = recordAgentPayment(ctx, ctx.GetString(constants.User_KEY), request, paidOn); err != nil {
		var coded adminError
		if !errors.As(err, &coded) {
			logger.LogError(sessionId, err)
			err = fmt.Errorf(constants.Creation_Failed, "payment")
		}

		return
	}

	utils.SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_AGENT_PAYMENT, request.AgentId, constants.Role_Agent,
		constants.NOTIFICATION_TITLE_AGENT_PAYMENT, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_AGENT_PAYMENT, request.Amount, due), nil)

	return
}

func AddAgentBonus(ctx *gin.Context, sessionId string, request AgentBonusRequest) (err error) {
	logger.LogInfo("Request received in AddAgentBonus", sessionId)

	if err = addAgentBonus(ctx, ctx.GetString(constants.User_KEY), request); err != nil {
		var coded adminError
		if !errors.As(err, &coded) {
			logger.LogError(sessionId, err)
			err = fmt.Errorf(constants.Creation_Failed, "bonus")
		}

		return
	}

	utils.SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_AGENT_PAYMENT, request.AgentId, constants.Role_Agent,
		constants.NOTIFICATION_TITLE_AGENT_BONUS, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_AGENT_BONUS, request.Amount), nil)

	return
}

func ReplyToAgent(ctx *gin.Context, sessionId string, request AgentSupportReplyRequest) (err error) {
	logger.LogInfo("Request received in ReplyToAgent", sessionId)

	if err = createAgentSupportReply(ctx, ctx.GetString(constants.User_KEY), request); err != nil {
		var coded adminError
		if !errors.As(err, &coded) {
			logger.LogError(sessionId, err)
			err = fmt.Errorf(constants.Unable_To_Do_Job, "send the reply")
		}

		return
	}

	utils.SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_AGENT_SUPPORT, request.AgentId, constants.Role_Agent,
		constants.NOTIFICATION_TITLE_AGENT_SUPPORT, constants.NOTIFICATION_MESSAGE_AGENT_SUPPORT, nil)

	return
}
