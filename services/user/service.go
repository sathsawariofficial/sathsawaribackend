package user

import (
	"encoding/json"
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
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Register puts somebody on the platform in one role. There are three ways in and
// they all end at the same place, one account per number:
//
//   - the number is new, so the account and the role are written together;
//   - the number is here in this role but the role is not working, so the otp is sent
//     again. Nothing about the account changes until that code comes back;
//   - the number is here with a finished account in some other role, so this adds
//     the role to it, once they prove the account is theirs with its password.
//
// The third is the point of the whole design. A driver who wants to ride is not a
// second person, and registering them as one is what the split tables used to force.
func Register(ctx *gin.Context, sessionId string, request RegistrationRequest) (response RegistrationResponse, err error) {
	logger.LogInfo("Request received in Register", sessionId)

	existing, err := database.GetUserByMobile(ctx, request.MobileNumber)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logger.LogError(sessionId, "get user error: "+err.Error())
		err = errors.New(constants.Unknown_Error)
		return
	}

	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil

		// a code that belongs to nobody is refused rather than ignored, so the person
		// can correct it instead of the agent quietly losing them
		if err = checkReferralCode(ctx, sessionId, request.ReferralCode); err != nil {
			return
		}

		response.UserId, err = createAccountWithRole(ctx, sessionId, request)
		if err != nil {
			logger.LogError(sessionId, "failed to create the account error: "+err.Error())
			err = fmt.Errorf(constants.Registeration_Failed, request.Role)
			return
		}

		response.Roles = []string{request.Role}
		holdRegistration(sessionId, request.MobileNumber, activationOperation(request.Role), request.EXTPassword)
		if response.OTP, err = sendActivationOTP(ctx, sessionId, request); err != nil {
			return
		}

		logger.LogInfo("Response returned from Register", sessionId)

		return
	}

	roles, err := database.GetUserRoles(ctx, existing.ID)
	if err != nil {
		logger.LogError(sessionId, "get roles error: "+err.Error())
		err = errors.New(constants.Unknown_Error)
		return
	}

	response.UserId = existing.ID

	if held := findRole(roles, request.Role); held != nil {
		// they already have this role. Only one that is not working may be
		// registered again, a working one has to be signed into instead.
		if held.Status == constants.Status_Active {
			logger.LogError(sessionId, "role already registered")
			err = fmt.Errorf(constants.Already_Registered, request.Role)
			return
		}

		response.Roles = roleNames(roles)

		// an account that works belongs to somebody who can sign in to it, so they
		// prove it is theirs with its password and nothing on it is written over
		if existing.Status == constants.Status_Active {
			if err = utils.ComparePassword(existing.Password, request.Password); err != nil {
				logger.LogError(sessionId, "wrong password for an existing account")
				err = errors.New(constants.Mobile_Already_Registered)
				return
			}

			if held.Suspended {
				logger.LogError(sessionId, "role is suspended")
				err = fmt.Errorf(constants.Role_Suspended, request.Role)
				return
			}

			response.OTP, err = sendActivationOTP(ctx, sessionId, request)

			return
		}

		// nobody can sign in to this one, so it is started over with the new details
		if err = checkReferralCode(ctx, sessionId, request.ReferralCode); err != nil {
			return
		}

		if response.OTP, err = restartRegistration(ctx, sessionId, request); err != nil {
			return
		}

		attachReferral(ctx, sessionId, existing.ID, request)

		return
	}

	// the number belongs to a working account in another role, so this is the same
	// person asking for a second hat. They prove it with the password they already
	// have, and get the role without a second account being made for them.
	if err = utils.ComparePassword(existing.Password, request.Password); err != nil {
		logger.LogError(sessionId, "wrong password for an existing account")
		err = errors.New(constants.Mobile_Already_Registered)
		return
	}

	if err = addRoleToAccount(ctx, sessionId, existing.ID, request.Role, constants.Status_Active); err != nil {
		logger.LogError(sessionId, "failed to add the role error: "+err.Error())
		err = fmt.Errorf(constants.Registeration_Failed, request.Role)
		return
	}

	response.AddedToExisting = true
	response.Roles = append(roleNames(roles), request.Role)

	logger.LogInfo("Response returned from Register", sessionId)

	return
}

// Login signs one person in for every role they hold, or for the single role they
// asked for. A role that is still waiting on its otp gets the otp resent instead of
// a token, which is how a half finished registration picks itself up.
func Login(ctx *gin.Context, sessionId string, request LoginRequest) (response LoginResponse, err error) {
	logger.LogInfo("Request received in Login", sessionId)

	if utils.LoginLocked(sessionId, request.MobileNumber) {
		logger.LogError(sessionId, "login locked for "+request.MobileNumber)
		err = utils.ErrTooManyAttempts
		return
	}

	user, err := database.GetUserByMobile(ctx, request.MobileNumber)
	if err != nil {
		logger.LogError(sessionId, err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// the same answer and the same counting as a wrong password, so the
			// response does not say whether a number has an account
			utils.RecordLoginFailure(sessionId, request.MobileNumber)
			err = errors.New(constants.Invalid_Credentials)
			return
		}

		err = errors.New(constants.Login_Failed)
		return
	}

	roles, err := database.GetUserRoles(ctx, user.ID)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Login_Failed)
		return
	}

	if len(roles) == 0 {
		logger.LogError(sessionId, "account holds no roles")
		utils.RecordLoginFailure(sessionId, request.MobileNumber)
		err = errors.New(constants.Invalid_Credentials)
		return
	}

	if user.Status != constants.Status_Active && user.Status != constants.Status_PendingApproval {
		logger.LogError(sessionId, "account is "+user.Status)
		utils.RecordLoginFailure(sessionId, request.MobileNumber)
		err = errors.New(constants.Invalid_Credentials)
		return
	}

	// the password is checked first, for an account still waiting on its code too, so
	// knowing a number is not enough to have codes texted to it
	if err = utils.ComparePassword(user.Password, request.Password); err != nil {
		logger.LogError(sessionId, "invalid password error")
		utils.RecordLoginFailure(sessionId, request.MobileNumber)
		err = errors.New(constants.Invalid_Credentials)
		return
	}

	// an account still waiting on the otp of its first role is sent it again rather
	// than being signed in
	if user.Status == constants.Status_PendingApproval {
		response.OTP, err = resendActivationOTP(ctx, sessionId, request.MobileNumber, pendingRole(roles))
		return
	}

	utils.ClearLoginFailures(request.MobileNumber)

	active := activeRoleNames(roles)
	if len(active) == 0 {
		logger.LogError(sessionId, "no active roles on the account")
		err = errors.New(constants.Operation_Not_Permitted)
		return
	}

	// naming a role narrows the token to it, which is what a single purpose app
	// should do. Leaving it out hands back a token good for everything they hold.
	if request.Role != "" && !contains(active, request.Role) {
		if held := findRole(roles, request.Role); held != nil && held.Status == constants.Status_PendingApproval {
			response.OTP, err = resendActivationOTP(ctx, sessionId, request.MobileNumber, request.Role)
			return
		}

		logger.LogError(sessionId, "account does not hold an active "+request.Role+" role")
		err = fmt.Errorf(constants.Role_Not_Held, request.Role)
		return
	}

	response.Token, err = issueToken(sessionId, user.ID, active, request.Role)
	if err != nil {
		return
	}

	saveFCM(ctx, sessionId, user.ID, request.FCM)

	if !utils.IsStringEmpty(request.DeviceId) {
		if deviceErr := saveDevice(ctx, user.ID, request.DeviceId); deviceErr != nil {
			logger.LogError(sessionId, deviceErr)
		}
	}

	response.User, err = readProfile(ctx, sessionId, user.ID)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Login_Failed)
		return
	}

	logger.LogInfo("Response returned from Login", sessionId)

	return
}

// Logout drops the session, which ends every role at once because there is one
// session for the account rather than one per role.
func Logout(ctx *gin.Context, sessionId string) (err error) {
	logger.LogInfo("Request received in Logout", sessionId)

	// the phone goes quiet with the session. The places a driver follows are kept,
	// so signing back in picks their alerts up where they left them, but nothing is
	// pushed to a phone nobody is signed in on.
	clearFCM(ctx, sessionId, ctx.GetString(constants.User_KEY))

	if err = deleteSession(ctx.GetString(constants.Encrypted_User_KEY)); err != nil {
		logger.LogError(sessionId, "session deleted error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, "log the user out")
		return
	}

	logger.LogInfo("Response returned from Logout", sessionId)

	return
}

func Profile(ctx *gin.Context, sessionId, userId string) (info UserInfo, err error) {
	logger.LogInfo("Request received in Profile", sessionId)

	info, err = readProfile(ctx, sessionId, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	logger.LogInfo("Response returned from Profile", sessionId)

	return
}

func Roles(ctx *gin.Context, sessionId, userId string) (roles []postgress.UserRole, err error) {
	logger.LogInfo("Request received in Roles", sessionId)

	roles, err = database.GetUserRoles(ctx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Unable_To_Do_Job, "read the roles")
	}

	return
}

// AddRole gives a signed in person a role they do not have yet. Nothing has to be
// proved, they are already holding a token for this account, so the role starts
// active straight away. Only roles somebody may give themselves are allowed: an
// admin is made by another admin, never by asking.
func AddRole(ctx *gin.Context, sessionId, userId, role string) (roles []postgress.UserRole, token string, err error) {
	logger.LogInfo("Request received in AddRole", sessionId)

	existing, err := database.GetUserRoles(ctx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Unknown_Error)
		return
	}

	if findRole(existing, role) != nil {
		err = fmt.Errorf(constants.Already_Registered, role)
		return
	}

	// driving and riding both reach the person by sms, for the otp and for everything
	// afterwards. An admin account has no number, so it cannot take one of these on
	// without leaving an account nothing can be delivered to.
	user, err := database.GetUserById(ctx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Unknown_Error)
		return
	}

	if user.Mobile == nil || *user.Mobile == "" {
		logger.LogError(sessionId, "account has no mobile number to attach a "+role+" role to")
		err = fmt.Errorf(constants.Role_Needs_Mobile, role)
		return
	}

	if err = addRoleToAccount(ctx, sessionId, userId, role, constants.Status_Active); err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Failed_To_Do_Job, "add the role")
		return
	}

	roles, token = reissueToken(ctx, sessionId, userId)

	logger.LogInfo("Response returned from AddRole", sessionId)

	return
}

// SetRoleStatus switches one of your own roles on or off. The account and the other
// roles are untouched, so somebody can stop driving for a month and keep riding.
//
// The one thing it will not do is switch off the last thing an account can still do.
// Login only hands out a token for a role you can act in, so an account with nothing
// active cannot sign in, and nothing can be switched back on without signing in:
// that is a locked door with the key on the inside. Somebody who really means to go
// deletes the account instead, and an admin suspending the same role is a different
// thing, deliberately recoverable by the admin who did it.
func SetRoleStatus(ctx *gin.Context, sessionId, userId, role, status string) (roles []postgress.UserRole, token string, err error) {
	logger.LogInfo("Request received in SetRoleStatus", sessionId)

	if status != constants.Status_Active {
		if roles, err = database.GetUserRoles(ctx, userId); err != nil {
			logger.LogError(sessionId, err)
			err = fmt.Errorf(constants.Failed_To_Do_Job, "update the role")
			return
		}

		stillActive := 0
		for _, held := range roles {
			if held.Status == constants.Status_Active && held.Role != role {
				stillActive++
			}
		}

		if stillActive == 0 {
			logger.LogError(sessionId, "refusing to switch off the last active role")
			err = errors.New(constants.Last_Active_Role)
			return
		}
	}

	notices, onHold, err := setRoleStatus(ctx, userId, role, status)
	if err != nil {
		logger.LogError(sessionId, err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = fmt.Errorf(constants.Role_Not_Held, role)
			return
		}

		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "update the role"))
		return
	}

	utils.SendOwnerNotices(ctx, sessionId, notices)
	utils.NotifyRidesOnHold(ctx, sessionId, onHold)

	roles, token = reissueToken(ctx, sessionId, userId)

	logger.LogInfo("Response returned from SetRoleStatus", sessionId)

	return
}

// ChangePassword and ForgotPassword act on the account, not on a role, because there
// is one password for the person however many hats they wear. Neither writes
// anything: the new password waits in the otp cache until the number confirms it.
func ChangePassword(ctx *gin.Context, sessionId, userId string, request ChangePasswordRequest) (otp string, err error) {
	logger.LogInfo("Request received in ChangePassword", sessionId)

	user, err := database.GetUserById(ctx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.User_Not_Found)
		return
	}

	if err = utils.ComparePassword(user.Password, request.OldPassword); err != nil {
		logger.LogError(sessionId, "invalid password error")
		err = errors.New(constants.Invalid_Password)
		return
	}

	hashed, err := utils.HashPassword(sessionId, request.NewPassword)
	if err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Update_Failed, "password")
		return
	}

	otp, err = utils.SendOTP(ctx, sessionId, mobileOf(user), constants.UPDATE_PASSWORD_OPERATION)
	if err != nil {
		logger.LogError(sessionId, "failed to send otp: "+err.Error())
		if !errors.Is(err, utils.ErrTooManyAttempts) {
			err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		}
		return
	}

	// the new password waits under the otp until the number confirms it, so a change
	// nobody confirms never takes effect
	if err = redis.SetRedisValueTTL(database.DatabaseConn.RedisConn, utils.PendingKey(mobileOf(user), constants.UPDATE_PASSWORD_OPERATION), hashed,
		time.Duration(configuration.ConfigurationData.Database.Redis.TTL)*time.Second); err != nil {
		logger.LogError(sessionId, "pasword not found in cache error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	logger.LogInfo("Response returned from ChangePassword", sessionId)

	return
}

func ForgotPassword(ctx *gin.Context, sessionId, mobileNumber string) (otp string, err error) {
	logger.LogInfo("Request received in ForgotPassword", sessionId)

	// the same answer whether or not the number has an account, as login gives, so this
	// cannot be used to find out who is registered. Nothing is sent to a number without one.
	user, err := database.GetUserByMobile(ctx, mobileNumber)
	if err != nil {
		logger.LogError(sessionId, err)
		err = nil
		return
	}

	if user.Status != constants.Status_Active {
		logger.LogError(sessionId, "account is "+user.Status)
		return
	}

	otp, err = utils.SendOTP(ctx, sessionId, mobileNumber, constants.FORGOT_PASSWORD_OPERATION)
	if err != nil {
		logger.LogError(sessionId, err)
		if !errors.Is(err, utils.ErrTooManyAttempts) {
			err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		}
	}

	logger.LogInfo("Response returned from ForgotPassword", sessionId)

	return
}

// SetPassword is the other half of the two step password change: the otp has been
// confirmed, so whatever was waiting is written.
func SetPassword(ctx *gin.Context, sessionId, mobileNumber, password string) (err error) {
	if err = updatePasswordByMobile(ctx, mobileNumber, password); err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Update_Failed, "password")
	}

	return
}

func mobileOf(user postgress.User) string {
	if user.Mobile == nil {
		return ""
	}

	return *user.Mobile
}

// sendActivationOTP and resendActivationOTP fail the request only when the rate limit
// stopped the send, so the person is told to wait instead of being told a code is on
// its way. Any other failure to send is logged and the account is left waiting on its
// code, which a resend can retry.
func sendActivationOTP(ctx *gin.Context, sessionId string, request RegistrationRequest) (string, error) {
	otp, err := utils.SendOTP(ctx, sessionId, request.MobileNumber, activationOperation(request.Role))
	if err != nil {
		logger.LogError(sessionId, err)
	}

	return utils.ExposeOTP(otp), limitError(err)
}

// restartRegistration sends the code for a registration begun again over an account
// nobody can sign in to. Anybody can ask for this knowing only the number, so the new
// name, gender and password are held under the code and written when it comes back,
// never before. They are held only once a code has gone out, so a request the rate
// limit stopped cannot swap the details under somebody else's code.
func restartRegistration(ctx *gin.Context, sessionId string, request RegistrationRequest) (string, error) {
	operation := activationOperation(request.Role)

	claimed, err := claimRegistration(sessionId, request.MobileNumber, operation, request.Password)
	if err != nil {
		return "", err
	}

	otp, err := utils.SendOTP(ctx, sessionId, request.MobileNumber, operation)
	if err != nil {
		logger.LogError(sessionId, err)
		// no code went out, so a claim made just now holds nothing
		if claimed {
			_ = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, utils.RegistrationClaimKey(request.MobileNumber, operation))
		}
		return "", limitError(err)
	}

	holdRegistration(sessionId, request.MobileNumber, operation, request.EXTPassword)

	details, err := json.Marshal(map[string]string{
		"name":     request.Name,
		"gender":   request.Gender.String(),
		"password": request.EXTPassword,
	})
	if err == nil {
		err = redis.SetRedisValueTTL(database.DatabaseConn.RedisConn, utils.PendingKey(request.MobileNumber, operation), string(details),
			time.Duration(configuration.ConfigurationData.Database.Redis.TTL)*time.Second)
	}
	if err != nil {
		logger.LogError(sessionId, "pending registration not stored error: "+err.Error())
		return "", fmt.Errorf(constants.Registeration_Failed, request.Role)
	}

	return utils.ExposeOTP(otp), nil
}

// claimRegistration refuses to begin a waiting registration again with a password other
// than the one that began it. It takes the claim when nobody holds it, in one step, so
// two requests arriving together cannot both take it, and says whether it did.
func claimRegistration(sessionId, mobile, operation, password string) (bool, error) {
	rdb := database.DatabaseConn.RedisConn
	key := utils.RegistrationClaimKey(mobile, operation)

	hashed, err := utils.HashPassword(sessionId, password)
	if err == nil {
		var claimed bool
		if claimed, err = redis.SetIfAbsent(rdb, key, hashed, registrationClaimTTL()); claimed {
			return true, nil
		}
	}

	var held string
	if err == nil {
		held, err = redis.GetRedisValue(rdb, key)
	}
	if err != nil {
		logger.LogError(sessionId, "registration claim error: "+err.Error())
		return false, fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
	}

	if utils.ComparePassword(held, password) != nil {
		logger.LogError(sessionId, "another password tried to begin a waiting registration again")
		return false, fmt.Errorf(constants.Registration_In_Progress, constants.Registration_Claim_Minutes)
	}

	return false, nil
}

// holdRegistration gives the claim to this password for a full window. Its failure is
// only logged, the registration itself has already happened.
func holdRegistration(sessionId, mobile, operation, hashedPassword string) {
	if err := redis.SetRedisValueTTL(database.DatabaseConn.RedisConn, utils.RegistrationClaimKey(mobile, operation),
		hashedPassword, registrationClaimTTL()); err != nil {
		logger.LogError(sessionId, "registration claim not stored error: "+err.Error())
	}
}

func registrationClaimTTL() time.Duration {
	return constants.Registration_Claim_Minutes * time.Minute
}

func resendActivationOTP(ctx *gin.Context, sessionId, mobile, role string) (string, error) {
	if role == "" {
		return "", nil
	}

	// this code is for somebody who just signed in with the password the account has,
	// so details held from a later registration must not ride in on it
	if err := redis.DeleteRedisValue(database.DatabaseConn.RedisConn, utils.PendingKey(mobile, activationOperation(role))); err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
	}

	// signing in proved the password, so the waiting registration is theirs
	if user, userErr := database.GetUserByMobile(ctx, mobile); userErr == nil {
		holdRegistration(sessionId, mobile, activationOperation(role), user.Password)
	} else {
		logger.LogError(sessionId, userErr)
	}

	otp, err := utils.SendOTP(ctx, sessionId, mobile, activationOperation(role))
	if err != nil {
		logger.LogError(sessionId, err)
	}

	return utils.ExposeOTP(otp), limitError(err)
}

func limitError(err error) error {
	if errors.Is(err, utils.ErrTooManyAttempts) {
		return err
	}

	return nil
}

// activationOperation keeps one otp operation per role, so that confirming a number
// for driving does not silently confirm it for riding too.
func activationOperation(role string) string {
	return constants.ACTIVATE_ROLE_OPERATION + strings.ToUpper(role)
}

// RoleFromActivationOperation reads the role back out of an otp operation, which is
// how the otp verification knows which role it is switching on.
func RoleFromActivationOperation(operation string) (string, bool) {
	if !strings.HasPrefix(operation, constants.ACTIVATE_ROLE_OPERATION) {
		return "", false
	}

	role := strings.ToLower(strings.TrimPrefix(operation, constants.ACTIVATE_ROLE_OPERATION))

	return role, constants.NewRole(role)
}

func findRole(roles []postgress.UserRole, role string) *postgress.UserRole {
	for index := range roles {
		if roles[index].Role == role {
			return &roles[index]
		}
	}

	return nil
}

func roleNames(roles []postgress.UserRole) (names []string) {
	for _, role := range roles {
		names = append(names, role.Role)
	}

	return
}

func activeRoleNames(roles []postgress.UserRole) (names []string) {
	for _, role := range roles {
		if role.Status == constants.Status_Active {
			names = append(names, role.Role)
		}
	}

	return
}

func pendingRole(roles []postgress.UserRole) string {
	for _, role := range roles {
		if role.Status == constants.Status_PendingApproval {
			return role.Role
		}
	}

	return ""
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}

	return false
}

////////////////////////////// COMPLAINTS //////////////////////////////

func CreateComplaint(ctx *gin.Context, sessionId, userId string, request CreateComplaintRequest) (complaintId string, err error) {
	logger.LogInfo("Request received in CreateComplaint", sessionId)

	complaintId, err = createComplaint(ctx, userId, ctx.GetString(constants.Acting_Role_KEY), request)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "complaint"))
	}

	return
}

func GetMyComplaints(ctx *gin.Context, sessionId, userId string, page int) (complaints []postgress.Complaint, totalRows int64, err error) {
	logger.LogInfo("Request received in GetMyComplaints", sessionId)

	return getMyComplaints(ctx, userId, page)
}

func GetMyComplaint(ctx *gin.Context, sessionId, userId, complaintId string) (complaint postgress.Complaint, thread []postgress.ComplaintMessage, err error) {
	logger.LogInfo("Request received in GetMyComplaint", sessionId)

	complaint, thread, err = getMyComplaint(ctx, userId, complaintId)
	if err != nil {
		logger.LogError(sessionId, err)
		err = errors.New(constants.Complaint_Not_Found)
	}

	return
}

func AddComplaintFollowUp(ctx *gin.Context, sessionId, userId, complaintId string, request ComplaintFollowUpRequest) (err error) {
	logger.LogInfo("Request received in AddComplaintFollowUp", sessionId)

	if _, _, err = getMyComplaint(ctx, userId, complaintId); err != nil {
		logger.LogError(sessionId, err)
		return errors.New(constants.Complaint_Not_Found)
	}

	if err = addComplaintFollowUp(ctx, userId, complaintId, request.Body); err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Creation_Failed, "message")
	}

	return
}

////////////////////////////// PROFILE EDITS //////////////////////////////

func UpdateProfile(ctx *gin.Context, sessionId, userId string, request UpdateProfileRequest) (info UserInfo, err error) {
	logger.LogInfo("Request received in UpdateProfile", sessionId)

	if err = updateProfile(ctx, userId, request); err != nil {
		logger.LogError(sessionId, err)
		err = fmt.Errorf(constants.Update_Failed, "profile")
		return
	}

	return Profile(ctx, sessionId, userId)
}

// SetProfilePicture keeps an uploaded picture as the person's own, replacing the one
// they had. The old file goes only after the account points at the new one, and a new
// file the account never pointed at is removed again.
func SetProfilePicture(ctx *gin.Context, sessionId, userId string, header *multipart.FileHeader) (picture string, err error) {
	logger.LogInfo("Request received in SetProfilePicture", sessionId)

	path, err := utils.SaveImage(constants.Media_Profiles, header)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	old, err := swapProfilePicture(ctx, userId, path)
	if err != nil {
		logger.LogError(sessionId, err)
		utils.DeleteImage(path)
		err = fmt.Errorf(constants.Update_Failed, "profile picture")
		return
	}

	utils.DeleteImage(old)

	return utils.MediaURL(path), nil
}

func RemoveProfilePicture(ctx *gin.Context, sessionId, userId string) (err error) {
	logger.LogInfo("Request received in RemoveProfilePicture", sessionId)

	old, err := swapProfilePicture(ctx, userId, "")
	if err != nil {
		logger.LogError(sessionId, err)
		return fmt.Errorf(constants.Update_Failed, "profile picture")
	}

	utils.DeleteImage(old)

	return
}

// ChangeMobile starts moving the account to a new number. Nothing changes yet: the
// code goes to the new number and the account waits, under that number, until the
// code comes back through the one otp verification every operation uses. Asking again
// sends a fresh code.
func ChangeMobile(ctx *gin.Context, sessionId, userId string, request ChangeMobileRequest) (otp string, err error) {
	logger.LogInfo("Request received in ChangeMobile", sessionId)

	user, err := database.GetUserById(ctx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		return "", errors.New(constants.User_Not_Found)
	}

	if user.ParentID != nil {
		return "", errors.New(constants.Mobile_Change_Sub_Account)
	}

	if err = utils.ComparePassword(user.Password, request.Password); err != nil {
		logger.LogError(sessionId, "invalid password error")
		return "", errors.New(constants.Invalid_Password)
	}

	if mobileOf(user) == request.NewMobileNumber {
		return "", errors.New(constants.Mobile_Same_As_Current)
	}

	if taken, lookupErr := database.GetUserByMobile(ctx, request.NewMobileNumber); lookupErr == nil && taken.ID != "" {
		return "", errors.New(constants.Mobile_Already_Registered)
	}

	otp, err = utils.SendOTP(ctx, sessionId, request.NewMobileNumber, constants.UPDATE_MOBILE_OPERATION)
	if err != nil {
		logger.LogError(sessionId, "failed to send otp: "+err.Error())
		if !errors.Is(err, utils.ErrTooManyAttempts) {
			err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		}
		return
	}

	// who is moving to this number waits under it until the code confirms it
	if err = redis.SetRedisValueTTL(database.DatabaseConn.RedisConn, utils.PendingKey(request.NewMobileNumber, constants.UPDATE_MOBILE_OPERATION), userId,
		time.Duration(configuration.ConfigurationData.Database.Redis.TTL)*time.Second); err != nil {
		logger.LogError(sessionId, "pending mobile change not stored error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	return
}

// checkReferralCode refuses a code no agent has. No code is always fine.
func checkReferralCode(ctx *gin.Context, sessionId, code string) error {
	if utils.IsStringEmpty(code) {
		return nil
	}

	if _, err := database.GetAgentByCode(ctx, code); err != nil {
		logger.LogError(sessionId, "referral code not found: "+code)
		return errors.New(constants.Agent_Code_Invalid)
	}

	return nil
}

////////////////////////////// ID CARD //////////////////////////////

// GetIDCard says whether the person may keep an ID card and whether they have one
func GetIDCard(ctx *gin.Context, sessionId, userId string) (response IDCardResponse, err error) {
	logger.LogInfo("Request received in GetIDCard", sessionId)

	if response.Available, err = idCardAvailable(ctx, userId); err != nil {
		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	if !response.Available {
		return
	}

	if card, cardErr := database.GetUserIDCard(ctx, userId); cardErr == nil {
		response.HasCard = true
		response.UpdatedAt = &card.UpdatedAt
	}

	return
}

// SaveIDCard keeps the sides of the card that were sent. Both are needed the first
// time, and afterwards either can be replaced alone.
func SaveIDCard(ctx *gin.Context, sessionId, userId string, front, back *multipart.FileHeader) (response IDCardResponse, err error) {
	logger.LogInfo("Request received in SaveIDCard", sessionId)

	available, err := idCardAvailable(ctx, userId)
	if err != nil {
		logger.LogError(sessionId, err)
		return response, errors.New(constants.Unknown_Error)
	}

	if !available {
		return response, errors.New(constants.IDCard_Not_Available)
	}

	if front == nil && back == nil {
		return response, errors.New(constants.IDCard_Both_Sides)
	}

	if err = storeIDCard(ctx, sessionId, userId, front, back); err != nil {
		return
	}

	return GetIDCard(ctx, sessionId, userId)
}
