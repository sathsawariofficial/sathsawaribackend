package constants

import (
	"regexp"
	"time"
)

// regex
var (
	Lowercase_Regex   = regexp.MustCompile(`[a-z]`)
	Uppercase_Regex   = regexp.MustCompile(`[A-Z]`)
	Digit_Regex       = regexp.MustCompile(`\d`)
	Mobile_Regex      = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
	SpecialChar_Regex = regexp.MustCompile(`[\W_]`)
	Email_Regex       = regexp.MustCompile(`^[a-zA-Z0-9._%+-]{1,64}@[a-zA-Z0-9.-]{1,253}\.[a-zA-Z]{2,63}$`)
)

// Business_Location is the wall clock every pick & drop schedule is written in. The
// ride closer already reads ride times in PKT, and a schedule of "08:00 every
// Monday" only means something against one fixed zone, whatever zone the server
// itself happens to run in.
var Business_Location = time.FixedZone("PKT", 5*60*60)

// Business_Location_Name is the same zone as Postgres knows it, for the queries that
// turn a stored timestamp back into wall clock time.
const Business_Location_Name = "Asia/Karachi"

const (
	HOME_PAGE      = "home.html"
	TERMS_ENGLISH  = "terms_en.html"
	TERMS_URDU     = "terms_ur.html"
	DELETE_PAGE    = "delete_account.html"
	PRIVACY_POLICY = "privacy_policy.html"
)

const (
	LANG_ENGLISH = "en"
	LANG_URDU    = "ur"
)

const (
	NOTIFICATION_TYPE_RIDE_CREATED          = "ride_created"
	NOTIFICATION_TYPE_PIN_CREATED           = "pin_created"
	NOTIFICATION_TYPE_SMS_TO_SERVICE        = "sms_to_service"
	NOTIFICATION_TYPE_BACKUP_SMS_TO_SERVICE = "sms_to_backup_service"
	NOTIFICATION_TYPE_INFORMATION           = "information"
	NOTIFICATION_TYPE_VERIFICATION          = "verification_decision"
	NOTIFICATION_TYPE_COMPLAINT_REPLY       = "complaint_reply"
	// a rider with a seat is told the driver moved the ride's time or places
	NOTIFICATION_TYPE_RIDE_UPDATED = "ride_updated"
	// an admin took a ride off the platform, its riders are told with the reason
	NOTIFICATION_TYPE_RIDE_CANCELLED = "ride_cancelled"
	NOTIFICATION_TYPE_MARKETING      = "marketing"
	// a driver is told their recurring ride series ends, the day before and on the day
	// when they have not posted a new ride, and nudged weekly while they post none
	NOTIFICATION_TYPE_RIDE_SERIES_ENDING = "ride_series_ending"
	NOTIFICATION_TYPE_DRIVER_WEEKLY_TIP  = "driver_weekly_tip"
	// a rider who booked a seat is told their ride is on hold when its driver stops driving
	NOTIFICATION_TYPE_RIDE_ON_HOLD = "ride_on_hold"
	// the driver is told a rider cancelled their seat, and the rider that the driver did
	NOTIFICATION_TYPE_SEAT_CANCELLED = "seat_cancelled"
	// a driver is told when wrong codes have paused booking their ride with its code
	NOTIFICATION_TYPE_RIDE_CODE_LOCKED = "ride_code_locked"

	NOTIFICATION_TYPE_PICKDROP_REQUEST  = "pickdrop_request"
	NOTIFICATION_TYPE_PICKDROP_DECISION = "pickdrop_decision"
	NOTIFICATION_TYPE_PICKDROP_UPDATE   = "pickdrop_update"
	NOTIFICATION_TYPE_SHIFT_CREATED     = "shift_created"
	NOTIFICATION_TYPE_SHIFT_UPDATED     = "shift_updated"
	NOTIFICATION_TYPE_SHIFT_DELETED     = "shift_deleted"
	NOTIFICATION_TYPE_SHIFT_ASSIGNED    = "shift_assigned"
	NOTIFICATION_TYPE_SHIFT_PASSENGER   = "shift_passenger"
	NOTIFICATION_TYPE_SHIFT_ABSENCE     = "shift_absence"
	NOTIFICATION_TYPE_SHIFT_REMINDER    = "shift_reminder"
	// a term shift nearing its end, and a passenger asking for a seat on one
	NOTIFICATION_TYPE_SHIFT_ENDING        = "shift_ending"
	NOTIFICATION_TYPE_SHIFT_JOIN_REQUEST  = "shift_join_request"
	NOTIFICATION_TYPE_SHIFT_JOIN_DECISION = "shift_join_decision"

	// a trip as it is driven, and what the owner and the driver tell a shift
	NOTIFICATION_TYPE_SHIFT_TRIP_STARTED   = "shift_trip_started"
	NOTIFICATION_TYPE_SHIFT_STOP_NEXT      = "shift_stop_next"
	NOTIFICATION_TYPE_SHIFT_STOP_REACHED   = "shift_stop_reached"
	NOTIFICATION_TYPE_SHIFT_TRIP_COMPLETED = "shift_trip_completed"
	NOTIFICATION_TYPE_SHIFT_TRIP_MISSED    = "shift_trip_missed"
	NOTIFICATION_TYPE_SHIFT_ANNOUNCEMENT   = "shift_announcement"

	// a passenger's monthly fee between them and the owner, and a payment the owner
	// made to a driver
	NOTIFICATION_TYPE_PICKDROP_FEE            = "pickdrop_fee"
	NOTIFICATION_TYPE_PICKDROP_DRIVER_PAYMENT = "pickdrop_driver_payment"

	// place alerts are pushed straight to the device and never kept in the notifications table
	NOTIFICATION_TYPE_RIDE_PLACE_ALERT         = "ride_place_alert"
	NOTIFICATION_TYPE_RIDE_REQUEST_PLACE_ALERT = "ride_request_place_alert"
)

const (
	ANNOUNCEMENT_TYPE_GENERAL = "general"
)

func NewAnnouncementType(msg string) bool {
	switch msg {
	case ANNOUNCEMENT_TYPE_GENERAL:
		return true
	default:
		return false
	}
}

// NewNotificationType is what an admin may broadcast. The pick & drop and shift
// types are left out on purpose, those notifications only make sense for the
// people inside one service and are never sent to everybody.
func NewNotificationType(notificationType string) bool {
	switch notificationType {
	case NOTIFICATION_TYPE_RIDE_CREATED,
		NOTIFICATION_TYPE_PIN_CREATED,
		NOTIFICATION_TYPE_SMS_TO_SERVICE,
		NOTIFICATION_TYPE_INFORMATION,
		NOTIFICATION_TYPE_MARKETING:
		return true
	default:
		return false
	}
}

// IsUserNotificationType reports whether a notification is meant for one user and
// delivered through their fcm with its type in the data: the pick & drop and shift
// notifications, and a rider being told their ride is on hold, and a driver
// told what became of their verification request.
func IsUserNotificationType(notificationType string) bool {
	switch notificationType {
	case NOTIFICATION_TYPE_RIDE_ON_HOLD,
		NOTIFICATION_TYPE_SEAT_CANCELLED,
		NOTIFICATION_TYPE_RIDE_CODE_LOCKED,
		NOTIFICATION_TYPE_PICKDROP_REQUEST,
		NOTIFICATION_TYPE_PICKDROP_DECISION,
		NOTIFICATION_TYPE_PICKDROP_UPDATE,
		NOTIFICATION_TYPE_SHIFT_CREATED,
		NOTIFICATION_TYPE_SHIFT_UPDATED,
		NOTIFICATION_TYPE_SHIFT_DELETED,
		NOTIFICATION_TYPE_SHIFT_ASSIGNED,
		NOTIFICATION_TYPE_SHIFT_PASSENGER,
		NOTIFICATION_TYPE_SHIFT_ABSENCE,
		NOTIFICATION_TYPE_SHIFT_REMINDER,
		NOTIFICATION_TYPE_SHIFT_ENDING,
		NOTIFICATION_TYPE_SHIFT_JOIN_REQUEST,
		NOTIFICATION_TYPE_SHIFT_JOIN_DECISION,
		NOTIFICATION_TYPE_SHIFT_TRIP_STARTED,
		NOTIFICATION_TYPE_SHIFT_STOP_NEXT,
		NOTIFICATION_TYPE_SHIFT_STOP_REACHED,
		NOTIFICATION_TYPE_SHIFT_TRIP_COMPLETED,
		NOTIFICATION_TYPE_SHIFT_TRIP_MISSED,
		NOTIFICATION_TYPE_SHIFT_ANNOUNCEMENT,
		NOTIFICATION_TYPE_PICKDROP_FEE,
		NOTIFICATION_TYPE_PICKDROP_DRIVER_PAYMENT,
		NOTIFICATION_TYPE_VERIFICATION,
		NOTIFICATION_TYPE_COMPLAINT_REPLY,
		NOTIFICATION_TYPE_RIDE_UPDATED,
		NOTIFICATION_TYPE_RIDE_CANCELLED,
		NOTIFICATION_TYPE_RIDE_SERIES_ENDING,
		NOTIFICATION_TYPE_DRIVER_WEEKLY_TIP,
		NOTIFICATION_TYPE_CHAT_MESSAGE,
		NOTIFICATION_TYPE_CHAT_POLL,
		NOTIFICATION_TYPE_CHAT_JOIN_REQUEST,
		NOTIFICATION_TYPE_CHAT_JOIN_DECISION,
		NOTIFICATION_TYPE_CHAT_GROUP,
		NOTIFICATION_TYPE_AGENT_REFERRAL,
		NOTIFICATION_TYPE_AGENT_PAYMENT,
		NOTIFICATION_TYPE_AGENT_SUPPORT:
		return true
	default:
		return false
	}
}

const (
	// who a console broadcast goes to besides the two roles: everybody, the members of
	// one service ("service:<id>"), or the accounts it names itself
	Broadcast_Audience_All            = "all"
	Broadcast_Audience_Users          = "users"
	Broadcast_Audience_Service_Prefix = "service:"
)

const (
	Approch_Complain = "complain"
	Approch_Cantact  = "contact"
)

func NewApprochType(approchType string) bool {
	switch approchType {
	case Approch_Complain,
		Approch_Cantact:
		return true
	default:
		return false
	}
}

// Refusal is a business rule turning a request down. Its message is written for the
// caller and goes back as it stands, where a database failure is logged and replaced
// by a generic message so nothing internal leaks out.
//
// It lives in constants rather than in utils because pkgs/database has to be able to
// refuse things too, and utils already depends on database. utils.Refuse and
// utils.ClientError are the same thing under a friendlier name and still work.
type Refusal struct {
	Message string
	// an optional machine readable reason the app can switch on, sent as errorCode
	Code string
}

func (refusal Refusal) Error() string {
	return refusal.Message
}

func Refuse(message string) error {
	return Refusal{Message: message}
}

// RefuseWithCode is a refusal that also names its reason for the app.
func RefuseWithCode(code, message string) error {
	return Refusal{Message: message, Code: code}
}
