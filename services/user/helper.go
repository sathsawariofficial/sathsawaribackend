package user

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func timeoutContext(orgCtx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
}

func mapUser(request RegistrationRequest) postgress.User {
	mobile := request.MobileNumber

	return postgress.User{
		ID:       database.GenerateUUID(),
		Mobile:   &mobile,
		Name:     request.Name,
		Gender:   request.Gender.String(),
		Password: request.EXTPassword,
		Status:   constants.Status_PendingApproval,
	}
}

func mapUserRole(userId, role, status string) postgress.UserRole {
	return postgress.UserRole{
		ID:     database.GenerateUUID(),
		UserID: userId,
		Role:   role,
		Status: status,
	}
}

func mapFCM(userId, fcm string) postgress.UserFCM {
	return postgress.UserFCM{
		ID:     database.GenerateUUID(),
		UserId: userId,
		FCM:    fcm,
	}
}

// createAccountWithRole writes a brand new person: the account, the role they asked
// for and that role's own table, all or nothing.
func createAccountWithRole(orgCtx *gin.Context, sessionId string, request RegistrationRequest) (userId string, err error) {
	logger.LogInfo("Request received in createAccountWithRole", sessionId)

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	user := mapUser(request)

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}

		role := mapUserRole(user.ID, request.Role, constants.Status_PendingApproval)
		if err := tx.Create(&role).Error; err != nil {
			return err
		}

		if err := database.SetRoleProfile(tx, user.ID, request.Role); err != nil {
			return err
		}

		// the agent who brought them is written with the account, never after it
		if !utils.IsStringEmpty(request.ReferralCode) {
			return database.AttachReferral(tx, user.ID, request.Role, request.ReferralCode)
		}

		return nil
	})
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	if !utils.IsStringEmpty(request.DeviceId) {
		if err := saveDevice(orgCtx, user.ID, request.DeviceId); err != nil {
			logger.LogError(sessionId, err)
		}
	}

	logger.LogInfo("Response returned from createAccountWithRole", sessionId)

	return user.ID, nil
}

// addRoleToAccount gives a role to somebody who is already here. The role starts
// pending and the same otp that verifies a new account verifies this one, because
// what is being confirmed is still that this number reaches this person.
func addRoleToAccount(orgCtx context.Context, sessionId, userId, role, status string) (err error) {
	logger.LogInfo("Request received in addRoleToAccount", sessionId)

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		userRole := mapUserRole(userId, role, status)
		if err := tx.Create(&userRole).Error; err != nil {
			return err
		}

		return database.SetRoleProfile(tx, userId, role)
	})
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	logger.LogInfo("Response returned from addRoleToAccount", sessionId)

	return
}

func saveDevice(orgCtx context.Context, userId, deviceId string) error {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	return database.DatabaseConn.Postgres.WithContext(ctx).
		Where("driver_id = ?", userId).
		Assign(postgress.DriverDevice{DriverId: userId, DeviceId: deviceId}).
		FirstOrCreate(&postgress.DriverDevice{}).Error
}

// saveFCM keeps the one device token an account is reachable on. It belongs to the
// account rather than to a role, so somebody who drives and rides is reached once.
//
// A token identifies a phone, not a person, and a phone changes hands: somebody logs
// out, somebody else logs in, and the app registers the same token again. So signing
// in takes the token off whoever held it before. Without that, both accounts stay
// reachable on it and the new owner is pushed the previous owner's ride requests.
func saveFCM(orgCtx context.Context, sessionId, userId, fcm string) {
	if utils.IsStringEmpty(fcm) {
		return
	}

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err := database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// this phone is no longer anybody else's
		if err := tx.Where("fcm = ? AND user_id <> ?", fcm, userId).
			Delete(&postgress.UserFCM{}).Error; err != nil {
			return err
		}

		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}},
			DoUpdates: clause.Assignments(map[string]interface{}{"fcm": fcm, "updated_at": time.Now()}),
		}).Create(mapFCMPointer(userId, fcm)).Error
	})
	if err != nil {
		logger.LogError(sessionId, err)
	}
}

// clearFCM stops an account being pushed to. Logging out uses it: the alerts a driver
// follows places for are work offered to somebody who is signed in and can take it,
// and a phone that has been logged out of should go quiet rather than keep buzzing
// with ride requests its owner cannot open. Signing back in registers it again.
func clearFCM(orgCtx context.Context, sessionId, userId string) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	if err := database.DatabaseConn.Postgres.WithContext(ctx).
		Where("user_id = ?", userId).
		Delete(&postgress.UserFCM{}).Error; err != nil {
		logger.LogError(sessionId, err)
	}
}

func mapFCMPointer(userId, fcm string) *postgress.UserFCM {
	record := mapFCM(userId, fcm)
	return &record
}

// issueToken mints the one signed in token and records the session in redis, which
// is what makes a logout take effect everywhere at once.
func issueToken(sessionId, userId string, roles []string, activeRole string) (token string, err error) {
	encryptedUserId, err := utils.EncryptAES(sessionId, userId)
	if err != nil {
		logger.LogError(sessionId, "failed to set session error: "+err.Error())
		err = errors.New(constants.Login_Failed)
		return
	}

	if err = deleteSession(encryptedUserId); err != nil {
		logger.LogError(sessionId, "trying to delete session before new login error: "+err.Error())
	}

	token, err = utils.CreateJWT(sessionId, utils.NewUserTokenClaims(encryptedUserId, roles, activeRole))
	if err != nil {
		logger.LogError(sessionId, "failed to created jwt token error: "+err.Error())
		err = errors.New(constants.Login_Failed)
		return
	}

	if err = setSession(encryptedUserId, token); err != nil {
		logger.LogError(sessionId, "session deleted error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, "sign the user in")
		return
	}

	return
}

// reissueToken hands back a session for the roles an account holds now. The token the
// app is holding lists the roles as they stood when it was issued, so a role picked up
// or switched back on is out of its reach until it is replaced. The new one covers
// every active role, as a login naming none does, because the point of picking a role
// up is to go and use it. The change itself has already been made, so failing here
// only leaves the app to sign in again, and is not reported as the change failing.
func reissueToken(orgCtx *gin.Context, sessionId, userId string) (roles []postgress.UserRole, token string) {
	roles, err := database.GetUserRoles(orgCtx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	token, err = issueToken(sessionId, userId, activeRoleNames(roles), "")
	if err != nil {
		logger.LogError(sessionId, err)
		token = ""
	}

	return
}

// readProfile gathers everything an api says about a person: the account, every role
// they hold and, where they drive, the driving side of them.
func readProfile(orgCtx *gin.Context, sessionId, userId string) (info UserInfo, err error) {
	user, err := database.GetUserById(orgCtx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	roles, err := database.GetUserRoles(orgCtx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	info = mapUserInfo(user, roles)

	if !holdsRole(roles, constants.Role_Driver) {
		return
	}

	driver, err := database.GetDriverById(orgCtx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = nil
		return
	}

	totalRides, totalVehicles := countDriverTotals(orgCtx, userId)
	info.Driver = &DriverInfo{
		Rating:       driver.Rating,
		HasPin:       driver.HasPin(),
		Verified:     driver.Verified,
		TotalRides:   totalRides,
		TotalVehicle: totalVehicles,
	}

	return
}

func holdsRole(roles []postgress.UserRole, role string) bool {
	for _, held := range roles {
		if held.Role == role {
			return true
		}
	}

	return false
}

func countDriverTotals(orgCtx context.Context, userId string) (rides, vehicles int64) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	db.Model(&postgress.Ride{}).Where("driver_id = ?", userId).Count(&rides)
	db.Model(&postgress.Vehicle{}).Where("driver_id = ?", userId).Count(&vehicles)

	return
}

// setRoleStatus switches one of the person's own roles. Switching riding off takes them
// off every active shift, the same as an admin suspension does, since nobody can ride a
// seat they cannot see; the owners who lost a passenger are returned to be told.
func setRoleStatus(orgCtx context.Context, userId, role, status string) (notices []database.OwnerNotice, onHold []database.RideOnHold, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// a live service needs its owner able to run it, so driving stays on until the
		// service is disabled
		if role == constants.Role_Driver && status != constants.Status_Active {
			var owned int64
			if e := tx.Model(&postgress.PickDropService{}).
				Where("owner_driver_id = ? AND status = ?", userId, constants.Status_Active).
				Count(&owned).Error; e != nil {
				return e
			}
			if owned > 0 {
				return constants.Refuse(constants.Owner_Cannot_Give_Up_Driving)
			}
		}

		result := tx.Model(&postgress.UserRole{}).
			Where("user_id = ? AND role = ? AND NOT suspended", userId, role).
			Updates(map[string]interface{}{"status": status, "update_by": userId, "updated_at": time.Now()})

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected == 0 {
			return database.RoleUnchangedError(tx, userId, role)
		}

		if status == constants.Status_Active {
			return nil
		}

		// a driver who stops driving keeps their rides out of sight until they drive
		// again, and the riders holding seats on them are told
		if role == constants.Role_Driver {
			var e error
			onHold, e = database.RidesOnHold(tx, userId)
			return e
		}

		if role != constants.Role_Passenger {
			return nil
		}

		shiftIds, e := database.RemovePassengerFromActiveShifts(tx, userId, "", constants.Removal_Reason_Stopped_Riding, userId)
		if e != nil || len(shiftIds) == 0 {
			return e
		}

		notices, e = database.ShiftOwnerNotices(tx, shiftIds, userId, constants.NOTIFICATION_TYPE_SHIFT_PASSENGER,
			constants.NOTIFICATION_TITLE_SHIFT_PASSENGER, constants.NOTIFICATION_MESSAGE_SHIFT_PASSENGER_STOPPED)
		return e
	})

	return
}

func updatePasswordByMobile(orgCtx context.Context, mobile, password string) error {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	result := database.DatabaseConn.Postgres.WithContext(ctx).
		Model(&postgress.User{}).
		Where("mobile = ?", mobile).
		Updates(map[string]interface{}{"password": password, "updated_at": time.Now()})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func setSession(encryptedUserId, token string) error {
	return redis.SetRedisValueTTL(database.DatabaseConn.RedisConn, encryptedUserId, token,
		time.Duration(configuration.ConfigurationData.Auth.ExpirationTime)*time.Second)
}

func deleteSession(encryptedUserId string) error {
	return redis.DeleteRedisValue(database.DatabaseConn.RedisConn, encryptedUserId)
}

////////////////////////////// COMPLAINTS //////////////////////////////

func createComplaint(orgCtx *gin.Context, userId, role string, request CreateComplaintRequest) (complaintId string, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	if role != constants.Role_Driver {
		role = constants.Role_Passenger
	}

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var waiting int64
		if err := tx.Model(&postgress.Complaint{}).
			Where("user_id = ? AND status NOT IN ?", userId, []string{constants.Complaint_Status_Done, constants.Complaint_Status_Closed}).Count(&waiting).Error; err != nil {
			return err
		}
		if waiting >= constants.Max_Open_Complaints {
			return fmt.Errorf(constants.Complaint_Too_Many_Open, constants.Max_Open_Complaints)
		}

		complaintId = database.GenerateUUID()

		return tx.Create(&postgress.Complaint{
			ID:       complaintId,
			UserID:   userId,
			Role:     role,
			Category: request.Category,
			Subject:  request.Subject,
			Message:  request.Message,
			RideID:   request.RideId,
			Status:   constants.Complaint_Status_Open,
		}).Error
	})

	return
}

func getMyComplaints(orgCtx *gin.Context, userId string, page int) (complaints []postgress.Complaint, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	pageSize := configuration.ConfigurationData.PageSize

	query := database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.Complaint{}).Where("user_id = ?", userId)
	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.Order("created_at desc, id").Limit(pageSize).Offset((page - 1) * pageSize).Find(&complaints).Error

	return
}

// getMyComplaint reads a complaint only when it is the user's own, with the thread
// minus the internal notes
func getMyComplaint(orgCtx *gin.Context, userId, complaintId string) (complaint postgress.Complaint, thread []postgress.ComplaintMessage, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	if err = db.Where("id = ? AND user_id = ?", complaintId, userId).Take(&complaint).Error; err != nil {
		return
	}

	err = db.Where("complaint_id = ? AND kind <> ?", complaintId, constants.Complaint_Msg_Note).
		Order("created_at, id").Find(&thread).Error

	return
}

// addComplaintFollowUp adds the user's own message, and reopens a resolved complaint
// since they are saying it is not
func addComplaintFollowUp(orgCtx *gin.Context, userId, complaintId, body string) (err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	return database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&postgress.ComplaintMessage{
			ID:          database.GenerateUUID(),
			ComplaintID: complaintId,
			Kind:        constants.Complaint_Msg_User,
			AuthorID:    userId,
			Body:        body,
		}).Error; err != nil {
			return err
		}

		return tx.Model(&postgress.Complaint{}).Where("id = ? AND status = ?", complaintId, constants.Complaint_Status_Done).
			Updates(map[string]any{"status": constants.Complaint_Status_Open, "resolved_at": nil}).Error
	})
}

////////////////////////////// PROFILE EDITS //////////////////////////////

func updateProfile(orgCtx *gin.Context, userId string, request UpdateProfileRequest) error {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	changes := map[string]any{"update_by": userId}
	if request.Name != nil {
		changes["name"] = *request.Name
	}
	if request.Gender != nil {
		changes["gender"] = request.Gender.String()
	}

	return database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.User{}).Where("id = ?", userId).Updates(changes).Error
}

// swapProfilePicture points the account at a new picture, or at none, and returns the
// one it had so the caller can delete the file once the row has changed.
func swapProfilePicture(orgCtx *gin.Context, userId, path string) (old string, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user postgress.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", userId).Take(&user).Error; err != nil {
			return err
		}

		old = user.ProfilePicture

		return tx.Model(&postgress.User{}).Where("id = ?", userId).
			Updates(map[string]any{"profile_picture": path, "update_by": userId}).Error
	})

	return
}

// attachReferral records the agent of a registration begun again over an account that
// is still waiting on its code. A failure is logged and the registration goes on: the
// person is registering, whether they are credited to an agent is not theirs to fail on.
func attachReferral(orgCtx *gin.Context, sessionId, userId string, request RegistrationRequest) {
	if utils.IsStringEmpty(request.ReferralCode) {
		return
	}

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	if err := database.AttachReferral(database.DatabaseConn.Postgres.WithContext(ctx), userId, request.Role, request.ReferralCode); err != nil {
		logger.LogError(sessionId, "failed to attach the referral error: "+err.Error())
	}
}

// idCardAvailable says whether any role the person works in may keep an ID card
func idCardAvailable(orgCtx *gin.Context, userId string) (bool, error) {
	roles, err := database.GetUserRoles(orgCtx, userId)
	if err != nil {
		return false, err
	}

	return constants.IDCardAvailable(activeRoleNames(roles)), nil
}

// storeIDCard writes the pictures to the private folder, points the card at them and
// only then removes the ones they replace. Pictures the card never pointed at are
// removed again.
func storeIDCard(orgCtx *gin.Context, sessionId, userId string, front, back *multipart.FileHeader) (err error) {
	var frontPath, backPath string
	saved := []string{}

	for _, side := range []struct {
		header *multipart.FileHeader
		path   *string
	}{{front, &frontPath}, {back, &backPath}} {
		if side.header == nil {
			continue
		}

		if *side.path, err = utils.SavePrivateImage(constants.Media_IDCard, side.header); err != nil {
			logger.LogError(sessionId, err)
			for _, file := range saved {
				utils.DeletePrivateImage(file)
			}
			return
		}

		saved = append(saved, *side.path)
	}

	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	var replaced []string
	err = database.DatabaseConn.Postgres.WithContext(ctx).Transaction(func(tx *gorm.DB) (e error) {
		replaced, e = database.SaveUserIDCard(tx, userId, frontPath, backPath)
		return
	})
	if err != nil {
		logger.LogError(sessionId, err)
		for _, file := range saved {
			utils.DeletePrivateImage(file)
		}

		var refusal constants.Refusal
		if errors.As(err, &refusal) {
			return errors.New(refusal.Message)
		}

		return fmt.Errorf(constants.Update_Failed, "ID card")
	}

	for _, file := range replaced {
		utils.DeletePrivateImage(file)
	}

	return nil
}
