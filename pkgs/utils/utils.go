package utils

import (
	"context"
	"crypto/hmac"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"math/big"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/database/redis"
	httpcall "rideshare/pkgs/externalCall/http"
	"rideshare/pkgs/integrations/telenor"
	"rideshare/pkgs/logger"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/rs/xid"
)

func IsStringEmptyWithKey(targetString string, keyName string, result *string) bool {
	isEmpty := IsStringEmpty(targetString)
	if isEmpty {
		keyNamesList := strings.Split(keyName, ".")
		listLen := len(keyNamesList)

		if listLen > 0 {
			*result = keyNamesList[listLen-1]
		} else {
			*result = keyName
		}
	}

	return isEmpty
}

/*
It checks if string is empty by checking its length
*/
// NormalizeVehicleNumber is how a number plate is kept: trimmed, spaces collapsed,
// upper case, so " c1-coa-1 " and "C1-COA-1" are recognised as the same plate.
func NormalizeVehicleNumber(number string) string {
	return strings.ToUpper(strings.Join(strings.Fields(number), " "))
}

// VehicleNumberKey is what two plates are compared by: upper case with every space,
// hyphen and other punctuation dropped, so "ICT-10A", "ict 10a" and "ICT10A" are one
// vehicle. database.VehicleNumberTaken builds the same key in SQL.
func VehicleNumberKey(number string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return -1
		}
		return r
	}, strings.ToUpper(number))
}

// LikeTerm turns what somebody typed into a contains pattern for LIKE/ILIKE. Their %,
// _ and \ are matched as the characters they are, so typing % finds a % rather than
// everything.
func LikeTerm(search string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(search))
	return "%" + escaped + "%"
}

// RefuseMarkup refuses text that carries < or >. Names, titles, notes and places are
// shown to other people in the apps and the admin console, and none of them ever
// needs a tag, so markup is turned away rather than stored for a screen to render.
func RefuseMarkup(field, text string) error {
	if strings.ContainsAny(text, "<>") {
		return fmt.Errorf(constants.Markup_Not_Allowed, field)
	}

	return nil
}

// CleanName trims a person's name and collapses runs of spaces, so a name made only of
// spaces is empty and the same name typed twice reads the same.
func CleanName(name string) string {
	return strings.Join(strings.Fields(name), " ")
}

func IsStringEmpty(val string) bool {
	var isValid bool

	if len(val) == 0 {
		isValid = true
	}

	return isValid
}

func GetCurrentTime() time.Time {
	return time.Now().UTC()
}

/*
it return the non empty value, by giving priority to option 1
*/
func ChoiseMaker(option1, option2 string) string {
	result := option1

	if IsStringEmpty(option1) {
		result = option2
	}

	return result
}

func IsValidMobileNumber(mobile string) error {
	mobileLen := len(mobile)

	if !(mobileLen >= constants.MobileNumber_Min_Len && mobileLen <= constants.MobileNumber_Max_Len) {
		return fmt.Errorf("length of the mobile number should be between %v and %v characters", constants.MobileNumber_Min_Len, constants.MobileNumber_Max_Len)
	}
	if !constants.Mobile_Regex.MatchString(mobile) {
		return fmt.Errorf("invalid mobile number %v", mobile)
	}

	return nil
}

func IsValidPassword(password string) bool {
	passLen := len(password)

	// Check length
	if passLen < constants.Password_Min_Len || passLen > constants.Password_Max_Len {
		return false
	}

	// Check for at least one lowercase letter
	if !constants.Lowercase_Regex.MatchString(password) {
		return false
	}

	// Check for at least one uppercase letter
	if !constants.Uppercase_Regex.MatchString(password) {
		return false
	}

	// Check for at least one digit
	if !constants.Digit_Regex.MatchString(password) {
		return false
	}

	// Check for at least one special character
	if !constants.SpecialChar_Regex.MatchString(password) {
		return false
	}

	// If all checks passed, return true
	return true
}

func PKValidation(pk string) bool {
	if IsStringEmpty(pk) || len(pk) > constants.Postgress_PK_Size {
		return false
	}

	return true
}

func CreateBase64Encoding(value string) string {
	// Encode to base64
	base64EncodedValue := base64.StdEncoding.EncodeToString([]byte(value))
	return base64EncodedValue
}

func IsValidEmail(email string) bool {
	if len(email) < 6 || len(email) > 254 {
		return false
	}
	return constants.Email_Regex.MatchString(email)
}

// GenerateOTP returns a 6-digit random number as a string
// GenerateOTP draws a six digit code from the operating system's random source, so
// a code cannot be predicted from the ones before it.
func GenerateOTP() string {
	n, err := cryptorand.Int(cryptorand.Reader, big.NewInt(900000))
	if err != nil {
		// the system source failing is not something to guess past
		panic("crypto/rand unavailable: " + err.Error())
	}

	return fmt.Sprintf("%06d", n.Int64()+100000) // 100000-999999
}

// ExposeOTP is the only way a one time code may reach an API response. It hands the
// code back only when the configuration asks for it and the environment is not
// production, and an empty string otherwise, so the code travels by sms alone.
func ExposeOTP(otp string) string {
	if configuration.ConfigurationData.Auth.ReturnOTPInResponse &&
		!strings.EqualFold(configuration.ConfigurationData.Envirnment, constants.Production) {
		return otp
	}

	return ""
}

// PendingKey is where something waits for an otp to confirm it, such as a new
// password. It belongs to one number and one operation, never to the code alone,
// which two people could share.
func PendingKey(mobileNumber, operation string) string {
	return fmt.Sprintf("%s:%s:pending", mobileNumber, operation)
}

// RegistrationClaimKey holds the password hash of whoever began the registration that
// is waiting on a code. Until it expires, another password cannot begin it again, so a
// stranger cannot swap their details in under the code the owner is about to type.
func RegistrationClaimKey(mobileNumber, operation string) string {
	return PendingKey(mobileNumber, operation+"_CLAIM")
}

func ConvertStrToTime(dateTime string) (time.Time, error) {
	return time.Parse(constants.DateTimeLayout, dateTime)
}

func HandleMobileNumberInQuery(mobile_number string) string {
	mobileNumber := strings.TrimSpace(mobile_number)
	if !strings.HasPrefix(mobileNumber, "+") {
		mobileNumber = "+" + mobileNumber
	}

	return mobileNumber
}

func CleanMobileNumber(mobile_number string) string {
	mobileNumber := strings.TrimPrefix(mobile_number, "+")

	return mobileNumber
}

func InSlice(arr []int, target int) bool {
	for _, v := range arr {
		if v == target {
			return true
		}
	}
	return false
}

func GeneralSuccessResp(replyMessage string) APIResponse {
	return APIResponse{
		Code:    http.StatusOK,
		Message: ChoiseMaker(replyMessage, constants.Success),
	}
}

func GeneralSocketResp(sessionId string, code int, replyMessage string) []byte {
	response := APIResponse{
		Code:    code,
		Message: replyMessage,
	}

	bResp, err := json.Marshal(response)
	if err != nil {
		logger.LogError(sessionId, err)
	}

	return bResp
}

func SendNotification(orgCtx *gin.Context, sessionId, notificationType, driverId, title, message string, data map[string]string) {
	SendUserNotification(orgCtx, sessionId, notificationType, driverId, constants.Role_Driver, title, message, data)
}

// SendUserNotification is SendNotification with the role the receiver is being
// written to in spelled out, a shift notification has to reach passengers as well as
// drivers. The fcm it is delivered on belongs to the account, not to the role, so one
// person who drives and rides has one device registered and hears about both.
// EndUserSessions signs the account behind a number out and stops pushes to the phone
// it was signed in on. It follows every password change and reset: whoever held the
// session, the owner on another phone or somebody who took the token, has to sign in
// with the new password. A failure is logged, the password has already changed.
func EndUserSessions(ctx context.Context, sessionId, mobileNumber string) {
	user, err := database.GetUserByMobile(ctx, mobileNumber)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	encryptedUserId, err := EncryptAES(sessionId, user.ID)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	if err = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, encryptedUserId); err != nil {
		logger.LogError(sessionId, err)
	}

	if err = database.DatabaseConn.Postgres.WithContext(ctx).Where("user_id = ?", user.ID).Delete(&postgress.UserFCM{}).Error; err != nil {
		logger.LogError(sessionId, err)
	}
}

// NotifyRidesOnHold tells each rider with an account that a ride they booked is on
// hold because its driver stopped driving, once that change has committed.
func NotifyRidesOnHold(ctx *gin.Context, sessionId string, rides []database.RideOnHold) {
	for _, ride := range rides {
		SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_RIDE_ON_HOLD, ride.UserId, constants.Role_Passenger,
			constants.NOTIFICATION_TITLE_RIDE_ON_HOLD,
			fmt.Sprintf(constants.NOTIFICATION_MESSAGE_RIDE_ON_HOLD, ride.StartLocation, ride.EndLocation, DisplayDateTime(ride.StartDatetime)),
			map[string]string{constants.NOTIFICATION_KEY_RIDE_ID: ride.RideId})
	}
}

// SendOwnerNotices tells service owners what was built for them inside a transaction,
// once it has committed.
func SendOwnerNotices(ctx *gin.Context, sessionId string, notices []database.OwnerNotice) {
	for _, item := range notices {
		SendUserNotification(ctx, sessionId, item.Type, item.OwnerId, constants.Role_Driver, item.Title, item.Message, item.Data)
	}
}

func SendUserNotification(orgCtx *gin.Context, sessionId, notificationType, userId, userType, title, message string, data map[string]string) {
	logger.LogDebug("Request received  in SendNotification", sessionId, fmt.Sprintf("notificationType: %s, userId: %s, title: %s, message: %s", notificationType, userId, title, message))

	var fcm string

	lookupUserFCM := func() bool {
		userFCM, err := database.GetUserFCM(orgCtx, userId)
		if err != nil {
			logger.LogError(sessionId, err)
			return false
		}
		fcm = userFCM.FCM

		// a sub account has no phone, what is meant for it is heard on its parent's,
		// so the parent is told which child it is about, in the title and in the data
		// the app reads to open the right sub account
		if label := database.GetSubAccountLabel(orgCtx, userId); label != "" {
			title = label + ": " + title

			labelled := make(map[string]string, len(data)+1)
			for key, value := range data {
				labelled[key] = value
			}
			labelled[constants.SUB_ACCOUNT_DATA_KEY] = userId
			data = labelled
		}

		return true
	}

	switch notificationType {
	case constants.NOTIFICATION_TYPE_RIDE_CREATED,
		constants.NOTIFICATION_TYPE_PIN_CREATED,
		constants.NOTIFICATION_TYPE_INFORMATION,
		constants.NOTIFICATION_TYPE_MARKETING,
		constants.NOTIFICATION_TITLE_RIDE_BOOKED:
		if !lookupUserFCM() {
			return
		}
	case constants.NOTIFICATION_TYPE_SMS_TO_SERVICE,
		constants.NOTIFICATION_TYPE_BACKUP_SMS_TO_SERVICE:
		if configuration.ConfigurationData.Integerations.SMS.LocalSMSService ||
			notificationType == constants.NOTIFICATION_TYPE_BACKUP_SMS_TO_SERVICE {
			smsFCM, err := database.GetSMSFCM(orgCtx)
			if err != nil {
				logger.LogError(sessionId, err)
				return
			}
			fcm = smsFCM.FCM
		} else {
			mobileNumber, ok := data[constants.SMS_KEY_MOBILE_NUMBER]
			if !ok {
				err := errors.New("mobile number not found for sms")
				logger.LogError(sessionId, err)
				return
			}
			go SendOTPSMS(orgCtx, sessionId, mobileNumber, message)
			return
		}
	default:
		if !constants.IsUserNotificationType(notificationType) {
			logger.LogWarning(sessionId, fmt.Sprintf("unhandled notification type: %s", notificationType))
			return
		}

		if !lookupUserFCM() {
			return
		}

		// the app opens the right screen by the type, from the push and from the
		// notifications list alike, so it travels in the data rather than the title
		typed := make(map[string]string, len(data)+1)
		for key, value := range data {
			typed[key] = value
		}
		typed[constants.NOTIFICATION_KEY_TYPE] = notificationType
		data = typed
	}

	redis.SendNotification(database.DatabaseConn.RedisConn, redis.NotificationRequest{
		Token:            fcm,
		Title:            title,
		Message:          message,
		UserType:         userType,
		UserId:           userId,
		NotificationType: notificationType,
		Data:             data,
	})
}

func SendOTPSMS(orgCtx *gin.Context, sessionId, receiverMobile, message string) {
	logger.LogInfo("Request received in SendOTPSMS", sessionId)
	logger.LogDebug("Request received in SendOTPSMS", sessionId, fmt.Sprintf("receiver mobile: %s, message: %s", receiverMobile, message))

	var err error

	defer func() {
		if err != nil {
			message := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SMS_TO_SERVICE, message, constants.DEFAULT_APP_HASH)

			// messaging partner
			SendNotification(orgCtx, sessionId, constants.NOTIFICATION_TYPE_BACKUP_SMS_TO_SERVICE, "", constants.NOTIFICATION_TYPE_SMS_TO_SERVICE, message, map[string]string{
				constants.SMS_KEY_MOBILE_NUMBER: receiverMobile,
				constants.SMS_KEY_MESSAGE:       message,
			})

		}
	}()

	// primary: Telenor
	if telenor.Enabled() {
		text := fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SMS_TO_SERVICE, message, constants.DEFAULT_APP_HASH)
		var messageID string
		messageID, err = telenor.SendSMS(orgCtx, sessionId, CleanMobileNumber(receiverMobile), text)
		if err == nil {
			logger.LogInfo("Response returned from SendOTPSMS (telenor)", sessionId)
			logger.LogDebug("Response returned from SendOTPSMS (telenor)", sessionId, messageID)
			return
		}
		logger.LogError(sessionId, err)
	}

	// secondary: its.com.pk
	request := map[string]string{
		"key":      configuration.ConfigurationData.Integerations.SMS.APIKey,
		"receiver": CleanMobileNumber(receiverMobile),
		"sender":   configuration.ConfigurationData.Integerations.SMS.Mask,
		"otpcode":  message,
	}

	logger.LogDebug("SendOTPSMS", sessionId, request)

	var url string
	url, err = httpcall.AddQueryParams(configuration.ConfigurationData.Integerations.SMS.URL, request)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	resp, err := httpcall.MakeRequest(orgCtx, httpcall.RequestOptions{
		Method:    http.MethodGet,
		Path:      url,
		Body:      nil,
		Headers:   map[string]string{},
		SessionID: sessionId,
	})
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}
	logger.LogDebug("response", sessionId, string(resp))

	var response SMSResponse
	err = json.Unmarshal(resp, &response)
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	logger.LogInfo("Response returned from SendOTPSMS", sessionId)
	logger.LogDebug("Response returned from SendOTPSMS", sessionId, response)
}

func GetPageNumber(ctx *gin.Context) (page int, err error) {
	pageStr := ctx.DefaultQuery(constants.Page_Key, "1")
	page, err = strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}

	return
}

func ValidateId(id string) error {
	if !PKValidation(id) {
		return fmt.Errorf(constants.Invalid_Data, "id")
	}

	return nil
}

func CalculatePagesize(totalRows int64) (pageSize int) {
	size := int(math.Ceil(float64(totalRows) / float64(configuration.ConfigurationData.PageSize))) // Output: 2

	if size == 0 {
		pageSize = 1
	} else {
		pageSize = size
	}

	return
}

func RandomId() string {
	return xid.New().String()
}

func GetSocketUpgrader() websocket.Upgrader {
	var upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			// Allow all connections by default (not recommended for production)
			return true
		},
	}

	Upgrade = upgrader
	return upgrader
}

func VerifyOTPOperations(operation string) (isValid bool) {
	// activating a role is one operation per role, spelled ACTIVATE_ROLE_<ROLE>, so
	// it is recognised by its shape rather than being listed a role at a time
	if role, ok := strings.CutPrefix(operation, constants.ACTIVATE_ROLE_OPERATION); ok {
		return constants.NewRole(strings.ToLower(role))
	}

	switch operation {
	case constants.ACTIVATE_VEHICLE_OPERATION,
		constants.UPDATE_PASSWORD_OPERATION,
		constants.UPDATE_MOBILE_OPERATION,
		constants.FORGOT_PASSWORD_OPERATION,
		constants.FORGOT_PIN_OPERATION,
		constants.UPDATE_PIN_OPERATION,
		constants.BOOK_RIDE_OPERATION:
		return true
	default:
		return false
	}
}

func GetOTP(ctx *gin.Context, sessionId, mobileNumber string) (otp string, err error) {
	logger.LogInfo("Request received in GetOTP", sessionId)

	otp, err = redis.GetRedisValue(database.DatabaseConn.RedisConn, mobileNumber)
	if err != nil {
		logger.LogError(sessionId, "session deleted error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	logger.LogInfo("Response returned from GetOTP", sessionId)
	logger.LogDebug2("Response returned from GetOTP", sessionId, otp)

	return
}

func SendOTP(ctx *gin.Context, sessionId, mobileNumber, operation string) (otp string, err error) {
	logger.LogInfo("Request received in SendOTP", sessionId)

	// a number can only be sent so many codes in a window, whatever the operation, so
	// the endpoints that send them cannot be used to flood a phone or to buy guesses
	limits := configuration.ConfigurationData.Auth.OTP
	sent, err := redis.IncrementWithTTL(database.DatabaseConn.RedisConn, "otp:send:"+mobileNumber,
		time.Duration(limits.SendWindowSeconds)*time.Second)
	if err != nil {
		logger.LogError(sessionId, "otp send counter error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}
	if sent > int64(limits.MaxSendsPerWindow) {
		logger.LogError(sessionId, "too many otp requests for "+mobileNumber)
		err = ErrTooManyAttempts
		return
	}

	otp = GenerateOTP()

	message := otp
	if configuration.ConfigurationData.Integerations.SMS.LocalSMSService {
		message = fmt.Sprintf(constants.NOTIFICATION_MESSAGE_SMS_TO_SERVICE, otp, constants.DEFAULT_APP_HASH)
	}

	// messaging partner
	SendNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_SMS_TO_SERVICE, "", constants.NOTIFICATION_TYPE_SMS_TO_SERVICE, message, map[string]string{
		constants.SMS_KEY_MOBILE_NUMBER: mobileNumber,
		constants.SMS_KEY_MESSAGE:       message,
	})

	key := fmt.Sprintf("%s:%s", mobileNumber, operation)
	err = redis.SetRedisValueTTL(database.DatabaseConn.RedisConn, key, otp, time.Duration(configuration.ConfigurationData.Database.Redis.TTL)*time.Second)
	if err != nil {
		logger.LogError(sessionId, "session deleted error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}

	// a fresh code starts its guesses from zero
	_ = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, otpAttemptsKey(key))

	logger.LogInfo("Response returned from SendOTP", sessionId)
	logger.LogDebug2("Response returned from SendOTP", sessionId, otp)

	return
}

// GetDriver finds the account behind a number in its driver role, and GetPassenger
// the same account in its passenger role. They return gorm.ErrRecordNotFound both
// when nobody has that number and when whoever has it does not wear that hat.
func GetDriver(orgCtx *gin.Context, mobile string) (postgress.UserAccount, error) {
	return database.GetUserAccountByMobile(orgCtx, mobile, constants.Role_Driver)
}

func GetPassenger(orgCtx *gin.Context, mobile string) (postgress.UserAccount, error) {
	return database.GetUserAccountByMobile(orgCtx, mobile, constants.Role_Passenger)
}

func GenerateShortCode(id string) string {
	hash := sha256.Sum256([]byte(id))

	// First 8 bytes -> uint64
	n := binary.BigEndian.Uint64(hash[:constants.DEFAULT_SHORT_CODE_LEN])

	return encodeBase62(n)
}

func encodeBase62(n uint64) string {
	if n == 0 {
		return "0"
	}

	var out []byte

	for n > 0 {
		out = append(out, constants.URL_SHORTNER_SEED[n%62])
		n /= 62
	}

	// reverse
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}

	return string(out)
}

func CreateOpenRideLink(urlType, shortCode string) string {
	switch urlType {
	case constants.LIKE_TYPE_RIDE_REQUEST_URL:
		return constants.RIDE_REQUEST_BASE_URL + shortCode
	case constants.LIKE_TYPE_RIDE_URL:
		return constants.RIDE_BASE_URL + shortCode
	case constants.LIKE_TYPE_SHIFT_URL:
		return constants.SHIFT_BASE_URL + shortCode
	case constants.LIKE_TYPE_SHIFT_REQUEST_URL:
		return constants.SHIFT_REQUEST_BASE_URL + shortCode
	case constants.LIKE_TYPE_PICKDROP_URL:
		return constants.PICKDROP_BASE_URL + shortCode
	case constants.LIKE_TYPE_PICKDROP_AD_URL:
		return constants.PICKDROP_AD_BASE_URL + shortCode
	default:
		return constants.RIDE_BASE_URL + shortCode
	}
}

func IsUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

// NormalizeClock accepts a wall clock time as HH:MM or HH:MM:SS and hands it back as
// HH:MM, the form every schedule is stored and compared in.
func NormalizeClock(value string) (string, error) {
	value = strings.TrimSpace(value)

	for _, layout := range []string{constants.Clock_Layout, "15:04:05"} {
		if clock, err := time.Parse(layout, value); err == nil {
			return clock.Format(constants.Clock_Layout), nil
		}
	}

	return "", fmt.Errorf(constants.Invalid_Data, "time, use HH:MM")
}

// ParseBusinessDate reads a YYYY-MM-DD date on the business wall clock.
func ParseBusinessDate(value, key string) (time.Time, error) {
	day, err := time.ParseInLocation(constants.Date_Layout, strings.TrimSpace(value), constants.Business_Location)
	if err != nil {
		return day, fmt.Errorf(constants.Invalid_Data, key+", use YYYY-MM-DD")
	}

	return day, nil
}

// ValidateDaysOfWeek checks a set of weekdays, Monday 1 to Sunday 7, each at most once.
func ValidateDaysOfWeek(days []int) error {
	if len(days) == 0 {
		return fmt.Errorf(constants.Missing_Data, "Days of week")
	}

	seen := map[int]bool{}
	for _, day := range days {
		if day < constants.Day_Of_Week_Min_Value || day > constants.Day_Of_Week_Max_Value {
			return fmt.Errorf(constants.Invalid_Data, "day of week, use 1 for Monday to 7 for Sunday")
		}

		if seen[day] {
			return fmt.Errorf(constants.Invalid_Data, "days of week, a day is repeated")
		}
		seen[day] = true
	}

	return nil
}

// ParseDaysOfWeekQuery reads days of week sent as a comma separated query value.
func ParseDaysOfWeekQuery(value string) (days []int, err error) {
	if IsStringEmpty(strings.TrimSpace(value)) {
		return
	}

	for _, part := range strings.Split(value, ",") {
		day, e := strconv.Atoi(strings.TrimSpace(part))
		if e != nil {
			return nil, fmt.Errorf(constants.Invalid_Data, "days of week")
		}
		days = append(days, day)
	}

	return days, ValidateDaysOfWeek(days)
}

// ValidateRouteLocations checks an ordered route and hands it back cleaned: names
// trimmed. When requireTime asks for it, every time is checked as HH:MM and each
// place has to be reached after the one before it, a route is driven in order.
// A route that does not require time (an advertisement's stops, shown to passengers
// only as a preview of the route) carries no time at all.
func ValidateRouteLocations(locations []RouteLocation, minLen, maxLen int, requireTime bool) ([]RouteLocation, error) {
	if len(locations) < minLen {
		return nil, fmt.Errorf("at least %d location(s) are required", minLen)
	}

	if len(locations) > maxLen {
		return nil, fmt.Errorf("no more than %d locations can be sent", maxLen)
	}

	cleaned := make([]RouteLocation, 0, len(locations))
	previous := ""

	for index, location := range locations {
		name := strings.TrimSpace(location.Location)
		if IsStringEmpty(name) {
			return nil, fmt.Errorf(constants.Missing_Data, fmt.Sprintf("Location %d", index+1))
		}

		if len(name) > constants.Location_Max_Len {
			return nil, fmt.Errorf("length of location %d should not be more than %v characters", index+1, constants.Location_Max_Len)
		}

		if err := RefuseMarkup(fmt.Sprintf("Location %d", index+1), name); err != nil {
			return nil, err
		}

		if location.Lat < -90 || location.Lat > 90 || location.Lng < -180 || location.Lng > 180 {
			return nil, fmt.Errorf(constants.Invalid_Data, fmt.Sprintf("coordinates of location %d", index+1))
		}

		clock := ""
		if requireTime {
			var err error
			clock, err = NormalizeClock(location.Time)
			if err != nil {
				return nil, fmt.Errorf(constants.Invalid_Data, fmt.Sprintf("time of location %d, use HH:MM", index+1))
			}

			if previous != "" && clock <= previous {
				return nil, fmt.Errorf("location %d has to be reached after location %d", index+1, index)
			}
			previous = clock
		}

		cleaned = append(cleaned, RouteLocation{
			Location: name,
			Lat:      location.Lat,
			Lng:      location.Lng,
			Time:     clock,
		})
	}

	return cleaned, nil
}

// RefuseRepeatedStop refuses a route that goes from a place straight to the same
// place, which is not a trip: two stops in a row at one place, or a two stop route
// that starts and ends there, the rule rides already follow. A loop that comes back
// to where it began through other stops is still a route.
func RefuseRepeatedStop(locations []RouteLocation) error {
	for index := 1; index < len(locations); index++ {
		if NormalizePlace(locations[index].Location) == NormalizePlace(locations[index-1].Location) {
			return fmt.Errorf(constants.Repeated_Stop, index+1, index)
		}
	}

	return nil
}

// RefuseStationaryRoute is the rule for timed routes (shifts and their requests): the
// same place twice in a row is fine, because that is a wait or a return (home, office
// at 09:00, office again at 17:00, home), but a route that never leaves one place is
// still not a trip.
func RefuseStationaryRoute(locations []RouteLocation) error {
	for index := 1; index < len(locations); index++ {
		if NormalizePlace(locations[index].Location) != NormalizePlace(locations[0].Location) {
			return nil
		}
	}

	if len(locations) > 1 {
		return fmt.Errorf(constants.Repeated_Stop, 2, 1)
	}

	return nil
}

func Refuse(message string) error {
	return constants.Refuse(message)
}

// ClientError turns whatever came out of a transaction into what the caller may see:
// a refusal keeps its own message, anything else is logged and hidden behind the
// fallback.
func ClientError(sessionId string, err error, fallback string) error {
	logger.LogError(sessionId, err)

	var refusal Refusal
	if errors.As(err, &refusal) {
		// a refusal with a code keeps it, the chat handlers send it as errorCode
		if refusal.Code != "" {
			return refusal
		}
		return errors.New(refusal.Message)
	}

	return errors.New(fallback)
}

// RoutePoints lower cases every place of a route in order, the same normalisation
// ride route points get, so the same array search finds them.
func RoutePoints(locations []RouteLocation) []string {
	points := make([]string, 0, len(locations))
	for _, location := range locations {
		points = append(points, strings.ToLower(strings.TrimSpace(location.Location)))
	}

	return points
}

// NormalizePlace is the form a place name is compared in: trimmed, inner runs of spaces
// collapsed and lower cased, so "Saddar", " saddar " and "SADDAR" are the same place.
func NormalizePlace(place string) string {
	return strings.ToLower(strings.Join(strings.Fields(place), " "))
}

// NormalizePlaces puts the places a user follows in the form they are matched in, dropping
// blanks and repeats, and refuses a list that is too long or a name no location could have.
func NormalizePlaces(places []string) ([]string, error) {
	normalized := make([]string, 0, len(places))

	for _, place := range places {
		if place = NormalizePlace(place); place == "" || slices.Contains(normalized, place) {
			continue
		}
		if len(place) > constants.General_Max_Len {
			return nil, fmt.Errorf("length of a place should be between %v and %v characters", constants.General_Min_Len, constants.General_Max_Len)
		}

		normalized = append(normalized, place)
	}

	if len(normalized) > constants.Notification_Places_Max_Count {
		return nil, fmt.Errorf("there cannot be more than %d places", constants.Notification_Places_Max_Count)
	}

	return normalized, nil
}

// DisplayDateTime turns a stored ride time into the short form a notification shows, and
// hands the stored text back unchanged if it does not parse.
func DisplayDateTime(dateTime string) string {
	parsed, err := ConvertStrToTime(dateTime)
	if err != nil {
		return dateTime
	}

	return parsed.Format(constants.DisplayDateTimeLayout)
}

// NotifyPlaceSubscribers tells every user of a type who follows one of the places that a
// ride, or a ride request, taking it in has just been put out, with the link that opens
// it. Run it in its own goroutine once the ride or request is saved.
//
// Place alerts are never kept in the notifications table. They are pushed to firebase
// from here, a few at a time, rather than queued on the notification channel: that
// channel has a single subscriber that also relays OTPs, and a place followed by
// thousands would hold every OTP up behind it.
func NotifyPlaceSubscribers(sessionId string, userType string, notificationType string, places []string, title, message, openURL string, data map[string]string) {
	logger.LogInfo("Request received in NotifyPlaceSubscribers", sessionId)

	defer func() {
		if r := recover(); r != nil {
			logger.LogError(sessionId, fmt.Errorf("panic recovered in NotifyPlaceSubscribers: %v", r))
		}
	}()

	matched := make([]string, 0, len(places))
	for _, place := range places {
		if place = NormalizePlace(place); place != "" && !slices.Contains(matched, place) {
			matched = append(matched, place)
		}
	}
	if len(matched) == 0 {
		return
	}

	payload := make(map[string]string, len(data)+5)
	for key, value := range data {
		payload[key] = value
	}
	payload[constants.NOTIFICATION_KEY_TYPE] = notificationType
	payload[constants.NOTIFICATION_KEY_TITLE] = title
	payload[constants.NOTIFICATION_KEY_BODY] = message
	payload[constants.NOTIFICATION_KEY_OPEN_URL] = openURL
	payload[constants.NOTIFICATION_KEY_ACTION] = constants.NOTIFICATION_ACTION_OPEN_URL

	var (
		wg      sync.WaitGroup
		failed  atomic.Int64
		senders = make(chan struct{}, constants.DEFAULT_PLACE_ALERT_SENDERS)
		// a device reached through more than one setting is still told once
		notified = make(map[string]bool)
	)

	afterId := ""
	for {
		recipients, err := database.GetPlaceAlertRecipients(context.Background(), userType, matched, afterId, constants.DEFAULT_PLACE_ALERT_PAGE_SIZE)
		if err != nil {
			logger.LogError(sessionId, "failed to get place alert recipients error: "+err.Error())
			break
		}

		for _, recipient := range recipients {
			if notified[recipient.FCM] {
				continue
			}
			notified[recipient.FCM] = true

			wg.Add(1)
			senders <- struct{}{}
			go func(token string) {
				defer func() {
					if r := recover(); r != nil {
						failed.Add(1)
						logger.LogError(sessionId, fmt.Errorf("panic recovered sending a place alert: %v", r))
					}
					<-senders
					wg.Done()
				}()

				if err := SendLinkPush(token, title, message, payload); err != nil {
					failed.Add(1)
					logger.LogDebug("place alert not delivered", sessionId, err.Error())
				}
			}(recipient.FCM)
		}

		if len(recipients) < constants.DEFAULT_PLACE_ALERT_PAGE_SIZE {
			break
		}
		afterId = recipients[len(recipients)-1].SettingId
	}

	wg.Wait()

	logger.LogInfo(fmt.Sprintf("place alert %s sent to %d device(s), %d failed", notificationType, len(notified), failed.Load()), sessionId)
}

// ValidateDriverRating checks the stars and tidies the comment a passenger gives a
// driver, for rides and shift trips alike. The comment may be left empty.
func ValidateDriverRating(rating int, comment *string) error {
	if rating < constants.Rating_Min_Value || rating > constants.Rating_Max_Value {
		return fmt.Errorf("rating should be between %v and %v", constants.Rating_Min_Value, constants.Rating_Max_Value)
	}

	*comment = strings.TrimSpace(*comment)
	if utf8.RuneCountInString(*comment) > constants.Rating_Comment_Max_Len {
		return fmt.Errorf("length of the comment should not exceed %v characters", constants.Rating_Comment_Max_Len)
	}

	return nil
}

// ErrTooManyAttempts is what a rate limit answers with, kept as one value so a caller
// can let it through instead of replacing it with a generic failure.
var ErrTooManyAttempts = errors.New(constants.Too_Many_Attempts)

// rateLimited is a rate limit refusal in its own words. errors.Is still finds
// ErrTooManyAttempts in it, so ErrorStatus answers it with a 429 all the same.
type rateLimited struct{ message string }

func (e rateLimited) Error() string { return e.message }

func (e rateLimited) Is(target error) bool { return target == ErrTooManyAttempts }

// RateLimited is a rate limit refusal that says more than Too_Many_Attempts.
func RateLimited(message string) error {
	return rateLimited{message: message}
}

func otpAttemptsKey(otpKey string) string {
	return "otp:attempts:" + otpKey
}

// CheckOTP compares a code with the one that was sent and counts a wrong guess. Once
// the guesses for a code reach the configured maximum the code is destroyed, so it
// cannot be found by trying every number, and a new one has to be asked for. A right
// code is used up, so it cannot be replayed.
func CheckOTP(ctx *gin.Context, sessionId, otpKey, given string) (sentOTP string, err error) {
	rdb := database.DatabaseConn.RedisConn
	limits := configuration.ConfigurationData.Auth.OTP
	attemptsKey := otpAttemptsKey(otpKey)

	used, err := redis.GetCounter(rdb, attemptsKey)
	if err != nil {
		logger.LogError(sessionId, "otp attempts error: "+err.Error())
		err = fmt.Errorf(constants.Unable_To_Do_Job, constants.Perform_this_operation)
		return
	}
	if used >= int64(limits.MaxVerifyAttempts) {
		_ = redis.DeleteRedisValue(rdb, otpKey)
		logger.LogError(sessionId, "otp attempts exhausted for "+otpKey)
		err = ErrTooManyAttempts
		return
	}

	sentOTP, err = GetOTP(ctx, sessionId, otpKey)
	if err != nil {
		logger.LogError(sessionId, "failed to get otp: "+err.Error())
		err = fmt.Errorf(constants.Invalid_Data, "OTP")
		return
	}

	if subtle.ConstantTimeCompare([]byte(sentOTP), []byte(given)) != 1 {
		count, countErr := redis.IncrementWithTTL(rdb, attemptsKey,
			time.Duration(configuration.ConfigurationData.Database.Redis.TTL)*time.Second)
		if countErr != nil {
			logger.LogError(sessionId, "otp attempts error: "+countErr.Error())
		}
		if count >= int64(limits.MaxVerifyAttempts) {
			_ = redis.DeleteRedisValue(rdb, otpKey)
		}

		err = fmt.Errorf(constants.Invalid_Data, "OTP")
		return
	}

	return
}

// ConsumeOTP uses a verified code up.
func ConsumeOTP(otpKey string) {
	rdb := database.DatabaseConn.RedisConn
	_ = redis.DeleteRedisValue(rdb, otpKey)
	_ = redis.DeleteRedisValue(rdb, otpAttemptsKey(otpKey))
}

func loginFailuresKey(identity string) string {
	return "login:failures:" + strings.ToLower(identity)
}

// LoginLocked says whether this number or username has used up its wrong passwords
// and has to wait out the lockout.
func LoginLocked(sessionId, identity string) bool {
	failures, err := redis.GetCounter(database.DatabaseConn.RedisConn, loginFailuresKey(identity))
	if err != nil {
		// failing to read the counter must not lock everybody out
		logger.LogError(sessionId, "login failures read error: "+err.Error())
		return false
	}

	return failures >= int64(configuration.ConfigurationData.Auth.Login.MaxFailedAttempts)
}

// RecordLoginFailure counts a failed sign in. The lockout runs from the first failure
// of the window, so it ends on its own without anybody having to clear it.
func RecordLoginFailure(sessionId, identity string) {
	_, err := redis.IncrementWithTTL(database.DatabaseConn.RedisConn, loginFailuresKey(identity),
		time.Duration(configuration.ConfigurationData.Auth.Login.LockoutSeconds)*time.Second)
	if err != nil {
		logger.LogError(sessionId, "login failures write error: "+err.Error())
	}
}

// ClearLoginFailures forgets the failures of someone who has just signed in.
func ClearLoginFailures(identity string) {
	_ = redis.DeleteRedisValue(database.DatabaseConn.RedisConn, loginFailuresKey(identity))
}

func rideCodeAttemptsKey(rideId string) string {
	return "ridecode:attempts:" + rideId
}

// ReserveRideCodeAttempt takes one of a ride's code attempts before the code is
// checked, and says whether there was one left. Taking it first is what makes the
// limit hold under a burst: parallel guesses each take their own slot, so no more of
// them than the allowance ever reach the check. Whoever turns out to have had the
// right code, or was stopped by something else, gives the slot back with
// ReleaseRideCodeAttempt, so only wrong codes stay counted. The window runs from the
// first attempt and ends on its own. attempt is the slot taken, so the one that uses
// up the allowance can tell the driver.
func ReserveRideCodeAttempt(sessionId, rideId string) (attempt int64, allowed bool) {
	limits := configuration.ConfigurationData.Auth.RideCode

	attempt, err := redis.IncrementWithTTL(database.DatabaseConn.RedisConn, rideCodeAttemptsKey(rideId),
		time.Duration(limits.LockoutSeconds)*time.Second)
	if err != nil {
		// failing to count must not stop everybody booking
		logger.LogError(sessionId, "ride code attempts write error: "+err.Error())
		return 0, true
	}

	return attempt, attempt <= int64(limits.MaxFailedAttempts)
}

// ReleaseRideCodeAttempt gives back a slot ReserveRideCodeAttempt took for an attempt
// whose code was not wrong.
func ReleaseRideCodeAttempt(sessionId, rideId string) {
	if err := redis.Decrement(database.DatabaseConn.RedisConn, rideCodeAttemptsKey(rideId)); err != nil {
		logger.LogError(sessionId, "ride code attempts release error: "+err.Error())
	}
}

// ErrorStatus picks the http status for a failed request: 429 where a rate limit is
// what stopped it, the status the caller would have used otherwise.
func ErrorStatus(err error, fallback int) int {
	if errors.Is(err, ErrTooManyAttempts) {
		return http.StatusTooManyRequests
	}

	return fallback
}

// Rupees writes a whole rupee amount the way the app shows money, Rs 12,500.
func Rupees(amount int64) string {
	digits := strconv.FormatInt(amount, 10)

	grouped := make([]byte, 0, len(digits)+len(digits)/3)
	for i := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped = append(grouped, ',')
		}
		grouped = append(grouped, digits[i])
	}

	return "Rs " + string(grouped)
}

////////////////////////////// PICTURES //////////////////////////////

// MediaDir is the folder uploaded pictures live in.
func MediaDir() string {
	if dir := configuration.ConfigurationData.General.MediaPath; dir != "" {
		return dir
	}

	return "./media"
}

// MediaURL is the address of a stored picture, empty when there is none. Pictures are
// served from /media, and the path is what is kept in the database so that moving the
// site never leaves a wrong address behind.
func MediaURL(path string) string {
	if path == "" {
		return ""
	}

	base := constants.APP_BASE_URL
	if configured := configuration.ConfigurationData.General.MediaURL; configured != "" {
		base = strings.TrimRight(configured, "/") + "/"
	}

	return base + "media/" + path
}

// SaveImage checks an uploaded picture and keeps it under the media folder, in a
// folder named for what it is a picture of, under a name nobody can guess. It looks at
// the bytes rather than the name or the declared type, so a file that is not a JPEG,
// PNG or WebP picture is refused whatever it is called. The returned path is what is
// stored, and what DeleteImage and MediaURL take.
func SaveImage(kind string, header *multipart.FileHeader) (path string, err error) {
	return saveImageIn(MediaDir(), kind, header)
}

// PrivateDir is the folder documents are kept in that are never served from /media.
func PrivateDir() string {
	if dir := configuration.ConfigurationData.General.PrivatePath; dir != "" {
		return dir
	}

	return "./private"
}

// SavePrivateImage is SaveImage into the private folder, for documents only the
// console may read through a signed link.
func SavePrivateImage(kind string, header *multipart.FileHeader) (path string, err error) {
	return saveImageIn(PrivateDir(), kind, header)
}

// PrivateFilePath is where a stored private document is on disk, empty for a path that
// tries to leave the private folder.
func PrivateFilePath(path string) string {
	if path == "" || strings.Contains(path, "..") {
		return ""
	}

	return filepath.Join(PrivateDir(), filepath.FromSlash(path))
}

func DeletePrivateImage(path string) {
	if target := PrivateFilePath(path); target != "" {
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			logger.LogError("media", err)
		}
	}
}

// documentKey is what signed document links are made with, tied to the site secret and
// good for nothing else
func documentKey() []byte {
	return []byte("document|" + configuration.ConfigurationData.Auth.Secrect)
}

func documentSignature(documentId string, expires int64) string {
	mac := hmac.New(sha256.New, documentKey())
	mac.Write([]byte(documentId + "|" + strconv.FormatInt(expires, 10)))

	return hex.EncodeToString(mac.Sum(nil))
}

// SignDocumentLink is a link to a private document that works until it expires
func SignDocumentLink(documentId string, ttl time.Duration) (link string, expires time.Time) {
	expires = time.Now().Add(ttl)

	return fmt.Sprintf("%s%s/document?doc=%s&exp=%d&sig=%s", constants.APP_BASE_URL, strings.TrimPrefix(constants.Api_Prefix, "/"),
		documentId, expires.Unix(), documentSignature(documentId, expires.Unix())), expires
}

// DocumentLinkValid says whether a signed link was made by SignDocumentLink and has
// not run out
func DocumentLinkValid(documentId, expiresText, signature string) bool {
	expires, err := strconv.ParseInt(expiresText, 10, 64)
	if err != nil || time.Now().Unix() > expires {
		return false
	}

	return hmac.Equal([]byte(documentSignature(documentId, expires)), []byte(signature))
}

func saveImageIn(root, kind string, header *multipart.FileHeader) (path string, err error) {
	if header == nil {
		return "", errors.New(constants.Image_Required)
	}

	if header.Size > constants.Image_Max_MB<<20 {
		return "", fmt.Errorf(constants.Image_Too_Large, constants.Image_Max_MB)
	}

	file, err := header.Open()
	if err != nil {
		return "", errors.New(constants.Image_Invalid)
	}
	defer file.Close()

	sniff := make([]byte, 512)
	read, _ := io.ReadFull(file, sniff)
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return "", errors.New(constants.Image_Invalid)
	}

	extension := ""
	switch http.DetectContentType(sniff[:read]) {
	case "image/jpeg":
		extension = ".jpg"
	case "image/png":
		extension = ".png"
	case "image/webp":
		extension = ".webp"
	default:
		return "", errors.New(constants.Image_Invalid)
	}

	// a jpeg or png has to actually decode, and not be absurdly large
	if extension != ".webp" {
		config, _, decodeErr := image.DecodeConfig(file)
		if decodeErr != nil || config.Width > constants.Image_Max_Pixels || config.Height > constants.Image_Max_Pixels {
			return "", errors.New(constants.Image_Invalid)
		}

		if _, err = file.Seek(0, io.SeekStart); err != nil {
			return "", errors.New(constants.Image_Invalid)
		}
	}

	directory := filepath.Join(root, kind)
	if err = os.MkdirAll(directory, 0o755); err != nil {
		return "", err
	}

	path = kind + "/" + uuid.NewString() + extension
	target, err := os.OpenFile(filepath.Join(root, filepath.FromSlash(path)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}

	// never more than the limit, whatever the client claimed the size to be
	written, err := io.Copy(target, io.LimitReader(file, constants.Image_Max_MB<<20+1))
	closeErr := target.Close()
	if err == nil && closeErr != nil {
		err = closeErr
	}
	if err == nil && written > constants.Image_Max_MB<<20 {
		err = fmt.Errorf(constants.Image_Too_Large, constants.Image_Max_MB)
	}
	if err != nil {
		if root == MediaDir() {
			DeleteImage(path)
		} else {
			DeletePrivateImage(path)
		}
		return "", err
	}

	return path, nil
}

// DeleteImage removes a stored picture. A picture that is already gone is not an
// error, and a path that tries to leave the media folder is ignored.
func DeleteImage(path string) {
	if path == "" || strings.Contains(path, "..") {
		return
	}

	if err := os.Remove(filepath.Join(MediaDir(), filepath.FromSlash(path))); err != nil && !os.IsNotExist(err) {
		logger.LogError("media", err)
	}
}

////////////////////////////// CHAT //////////////////////////////

// ChatMessageViewOf turns a stored message into the one a client is given. What a
// deleted message said is never sent again.
func ChatMessageViewOf(message postgress.ChatMessage, senderName string) ChatMessageView {
	view := ChatMessageView{
		Id:              message.ID,
		Seq:             message.Seq,
		GroupId:         message.GroupID,
		SenderId:        message.SenderID,
		SenderName:      senderName,
		Kind:            message.Kind,
		Text:            message.Body,
		PollId:          message.PollID,
		ClientMessageId: message.ClientMessageID,
		CreatedAt:       message.CreatedAt,
	}

	if message.DeletedAt != nil {
		view.Deleted = true
		view.Text = ""
		view.PollId = ""
		return view
	}

	if !IsStringEmpty(message.Data) {
		if err := json.Unmarshal([]byte(message.Data), &view.Data); err != nil {
			logger.LogError(constants.DEFAULT_SESSION, err)
		}
	}

	return view
}

// PublishChatEvent sends one event to the open chat sockets of these users, on
// whichever server they are. A failure is logged and no more: a client that missed it
// reads it from the api the next time it looks.
func PublishChatEvent(sessionId string, userIds []string, eventType string, data any) {
	if len(userIds) == 0 {
		return
	}

	frame, err := json.Marshal(ChatFrame{Type: eventType, Data: data})
	if err != nil {
		logger.LogError(sessionId, err)
		return
	}

	if err = redis.PublishMessage(database.DatabaseConn.RedisConn, redis.CHAT_CHANNEL, redis.ChatEvent{UserIds: userIds, Frame: frame}); err != nil {
		logger.LogError(sessionId, "failed to publish a chat event error: "+err.Error())
	}
}

// DeliverBookedInquiryMessages sends what database.PostBookedInquiryMessages posted to
// the open sockets of the two people in each chat. A system message pushes nobody.
func DeliverBookedInquiryMessages(sessionId string, posted []database.BookedInquiryMessage) {
	for _, entry := range posted {
		audience, err := database.ChatAudience(database.DatabaseConn.Postgres, entry.Group.ID)
		if err != nil {
			logger.LogError(sessionId, "failed to read the chat audience error: "+err.Error())
			continue
		}

		PublishChatEvent(sessionId, ChatSocketUserIds(audience), constants.Chat_Event_Message_New, ChatMessageViewOf(entry.Message, ""))
	}
}

// Chat pushes have a queue and workers of their own. A busy group can raise hundreds
// of them at once, and the one notification worker everything else goes through must
// not have a driver's arrival waiting behind them. They are not kept in the
// notifications list either, the conversation is where they are read.
var (
	chatPushQueue chan ChatPush
	chatPushStart sync.Once
)

func QueueChatPush(sessionId string, push ChatPush) {
	chatPushStart.Do(func() {
		chatPushQueue = make(chan ChatPush, constants.Chat_Push_Queue)
		for range constants.Chat_Push_Workers {
			go deliverChatPushes()
		}
	})

	select {
	case chatPushQueue <- push:
	default:
		logger.LogWarning(sessionId, "chat push queue is full, dropping a push for "+push.UserId)
	}
}

func deliverChatPushes() {
	for push := range chatPushQueue {
		sendChatPush(push)
	}
}

func sendChatPush(push ChatPush) {
	defer func() {
		if r := recover(); r != nil {
			logger.LogError(constants.WROKER_SESSION, fmt.Errorf("panic recovered: %v", r))
		}
	}()

	ctx := context.Background()

	fcm, err := database.GetUserFCM(ctx, push.UserId)
	if err != nil || IsStringEmpty(fcm.FCM) {
		return
	}

	data := make(map[string]string, len(push.Data)+2)
	for key, value := range push.Data {
		data[key] = value
	}
	data[constants.NOTIFICATION_KEY_TYPE] = constants.NOTIFICATION_TYPE_CHAT_MESSAGE

	title := push.Title
	if label := database.GetSubAccountLabel(ctx, push.UserId); label != "" {
		title = label + ": " + title
		data[constants.SUB_ACCOUNT_DATA_KEY] = push.UserId
	}

	if err = SendPush(fcm.FCM, title, push.Body, constants.NOTIFICATION_TYPE_CHAT_MESSAGE, data); err != nil {
		logger.LogError(constants.WROKER_SESSION, err)
	}
}

// ChatPushTargets picks who is pushed: everybody in the audience but those skipped,
// and one push per phone, so a parent with two children in a group is not told the
// same thing three times.
func ChatPushTargets(audience []postgress.ChatRecipient, skip map[string]bool) []string {
	byPhone := map[string]string{}
	for _, recipient := range audience {
		if skip[recipient.UserID] {
			continue
		}

		phone := recipient.ParentID
		if IsStringEmpty(phone) {
			phone = recipient.UserID
		}

		// the parent's own place in the group wins over a child's
		if _, taken := byPhone[phone]; !taken || recipient.UserID == phone {
			byPhone[phone] = recipient.UserID
		}
	}

	// whoever sent it does not hear it on their own phone either, through a child
	for id := range skip {
		delete(byPhone, id)
	}

	targets := make([]string, 0, len(byPhone))
	for _, userId := range byPhone {
		targets = append(targets, userId)
	}

	return targets
}

// ChatSocketUserIds is who an audience's sockets are registered under.
func ChatSocketUserIds(audience []postgress.ChatRecipient) []string {
	ids := make([]string, 0, len(audience))
	for _, recipient := range audience {
		ids = append(ids, recipient.UserID)
	}

	return ids
}

// DeliverChatMessage hands a message that has been committed to the group: to every
// open socket, and as a push of pushBody to each phone not skipped. An empty pushBody
// pushes nobody.
func DeliverChatMessage(sessionId string, group postgress.ChatGroup, message postgress.ChatMessage, senderName, pushBody string, skipPush map[string]bool) {
	audience, err := database.ChatAudience(database.DatabaseConn.Postgres, group.ID)
	if err != nil {
		logger.LogError(sessionId, "failed to read the chat audience error: "+err.Error())
		return
	}

	PublishChatEvent(sessionId, ChatSocketUserIds(audience), constants.Chat_Event_Message_New, ChatMessageViewOf(message, senderName))

	if IsStringEmpty(pushBody) {
		return
	}

	for _, userId := range ChatPushTargets(audience, skipPush) {
		push := ChatPush{
			UserId: userId,
			Title:  group.Name,
			Body:   pushBody,
			Data: map[string]string{
				constants.NOTIFICATION_KEY_GROUP_ID:   group.ID,
				constants.NOTIFICATION_KEY_MESSAGE_ID: message.ID,
			},
		}

		// the chat of an inquiry is named differently for each of its two people, so the
		// push is titled with who wrote, and says what kind of chat it belongs to
		if !IsStringEmpty(group.PassengerID) {
			push.Title = senderName
			push.Data[constants.NOTIFICATION_KEY_RIDE_ID] = group.RideID
			push.Data[constants.NOTIFICATION_KEY_KIND] = constants.Chat_Kind_Ride_Inquiry
			push.Data[constants.NOTIFICATION_KEY_SENDER_NAME] = senderName
		}

		QueueChatPush(sessionId, push)
	}
}
