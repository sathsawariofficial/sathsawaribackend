package general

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
)

func mapSMSFcmRequest(request SMSFCMRequest) *postgress.SMSFCM {
	return &postgress.SMSFCM{
		ID:      database.GenerateUUID(),
		App:     request.App,
		FCM:     request.FCM,
		APPHash: utils.ChoiseMaker(request.AppHash, constants.DEFAULT_APP_HASH),
	}
}

func mapContactData(request ApprochRequest) postgress.ApprochInfo {
	return postgress.ApprochInfo{
		ID:      database.GenerateUUID(),
		Name:    request.Name,
		Number:  request.Number,
		Email:   request.Email,
		Type:    request.Type,
		Message: request.Message,
	}
}

func activateVehicleByDriverId(orgCtx *gin.Context, driverId string) (err error) {
	var cancel context.CancelFunc
	ctx, cancel := context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
	defer cancel()

	if err = database.DatabaseConn.Postgres.WithContext(ctx).Model(&postgress.Vehicle{}).Where("driver_id = ?", driverId).
		Updates(postgress.Vehicle{
			Status: constants.Status_Active,
		}).Error; err != nil {
		return
	}

	return
}

// The two step password and pin flows below are the second half of a change that was
// started elsewhere: the first half sent an otp and, where there was something to
// remember, left it in redis under that otp. Nothing is written until the code comes
// back here.
//
// A password belongs to the account and a pin to the driving role, which is the only
// thing that still tells them apart. There is no longer a driver password and a
// separate passenger password on one number, so there is one pair of functions here
// where there used to be two.

func updateForgottonPassword(ctx *gin.Context, sessionId, mobileNumber, password string) (err error) {
	logger.LogInfo("Request recevied in updateForgottonPassword", sessionId)

	excryptedPassword, err := utils.HashPassword(sessionId, password)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	if err = database.SetUserPassword(ctx, mobileNumber, excryptedPassword); err != nil {
		logger.LogError(sessionId, "update forgotton password error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	utils.EndUserSessions(ctx, sessionId, mobileNumber)

	logger.LogInfo("Response returned from updateForgottonPassword", sessionId)

	return nil
}

func updatePassword(ctx *gin.Context, sessionId, mobileNumber string) (err error) {
	logger.LogInfo("Request recevied in updatePassword", sessionId)

	excryptedPassword, err := redis.GetRedisValue(database.DatabaseConn.RedisConn, utils.PendingKey(mobileNumber, constants.UPDATE_PASSWORD_OPERATION))
	if err != nil {
		logger.LogError(sessionId, "otp not found error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	if err = database.SetUserPassword(ctx, mobileNumber, excryptedPassword); err != nil {
		logger.LogError(sessionId, "update password error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, "update the password")
		return
	}

	utils.EndUserSessions(ctx, sessionId, mobileNumber)

	logger.LogInfo("Response returned from updatePassword", sessionId)

	return nil
}

func updateForgottonPin(ctx *gin.Context, sessionId, mobileNumber, pin string) (err error) {
	logger.LogInfo("Request recevied in updateForgottonPin", sessionId)

	excryptedPin, err := utils.HashPassword(sessionId, pin)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	if err = updatePinByMobile(ctx, sessionId, mobileNumber, excryptedPin); err != nil {
		logger.LogError(sessionId, "update forgotton Pin error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	logger.LogInfo("Response returned from updateForgottonPin", sessionId)

	return nil
}

func updatePinByMobile(orgCtx *gin.Context, sessionId, mobileNumber, encryptedPIN string) (err error) {
	if err = database.SetDriverPin(orgCtx, mobileNumber, encryptedPIN); err != nil {
		return
	}

	driver, err := utils.GetDriver(orgCtx, mobileNumber)
	if err != nil {
		logger.LogError(sessionId, "update Pin error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	message := constants.NOTIFICATION_MESSAGE_PIN_UPDATED
	utils.SendNotification(orgCtx, sessionId, constants.NOTIFICATION_TYPE_PIN_CREATED, driver.ID, constants.NOTIFICATION_TITLE_PIN_CREATION, message, map[string]string{
		constants.SMS_KEY_MOBILE_NUMBER: driver.Mobile,
		constants.SMS_KEY_MESSAGE:       message,
	})

	return
}

func updatePin(ctx *gin.Context, sessionId, mobileNumber string) (err error) {
	logger.LogInfo("Request recevied in updatePin", sessionId)

	excryptedPin, err := redis.GetRedisValue(database.DatabaseConn.RedisConn, utils.PendingKey(mobileNumber, constants.UPDATE_PIN_OPERATION))
	if err != nil {
		logger.LogError(sessionId, "otp not found error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	if err = updatePinByMobile(ctx, sessionId, mobileNumber, excryptedPin); err != nil {
		logger.LogError(sessionId, "update Pin error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, "update the Pin")
		return
	}

	logger.LogInfo("Response returned from updatePin", sessionId)

	return nil
}

// activateRoleByMobile switches on the role the otp was sent for. Confirming a number
// for driving does not confirm it for riding: the operation carries the role, so one
// person who registers twice confirms twice, once for each side.
func activateRoleByMobile(orgCtx *gin.Context, sessionId, mobileNumber, role string) (err error) {
	// the details of a registration begun again have been waiting for this code
	pendingKey := utils.PendingKey(mobileNumber, constants.ACTIVATE_ROLE_OPERATION+strings.ToUpper(role))

	var restarted map[string]interface{}
	if held, getErr := redis.GetRedisValue(database.DatabaseConn.RedisConn, pendingKey); getErr == nil {
		if err = json.Unmarshal([]byte(held), &restarted); err != nil {
			logger.LogError(sessionId, "pending registration unreadable error: "+err.Error())
			return fmt.Errorf(constants.Unable_To_Do_Job, "activate the "+role)
		}
	}

	if err = database.ActivateUserRole(orgCtx, mobileNumber, role, restarted); err != nil {
		logger.LogError(sessionId, "activate role error: "+err.Error())
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Unable_To_Do_Job, "activate the "+role))
	}

	_ = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, pendingKey)
	_ = redis.DeleteRedisValue(database.DatabaseConn.RedisConn,
		utils.RegistrationClaimKey(mobileNumber, constants.ACTIVATE_ROLE_OPERATION+strings.ToUpper(role)))

	countReferral(orgCtx, sessionId, mobileNumber, role)

	return
}

// countReferral counts the registration towards the agent who brought the person, now
// that the number is proved, and tells the agent: that message is their proof. It never
// fails the verification, the person is in whether or not an agent is credited.
func countReferral(orgCtx *gin.Context, sessionId, mobileNumber, role string) {
	notice, err := database.ActivateAgentReferral(orgCtx, mobileNumber, role)
	if err != nil {
		logger.LogError(sessionId, "failed to count the referral error: "+err.Error())
		return
	}

	if notice == nil || notice.Blocked {
		return
	}

	message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_AGENT_REFERRAL, notice.ReferredName, notice.Role, notice.Code)
	if notice.Bonus > 0 {
		message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_AGENT_REFERRAL_BONUS, notice.ReferredName, notice.Role, notice.Code, notice.Bonus)
	}

	utils.SendUserNotification(orgCtx, sessionId, constants.NOTIFICATION_TYPE_AGENT_REFERRAL, notice.AgentID, constants.Role_Agent,
		constants.NOTIFICATION_TITLE_AGENT_REFERRAL, message,
		map[string]string{"role": notice.Role, "code": notice.Code})
}

func getActiveDriver(orgCtx *gin.Context, sessionId, mobileNumber string) (driver postgress.UserAccount, err error) {
	logger.LogInfo("Request recevied in getActiveDriver", sessionId)
	logger.LogDebug("Request recevied in getActiveDriver", sessionId, mobileNumber)

	driver, err = utils.GetDriver(orgCtx, mobileNumber)
	if err != nil {
		logger.LogError(sessionId, "get driver error: "+err.Error())
		err = errors.New(constants.Driver_Not_Found)
		return
	}
	if driver.Status != constants.Status_Active || driver.RoleStatus != constants.Status_Active {
		logger.LogError(sessionId, "driver is not active error")
		err = errors.New(constants.Driver_Not_Found)
		return
	}

	logger.LogInfo("Response returned from getActiveDriver", sessionId)
	return
}

// updateMobile moves the account that asked for it to the number the code just proved.
// Who asked waits under the new number, and a request nobody confirmed in time is
// gone. The number is checked again here because somebody may have registered it
// since, and the account keeps its session: it was signed in, and has just proved the
// new number as well.
func updateMobile(ctx *gin.Context, sessionId, mobileNumber string) (err error) {
	logger.LogInfo("Request recevied in updateMobile", sessionId)

	pendingKey := utils.PendingKey(mobileNumber, constants.UPDATE_MOBILE_OPERATION)

	userId, err := redis.GetRedisValue(database.DatabaseConn.RedisConn, pendingKey)
	if err != nil || userId == "" {
		logger.LogError(sessionId, "pending mobile change not found")
		return errors.New(constants.Mobile_Change_Expired)
	}

	if taken, lookupErr := database.GetUserByMobile(ctx, mobileNumber); lookupErr == nil && taken.ID != "" {
		return errors.New(constants.Mobile_Already_Registered)
	}

	if err = database.SetUserMobile(ctx, userId, mobileNumber); err != nil {
		logger.LogError(sessionId, "update mobile error: "+err.Error())
		return fmt.Errorf(constants.Update_Failed, "mobile number")
	}

	_ = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, pendingKey)

	logger.LogInfo("Response returned from updateMobile", sessionId)

	return nil
}
