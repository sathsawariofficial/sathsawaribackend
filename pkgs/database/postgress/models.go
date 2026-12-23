package postgress

import (
	"time"

	"github.com/lib/pq"
)

////////////////////////////// IDENTITY //////////////////////////////

// User is one person on the platform, whatever they do with it. There is exactly one
// account per mobile number: the same person driving, riding and running the console
// is one row here holding the things that are true of them no matter which hat they
// are wearing, their name, their number, the single password they sign in with and
// whether the whole account is allowed to work at all.
//
// What is true of them only in one role does not live here. It lives in that role's
// own table, keyed by this id: DriverProfile, PassengerProfile, AdminProfile. Adding
// a role later is one row in UserRole and, if it has anything of its own, one more
// table beside those, and nothing already written has to change.
//
// Mobile is unique but nullable, because an admin signs in with a username and may
// have no number at all. Postgres lets any number of rows hold a null there.
type User struct {
	ID       string  `json:"id" gorm:"primary_key"`
	Mobile   *string `json:"mobile" gorm:"uniqueIndex"`
	Name     string  `json:"name" gorm:"not null"`
	Gender   string  `json:"gender"`
	Password string  `json:"password" gorm:"not null"`
	Status   string  `json:"status" gorm:"index;not null"`
	// AccountType says what kind of account this is, standard unless they turned on a
	// type that can have sub accounts. A sub account carries the type its parent's
	// type gives it, and ParentID points at the account that manages it.
	AccountType string  `json:"account_type" gorm:"index;not null;default:'standard'"`
	ParentID    *string `json:"parent_id" gorm:"index"`
	// ProfilePicture is the path of the picture under the media folder, empty for none
	ProfilePicture string    `json:"profile_picture"`
	UpdateBy       string    `json:"update_by"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// UserRole is one hat a user wears, and the only place that says they wear it. It
// carries its own status so a role can be switched off on its own: a driver who
// deactivates their driving is still able to ride as a passenger, and an admin
// suspending somebody's passenger account does not take their livelihood away.
//
// A user may act in a role only when both their account and this row are active.
// Suspended says an admin switched the role off, which only an admin can undo. A role
// its owner switched off themselves is inactive without it.
type UserRole struct {
	ID        string    `json:"id" gorm:"primary_key"`
	UserID    string    `json:"user_id" gorm:"uniqueIndex:idx_user_roles_user_role;not null"`
	Role      string    `json:"role" gorm:"uniqueIndex:idx_user_roles_user_role;index;not null"`
	Status    string    `json:"status" gorm:"index;not null"`
	Suspended bool      `json:"suspended" gorm:"not null;default:false"`
	UpdateBy  string    `json:"update_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DriverProfile is what is only true of somebody while they are driving: the pin
// that guards their vehicles, and the rating their passengers have given them. It
// exists exactly when the user holds the driver role.
type DriverProfile struct {
	UserID        string `json:"user_id" gorm:"primary_key"`
	Pin           string `json:"pin"`
	Rating        string `json:"rating"`
	NumberOfVotes string `json:"number_of_votes"`
	// Verified is the badge: true while at least one approved verification request
	// stands for this driver. It is kept here, derived from verification_requests, so
	// that every list of drivers can show it with the join it already has.
	Verified   bool       `json:"verified" gorm:"not null;default:false"`
	VerifiedAt *time.Time `json:"verified_at"`
	// WeeklyTipsOff is the driver opting out of the weekly nudge to post rides, the
	// nudge is on for everyone until they turn it off. WeeklyTipAt is when it was
	// last sent, it is what keeps the nudge to one a week.
	WeeklyTipsOff bool       `json:"weekly_tips_off" gorm:"not null;default:false"`
	WeeklyTipAt   *time.Time `json:"weekly_tip_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// RecurringRideNotice is the record that a driver was told their recurring ride ends,
// one row per series, kind and last ride date. The unique index is the claim that keeps
// each notice to once however often the worker runs, and extending the series moves its
// last date so it is warned again for the new end.
type RecurringRideNotice struct {
	ID        string    `json:"id" gorm:"primary_key"`
	SeriesID  string    `json:"series_id" gorm:"not null;uniqueIndex:idx_recurring_ride_notice"`
	Kind      string    `json:"kind" gorm:"not null;uniqueIndex:idx_recurring_ride_notice"`
	LastStart string    `json:"last_start" gorm:"not null;uniqueIndex:idx_recurring_ride_notice"`
	CreatedAt time.Time `json:"created_at"`
}

// PassengerProfile is what is only true of somebody while they are riding. It holds
// nothing of its own yet, and exists so that the day it does, the column goes here
// rather than onto User where it would sit empty for every driver and admin.
type PassengerProfile struct {
	UserID    string    `json:"user_id" gorm:"primary_key"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AdminProfile is what is only true of somebody while they are running the console:
// the username they sign in with, which is theirs alone.
type AdminProfile struct {
	UserID   string `json:"user_id" gorm:"primary_key"`
	Username string `json:"username" gorm:"uniqueIndex;not null"`
	// AdminRole is what they may do in the console, one of the fixed admin roles.
	// Admins that existed before roles did are super admins, which the default gives them.
	AdminRole string    `json:"admin_role" gorm:"not null;default:'super_admin'"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AgentProfile is what is only true of somebody while they are an agent: the code
// they are known by, which is also what their referral link carries, and where they
// live. It is written by the admin who makes the account and exists exactly while the
// user holds the agent role. The code is not the primary key and never changes.
type AgentProfile struct {
	UserID    string    `json:"user_id" gorm:"primary_key"`
	Code      string    `json:"code" gorm:"uniqueIndex;not null"`
	Address   string    `json:"address" gorm:"not null"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AgentReferral is one person an agent brought. A person has one referral for good, so
// nobody can be claimed by a second agent. It stays pending until the number they
// registered with is proved, and only a registered one counts and pays.
type AgentReferral struct {
	ID           string     `json:"id" gorm:"primary_key"`
	AgentID      string     `json:"agent_id" gorm:"index;not null"`
	UserID       string     `json:"user_id" gorm:"uniqueIndex;not null"`
	Role         string     `json:"role" gorm:"not null"`
	Status       string     `json:"status" gorm:"index;not null"`
	RegisteredAt *time.Time `json:"registered_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

// AgentEarning is one amount added to what an agent is owed, written when it is earned
// with the amount that was in force then, so changing a rate never rewrites history.
// RefID says what it was earned for (the referral, the ride, the booking) and is
// unique per agent and kind, which is what stops one ride paying twice.
type AgentEarning struct {
	ID         string    `json:"id" gorm:"primary_key"`
	AgentID    string    `json:"agent_id" gorm:"index;not null"`
	ReferralID string    `json:"referral_id" gorm:"index"`
	Kind       string    `json:"kind" gorm:"not null"`
	Role       string    `json:"role"`
	Amount     int64     `json:"amount" gorm:"not null"`
	RefID      string    `json:"ref_id"`
	Note       string    `json:"note"`
	CreatedBy  string    `json:"created_by"`
	CreatedAt  time.Time `json:"created_at" gorm:"index"`
}

// AgentPayment is money an admin handed to an agent. Nothing here is edited, one made
// by mistake is voided and stays on record.
type AgentPayment struct {
	ID         string     `json:"id" gorm:"primary_key"`
	AgentID    string     `json:"agent_id" gorm:"index;not null"`
	Amount     int64      `json:"amount" gorm:"not null"`
	Note       string     `json:"note"`
	PaidOn     time.Time  `json:"paid_on"`
	Status     string     `json:"status" gorm:"index;not null"`
	RecordedBy string     `json:"recorded_by"`
	VoidedBy   string     `json:"voided_by"`
	VoidedAt   *time.Time `json:"voided_at"`
	CreatedAt  time.Time  `json:"created_at" gorm:"index"`
}

// AgentBonusRate is what an agent earns for the people they bring in as one role. The
// row with an empty AgentID is the rate everybody gets, a row with an agent's id
// replaces it for that agent and that role alone. Amounts are whole rupees, and the
// bonus for activity only runs for PeriodDays after the person registered, for at
// most ActivityCap times, where 0 is no limit.
type AgentBonusRate struct {
	AgentID           string    `json:"agent_id" gorm:"primaryKey;default:''"`
	Role              string    `json:"role" gorm:"primaryKey"`
	RegistrationBonus int64     `json:"registration_bonus" gorm:"not null;default:0"`
	ActivityBonus     int64     `json:"activity_bonus" gorm:"not null;default:0"`
	PeriodDays        int       `json:"period_days" gorm:"not null;default:0"`
	ActivityCap       int       `json:"activity_cap" gorm:"not null;default:0"`
	UpdatedBy         string    `json:"updated_by"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// AgentSupportMessage is one message in the single conversation an agent has with the
// console. A message is unread for the side that did not write it for as long as that
// side's read time is empty.
type AgentSupportMessage struct {
	ID          string     `json:"id" gorm:"primary_key"`
	AgentID     string     `json:"agent_id" gorm:"index;not null"`
	Sender      string     `json:"sender" gorm:"not null"`
	SenderID    string     `json:"sender_id" gorm:"not null"`
	Body        string     `json:"body" gorm:"not null"`
	AgentReadAt *time.Time `json:"agent_read_at"`
	AdminReadAt *time.Time `json:"admin_read_at"`
	CreatedAt   time.Time  `json:"created_at" gorm:"index"`
}

// UserIDCard is the two sides of somebody's ID card, kept in the private folder. It
// belongs to the person and not to a role, so any role can be allowed to keep one.
type UserIDCard struct {
	UserID    string    `json:"user_id" gorm:"primary_key"`
	FrontFile string    `json:"front_file" gorm:"not null"`
	BackFile  string    `json:"back_file" gorm:"not null"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AuditLog is one thing an admin did, written after it succeeded and never changed.
// It keeps the admin's id rather than a reference, so the trail outlives the admin.
type AuditLog struct {
	ID         string    `json:"id" gorm:"primary_key"`
	AdminID    string    `json:"admin_id" gorm:"index;not null"`
	Action     string    `json:"action" gorm:"index;not null"`
	TargetType string    `json:"target_type" gorm:"index"`
	TargetID   string    `json:"target_id" gorm:"index"`
	Detail     string    `json:"detail"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"created_at" gorm:"index"`
}

// AuditLogDetails is an audit row with the admin it belongs to.
type AuditLogDetails struct {
	AuditLog
	AdminUsername string `json:"admin_username"`
	AdminName     string `json:"admin_name"`
}

// Complaint is something a user told the platform. Its thread is ComplaintMessage.
type Complaint struct {
	ID         string     `json:"id" gorm:"primary_key"`
	UserID     string     `json:"user_id" gorm:"index;not null"`
	Role       string     `json:"role" gorm:"not null"`
	Category   string     `json:"category" gorm:"index;not null"`
	Subject    string     `json:"subject" gorm:"not null"`
	Message    string     `json:"message" gorm:"not null"`
	RideID     string     `json:"ride_id"`
	Status     string     `json:"status" gorm:"index;not null"`
	AssignedTo string     `json:"assigned_to" gorm:"index"`
	ResolvedAt *time.Time `json:"resolved_at"`
	CreatedAt  time.Time  `json:"created_at" gorm:"index"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// ComplaintMessage is one entry in a complaint's thread: a follow up from the user,
// a reply from an admin that the user sees, or an internal note that they never do.
type ComplaintMessage struct {
	ID          string    `json:"id" gorm:"primary_key"`
	ComplaintID string    `json:"complaint_id" gorm:"index;not null"`
	Kind        string    `json:"kind" gorm:"not null"`
	AuthorID    string    `json:"author_id" gorm:"not null"`
	Body        string    `json:"body" gorm:"not null"`
	CreatedAt   time.Time `json:"created_at"`
}

// ComplaintDetails is a complaint read with the people on it.
type ComplaintDetails struct {
	Complaint
	UserName       string `json:"user_name"`
	UserMobile     string `json:"user_mobile"`
	AssignedToName string `json:"assigned_to_name"`
}

// ComplaintMessageDetails is a thread entry with the name of whoever wrote it.
type ComplaintMessageDetails struct {
	ComplaintMessage
	AuthorName string `json:"author_name"`
}

// AppSetting is one server side setting, its value kept as json so that numbers,
// switches, text and lists share a table.
type AppSetting struct {
	Key       string    `json:"key" gorm:"primary_key"`
	Value     string    `json:"value" gorm:"type:jsonb;not null"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BroadcastHistoryItem is one message the console sent, a push broadcast or an
// announcement, for the history list.
type BroadcastHistoryItem struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Audience    string     `json:"audience"`
	Type        string     `json:"type"`
	Title       string     `json:"title"`
	Message     string     `json:"message"`
	Link        string     `json:"link"`
	Processed   bool       `json:"processed"`
	ScheduledAt *time.Time `json:"scheduled_at"`
	CreatedBy   string     `json:"created_by"`
	SenderName  string     `json:"sender_name"`
	CreatedAt   time.Time  `json:"created_at"`
}

type DELUser struct {
	ID       string `json:"id" gorm:"primary_key"`
	Mobile   string `json:"mobile"`
	Name     string `json:"name"`
	Gender   string `json:"gender"`
	Password string `json:"password"`
	Status   string `json:"status"`
	Roles    string `json:"roles"`
	// the account type and the parent a deleted account had
	AccountType string    `json:"account_type"`
	ParentID    string    `json:"parent_id"`
	DeletedBy   string    `json:"deleted_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// UserAccount is a user read together with one role they hold, and with that role's
// own columns where it has any. It is what every service reads when it needs the
// person behind an id, so that no caller has to know how identity is spread over
// four tables.
type UserAccount struct {
	ID       string `json:"id"`
	Mobile   string `json:"mobile"`
	Name     string `json:"name"`
	Gender   string `json:"gender"`
	Password string `json:"password"`
	// Status is the whole account, RoleStatus only the role it was read in
	Status     string `json:"status"`
	Role       string `json:"role"`
	RoleStatus string `json:"role_status"`
	// the driver profile, left empty when the role read was not driver
	Pin           string `json:"pin"`
	Rating        string `json:"rating"`
	NumberOfVotes string `json:"number_of_votes"`
	Verified      bool   `json:"verified"`
	// the admin profile, left empty when the role read was not admin
	Username  string `json:"username"`
	AdminRole string `json:"admin_role"`
	// when the account was opened, which the console lists people by
	CreatedAt time.Time `json:"created_at"`
	// standard, parent or child, and for a sub account the parent that manages it
	AccountType string `json:"account_type"`
	ParentID    string `json:"parent_id"`
}

// HasPin says whether the driver ever set the pin their vehicles are guarded by.
func (account UserAccount) HasPin() bool {
	return account.Pin != ""
}

type SMSFCM struct {
	ID        string    `json:"id" gorm:"primary_key"`
	App       string    `json:"app"`
	FCM       string    `json:"fcm" gorm:"not null"`
	APPHash   string    `json:"app_hash"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type DriverDevice struct {
	DriverId string `json:"driver_id"`
	DeviceId string `json:"device_id"`
}

type UserFCM struct {
	ID        string    `json:"id" gorm:"primary_key"`
	UserId    string    `gorm:"index:idx_user_fcm,unique;not null"`
	FCM       string    `json:"FCM"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Vehicle carries the number of passenger seats it offers, the driver's own seat is
// not counted. A vehicle registered before seats were recorded holds 0, which means
// unknown: ride share keeps working on it, but it can never be put on a shift.
type Vehicle struct {
	ID            string `json:"id" gorm:"primary_key"`
	DriverId      string `json:"driver_id" gorm:"not null"`
	VehicleNumber string `json:"vehicle_number" gorm:"unique;not null"`
	VehicleInfo   string `json:"vehicle_info" gorm:"not null"`
	Status        string `json:"status"`
	NumberOfSeats int    `json:"number_of_seats" gorm:"not null;default:0"`
	HasAC         bool   `json:"has_ac" gorm:"not null;default:false"`
	HasHeating    bool   `json:"has_heating" gorm:"not null;default:false"`
	// Picture is the path of the car's picture under the media folder, empty for none
	Picture   string    `json:"picture"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type DELVehicle struct {
	ID            string    `json:"id" gorm:"primary_key"`
	DriverId      string    `json:"driver_id" gorm:"not null"`
	VehicleNumber string    `json:"vehicle_number" gorm:"unique;not null"`
	VehicleInfo   string    `json:"vehicle_info" gorm:"not null"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Ride struct {
	ID                   string         `json:"id" gorm:"primary_key"`
	DriverID             string         `json:"driver_id" gorm:"not null"`
	VehicleID            string         `json:"vehicle_id" gorm:"not null"`
	StartDatetime        string         `json:"start_datetime" gorm:"not null"`
	EstimatedEndDatetime string         `json:"estimated_end_datetime" gorm:"not null"`
	NumberOfSeats        int            `json:"number_of_seats" gorm:"not null"`
	SeatsTaken           int            `json:"seats_taken" gorm:"not null;default:0"`
	StartLocation        string         `json:"start_location" gorm:"not null"`
	EndLocation          string         `json:"end_location" gorm:"not null"`
	RoutePoints          pq.StringArray `json:"route_points" gorm:"type:text[]"`
	Fare                 float64        `json:"fare" gorm:"not null"`
	RouteDetails         string         `json:"route_details" gorm:"not null"`
	IsActive             bool           `json:"is_active" gorm:"not null"`
	ParentRideId         string         `json:"parent_id"`
	Code                 string         `json:"code"`
	CreatedAt            time.Time      `json:"created_at"`
	UpdatedAt            time.Time      `json:"updated_at"`
}

type RideSearchReplica struct {
	RideID         string         `gorm:"column:ride_id"`
	StartLocation  string         `gorm:"column:start_location"`
	EndLocation    string         `gorm:"column:end_location"`
	RoutePoints    pq.StringArray `gorm:"column:route_points;type:text[]"`
	StartDatetime  string         `gorm:"column:start_datetime"`
	AvailableSeats int            `gorm:"column:available_seats"`
	IsActive       bool           `gorm:"column:is_active"`
}

// TableName tells GORM to point to your new search replica table
func (RideSearchReplica) TableName() string {
	return "ride_searches"
}

type DELRide struct {
	ID                   string         `json:"id" gorm:"primary_key"`
	DriverID             string         `json:"driver_id" gorm:"not null"`
	VehicleID            string         `json:"vehicle_id" gorm:"not null"`
	StartDatetime        string         `json:"start_datetime" gorm:"not null"`
	EstimatedEndDatetime string         `json:"estimated_end_datetime" gorm:"not null"`
	NumberOfSeats        int            `json:"number_of_seats" gorm:"not null"`
	SeatsTaken           int            `json:"seats_taken" gorm:"not null;default:0"`
	StartLocation        string         `json:"start_location" gorm:"not null"`
	EndLocation          string         `json:"end_location" gorm:"not null"`
	RoutePoints          pq.StringArray `json:"route_points" gorm:"type:text[]"`
	Fare                 float64        `json:"fare" gorm:"not null"`
	RouteDetails         string         `json:"route_details" gorm:"not null"`
	IsActive             bool           `json:"is_active" gorm:"not null"`
	ParentRideId         string         `json:"parent_id"`
	Code                 string         `json:"code"`
	CreatedAt            time.Time      `json:"created_at"`
	UpdatedAt            time.Time      `json:"updated_at"`
}

type RideBooking struct {
	ID           string    `json:"id" gorm:"primary_key"`
	RideID       string    `json:"ride_id" gorm:"not null"`
	BookingID    string    `json:"booking_id"`
	Name         string    `json:"name" gorm:"not null"`
	MobileNumber string    `json:"mobileNumber" gorm:"not null"`
	Seats        int       `json:"seats" gorm:"not null"`
	Reserved     bool      `json:"reserved" gorm:"not null;default:false"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type RideTemplate struct {
	ID                   string    `json:"id" gorm:"primary_key"`
	RideID               string    `json:"ride_id" gorm:"not null"`
	DriverID             string    `json:"driver_id" gorm:"not null"`
	VehicleID            string    `json:"vehicle_id" gorm:"not null"`
	StartDatetime        string    `json:"start_datetime" gorm:"not null"`
	EstimatedEndDatetime string    `json:"estimated_end_datetime" gorm:"not null"`
	NumberOfSeats        int       `json:"number_of_seats" gorm:"not null"`
	SeatsTaken           int       `json:"seats_taken" gorm:"not null;default:0"`
	StartLocation        string    `json:"start_location" gorm:"not null"`
	EndLocation          string    `json:"end_location" gorm:"not null"`
	Fare                 float64   `json:"fare" gorm:"not null"`
	RouteDetails         string    `json:"route_details" gorm:"not null"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`

	// forign key relation
	Vehicle Vehicle `json:"vehicles" gorm:"foreignKey:VehicleID;references:ID"`
}

type RideDetails struct {
	ID                   string         `json:"id"`
	DriverID             string         `json:"driver_id"`
	DriverName           string         `json:"driver_name"`
	DriverMobile         string         `json:"driver_mobile"`
	Rating               string         `json:"rating"`
	DriverVerified       bool           `json:"driver_verified"`
	VehicleNumber        string         `json:"vehicle_number"`
	VehicleInfo          string         `json:"vehicle_info"`
	StartDatetime        string         `json:"start_datetime"`
	EstimatedEndDatetime string         `json:"estimated_end_datetime"`
	NumberOfSeats        int            `json:"number_of_seats"`
	SeatsTaken           int            `json:"seats_taken"`
	StartLocation        string         `json:"start_location"`
	EndLocation          string         `json:"end_location"`
	RoutePoints          pq.StringArray `json:"route_points" gorm:"column:route_points"`
	Fare                 float64        `json:"fare"`
	VehicleId            string         `json:"vehicle_id"`
	Code                 string         `json:"code"`
	RouteDetails         string         `json:"route_details"`
	ParentRideId         string         `json:"parent_id"`
	IsActive             bool           `json:"is_active"`
	CreatedAt            time.Time      `json:"created_at"`
	UpdatedAt            time.Time      `json:"updated_at"`
}

type RidePassenger struct {
	ID           string    `json:"id" gorm:"primary_key"`
	RideId       string    `json:"ride_id"`
	PassengerId  string    `json:"passenger_id"`
	Name         string    `json:"name" gorm:"not null"`
	MobileNumber string    `json:"mobile_number"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type PassengerRating struct {
	ID                    string    `json:"id" gorm:"primary_key"`
	DriverID              string    `json:"driver_id"`
	RideID                string    `json:"ride_id"`
	PassengerMobileNumber string    `json:"passenger_mobile_number" gorm:"not null"`
	CreatedAt             time.Time `json:"created_at"`
}

// VerificationRequest is somebody asking to be verified in one of their roles, and
// what became of it. One person may hold one open request per role and kind, which the
// partial unique index idx_verification_requests_open enforces, and every answered
// request is kept as the record of who decided and why.
//
// Documents is what the request carries to be checked. It is empty while a person is
// verified by hand; the day verification becomes kyc it holds the documents sent, and
// the admin decision stays what it is.
type VerificationRequest struct {
	ID         string     `json:"id" gorm:"primary_key"`
	UserID     string     `json:"user_id" gorm:"index;not null"`
	Role       string     `json:"role" gorm:"index;not null"`
	Kind       string     `json:"kind" gorm:"not null"`
	Status     string     `json:"status" gorm:"index;not null"`
	Message    string     `json:"message"`
	Documents  string     `json:"documents" gorm:"type:jsonb;not null;default:'[]'"`
	ReviewNote string     `json:"review_note"`
	ReviewedBy string     `json:"reviewed_by"`
	ReviewedAt *time.Time `json:"reviewed_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// DELVerificationRequest is what a verification request becomes when the role it was
// made in is given up.
type DELVerificationRequest struct {
	ID         string     `json:"id" gorm:"primary_key"`
	UserID     string     `json:"user_id"`
	Role       string     `json:"role"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Message    string     `json:"message"`
	Documents  string     `json:"documents" gorm:"type:jsonb;not null;default:'[]'"`
	ReviewNote string     `json:"review_note"`
	ReviewedBy string     `json:"reviewed_by"`
	ReviewedAt *time.Time `json:"reviewed_at"`
	DeletedBy  string     `json:"deleted_by"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// VerificationDetails is a request as the console reads it, with the person asking.
type VerificationDetails struct {
	ID            string     `json:"id"`
	UserID        string     `json:"user_id"`
	UserName      string     `json:"user_name"`
	UserMobile    string     `json:"user_mobile"`
	Role          string     `json:"role"`
	Kind          string     `json:"kind"`
	Status        string     `json:"status"`
	Message       string     `json:"message"`
	Documents     string     `json:"documents"`
	ReviewNote    string     `json:"review_note"`
	ReviewedBy    string     `json:"reviewed_by"`
	ReviewedAt    *time.Time `json:"reviewed_at"`
	Rating        string     `json:"rating"`
	NumberOfVotes string     `json:"number_of_votes"`
	Verified      bool       `json:"verified"`
	CreatedAt     time.Time  `json:"created_at"`
}

// DriverRating is what one passenger said about one driver after one trip. A trip is
// a ride or one day of a shift (its occurrence), and a passenger rates it once, which
// the unique index enforces. It is kept beside the average on DriverProfile so that
// what the average was made of can still be read, and so a driver's reviews can be
// shown. The comment is optional.
type DriverRating struct {
	ID          string    `json:"id" gorm:"primary_key"`
	DriverID    string    `json:"driver_id" gorm:"index;not null"`
	PassengerID string    `json:"passenger_id" gorm:"uniqueIndex:idx_driver_ratings_trip;not null"`
	Source      string    `json:"source" gorm:"uniqueIndex:idx_driver_ratings_trip;not null"`
	TripID      string    `json:"trip_id" gorm:"uniqueIndex:idx_driver_ratings_trip;not null"`
	ShiftID     string    `json:"shift_id"`
	Rating      int       `json:"rating" gorm:"not null"`
	Comment     string    `json:"comment"`
	CreatedAt   time.Time `json:"created_at"`
	// Hidden is the console taking a review off the driver's profile, the rating
	// behind it still counts. HiddenBy and HiddenAt say who and when.
	Hidden   bool       `json:"hidden" gorm:"not null;default:false"`
	HiddenBy string     `json:"hidden_by"`
	HiddenAt *time.Time `json:"hidden_at"`
}

// DriverRatingDetails is one review as the driver reads it, without who wrote it.
type DriverRatingDetails struct {
	ID        string    `json:"id"`
	Source    string    `json:"source"`
	Rating    int       `json:"rating"`
	Comment   string    `json:"comment"`
	TripDate  string    `json:"trip_date"`
	TripName  string    `json:"trip_name"`
	CreatedAt time.Time `json:"created_at"`
}

type DriverDetails struct {
	ID           string `json:"id"`
	VehicleID    string `json:"vehicleId"`
	DriverMobile string `json:"driverMobile"`
	DriverName   string `json:"driverName"`
	Rating       string `json:"rating"`
	HasPin       bool   `json:"hasPin"`
	Verified     bool   `json:"verified"`
}

type ApprochInfo struct {
	ID        string    `json:"id" gorm:"primary_key"`
	Name      string    `json:"name"`
	Number    string    `json:"number"`
	Email     string    `json:"email"`
	Message   string    `json:"message"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// Handled is the console saying somebody dealt with it, by whom and when, with a
	// note. ComplaintID is the complaint it was turned into, empty while it was not.
	Handled     bool       `json:"handled" gorm:"not null;default:false;index"`
	HandledBy   string     `json:"handled_by"`
	HandledAt   *time.Time `json:"handled_at"`
	HandledNote string     `json:"handled_note"`
	ComplaintID string     `json:"complaint_id"`
}

type NotificationRequest struct {
	ID               string    `json:"id" gorm:"primary_key"`
	UserId           string    `json:"user_id" gorm:"not null"`
	UserType         string    `json:"user_type" gorm:"not null"`
	Title            string    `json:"title"`
	Message          string    `json:"message"`
	NotificationType string    `json:"notification_request"`
	Data             string    `json:"data"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// PlaceNotificationSetting holds the places one user follows. A passenger is told when a
// ride takes in one of their places, a driver when a ride request does. A passenger has
// no account, so their setting belongs to their device (UserId is the device id) and
// keeps the device's fcm, while a driver's belongs to the driver and reaches them
// through user_fcms. Places are kept normalized (utils.NormalizePlace), which is what
// makes matching them case blind.
type PlaceNotificationSetting struct {
	ID        string         `json:"id" gorm:"primary_key"`
	UserType  string         `json:"user_type" gorm:"not null;uniqueIndex:idx_place_notification_user"`
	UserId    string         `json:"user_id" gorm:"not null;uniqueIndex:idx_place_notification_user"`
	FCM       string         `json:"fcm"`
	Enabled   bool           `json:"enabled" gorm:"not null"`
	Places    pq.StringArray `json:"places" gorm:"type:text[];not null"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type MissingLocations struct {
	DeviceId string  `json:"device_id"`
	Place    string  `json:"place"`
	UserLat  float64 `json:"lat"`
	UserLng  float64 `json:"long"`
}

type BroadcastNotificationRequests struct {
	ID               string `json:"id" gorm:"primary_key"`
	UserType         string `json:"user_type" gorm:"not null"`
	Title            string `json:"title"`
	Message          string `json:"message"`
	NotificationType string `json:"notification_request"`
	Processed        bool   `json:"processed"`
	Data             string `json:"data"`
	// ScheduledAt holds the message back until then, empty means send now
	ScheduledAt *time.Time `json:"scheduled_at"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type AnnouncementRequests struct {
	ID        string `json:"id" gorm:"primary_key"`
	Title     string `json:"title"`
	Message   string `json:"message"`
	Type      string `json:"type"`
	Link      string `json:"link"`
	Processed bool   `json:"processed"`
	// ScheduledAt keeps it off the public list until then, empty means now
	ScheduledAt *time.Time `json:"scheduled_at"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type RideRequest struct {
	ID                   string    `json:"id" gorm:"primary_key"`
	StartDatetime        string    `json:"start_datetime" gorm:"not null"`
	EstimatedEndDatetime string    `json:"estimated_end_datetime" gorm:"not null"`
	NumberOfSeats        int       `json:"number_of_seats" gorm:"not null"`
	StartLocation        string    `json:"start_location" gorm:"not null"`
	EndLocation          string    `json:"end_location" gorm:"not null"`
	RouteDetails         string    `json:"route_details"`
	ContactNumber        string    `json:"contact_number" gorm:"not null;default:'N/A'"`
	IsActive             bool      `json:"is_active" gorm:"not null"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// PlatformOverview is the whole product counted in one query, the numbers an admin
// wants on the first screen before drilling into anything.
type PlatformOverview struct {
	TotalDrivers        int64 `json:"total_drivers"`
	ActiveDrivers       int64 `json:"active_drivers"`
	TotalPassengers     int64 `json:"total_passengers"`
	ActivePassengers    int64 `json:"active_passengers"`
	TotalVehicles       int64 `json:"total_vehicles"`
	SeatedVehicles      int64 `json:"seated_vehicles"`
	TotalRides          int64 `json:"total_rides"`
	ActiveRides         int64 `json:"active_rides"`
	TotalServices       int64 `json:"total_services"`
	ActiveServices      int64 `json:"active_services"`
	TotalShifts         int64 `json:"total_shifts"`
	ActiveShifts        int64 `json:"active_shifts"`
	TotalAdvertisements int64 `json:"total_advertisements"`
	OpenShiftRequests   int64 `json:"open_shift_requests"`
	PendingJoinRequests int64 `json:"pending_join_requests"`
}

////////////////////////////// PICK & DROP //////////////////////////////

// PickDropService is the organisation a driver runs once they enable Pick & Drop.
// It has exactly one owner, the driver who enabled it, and nobody else manages it.
// It is never deleted, disabling it keeps its members, vehicles and shift history.
type PickDropService struct {
	ID            string `json:"id" gorm:"primary_key"`
	Name          string `json:"name" gorm:"not null"`
	Description   string `json:"description"`
	OwnerDriverID string `json:"owner_driver_id" gorm:"index;not null"`
	Status        string `json:"status" gorm:"index;not null"`
	// the short code of the service's share link. It is the service's for good, it
	// stops opening anything only while the owner is not offering the service.
	ShareCode  string     `json:"share_code"`
	DisabledAt *time.Time `json:"disabled_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// PickDropDriver is one request of a driver to join a service. A row is never
// reused: asking again after leaving writes a new row, so when somebody joined and
// left stays answerable. A partial unique index allows one open row per driver.
type PickDropDriver struct {
	ID        string `json:"id" gorm:"primary_key"`
	ServiceID string `json:"service_id" gorm:"index;not null"`
	DriverID  string `json:"driver_id" gorm:"index;not null"`
	// driver can drive the service's shifts, vehicles belongs only through the
	// vehicles they brought and is never put behind the wheel of a shift
	JoinType    string     `json:"join_type" gorm:"not null;default:'driver'"`
	Status      string     `json:"status" gorm:"index;not null"`
	RequestedAt time.Time  `json:"requested_at" gorm:"not null"`
	DecidedBy   string     `json:"decided_by"`
	DecidedAt   *time.Time `json:"decided_at"`
	EndedBy     string     `json:"ended_by"`
	EndedAt     *time.Time `json:"ended_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// PickDropVehicle is a vehicle offered to a service. The owner's own vehicles are
// approved as they are added, a joining driver's vehicles wait for the owner.
type PickDropVehicle struct {
	ID          string     `json:"id" gorm:"primary_key"`
	ServiceID   string     `json:"service_id" gorm:"index;not null"`
	VehicleID   string     `json:"vehicle_id" gorm:"index;not null"`
	DriverID    string     `json:"driver_id" gorm:"index;not null"`
	Status      string     `json:"status" gorm:"index;not null"`
	RequestedAt time.Time  `json:"requested_at" gorm:"not null"`
	DecidedBy   string     `json:"decided_by"`
	DecidedAt   *time.Time `json:"decided_at"`
	EndedBy     string     `json:"ended_by"`
	EndedAt     *time.Time `json:"ended_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// PickDropPassenger is one request of a passenger to join a service, kept after it
// is decided for the same reason as PickDropDriver.
type PickDropPassenger struct {
	ID          string     `json:"id" gorm:"primary_key"`
	ServiceID   string     `json:"service_id" gorm:"index;not null"`
	PassengerID string     `json:"passenger_id" gorm:"index;not null"`
	Status      string     `json:"status" gorm:"index;not null"`
	RequestedAt time.Time  `json:"requested_at" gorm:"not null"`
	DecidedBy   string     `json:"decided_by"`
	DecidedAt   *time.Time `json:"decided_at"`
	EndedBy     string     `json:"ended_by"`
	EndedAt     *time.Time `json:"ended_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// PassengerAvailability is one day of a passenger's standing weekly requirement.
type PassengerAvailability struct {
	ID          string    `json:"id" gorm:"primary_key"`
	PassengerID string    `json:"passenger_id" gorm:"uniqueIndex:idx_passenger_availability_day;not null"`
	DayOfWeek   int       `json:"day_of_week" gorm:"uniqueIndex:idx_passenger_availability_day;not null"`
	IsRequired  bool      `json:"is_required" gorm:"not null"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PassengerAvailabilityLocation is one place and time of a required day, in order.
type PassengerAvailabilityLocation struct {
	ID          string    `json:"id" gorm:"primary_key"`
	PassengerID string    `json:"passenger_id" gorm:"index;not null"`
	DayOfWeek   int       `json:"day_of_week" gorm:"not null"`
	Sequence    int       `json:"sequence" gorm:"not null"`
	Location    string    `json:"location" gorm:"not null"`
	Lat         float64   `json:"lat"`
	Lng         float64   `json:"lng"`
	Time        string    `json:"time" gorm:"not null"`
	CreatedAt   time.Time `json:"created_at"`
}

type DELPassengerAvailability struct {
	ID          string    `json:"id" gorm:"primary_key"`
	PassengerID string    `json:"passenger_id" gorm:"index;not null"`
	DayOfWeek   int       `json:"day_of_week"`
	IsRequired  bool      `json:"is_required"`
	DeletedBy   string    `json:"deleted_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type DELPassengerAvailabilityLocation struct {
	ID          string    `json:"id" gorm:"primary_key"`
	PassengerID string    `json:"passenger_id" gorm:"index;not null"`
	DayOfWeek   int       `json:"day_of_week"`
	Sequence    int       `json:"sequence"`
	Location    string    `json:"location"`
	Lat         float64   `json:"lat"`
	Lng         float64   `json:"lng"`
	Time        string    `json:"time"`
	CreatedAt   time.Time `json:"created_at"`
}

// PickDropAdvertisement is a public offer of a route by a service. The start, end and
// route points are kept lower cased exactly like a ride's, which is what lets the
// same trigram and array searches find them.
type PickDropAdvertisement struct {
	ID            string         `json:"id" gorm:"primary_key"`
	ServiceID     string         `json:"service_id" gorm:"index;not null"`
	Title         string         `json:"title" gorm:"not null"`
	Description   string         `json:"description"`
	Fare          float64        `json:"fare" gorm:"not null;default:0"`
	DaysOfWeek    pq.Int64Array  `json:"days_of_week" gorm:"type:integer[];not null"`
	StartTime     string         `json:"start_time" gorm:"not null"`
	EndTime       string         `json:"end_time" gorm:"not null"`
	StartLocation string         `json:"start_location" gorm:"not null"`
	EndLocation   string         `json:"end_location" gorm:"not null"`
	RoutePoints   pq.StringArray `json:"route_points" gorm:"type:text[]"`
	// the short code of the advertisement's share link, its own for good; it opens
	// only while the advertisement exists and its service is offered
	ShareCode string    `json:"share_code"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PickDropAdvertisementLocation struct {
	ID              string    `json:"id" gorm:"primary_key"`
	AdvertisementID string    `json:"advertisement_id" gorm:"index;not null"`
	Sequence        int       `json:"sequence" gorm:"not null"`
	Location        string    `json:"location" gorm:"not null"`
	Lat             float64   `json:"lat"`
	Lng             float64   `json:"lng"`
	Time            string    `json:"time" gorm:"not null"`
	CreatedAt       time.Time `json:"created_at"`
}

type DELPickDropAdvertisement struct {
	ID            string         `json:"id" gorm:"primary_key"`
	ServiceID     string         `json:"service_id" gorm:"index"`
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	Fare          float64        `json:"fare"`
	DaysOfWeek    pq.Int64Array  `json:"days_of_week" gorm:"type:integer[]"`
	StartTime     string         `json:"start_time"`
	EndTime       string         `json:"end_time"`
	StartLocation string         `json:"start_location"`
	EndLocation   string         `json:"end_location"`
	RoutePoints   pq.StringArray `json:"route_points" gorm:"type:text[]"`
	CreatedBy     string         `json:"created_by"`
	DeletedBy     string         `json:"deleted_by"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type DELPickDropAdvertisementLocation struct {
	ID              string    `json:"id" gorm:"primary_key"`
	AdvertisementID string    `json:"advertisement_id" gorm:"index"`
	Sequence        int       `json:"sequence"`
	Location        string    `json:"location"`
	Lat             float64   `json:"lat"`
	Lng             float64   `json:"lng"`
	Time            string    `json:"time"`
	CreatedAt       time.Time `json:"created_at"`
}

// PickDropServiceDetails is a service as a list shows it, with its size counted by
// subselects and the caller's own standing in it.
type PickDropServiceDetails struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	OwnerDriverID  string `json:"owner_driver_id"`
	OwnerName      string `json:"owner_name"`
	OwnerMobile    string `json:"owner_mobile"`
	Status         string `json:"status"`
	ShareCode      string `json:"share_code"`
	DriverCount    int64  `json:"driver_count"`
	VehicleCount   int64  `json:"vehicle_count"`
	PassengerCount int64  `json:"passenger_count"`
	// set only by the admin service listing, zero everywhere else
	ShiftCount int64     `json:"shift_count"`
	MyStatus   string    `json:"my_status"`
	CreatedAt  time.Time `json:"created_at"`
}

type PickDropDriverDetails struct {
	ID           string     `json:"id"`
	ServiceID    string     `json:"service_id"`
	DriverID     string     `json:"driver_id"`
	DriverName   string     `json:"driver_name"`
	DriverMobile string     `json:"driver_mobile"`
	Rating       string     `json:"rating"`
	JoinType     string     `json:"join_type"`
	Status       string     `json:"status"`
	RequestedAt  time.Time  `json:"requested_at"`
	DecidedAt    *time.Time `json:"decided_at"`
	EndedAt      *time.Time `json:"ended_at"`
}

type PickDropVehicleDetails struct {
	ID            string     `json:"id"`
	ServiceID     string     `json:"service_id"`
	VehicleID     string     `json:"vehicle_id"`
	VehicleNumber string     `json:"vehicle_number"`
	VehicleInfo   string     `json:"vehicle_info"`
	NumberOfSeats int        `json:"number_of_seats"`
	HasAC         bool       `json:"has_ac"`
	HasHeating    bool       `json:"has_heating"`
	DriverID      string     `json:"driver_id"`
	DriverName    string     `json:"driver_name"`
	DriverMobile  string     `json:"driver_mobile"`
	OwnerJoinType string     `json:"owner_join_type"`
	Status        string     `json:"status"`
	RequestedAt   time.Time  `json:"requested_at"`
	DecidedAt     *time.Time `json:"decided_at"`
	EndedAt       *time.Time `json:"ended_at"`
	ActiveShifts  int64      `json:"active_shifts"`
}

type PickDropPassengerDetails struct {
	ID              string     `json:"id"`
	ServiceID       string     `json:"service_id"`
	PassengerID     string     `json:"passenger_id"`
	PassengerName   string     `json:"passenger_name"`
	PassengerMobile string     `json:"passenger_mobile"`
	Gender          string     `json:"gender"`
	Status          string     `json:"status"`
	RequestedAt     time.Time  `json:"requested_at"`
	DecidedAt       *time.Time `json:"decided_at"`
	EndedAt         *time.Time `json:"ended_at"`
	ActiveShifts    int64      `json:"active_shifts"`
}

// AvailableDriverDetails is somebody the owner can put behind the wheel of a shift:
// the owner themselves or an approved driver of the service.
type AvailableDriverDetails struct {
	DriverID     string     `json:"driver_id"`
	DriverName   string     `json:"driver_name"`
	DriverMobile string     `json:"driver_mobile"`
	Rating       string     `json:"rating"`
	IsOwner      bool       `json:"is_owner"`
	JoinedAt     *time.Time `json:"joined_at"`
	ActiveShifts int64      `json:"active_shifts"`
}

type AdvertisementDetails struct {
	ID            string        `json:"id"`
	ServiceID     string        `json:"service_id"`
	ServiceName   string        `json:"service_name"`
	OwnerDriverID string        `json:"owner_driver_id"`
	OwnerName     string        `json:"owner_name"`
	OwnerMobile   string        `json:"owner_mobile"`
	Title         string        `json:"title"`
	Description   string        `json:"description"`
	Fare          float64       `json:"fare"`
	DaysOfWeek    pq.Int64Array `json:"days_of_week" gorm:"type:integer[]"`
	StartTime     string        `json:"start_time"`
	EndTime       string        `json:"end_time"`
	VehicleCount  int64         `json:"vehicle_count"`
	ShareCode     string        `json:"share_code"`
	CreatedAt     time.Time     `json:"created_at"`
}

////////////////////////////// FEES AND PAYMENTS //////////////////////////////

// PickDropPassengerFee is the monthly fee an owner expects from one passenger, from
// FromMonth (YYYY-MM) on until a later row of the same passenger takes over. Setting
// a fee again from the same month replaces it, an amount of zero means no fee from
// that month on, and a change never rewrites the fee of a month before it.
type PickDropPassengerFee struct {
	ID          string    `json:"id" gorm:"primary_key"`
	ServiceID   string    `json:"service_id" gorm:"uniqueIndex:idx_pick_drop_passenger_fee_month;not null"`
	PassengerID string    `json:"passenger_id" gorm:"uniqueIndex:idx_pick_drop_passenger_fee_month;not null"`
	FromMonth   string    `json:"from_month" gorm:"uniqueIndex:idx_pick_drop_passenger_fee_month;not null"`
	Amount      int64     `json:"amount" gorm:"not null"`
	SetBy       string    `json:"set_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PickDropFeePayment is one payment toward a passenger's fee for a month, made
// outside the app and written down in it. A passenger's own record starts claimed and
// they can never change it, paying in installments is one row per installment. The
// owner confirms a claim, or disputes it when the money never came; a disputed one
// can still be confirmed later, a confirmed one is final. A payment the owner records
// themselves is confirmed from the start. RecordedBy is whoever wrote it down, the
// parent when they pay for a sub account.
type PickDropFeePayment struct {
	ID           string     `json:"id" gorm:"primary_key"`
	ServiceID    string     `json:"service_id" gorm:"index:idx_pick_drop_fee_payment_month,priority:1;not null"`
	Month        string     `json:"month" gorm:"index:idx_pick_drop_fee_payment_month,priority:2;not null"`
	PassengerID  string     `json:"passenger_id" gorm:"index;not null"`
	Amount       int64      `json:"amount" gorm:"not null"`
	PaidAt       time.Time  `json:"paid_at" gorm:"not null"`
	Note         string     `json:"note"`
	Status       string     `json:"status" gorm:"not null"`
	RecordedBy   string     `json:"recorded_by" gorm:"not null"`
	RecorderRole string     `json:"recorder_role" gorm:"not null"`
	DecidedBy    string     `json:"decided_by"`
	DecidedAt    *time.Time `json:"decided_at"`
	DecisionNote string     `json:"decision_note"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// PickDropDriverPayment is a payment the owner of a service made to one of its
// drivers and wrote down, on the date it was made. It belongs to no month. The driver
// says whether it reached them: not received can still turn into received later,
// received is final.
type PickDropDriverPayment struct {
	ID                  string     `json:"id" gorm:"primary_key"`
	ServiceID           string     `json:"service_id" gorm:"index:idx_pick_drop_driver_payment_paid,priority:1;not null"`
	DriverID            string     `json:"driver_id" gorm:"index;not null"`
	Amount              int64      `json:"amount" gorm:"not null"`
	PaidAt              time.Time  `json:"paid_at" gorm:"index:idx_pick_drop_driver_payment_paid,priority:2;not null"`
	Note                string     `json:"note"`
	RecordedBy          string     `json:"recorded_by" gorm:"not null"`
	Acknowledgement     string     `json:"acknowledgement" gorm:"not null;default:'pending'"`
	AcknowledgedAt      *time.Time `json:"acknowledged_at"`
	AcknowledgementNote string     `json:"acknowledgement_note"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// FeeRosterDetails is one passenger's month as the owner's monthly list reads it: the
// fee in force that month and what was paid toward it, split by where each payment
// stands. A passenger deleted since keeps their archived name.
type FeeRosterDetails struct {
	PassengerID     string     `json:"passenger_id"`
	PassengerName   string     `json:"passenger_name"`
	PassengerMobile string     `json:"passenger_mobile"`
	IsDeleted       bool       `json:"is_deleted"`
	Fee             int64      `json:"fee"`
	ConfirmedAmount int64      `json:"confirmed_amount"`
	ClaimedAmount   int64      `json:"claimed_amount"`
	DisputedAmount  int64      `json:"disputed_amount"`
	AwaitingCount   int64      `json:"awaiting_count"`
	LastPaidAt      *time.Time `json:"last_paid_at"`
	Status          string     `json:"status"`
}

// FeePaymentDetails is one fee payment with the name of whoever wrote it down.
type FeePaymentDetails struct {
	ID           string     `json:"id"`
	ServiceID    string     `json:"service_id"`
	Month        string     `json:"month"`
	PassengerID  string     `json:"passenger_id"`
	Amount       int64      `json:"amount"`
	PaidAt       time.Time  `json:"paid_at"`
	Note         string     `json:"note"`
	Status       string     `json:"status"`
	RecordedBy   string     `json:"recorded_by"`
	RecorderRole string     `json:"recorder_role"`
	RecorderName string     `json:"recorder_name"`
	DecidedAt    *time.Time `json:"decided_at"`
	DecisionNote string     `json:"decision_note"`
	CreatedAt    time.Time  `json:"created_at"`
}

// DriverPaymentDetails is one driver payment with the service and the driver named.
type DriverPaymentDetails struct {
	ID                  string     `json:"id"`
	ServiceID           string     `json:"service_id"`
	ServiceName         string     `json:"service_name"`
	DriverID            string     `json:"driver_id"`
	DriverName          string     `json:"driver_name"`
	DriverMobile        string     `json:"driver_mobile"`
	Amount              int64      `json:"amount"`
	PaidAt              time.Time  `json:"paid_at"`
	Note                string     `json:"note"`
	Acknowledgement     string     `json:"acknowledgement"`
	AcknowledgedAt      *time.Time `json:"acknowledged_at"`
	AcknowledgementNote string     `json:"acknowledgement_note"`
	CreatedAt           time.Time  `json:"created_at"`
}

////////////////////////////// SHIFTS //////////////////////////////

// ShiftRequest is a passenger's recurring requirement put out for owners to find,
// the pick & drop counterpart of a ride request. A request addressed to one
// service is only shown to that service's owner.
type ShiftRequest struct {
	ID            string         `json:"id" gorm:"primary_key"`
	PassengerID   string         `json:"passenger_id" gorm:"index;not null"`
	ServiceID     string         `json:"service_id" gorm:"index"`
	ContactNumber string         `json:"contact_number" gorm:"not null"`
	Note          string         `json:"note"`
	DaysOfWeek    pq.Int64Array  `json:"days_of_week" gorm:"type:integer[];not null"`
	StartTime     string         `json:"start_time" gorm:"not null"`
	EndTime       string         `json:"end_time" gorm:"not null"`
	StartLocation string         `json:"start_location" gorm:"not null"`
	EndLocation   string         `json:"end_location" gorm:"not null"`
	RoutePoints   pq.StringArray `json:"route_points" gorm:"type:text[]"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type ShiftRequestLocation struct {
	ID             string    `json:"id" gorm:"primary_key"`
	ShiftRequestID string    `json:"shift_request_id" gorm:"index;not null"`
	Sequence       int       `json:"sequence" gorm:"not null"`
	Location       string    `json:"location" gorm:"not null"`
	Lat            float64   `json:"lat"`
	Lng            float64   `json:"lng"`
	Time           string    `json:"time" gorm:"not null"`
	CreatedAt      time.Time `json:"created_at"`
}

type DELShiftRequest struct {
	ID            string         `json:"id" gorm:"primary_key"`
	PassengerID   string         `json:"passenger_id" gorm:"index"`
	ServiceID     string         `json:"service_id"`
	ContactNumber string         `json:"contact_number"`
	Note          string         `json:"note"`
	DaysOfWeek    pq.Int64Array  `json:"days_of_week" gorm:"type:integer[]"`
	StartTime     string         `json:"start_time"`
	EndTime       string         `json:"end_time"`
	StartLocation string         `json:"start_location"`
	EndLocation   string         `json:"end_location"`
	RoutePoints   pq.StringArray `json:"route_points" gorm:"type:text[]"`
	DeletedBy     string         `json:"deleted_by"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type DELShiftRequestLocation struct {
	ID             string    `json:"id" gorm:"primary_key"`
	ShiftRequestID string    `json:"shift_request_id" gorm:"index"`
	Sequence       int       `json:"sequence"`
	Location       string    `json:"location"`
	Lat            float64   `json:"lat"`
	Lng            float64   `json:"lng"`
	Time           string    `json:"time"`
	CreatedAt      time.Time `json:"created_at"`
}

// Shift is the transportation assignment itself. It is ONE row however many days
// it runs: it recurs on its days of the week between its start date and its
// optional end date, from the time of its first location to the time of its last.
// OccupiedSeats is kept in step with the active shift passengers inside the same
// transaction and a CHECK constraint refuses it ever passing SeatCapacity.
type Shift struct {
	ID            string        `json:"id" gorm:"primary_key"`
	ServiceID     string        `json:"service_id" gorm:"index;not null"`
	Name          string        `json:"name"`
	DriverID      string        `json:"driver_id" gorm:"index;not null"`
	VehicleID     string        `json:"vehicle_id" gorm:"index;not null"`
	DaysOfWeek    pq.Int64Array `json:"days_of_week" gorm:"type:integer[];not null"`
	StartDate     string        `json:"start_date" gorm:"not null"`
	EndDate       string        `json:"end_date" gorm:"not null;default:''"`
	StartTime     string        `json:"start_time" gorm:"not null"`
	EndTime       string        `json:"end_time" gorm:"not null"`
	SeatCapacity  int           `json:"seat_capacity" gorm:"not null"`
	OccupiedSeats int           `json:"occupied_seats" gorm:"not null;default:0"`
	Status        string        `json:"status" gorm:"index;not null"`
	// a term shift is a long running one, monthly or whatever the owner sets: it always
	// has an end date, its owner is told as the end nears and can extend it, and
	// passengers of the service may ask to join it. EndingNoticeFor is the end date the
	// owner was last warned about, so an extension re-arms the warning.
	Term            bool   `json:"term" gorm:"not null;default:false"`
	EndingNoticeFor string `json:"ending_notice_for" gorm:"not null;default:''"`
	// the shift this one is the way back for, set when an owner builds both together.
	// It is only a link: the two shifts are edited, ended and deleted on their own.
	ReturnOfShiftID string    `json:"return_of_shift_id" gorm:"not null;default:''"`
	CreatedBy       string    `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// ShiftLocation is one stop of a shift's route, in the order it is driven.
type ShiftLocation struct {
	ID        string    `json:"id" gorm:"primary_key"`
	ShiftID   string    `json:"shift_id" gorm:"index;not null"`
	Sequence  int       `json:"sequence" gorm:"not null"`
	Location  string    `json:"location" gorm:"not null"`
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	Time      string    `json:"time" gorm:"not null"`
	CreatedAt time.Time `json:"created_at"`
}

// ShiftPassenger is a passenger's place on a shift. Removing somebody marks the row
// removed rather than deleting it, so the row itself is the record of when they
// were added and taken off, and a replacement passenger always gets a row of their
// own that no earlier attendance can ever be attached to.
type ShiftPassenger struct {
	ID               string     `json:"id" gorm:"primary_key"`
	ShiftID          string     `json:"shift_id" gorm:"index;not null"`
	ServiceID        string     `json:"service_id" gorm:"index;not null"`
	PassengerID      string     `json:"passenger_id" gorm:"index;not null"`
	LocationSequence int        `json:"location_sequence" gorm:"not null"`
	Status           string     `json:"status" gorm:"index;not null"`
	AddedBy          string     `json:"added_by"`
	AddedAt          time.Time  `json:"added_at" gorm:"not null"`
	RemovedBy        string     `json:"removed_by"`
	RemovedAt        *time.Time `json:"removed_at"`
	RemovalReason    string     `json:"removal_reason"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// ShiftJoinRequest is a passenger of the service asking for a seat on a term shift, at
// one of the stops of its route. The owner decides it. Like the service join
// requests it is never reused: asking again after a refusal writes a new row.
type ShiftJoinRequest struct {
	ID               string     `json:"id" gorm:"primary_key"`
	ShiftID          string     `json:"shift_id" gorm:"index;not null"`
	ServiceID        string     `json:"service_id" gorm:"index;not null"`
	PassengerID      string     `json:"passenger_id" gorm:"index;not null"`
	LocationSequence int        `json:"location_sequence" gorm:"not null"`
	Note             string     `json:"note"`
	Status           string     `json:"status" gorm:"index;not null"`
	RequestedAt      time.Time  `json:"requested_at" gorm:"not null"`
	DecidedBy        string     `json:"decided_by"`
	DecidedAt        *time.Time `json:"decided_at"`
	DecisionNote     string     `json:"decision_note"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// ShiftOccurrence is one day a shift actually runs, a trip. It is written ahead of the
// day by the scheduler, and it freezes who drove, in which vehicle, along which route,
// so a later edit of the shift never rewrites a trip that already happened. The
// reminder claim lives on the row, which is what makes the reminder safe to retry.
//
// The driver moves it along: scheduled until they start it, in transit while they
// mark its stops in order, completed at its last stop. ReachedSequence is the last
// stop they marked. A trip still open well after its end time is closed by the
// scheduler, missed when it was never started and auto completed when it was.
type ShiftOccurrence struct {
	ID               string     `json:"id" gorm:"primary_key"`
	ShiftID          string     `json:"shift_id" gorm:"uniqueIndex:idx_shift_occurrence_date;not null"`
	ServiceID        string     `json:"service_id" gorm:"index;not null"`
	OccurrenceDate   string     `json:"occurrence_date" gorm:"uniqueIndex:idx_shift_occurrence_date;not null"`
	StartTime        string     `json:"start_time" gorm:"not null"`
	EndTime          string     `json:"end_time" gorm:"not null"`
	StartsAt         string     `json:"starts_at" gorm:"index;not null"`
	EndsAt           string     `json:"ends_at" gorm:"not null"`
	DriverID         string     `json:"driver_id" gorm:"index;not null"`
	VehicleID        string     `json:"vehicle_id" gorm:"not null"`
	ShiftName        string     `json:"shift_name"`
	ServiceName      string     `json:"service_name"`
	DriverName       string     `json:"driver_name"`
	DriverMobile     string     `json:"driver_mobile"`
	VehicleNumber    string     `json:"vehicle_number"`
	Route            string     `json:"route"`
	Status           string     `json:"status" gorm:"index;not null"`
	StartedAt        *time.Time `json:"started_at"`
	CompletedAt      *time.Time `json:"completed_at"`
	AutoCompleted    bool       `json:"auto_completed" gorm:"not null;default:false"`
	ReachedSequence  int        `json:"reached_sequence" gorm:"not null;default:0"`
	DriverReminderAt *time.Time `json:"driver_reminder_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// ShiftOccurrenceStop is one stop of a trip the driver has got past: reached when they
// marked it, skipped when they went on to a later stop and nobody was travelling from
// this one that day. A stop with no row is still ahead of them.
type ShiftOccurrenceStop struct {
	ID           string    `json:"id" gorm:"primary_key"`
	OccurrenceID string    `json:"occurrence_id" gorm:"uniqueIndex:idx_occurrence_stop;not null"`
	ShiftID      string    `json:"shift_id" gorm:"index;not null"`
	Sequence     int       `json:"sequence" gorm:"uniqueIndex:idx_occurrence_stop;not null"`
	Location     string    `json:"location"`
	Status       string    `json:"status" gorm:"not null"`
	ReachedAt    time.Time `json:"reached_at" gorm:"not null"`
	CreatedAt    time.Time `json:"created_at"`
}

// ShiftAttendance is one passenger on one occurrence. Present is the default, so
// the row starts present and a passenger, or the driver of that trip, marks it absent.
// MarkedBy says which of them changed it last, empty while nobody has. It belongs to
// the shift, the passenger and the date, never to the seat, so nobody inherits it.
type ShiftAttendance struct {
	ID               string     `json:"id" gorm:"primary_key"`
	OccurrenceID     string     `json:"occurrence_id" gorm:"uniqueIndex:idx_shift_attendance_passenger;not null"`
	ShiftID          string     `json:"shift_id" gorm:"index;not null"`
	PassengerID      string     `json:"passenger_id" gorm:"uniqueIndex:idx_shift_attendance_passenger;index;not null"`
	OccurrenceDate   string     `json:"occurrence_date" gorm:"not null"`
	LocationSequence int        `json:"location_sequence"`
	Location         string     `json:"location"`
	LocationTime     string     `json:"location_time"`
	Status           string     `json:"status" gorm:"not null"`
	MarkedAt         *time.Time `json:"marked_at"`
	MarkedBy         string     `json:"marked_by" gorm:"not null;default:''"`
	ReminderAt       *time.Time `json:"reminder_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// ShiftAnnouncement is something the owner or the driver of a shift told everybody on
// it. It is kept, and shown with the shift, so a passenger who missed the push can
// still read it. AuthorRole is owner or driver, the owner when one person is both.
type ShiftAnnouncement struct {
	ID         string    `json:"id" gorm:"primary_key"`
	ShiftID    string    `json:"shift_id" gorm:"index:idx_shift_announcement_time,priority:1;not null"`
	ServiceID  string    `json:"service_id" gorm:"index;not null"`
	AuthorID   string    `json:"author_id" gorm:"index;not null"`
	AuthorRole string    `json:"author_role" gorm:"not null"`
	Message    string    `json:"message" gorm:"not null"`
	Recipients int       `json:"recipients"`
	CreatedAt  time.Time `json:"created_at" gorm:"index:idx_shift_announcement_time,priority:2"`
}

// ShiftAnnouncementDetails is an announcement with the name of who made it.
type ShiftAnnouncementDetails struct {
	ID         string    `json:"id"`
	ShiftID    string    `json:"shift_id"`
	Message    string    `json:"message"`
	AuthorID   string    `json:"author_id"`
	AuthorName string    `json:"author_name"`
	AuthorRole string    `json:"author_role"`
	CreatedAt  time.Time `json:"created_at"`
}

// DELShift keeps a deleted shift. The original row is hard deleted, the same
// archive then delete pattern rides already follow.
type DELShift struct {
	ID              string        `json:"id" gorm:"primary_key"`
	ServiceID       string        `json:"service_id" gorm:"index"`
	Name            string        `json:"name"`
	DriverID        string        `json:"driver_id"`
	VehicleID       string        `json:"vehicle_id"`
	DaysOfWeek      pq.Int64Array `json:"days_of_week" gorm:"type:integer[]"`
	StartDate       string        `json:"start_date"`
	EndDate         string        `json:"end_date"`
	StartTime       string        `json:"start_time"`
	EndTime         string        `json:"end_time"`
	SeatCapacity    int           `json:"seat_capacity"`
	OccupiedSeats   int           `json:"occupied_seats"`
	Status          string        `json:"status"`
	ReturnOfShiftID string        `json:"return_of_shift_id"`
	CreatedBy       string        `json:"created_by"`
	DeletedBy       string        `json:"deleted_by"`
	DeletedAt       time.Time     `json:"deleted_at"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

type DELShiftLocation struct {
	ID        string    `json:"id" gorm:"primary_key"`
	ShiftID   string    `json:"shift_id" gorm:"index"`
	Sequence  int       `json:"sequence"`
	Location  string    `json:"location"`
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	Time      string    `json:"time"`
	CreatedAt time.Time `json:"created_at"`
}

// ShiftDetails is the joined read projection of a shift with its service, driver
// and vehicle.
type ShiftDetails struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ServiceID     string `json:"service_id"`
	ServiceName   string `json:"service_name"`
	OwnerDriverID string `json:"owner_driver_id"`
	DriverID      string `json:"driver_id"`
	DriverName    string `json:"driver_name"`
	DriverMobile  string `json:"driver_mobile"`
	// the driver can no longer drive: their account or their driver role was switched
	// off, an admin suspension most often. Only the shift service selects it.
	DriverSuspended bool   `json:"driver_suspended"`
	VehicleID       string `json:"vehicle_id"`
	VehicleNumber   string `json:"vehicle_number"`
	VehicleInfo     string `json:"vehicle_info"`
	// the driver who brought the vehicle, who is not always the one driving it
	VehicleOwnerID   string        `json:"vehicle_owner_id"`
	VehicleOwnerName string        `json:"vehicle_owner_name"`
	DaysOfWeek       pq.Int64Array `json:"days_of_week" gorm:"type:integer[]"`
	StartDate        string        `json:"start_date"`
	EndDate          string        `json:"end_date"`
	StartTime        string        `json:"start_time"`
	EndTime          string        `json:"end_time"`
	SeatCapacity     int           `json:"seat_capacity"`
	OccupiedSeats    int           `json:"occupied_seats"`
	Status           string        `json:"status"`
	Term             bool          `json:"term"`
	ReturnOfShiftID  string        `json:"return_of_shift_id"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// ShiftJoinRequestDetails is a join request with who asked, for which shift and which
// stop, and how full the shift is.
type ShiftJoinRequestDetails struct {
	ID               string     `json:"id"`
	ShiftID          string     `json:"shift_id"`
	ShiftName        string     `json:"shift_name"`
	ShiftStatus      string     `json:"shift_status"`
	ServiceID        string     `json:"service_id"`
	ServiceName      string     `json:"service_name"`
	PassengerID      string     `json:"passenger_id"`
	PassengerName    string     `json:"passenger_name"`
	PassengerMobile  string     `json:"passenger_mobile"`
	LocationSequence int        `json:"location_sequence"`
	Location         string     `json:"location"`
	LocationTime     string     `json:"location_time"`
	Note             string     `json:"note"`
	Status           string     `json:"status"`
	SeatCapacity     int        `json:"seat_capacity"`
	OccupiedSeats    int        `json:"occupied_seats"`
	RequestedAt      time.Time  `json:"requested_at"`
	DecidedAt        *time.Time `json:"decided_at"`
	DecisionNote     string     `json:"decision_note"`
}

type ShiftPassengerDetails struct {
	ID               string    `json:"id"`
	ShiftID          string    `json:"shift_id"`
	PassengerID      string    `json:"passenger_id"`
	PassengerName    string    `json:"passenger_name"`
	PassengerMobile  string    `json:"passenger_mobile"`
	LocationSequence int       `json:"location_sequence"`
	Status           string    `json:"status"`
	AddedAt          time.Time `json:"added_at"`
}

// ShiftHistoryDetails is a shift as the owner's history shows it, live or deleted.
type ShiftHistoryDetails struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	DriverName    string        `json:"driver_name"`
	VehicleNumber string        `json:"vehicle_number"`
	DaysOfWeek    pq.Int64Array `json:"days_of_week" gorm:"type:integer[]"`
	StartDate     string        `json:"start_date"`
	EndDate       string        `json:"end_date"`
	StartTime     string        `json:"start_time"`
	EndTime       string        `json:"end_time"`
	Status        string        `json:"status"`
	CreatedAt     time.Time     `json:"created_at"`
	DeletedAt     *time.Time    `json:"deleted_at"`
}

// ShiftParticipationDetails is one stint of one passenger on one shift, the unit of
// the owner's passenger history.
type ShiftParticipationDetails struct {
	ID               string     `json:"id"`
	ShiftID          string     `json:"shift_id"`
	ShiftName        string     `json:"shift_name"`
	ShiftStatus      string     `json:"shift_status"`
	PassengerID      string     `json:"passenger_id"`
	PassengerName    string     `json:"passenger_name"`
	PassengerMobile  string     `json:"passenger_mobile"`
	LocationSequence int        `json:"location_sequence"`
	Status           string     `json:"status"`
	RemovalReason    string     `json:"removal_reason"`
	JoinedServiceAt  *time.Time `json:"joined_service_at"`
	AddedAt          time.Time  `json:"added_at"`
	RemovedAt        *time.Time `json:"removed_at"`
	TripsPresent     int64      `json:"trips_present"`
	TripsAbsent      int64      `json:"trips_absent"`
}

// ShiftTripDetails is one trip as the trip lists show it, read from the frozen
// occurrence with its attendance counted. NextSequence is the next stop somebody
// travels from, empty when nobody is left. The passenger's own columns are only
// filled on a passenger's list.
type ShiftTripDetails struct {
	ID              string     `json:"id"`
	ShiftID         string     `json:"shift_id"`
	ServiceID       string     `json:"service_id"`
	ShiftName       string     `json:"shift_name"`
	ServiceName     string     `json:"service_name"`
	OccurrenceDate  string     `json:"occurrence_date"`
	StartTime       string     `json:"start_time"`
	EndTime         string     `json:"end_time"`
	DriverID        string     `json:"driver_id"`
	DriverName      string     `json:"driver_name"`
	DriverMobile    string     `json:"driver_mobile"`
	VehicleNumber   string     `json:"vehicle_number"`
	Route           string     `json:"route"`
	Status          string     `json:"status"`
	StartedAt       *time.Time `json:"started_at"`
	CompletedAt     *time.Time `json:"completed_at"`
	AutoCompleted   bool       `json:"auto_completed"`
	ReachedSequence int        `json:"reached_sequence"`
	NextSequence    *int       `json:"next_sequence"`
	PresentCount    int64      `json:"present_count"`
	AbsentCount     int64      `json:"absent_count"`

	LocationSequence int    `json:"location_sequence"`
	Location         string `json:"location"`
	LocationTime     string `json:"location_time"`
	Attendance       string `json:"attendance"`
	MyRating         int    `json:"my_rating"`
}

type ShiftAttendanceDetails struct {
	PassengerID      string     `json:"passenger_id"`
	PassengerName    string     `json:"passenger_name"`
	PassengerMobile  string     `json:"passenger_mobile"`
	LocationSequence int        `json:"location_sequence"`
	Location         string     `json:"location"`
	LocationTime     string     `json:"location_time"`
	Status           string     `json:"status"`
	MarkedAt         *time.Time `json:"marked_at"`
	MarkedBy         string     `json:"marked_by"`
}

type ShiftRequestDetails struct {
	ID            string        `json:"id"`
	PassengerID   string        `json:"passenger_id"`
	PassengerName string        `json:"passenger_name"`
	ServiceID     string        `json:"service_id"`
	ServiceName   string        `json:"service_name"`
	ContactNumber string        `json:"contact_number"`
	Note          string        `json:"note"`
	DaysOfWeek    pq.Int64Array `json:"days_of_week" gorm:"type:integer[]"`
	StartTime     string        `json:"start_time"`
	EndTime       string        `json:"end_time"`
	CreatedAt     time.Time     `json:"created_at"`
}

////////////////////////////// CHAT //////////////////////////////

// ChatGroup is a conversation the owner of a Pick & Drop service runs for some of its
// people. The owner is in every group of their service without a member row. A group
// is never removed from the table, deleting it only marks it.
type ChatGroup struct {
	ID          string `json:"id" gorm:"primary_key"`
	ServiceID   string `json:"service_id" gorm:"index;not null"`
	Name        string `json:"name" gorm:"not null"`
	Description string `json:"description"`
	Status      string `json:"status" gorm:"not null"`
	CreatedBy   string `json:"created_by" gorm:"not null"`
	// set on the chat of one carpool ride, which has no service and no member rows:
	// its driver and whoever holds a seat on the ride are in it. It lasts as long as the
	// ride does, then moves to the del_chat_* tables.
	RideID string `json:"ride_id" gorm:"not null;default:''"`
	// set with RideID on the one to one chat of a passenger who has not booked with the
	// ride's driver (created_by): one per passenger per ride. Empty on a ride's own chat.
	PassengerID string `json:"passenger_id" gorm:"not null;default:''"`
	// when the driver stopped taking this passenger's messages
	BlockedAt *time.Time `json:"blocked_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// DELChatGroup, DELChatMessage and DELChatRead are what a ride's chat becomes when the
// ride ends or is cancelled: the same rows, kept out of the live tables. Nothing reads
// them back, they are there for support and disputes.
type DELChatGroup struct {
	ID          string     `json:"id" gorm:"primary_key"`
	ServiceID   string     `json:"service_id"`
	RideID      string     `json:"ride_id" gorm:"index"`
	PassengerID string     `json:"passenger_id" gorm:"not null;default:''"`
	BlockedAt   *time.Time `json:"blocked_at"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	// ended when the ride ran its course, cancelled when it was deleted
	ArchiveReason string    `json:"archive_reason"`
	ArchivedAt    time.Time `json:"archived_at"`
}

type DELChatMessage struct {
	ID              string     `json:"id" gorm:"primary_key"`
	Seq             int64      `json:"seq"`
	GroupID         string     `json:"group_id" gorm:"index"`
	SenderID        string     `json:"sender_id"`
	Kind            string     `json:"kind"`
	Body            string     `json:"body"`
	PollID          string     `json:"poll_id"`
	Data            string     `json:"data"`
	ClientMessageID string     `json:"client_message_id"`
	DeletedBy       string     `json:"deleted_by"`
	DeletedAt       *time.Time `json:"deleted_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

type DELChatRead struct {
	GroupID   string    `json:"group_id" gorm:"primaryKey"`
	UserID    string    `json:"user_id" gorm:"primaryKey"`
	ReadSeq   int64     `json:"read_seq"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChatGroupMember is one passenger or driver of the service in a group, or asking to
// be. A row is never reused, coming back after leaving writes a new one, and a partial
// unique index allows one open row per person and group.
type ChatGroupMember struct {
	ID      string `json:"id" gorm:"primary_key"`
	GroupID string `json:"group_id" gorm:"index;not null"`
	UserID  string `json:"user_id" gorm:"index;not null"`
	// the side of the service they are in the group as, passenger or driver
	Role        string     `json:"role" gorm:"not null"`
	Status      string     `json:"status" gorm:"not null"`
	RequestedAt time.Time  `json:"requested_at" gorm:"not null"`
	DecidedBy   string     `json:"decided_by"`
	DecidedAt   *time.Time `json:"decided_at"`
	EndedBy     string     `json:"ended_by"`
	EndedAt     *time.Time `json:"ended_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ChatRead is how far somebody has read a group, which unread counts are worked out
// from.
type ChatRead struct {
	GroupID   string    `json:"group_id" gorm:"primaryKey"`
	UserID    string    `json:"user_id" gorm:"primaryKey"`
	ReadSeq   int64     `json:"read_seq" gorm:"not null"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChatMessage is one entry of a group's conversation: what somebody wrote, a poll, or
// something the system says about a shift. Seq is given by the database and only ever
// grows, it is what a client pages by and catches up from after being offline. The
// column is added by createPickDropConstraints: left to AutoMigrate a bigserial is
// altered again on the next boot, which postgres refuses.
type ChatMessage struct {
	ID      string `json:"id" gorm:"primary_key"`
	Seq     int64  `json:"seq" gorm:"->;-:migration"`
	GroupID string `json:"group_id" gorm:"index;not null"`
	// empty on a system message
	SenderID string `json:"sender_id" gorm:"not null"`
	Kind     string `json:"kind" gorm:"not null"`
	Body     string `json:"body"`
	PollID   string `json:"poll_id"`
	// what a system message is about, as a json object of strings
	Data string `json:"data"`
	// the id the sending app gave it, so sending again after a lost reply adds nothing
	ClientMessageID string     `json:"client_message_id"`
	DeletedBy       string     `json:"deleted_by"`
	DeletedAt       *time.Time `json:"deleted_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

// ChatPoll asks a group who travels from which stop, for one vehicle and optionally one
// driver. A shift can be built straight from it.
type ChatPoll struct {
	ID        string `json:"id" gorm:"primary_key"`
	GroupID   string `json:"group_id" gorm:"index;not null"`
	Question  string `json:"question" gorm:"not null"`
	VehicleID string `json:"vehicle_id" gorm:"not null"`
	// empty while the owner has not chosen one
	DriverID string     `json:"driver_id"`
	Status   string     `json:"status" gorm:"not null"`
	ClosesAt *time.Time `json:"closes_at"`
	ClosedAt *time.Time `json:"closed_at"`
	// the shift built from the poll, empty until one is
	ShiftID   string    `json:"shift_id"`
	CreatedBy string    `json:"created_by" gorm:"not null"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChatPollOption is one stop and time a passenger can pick.
type ChatPollOption struct {
	ID       string  `json:"id" gorm:"primary_key"`
	PollID   string  `json:"poll_id" gorm:"index;not null"`
	Position int     `json:"position" gorm:"not null"`
	Text     string  `json:"text" gorm:"not null"`
	Time     string  `json:"time" gorm:"not null"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
}

// ChatPollVote is the one stop a passenger picked in a poll.
type ChatPollVote struct {
	PollID    string    `json:"poll_id" gorm:"primaryKey"`
	UserID    string    `json:"user_id" gorm:"primaryKey"`
	OptionID  string    `json:"option_id" gorm:"not null"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChatPollTemplate is a poll an owner saved in a group to post again. Options is the
// json list of its stops and times.
type ChatPollTemplate struct {
	ID        string    `json:"id" gorm:"primary_key"`
	GroupID   string    `json:"group_id" gorm:"index;not null"`
	Name      string    `json:"name" gorm:"not null"`
	Question  string    `json:"question" gorm:"not null"`
	VehicleID string    `json:"vehicle_id"`
	DriverID  string    `json:"driver_id"`
	Options   string    `json:"options" gorm:"type:jsonb;not null;default:'[]'"`
	CreatedBy string    `json:"created_by" gorm:"not null"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChatGroupShift ties a shift to a group, which then hears the shift's trips.
type ChatGroupShift struct {
	GroupID   string    `json:"group_id" gorm:"primaryKey"`
	ShiftID   string    `json:"shift_id" gorm:"primaryKey;index"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// ChatRecipient is somebody who reads a group. ParentID is set on a sub account, which
// has no phone of its own.
type ChatRecipient struct {
	UserID   string `json:"user_id"`
	Role     string `json:"role"`
	ParentID string `json:"parent_id"`
}

// ChatVote is a vote that still counts, with the name of who cast it.
type ChatVote struct {
	UserID   string `json:"user_id"`
	UserName string `json:"user_name"`
	OptionID string `json:"option_id"`
}
