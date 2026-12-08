package general

import (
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
)

func GetNotifications(ctx *gin.Context, sessionId, driverId string, page int) (notifications []postgress.NotificationRequest, totalRows int64, err error) {
	logger.LogInfo("Request received in GetNotifications", sessionId)
	logger.LogDebug("Request received in GetNotifications", sessionId, fmt.Sprintf("driverId: %s, page: %d", driverId, page))

	notifications, totalRows, err = database.GetAllNotificationByUserId(ctx, driverId, page)
	if err != nil {
		logger.LogError(sessionId, " get notifications error: "+err.Error())
		err = errors.New(constants.Unknown_Error)
		return
	}

	logger.LogInfo("Response returned from GetNotifications", sessionId)
	logger.LogDebug2("Response returned from GetNotifications", sessionId, fmt.Sprintf("notification count: %v, total rows: %v", len(notifications), totalRows))

	return
}

func GetAnnuncements(ctx *gin.Context, sessionId string, page int) (annoucements []postgress.AnnouncementRequests, totalRows int64, err error) {
	logger.LogInfo("Request received in GetAnnuncements", sessionId)
	logger.LogDebug("Request received in GetAnnuncements", sessionId, fmt.Sprintf("page: %d", page))

	annoucements, totalRows, err = database.GetAnnouncements(ctx, page)
	if err != nil {
		logger.LogError(sessionId, " get annoucements error: "+err.Error())
		err = errors.New(constants.Unknown_Error)
		return
	}

	logger.LogInfo("Response returned from GetAnnuncements", sessionId)
	logger.LogDebug2("Response returned from GetAnnuncements", sessionId, fmt.Sprintf("annoucement count: %v, total rows: %v", len(annoucements), totalRows))

	return
}

func SaveSMSFCM(ctx *gin.Context, sessionId string, request SMSFCMRequest) (err error) {
	logger.LogInfo("Request received in SaveSMSFCM", sessionId)

	err = database.DatabaseConn.Postgres.Create(mapSMSFcmRequest(request)).Error
	if err != nil {
		logger.LogError(sessionId, " get notifications error: "+err.Error())
		err = errors.New(constants.Unknown_Error)
		return
	}

	logger.LogInfo("Response returned from SaveSMSFCM", sessionId)

	return nil
}

func SaveApprochDetails(ctx *gin.Context, sessionId string, request ApprochRequest) (approchId string, err error) {
	logger.LogInfo("Request received in SaveApprochDetails", sessionId)

	// Save the approch info in the database
	approch := mapContactData(request)
	if err = database.DatabaseConn.Postgres.Create(&approch).Error; err != nil {
		logger.LogError(sessionId, "failed to create contact error: "+err.Error())
		err = fmt.Errorf(constants.Creation_Failed, "ride")
		return
	}
	approchId = approch.ID

	logger.LogInfo("Response returned from SaveApprochDetails", sessionId)
	logger.LogDebug2("Response returned from SaveApprochDetails", sessionId, approchId)

	return
}

func ResendOTP(ctx *gin.Context, sessionId, mobileNumber, operation string) (otp string, err error) {
	logger.LogInfo("Request received in ResendOTP", sessionId)

	// the number, not the role: an otp is resent for whatever operation is pending,
	// and the person waiting on it may be registering to ride rather than to drive
	user, err := database.GetUserByMobile(ctx, mobileNumber)
	if err != nil || user.Mobile == nil {
		logger.LogError(sessionId, fmt.Sprintf("no account to resend to: %v", err))
		err = errors.New(constants.Nothing_Waiting_On_OTP)
		return
	}

	waiting, err := waitingOnOTP(ctx, user, operation)
	if err != nil {
		logger.LogError(sessionId, "resend check error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}
	if !waiting {
		logger.LogError(sessionId, "nothing waiting on "+operation+" for "+*user.Mobile)
		err = errors.New(constants.Nothing_Waiting_On_OTP)
		return
	}

	// a fresh code, whether or not the last one is still alive: one that expired or
	// was guessed at too often is exactly when somebody asks for another
	otp, err = utils.SendOTP(ctx, sessionId, *user.Mobile, operation)
	if err != nil {
		logger.LogError(sessionId, "failed to send otp: "+err.Error())
		if !errors.Is(err, utils.ErrTooManyAttempts) {
			err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		}
		return
	}

	// a registration waiting under the old code waits as long as the new one
	if _, ok := activationRole(operation); ok {
		if ttlErr := redis.ExtendTTL(database.DatabaseConn.RedisConn, utils.PendingKey(*user.Mobile, operation),
			time.Duration(configuration.ConfigurationData.Database.Redis.TTL)*time.Second); ttlErr != nil {
			logger.LogError(sessionId, "pending registration not extended error: "+ttlErr.Error())
		}
	}

	logger.LogInfo("Response returned from ResendOTP", sessionId)
	logger.LogDebug2("Response returned from ResendOTP", sessionId, otp)

	return
}

// waitingOnOTP says whether something is still waiting for a code of this operation.
// Activating a role waits while the role is pending, a forgotten password or pin waits
// for nothing (the new one comes with the code), a change of password or pin waits
// while the change is still held. Anything else only waits while its code is alive.
func waitingOnOTP(ctx *gin.Context, user postgress.User, operation string) (bool, error) {
	if role, ok := activationRole(operation); ok {
		roles, err := database.GetUserRoles(ctx, user.ID)
		if err != nil {
			return false, err
		}
		for _, held := range roles {
			if held.Role == role && held.Status == constants.Status_PendingApproval {
				return true, nil
			}
		}
		return false, nil
	}

	switch operation {
	case constants.FORGOT_PASSWORD_OPERATION:
		return user.Status == constants.Status_Active, nil
	case constants.FORGOT_PIN_OPERATION:
		_, err := utils.GetDriver(ctx, *user.Mobile)
		return err == nil, nil
	case constants.UPDATE_PASSWORD_OPERATION, constants.UPDATE_PIN_OPERATION:
		return redis.KeyExists(database.DatabaseConn.RedisConn, utils.PendingKey(*user.Mobile, operation))
	}

	return redis.KeyExists(database.DatabaseConn.RedisConn, fmt.Sprintf("%s:%s", *user.Mobile, operation))
}

// activationRole reads the role out of an ACTIVATE_ROLE_<ROLE> otp operation.
func activationRole(operation string) (string, bool) {
	role, ok := strings.CutPrefix(operation, constants.ACTIVATE_ROLE_OPERATION)
	if !ok {
		return "", false
	}

	role = strings.ToLower(role)

	return role, constants.NewRole(role)
}

func VerifyOTP(ctx *gin.Context, sessionId string, request VerifyOTPRequest) (replyMessage string, err error) {
	logger.LogInfo("Request received in VerifyOTP", sessionId)

	key := fmt.Sprintf("%s:%s", request.MobileNumber, request.Operation)
	// a wrong guess is counted, and a code that has been guessed at too often is
	// destroyed, so it cannot be found by trying every number
	if _, err = utils.CheckOTP(ctx, sessionId, key, request.OTP); err != nil {
		logger.LogError(sessionId, "otp check error: "+err.Error())
		return
	}

	// activating a role is one operation per role, spelled ACTIVATE_ROLE_<ROLE>, so it
	// is matched on its shape before the fixed operations. A role added to the
	// platform is then verifiable the day it exists, with nothing changed here.
	if role, ok := activationRole(request.Operation); ok {
		if err = activateRoleByMobile(ctx, sessionId, request.MobileNumber, role); err != nil {
			logger.LogError(sessionId, "role activation error: "+err.Error())
			return
		}

		utils.ConsumeOTP(key)

		return fmt.Sprintf(constants.Success_Info, "The "+role+" account was activated"), nil
	}

	switch request.Operation {
	case constants.FORGOT_PASSWORD_OPERATION:
		err = updateForgottonPassword(ctx, sessionId, request.MobileNumber, request.Password)
		if err != nil {
			logger.LogError(sessionId, "update forgotton password error: "+err.Error())
			err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
			return
		}
		replyMessage = "Your password was resetted successfully"
	case constants.UPDATE_PASSWORD_OPERATION:
		err = updatePassword(ctx, sessionId, request.MobileNumber)
		if err != nil {
			logger.LogError(sessionId, "update password error: "+err.Error())
			err = fmt.Errorf(constants.Update_Failed, "password")
			return
		}
		replyMessage = "Your password was updated successfully"
	case constants.UPDATE_MOBILE_OPERATION:
		err = updateMobile(ctx, sessionId, request.MobileNumber)
		if err != nil {
			logger.LogError(sessionId, "update mobile error: "+err.Error())
			return
		}
		replyMessage = "Your mobile number was updated successfully"
	case constants.FORGOT_PIN_OPERATION:
		err = updateForgottonPin(ctx, sessionId, request.MobileNumber, request.Pin)
		if err != nil {
			logger.LogError(sessionId, "update forgotton pin error: "+err.Error())
			err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
			return
		}
		replyMessage = "Your pin was resetted successfully"
	case constants.UPDATE_PIN_OPERATION:
		err = updatePin(ctx, sessionId, request.MobileNumber)
		if err != nil {
			logger.LogError(sessionId, "update pin error: "+err.Error())
			err = fmt.Errorf(constants.Update_Failed, "pin")
			return
		}
		replyMessage = "Your pin was updated successfully"
	case constants.ACTIVATE_VEHICLE_OPERATION:
		var driver postgress.UserAccount
		driver, err = getActiveDriver(ctx, sessionId, request.MobileNumber)
		if err != nil {
			logger.LogError(sessionId, "vehicle activation error: "+err.Error())
			err = errors.New(constants.Driver_Not_Found)
			return
		}

		err = activateVehicleByDriverId(ctx, driver.ID)
		if err != nil {
			logger.LogError(sessionId, "vehicle activation error: "+err.Error())
			err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
			return
		}
		replyMessage = "Vehicle activated successfully"
	default:
		logger.LogError(sessionId, "invalid operation error: "+request.Operation)
		err = fmt.Errorf(constants.Invalid_Data, "operation")
		return
	}

	utils.ConsumeOTP(key)

	logger.LogInfo("Response returned from VerifyOTP", sessionId)

	return
}
