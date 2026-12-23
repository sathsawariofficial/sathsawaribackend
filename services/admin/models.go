package admin

import (
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"time"

	"github.com/lib/pq"
)

// PageMeta is what every list answers with beside its items: how many pages there are
// at the limit asked for, how many rows in all, and which page this is.
type PageMeta struct {
	TotalPages int   `json:"totalPages"`
	TotalCount int64 `json:"totalCount"`
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
}

type AdminLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type AdminLoginResponse struct {
	Token string     `json:"sessionId"`
	Admin AdminLogin `json:"admin"`
}

type AdminLogin struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Username    string   `json:"username"`
	Mobile      string   `json:"mobile"`
	Role        string   `json:"role"`
	Status      string   `json:"status"`
	Permissions []string `json:"permissions"`
	// the last time they signed in, left out of the sign in answer itself
	LastLoginAt *time.Time `json:"lastLoginAt,omitempty"`
}

// AdminDriverRow is one driver as the console lists them: the account read in its
// driver role, with the vehicles that hang off it.
type AdminDriverRow struct {
	postgress.UserAccount
	Vehicles []postgress.Vehicle
}

type DriverWithVehicle struct {
	ID            string    `json:"id"`
	UserId        string    `json:"userId"`
	DriverMobile  string    `json:"driverMobile"`
	DriverName    string    `json:"driverName"`
	Rating        string    `json:"rating"`
	NumberOfVotes string    `json:"numberOfVotes"`
	Verified      bool      `json:"verified"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"createdAt"`
	Vehicles      []Vehicle `json:"vehicles"`
}

type Vehicle struct {
	ID            string    `json:"id"`
	DriverId      string    `json:"driverId"`
	VehicleNumber string    `json:"vehicleNumber"`
	VehicleInfo   string    `json:"vehicleInfo"`
	Seats         int       `json:"seats"`
	Status        string    `json:"status"`
	Picture       string    `json:"picture"`
	CreatedAt     time.Time `json:"createdAt"`
}

// AdminVehicleItem is one vehicle as the console lists it. The owner is the driver who
// registered it, which is also the driver it belongs to until a shift lends it out.
type AdminVehicleItem struct {
	ID            string    `json:"id"`
	DriverId      string    `json:"driverId"`
	OwnerName     string    `json:"ownerName"`
	OwnerMobile   string    `json:"ownerMobile"`
	DriverName    string    `json:"driverName"`
	VehicleNumber string    `json:"vehicleNumber"`
	VehicleInfo   string    `json:"vehicleInfo"`
	Seats         int       `json:"seats"`
	HasAc         bool      `json:"hasAc"`
	HasHeating    bool      `json:"hasHeating"`
	Picture       string    `json:"picture"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// adminVehicleRow is what the vehicle list query reads before it is shaped
type adminVehicleRow struct {
	postgress.Vehicle
	OwnerName   string
	OwnerMobile string
}

type DriverFilter struct {
	Search   string
	Status   string // active, inactive or empty for both
	Verified string // true, false or empty for both
}

type VehicleFilter struct {
	Search   string
	Status   string
	DriverId string
}

type RideFilter struct {
	Search   string
	DriverId string
	From     string // YYYY-MM-DD
	To       string
	Status   string // active, completed, cancelled or empty for all
}

type DriverDetailsResponse struct {
	PageMeta
	Drivers []DriverWithVehicle `json:"drivers"`
}

type VehicleDetailsResponse struct {
	PageMeta
	Vehicles []AdminVehicleItem `json:"vehicles"`
}

// RideDetail is one ride as the console reads it, whether it is still on, has ended or
// was cancelled.
type RideDetail struct {
	ID                   string    `json:"id"`
	DriverId             string    `json:"driverId"`
	DriverName           string    `json:"driverName"`
	DriverMobile         string    `json:"driverMobile"`
	Rating               string    `json:"rating"`
	DriverVerified       bool      `json:"driverVerified"`
	VehicleId            string    `json:"vehicleId"`
	VehicleNumber        string    `json:"vehicleNumber"`
	VehicleInfo          string    `json:"vehicleInfo"`
	StartDatetime        string    `json:"startDatetime"`
	EstimatedEndDatetime string    `json:"estimatedEndDatetime"`
	NumberOfSeats        int       `json:"numberOfSeats"`
	SeatsTaken           int       `json:"seatsTaken"`
	StartLocation        string    `json:"startLocation"`
	EndLocation          string    `json:"endLocation"`
	Fare                 float64   `json:"fare"`
	RouteDetails         string    `json:"routeDetails"`
	IsActive             bool      `json:"isActive"`
	Status               string    `json:"status"`
	CreatedAt            time.Time `json:"createdAt"`
}

type RideDetailsResponse struct {
	PageMeta
	Rides []RideDetail `json:"rides"`
}

// adminRideRow is a ride read from the rides and the cancelled rides together
type adminRideRow struct {
	ID                   string
	DriverID             string
	DriverName           string
	DriverMobile         string
	Rating               string
	DriverVerified       bool
	VehicleID            string
	VehicleNumber        string
	VehicleInfo          string
	StartDatetime        string
	EstimatedEndDatetime string
	NumberOfSeats        int
	SeatsTaken           int
	StartLocation        string
	EndLocation          string
	Fare                 float64
	RouteDetails         string
	Status               string
	CreatedAt            time.Time
}

type AdminRideBooking struct {
	ID            string    `json:"id"`
	BookingId     string    `json:"bookingId"`
	Name          string    `json:"name"`
	Mobile        string    `json:"mobile"`
	Seats         int       `json:"seats"`
	Reserved      bool      `json:"reserved"`
	PassengerId   string    `json:"passengerId"`
	PassengerName string    `json:"passengerName"`
	CreatedAt     time.Time `json:"createdAt"`
}

type RideDetailResponse struct {
	Ride     RideDetail         `json:"ride"`
	Bookings []AdminRideBooking `json:"bookings"`
}

type CancelRideRequest struct {
	Reason string `json:"reason"`
}

// UpdateDriverRequest changes only what is sent. The vehicle fields change the vehicle
// named by vehicleId, or the driver's only vehicle when it is left out.
type UpdateDriverRequest struct {
	DriverName    *string `json:"driverName"`
	DriverMobile  *string `json:"driverMobile"`
	VehicleId     *string `json:"vehicleId"`
	VehicleNumber *string `json:"vehicleNumber"`
	VehicleInfo   *string `json:"vehicleInfo"`
}

type UpdateVehicleStatusRequest struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

type AdminRoleItem struct {
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

type AdminBroadcastRequest struct {
	// driver, passenger, all, or service:<id>. Naming userIds sends to those accounts
	// instead and leaves this to say nothing.
	UserType         string     `json:"userType"`
	UserIds          []string   `json:"userIds"`
	Title            string     `json:"title"`
	Message          string     `json:"message"`
	NotificationType string     `json:"notificationType"`
	ScheduleAt       *time.Time `json:"scheduleAt"`
}

// ApprochInfo is one get-in-touch message, a contact or a complaint, from somebody who
// may not even have an account. Handled says the console dealt with it.
type ApprochInfo struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Number        string     `json:"number"`
	Email         string     `json:"email"`
	Message       string     `json:"message"`
	Type          string     `json:"type"`
	Handled       bool       `json:"handled"`
	HandledBy     string     `json:"handledBy"`
	HandledByName string     `json:"handledByName"`
	HandledAt     *time.Time `json:"handledAt"`
	Note          string     `json:"note"`
	ComplaintId   string     `json:"complaintId"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type ApprochInfoResponse struct {
	PageMeta
	Approaches []ApprochInfo `json:"approaches"`
}

type ApprochFilter struct {
	Type    string
	Handled string // true, false or empty for both
	Search  string
}

type HandleApprochRequest struct {
	Handled bool   `json:"handled"`
	Note    string `json:"note"`
}

type AnnouncementRequest struct {
	Title      string     `json:"title"`
	Message    string     `json:"message"`
	Type       string     `json:"type"`
	Link       string     `json:"link"`
	ScheduleAt *time.Time `json:"scheduleAt"`
}

// AdminOverviewResponse is the platform at a glance, the first screen of an admin
// console before drilling into anything.
type AdminOverviewResponse struct {
	Drivers             AdminCountPair `json:"drivers"`
	Passengers          AdminCountPair `json:"passengers"`
	Vehicles            AdminCountPair `json:"vehicles"`
	Rides               AdminCountPair `json:"rides"`
	Services            AdminCountPair `json:"services"`
	Shifts              AdminCountPair `json:"shifts"`
	Advertisements      int64          `json:"advertisements"`
	OpenShiftRequests   int64          `json:"openShiftRequests"`
	PendingJoinRequests int64          `json:"pendingJoinRequests"`
}

// AdminCountPair is a total with the slice of it that is currently live, so the
// admin sees scale and activity in the same row.
type AdminCountPair struct {
	Total int64  `json:"total"`
	Live  int64  `json:"live"`
	Label string `json:"liveLabel"`
}

type AdminStatusRequest struct {
	Status string `json:"status"`
}

type AdminPassengerDetail struct {
	ID              string `json:"id"`
	PassengerName   string `json:"passengerName"`
	PassengerMobile string `json:"passengerMobile"`
	Gender          string `json:"gender"`
	Status          string `json:"status"`
	// standard, parent, or child for a sub account, whose parentId is the passenger
	// that manages it
	AccountType string    `json:"accountType"`
	ParentID    string    `json:"parentId"`
	CreatedAt   time.Time `json:"createdAt"`
}

type AdminPassengerListResponse struct {
	PageMeta
	Passengers []AdminPassengerDetail `json:"passengers"`
}

type AdminPassengerProfileResponse struct {
	Passenger     AdminPassengerDetail      `json:"passenger"`
	Parent        *AdminSubAccountItem      `json:"parent"`
	Memberships   []AdminPassengerService   `json:"memberships"`
	ActiveShifts  []AdminPassengerShift     `json:"activeShifts"`
	SubAccounts   []AdminSubAccountItem     `json:"subAccounts"`
	ShiftRequests []AdminPassengerRequest   `json:"shiftRequests"`
	Complaints    []AdminPassengerComplaint `json:"complaints"`
}

type AdminSubAccountItem struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Mobile    string    `json:"mobile"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type AdminPassengerService struct {
	ServiceId     string     `json:"serviceId"`
	ServiceName   string     `json:"serviceName"`
	ServiceStatus string     `json:"serviceStatus"`
	Status        string     `json:"status"`
	RequestedAt   time.Time  `json:"requestedAt"`
	DecidedAt     *time.Time `json:"decidedAt"`
}

type AdminPassengerShift struct {
	ShiftId          string        `json:"shiftId"`
	ShiftName        string        `json:"shiftName"`
	ServiceId        string        `json:"serviceId"`
	ServiceName      string        `json:"serviceName"`
	DriverName       string        `json:"driverName"`
	LocationSequence int           `json:"locationSequence"`
	DaysOfWeek       pq.Int64Array `json:"daysOfWeek" gorm:"type:integer[]"`
	StartTime        string        `json:"startTime"`
	EndTime          string        `json:"endTime"`
	AddedAt          time.Time     `json:"addedAt"`
}

type AdminPassengerRequest struct {
	ID          string        `json:"id"`
	ServiceId   string        `json:"serviceId"`
	ServiceName string        `json:"serviceName"`
	Note        string        `json:"note"`
	DaysOfWeek  pq.Int64Array `json:"daysOfWeek" gorm:"type:integer[]"`
	StartTime   string        `json:"startTime"`
	EndTime     string        `json:"endTime"`
	CreatedAt   time.Time     `json:"createdAt"`
}

type AdminPassengerComplaint struct {
	ID        string    `json:"id"`
	Subject   string    `json:"subject"`
	Category  string    `json:"category"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

////////////////////////////// PICK & DROP OVERSIGHT //////////////////////////////
// Read only: Pick & Drop itself stays run by each service's owner, the admin console
// only ever looks at it.

// adminShiftFilter narrows a platform-wide shift or shift-request list the same way
// the owner's own search does: a day of the week, a place or name, a clock window.
type adminShiftFilter struct {
	Status    string
	DayOfWeek int
	Search    string
	StartTime string
	EndTime   string
}

type AdminServiceSummary struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	OwnerDriverId  string    `json:"ownerDriverId"`
	OwnerName      string    `json:"ownerName"`
	OwnerMobile    string    `json:"ownerMobile"`
	Status         string    `json:"status"`
	DriverCount    int64     `json:"driverCount"`
	VehicleCount   int64     `json:"vehicleCount"`
	PassengerCount int64     `json:"passengerCount"`
	ShiftCount     int64     `json:"shiftCount"`
	CreatedAt      time.Time `json:"createdAt"`
}

type AdminServicesResponse struct {
	PageMeta
	Services []AdminServiceSummary `json:"services"`
}

// AdminServiceCounts is the same roster breakdown the owner's own dashboard sees:
// approved members by kind, vehicles-only members counted apart from driving ones,
// and everything still waiting on a decision.
type AdminServiceCounts struct {
	ApprovedDrivers       int64 `json:"approvedDrivers"`
	ApprovedVehicleOwners int64 `json:"approvedVehicleOwners"`
	ApprovedVehicles      int64 `json:"approvedVehicles"`
	ApprovedPassengers    int64 `json:"approvedPassengers"`
	PendingRequests       int64 `json:"pendingRequests"`
	ActiveShifts          int64 `json:"activeShifts"`
}

type AdminServiceDetailResponse struct {
	Service AdminServiceSummary `json:"service"`
	Counts  AdminServiceCounts  `json:"counts"`
	Shifts  []AdminShiftSummary `json:"shifts"`
}

type AdminShiftSummary struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	ServiceId        string    `json:"serviceId"`
	ServiceName      string    `json:"serviceName"`
	ServiceOwnerId   string    `json:"serviceOwnerId"`
	DriverId         string    `json:"driverId"`
	DriverName       string    `json:"driverName"`
	DriverMobile     string    `json:"driverMobile"`
	VehicleId        string    `json:"vehicleId"`
	VehicleNumber    string    `json:"vehicleNumber"`
	VehicleOwnerId   string    `json:"vehicleOwnerId"`
	VehicleOwnerName string    `json:"vehicleOwnerName"`
	DaysOfWeek       []int     `json:"daysOfWeek"`
	StartDate        string    `json:"startDate"`
	EndDate          string    `json:"endDate"`
	StartTime        string    `json:"startTime"`
	EndTime          string    `json:"endTime"`
	SeatCapacity     int       `json:"seatCapacity"`
	OccupiedSeats    int       `json:"occupiedSeats"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"createdAt"`
}

type AdminShiftsResponse struct {
	PageMeta
	Shifts []AdminShiftSummary `json:"shifts"`
}

type AdminShiftRequestItem struct {
	ID            string    `json:"id"`
	PassengerId   string    `json:"passengerId"`
	PassengerName string    `json:"passengerName"`
	ServiceId     string    `json:"serviceId"`
	ServiceName   string    `json:"serviceName"`
	ContactNumber string    `json:"contactNumber"`
	Note          string    `json:"note"`
	DaysOfWeek    []int     `json:"daysOfWeek"`
	StartTime     string    `json:"startTime"`
	EndTime       string    `json:"endTime"`
	CreatedAt     time.Time `json:"createdAt"`
}

type AdminShiftRequestsResponse struct {
	PageMeta
	Requests []AdminShiftRequestItem `json:"requests"`
}

type AdminAdvertisementItem struct {
	ID            string    `json:"id"`
	ServiceId     string    `json:"serviceId"`
	ServiceName   string    `json:"serviceName"`
	OwnerDriverId string    `json:"ownerDriverId"`
	OwnerName     string    `json:"ownerName"`
	OwnerMobile   string    `json:"ownerMobile"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	Fare          float64   `json:"fare"`
	DaysOfWeek    []int     `json:"daysOfWeek"`
	StartTime     string    `json:"startTime"`
	EndTime       string    `json:"endTime"`
	VehicleCount  int64     `json:"vehicleCount"`
	CreatedAt     time.Time `json:"createdAt"`
}

type AdminAdvertisementsResponse struct {
	PageMeta
	Advertisements []AdminAdvertisementItem `json:"advertisements"`
}

// VerificationDecisionRequest is the admin's answer to a verification request: approve
// or reject one waiting, revoke one already approved. Rejecting and revoking say why.
type VerificationDecisionRequest struct {
	Action string `json:"action"`
	Note   string `json:"note"`
}

// AdminVerificationItem is one verification request with the person who made it.
type AdminVerificationItem struct {
	ID            string     `json:"id"`
	UserId        string     `json:"userId"`
	UserName      string     `json:"userName"`
	UserMobile    string     `json:"userMobile"`
	Role          string     `json:"role"`
	Kind          string     `json:"kind"`
	Status        string     `json:"status"`
	Message       string     `json:"message"`
	ReviewNote    string     `json:"reviewNote,omitempty"`
	ReviewedBy    string     `json:"reviewedBy,omitempty"`
	ReviewedAt    *time.Time `json:"reviewedAt,omitempty"`
	Rating        string     `json:"rating"`
	NumberOfVotes string     `json:"numberOfVotes"`
	Verified      bool       `json:"verified"`
	// what the request carries to be checked, each opened through
	// verification/document with its id
	Documents []AdminDocumentItem `json:"documents"`
	CreatedAt time.Time           `json:"createdAt"`
}

type VerificationsResponse struct {
	PageMeta
	Verifications []AdminVerificationItem `json:"verifications"`
}

////////////////////////////// ADMIN ACCOUNTS, AUDIT, COMPLAINTS, SETTINGS //////////////////////////////

type AdminMeResponse struct {
	Admin AdminLogin `json:"admin"`
}

type AdminAccountItem struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	Mobile    string    `json:"mobile"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type AdminAccountsResponse struct {
	PageMeta
	Admins []AdminAccountItem `json:"admins"`
}

type CreateAdminRequest struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Mobile   string `json:"mobile"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// UpdateAdminRequest changes only the fields that are sent
type UpdateAdminRequest struct {
	Name   *string `json:"name"`
	Mobile *string `json:"mobile"` // an empty one removes it
	Role   *string `json:"role"`
	Status *string `json:"status"`
}

// ResetAdminPasswordRequest leaves newPassword out to have one generated and returned
type ResetAdminPasswordRequest struct {
	NewPassword string `json:"newPassword"`
}

type ChangeOwnPasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type AuditFilter struct {
	AdminId    string
	Action     string
	TargetType string
	TargetId   string
	From       *time.Time
	To         *time.Time
}

type AuditEntryItem struct {
	ID            string    `json:"id"`
	AdminId       string    `json:"adminId"`
	AdminUsername string    `json:"adminUsername"`
	AdminName     string    `json:"adminName"`
	Action        string    `json:"action"`
	TargetType    string    `json:"targetType"`
	TargetId      string    `json:"targetId"`
	Detail        string    `json:"detail"`
	Ip            string    `json:"ip"`
	CreatedAt     time.Time `json:"createdAt"`
}

type AuditResponse struct {
	PageMeta
	Entries []AuditEntryItem `json:"entries"`
}

type ComplaintFilter struct {
	Status   string
	Category string
	Assigned string // me, none or an admin id
	Search   string
}

type AdminComplaintItem struct {
	ID             string     `json:"id"`
	UserId         string     `json:"userId"`
	UserName       string     `json:"userName"`
	UserMobile     string     `json:"userMobile"`
	Role           string     `json:"role"`
	Category       string     `json:"category"`
	Subject        string     `json:"subject"`
	Message        string     `json:"message"`
	RideId         string     `json:"rideId"`
	Status         string     `json:"status"`
	AssignedTo     string     `json:"assignedTo"`
	AssignedToName string     `json:"assignedToName"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	ResolvedAt     *time.Time `json:"resolvedAt"`
}

type AdminComplaintsResponse struct {
	PageMeta
	Complaints []AdminComplaintItem `json:"complaints"`
}

type ComplaintThreadEntry struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Internal   bool      `json:"internal"`
	AuthorId   string    `json:"authorId"`
	AuthorName string    `json:"authorName"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"createdAt"`
}

type AdminComplaintDetailResponse struct {
	Complaint AdminComplaintItem     `json:"complaint"`
	Messages  []ComplaintThreadEntry `json:"messages"`
}

// UpdateComplaintRequest changes only what is sent. AssignedTo "" unassigns.
type UpdateComplaintRequest struct {
	Status     *string `json:"status"`
	AssignedTo *string `json:"assignedTo"`
}

type ComplaintBodyRequest struct {
	Body string `json:"body"`
}

type SettingDefinition struct {
	Key         string  `json:"key"`
	Kind        string  `json:"kind"`
	Label       string  `json:"label"`
	Description string  `json:"description"`
	Default     any     `json:"default"`
	Min         float64 `json:"min"`
	Max         float64 `json:"max"`
	MaxLength   int     `json:"maxLength"`
}

type SettingsResponse struct {
	Settings    map[string]any      `json:"settings"`
	Definitions []SettingDefinition `json:"definitions"`
}

type UpdateSettingsRequest struct {
	Settings map[string]any `json:"settings"`
}

type BroadcastHistoryItem struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Audience   string     `json:"audience"`
	Type       string     `json:"type"`
	Title      string     `json:"title"`
	Message    string     `json:"message"`
	Link       string     `json:"link"`
	Sent       bool       `json:"sent"`
	ScheduleAt *time.Time `json:"scheduleAt"`
	SentBy     string     `json:"sentBy"`
	SentByName string     `json:"sentByName"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type BroadcastHistoryResponse struct {
	PageMeta
	Messages []BroadcastHistoryItem `json:"messages"`
}

// UpdateAnnouncementRequest changes only what is sent
type UpdateAnnouncementRequest struct {
	Title      *string    `json:"title"`
	Message    *string    `json:"message"`
	Link       *string    `json:"link"`
	Type       *string    `json:"type"`
	ScheduleAt *time.Time `json:"scheduleAt"`
}

////////////////////////////// DRIVER DETAIL, REVIEWS, USERS //////////////////////////////

type AdminDriverDetail struct {
	ID            string     `json:"id"`
	UserId        string     `json:"userId"`
	DriverName    string     `json:"driverName"`
	DriverMobile  string     `json:"driverMobile"`
	Gender        string     `json:"gender"`
	Status        string     `json:"status"`
	AccountStatus string     `json:"accountStatus"`
	RoleStatus    string     `json:"roleStatus"`
	Suspended     bool       `json:"suspended"`
	Verified      bool       `json:"verified"`
	VerifiedAt    *time.Time `json:"verifiedAt"`
	HasPin        bool       `json:"hasPin"`
	Roles         []string   `json:"roles"`
	CreatedAt     time.Time  `json:"createdAt"`
}

// AdminReviewItem is one review a passenger left a driver, with both people on it
type AdminReviewItem struct {
	ID            string     `json:"id"`
	DriverId      string     `json:"driverId"`
	DriverName    string     `json:"driverName"`
	PassengerId   string     `json:"passengerId"`
	PassengerName string     `json:"passengerName"`
	Source        string     `json:"source"`
	TripId        string     `json:"tripId"`
	TripName      string     `json:"tripName"`
	TripDate      string     `json:"tripDate"`
	Rating        int        `json:"rating"`
	Comment       string     `json:"comment"`
	Hidden        bool       `json:"hidden"`
	HiddenBy      string     `json:"hiddenBy,omitempty"`
	HiddenAt      *time.Time `json:"hiddenAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type AdminRatingSummary struct {
	Average string            `json:"average"`
	Votes   string            `json:"votes"`
	Recent  []AdminReviewItem `json:"recent"`
}

type AdminVerificationState struct {
	Verified    bool       `json:"verified"`
	RequestId   string     `json:"requestId"`
	Kind        string     `json:"kind"`
	Status      string     `json:"status"`
	ReviewNote  string     `json:"reviewNote"`
	ReviewedAt  *time.Time `json:"reviewedAt"`
	RequestedAt *time.Time `json:"requestedAt"`
}

type AdminMembership struct {
	ServiceId     string `json:"serviceId"`
	ServiceName   string `json:"serviceName"`
	ServiceStatus string `json:"serviceStatus"`
	JoinType      string `json:"joinType,omitempty"`
	Status        string `json:"status"`
}

type AdminDriverServices struct {
	Owned  []AdminMembership `json:"owned"`
	Joined []AdminMembership `json:"joined"`
}

type AdminDriverDetailResponse struct {
	Driver       AdminDriverDetail      `json:"driver"`
	Vehicles     []Vehicle              `json:"vehicles"`
	Rating       AdminRatingSummary     `json:"rating"`
	Verification AdminVerificationState `json:"verification"`
	Services     AdminDriverServices    `json:"services"`
	Shifts       []AdminShiftSummary    `json:"shifts"`
	Rides        []RideDetail           `json:"rides"`
}

type AdminReviewsResponse struct {
	PageMeta
	Reviews []AdminReviewItem `json:"reviews"`
}

type HideReviewRequest struct {
	Hidden bool `json:"hidden"`
}

type ReviewFilter struct {
	DriverId string
	Hidden   string // true, false or empty for both
	Search   string
}

type AdminRideRequestItem struct {
	ID                   string    `json:"id"`
	StartDatetime        string    `json:"startDatetime"`
	EstimatedEndDatetime string    `json:"estimatedEndDatetime"`
	NumberOfSeats        int       `json:"numberOfSeats"`
	StartLocation        string    `json:"startLocation"`
	EndLocation          string    `json:"endLocation"`
	RouteDetails         string    `json:"routeDetails"`
	ContactNumber        string    `json:"contactNumber"`
	IsActive             bool      `json:"isActive"`
	CreatedAt            time.Time `json:"createdAt"`
}

type AdminRideRequestsResponse struct {
	PageMeta
	Requests []AdminRideRequestItem `json:"requests"`
}

type AdminBookingItem struct {
	ID            string    `json:"id"`
	BookingId     string    `json:"bookingId"`
	RideId        string    `json:"rideId"`
	Name          string    `json:"name"`
	Mobile        string    `json:"mobile"`
	Seats         int       `json:"seats"`
	Reserved      bool      `json:"reserved"`
	PassengerId   string    `json:"passengerId"`
	StartLocation string    `json:"startLocation"`
	EndLocation   string    `json:"endLocation"`
	StartDatetime string    `json:"startDatetime"`
	DriverId      string    `json:"driverId"`
	DriverName    string    `json:"driverName"`
	RideStatus    string    `json:"rideStatus"`
	CreatedAt     time.Time `json:"createdAt"`
}

type AdminBookingsResponse struct {
	PageMeta
	Bookings []AdminBookingItem `json:"bookings"`
}

// AdminUserView is one person with everything they are on the platform, whichever
// roles they hold
type AdminUserView struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Mobile      string              `json:"mobile"`
	Gender      string              `json:"gender"`
	Status      string              `json:"status"`
	AccountType string              `json:"accountType"`
	ParentId    string              `json:"parentId"`
	CreatedAt   time.Time           `json:"createdAt"`
	Roles       []AdminUserRole     `json:"roles"`
	Driver      *AdminUserDriver    `json:"driver,omitempty"`
	Passenger   *AdminUserPassenger `json:"passenger,omitempty"`
	// ReferredBy is the agent who brought them, absent for somebody nobody brought
	ReferredBy *database.AgentReferrer `json:"referredBy,omitempty"`
}

type AdminUserRole struct {
	Role      string `json:"role"`
	Status    string `json:"status"`
	Suspended bool   `json:"suspended"`
}

type AdminUserDriver struct {
	Verified      bool   `json:"verified"`
	Rating        string `json:"rating"`
	NumberOfVotes string `json:"numberOfVotes"`
	Vehicles      int64  `json:"vehicles"`
	Rides         int64  `json:"rides"`
	Services      int64  `json:"services"`
}

type AdminUserPassenger struct {
	Bookings     int64 `json:"bookings"`
	Memberships  int64 `json:"memberships"`
	ActiveShifts int64 `json:"activeShifts"`
	SubAccounts  int64 `json:"subAccounts"`
	Complaints   int64 `json:"complaints"`
}

////////////////////////////// ONE SHIFT, FINANCE, REPORTS //////////////////////////////

type AdminShiftStop struct {
	Sequence int     `json:"sequence"`
	Location string  `json:"location"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Time     string  `json:"time"`
}

type AdminShiftPassenger struct {
	ID               string     `json:"id"`
	PassengerId      string     `json:"passengerId"`
	PassengerName    string     `json:"passengerName"`
	PassengerMobile  string     `json:"passengerMobile"`
	LocationSequence int        `json:"locationSequence"`
	Status           string     `json:"status"`
	AddedAt          time.Time  `json:"addedAt"`
	RemovedAt        *time.Time `json:"removedAt"`
	RemovalReason    string     `json:"removalReason"`
}

type AdminShiftAnnouncement struct {
	ID         string    `json:"id"`
	Message    string    `json:"message"`
	AuthorId   string    `json:"authorId"`
	AuthorName string    `json:"authorName"`
	AuthorRole string    `json:"authorRole"`
	Recipients int       `json:"recipients"`
	CreatedAt  time.Time `json:"createdAt"`
}

type AdminShiftTrip struct {
	ID              string     `json:"id"`
	Date            string     `json:"date"`
	StartTime       string     `json:"startTime"`
	EndTime         string     `json:"endTime"`
	Status          string     `json:"status"`
	DriverName      string     `json:"driverName"`
	StartedAt       *time.Time `json:"startedAt"`
	CompletedAt     *time.Time `json:"completedAt"`
	AutoCompleted   bool       `json:"autoCompleted"`
	ReachedSequence int        `json:"reachedSequence"`
	Present         int64      `json:"present"`
	Absent          int64      `json:"absent"`
}

type AdminShiftAttendance struct {
	Date          string     `json:"date"`
	PassengerId   string     `json:"passengerId"`
	PassengerName string     `json:"passengerName"`
	Location      string     `json:"location"`
	Status        string     `json:"status"`
	MarkedBy      string     `json:"markedBy"`
	MarkedAt      *time.Time `json:"markedAt"`
}

type AdminShiftDetailResponse struct {
	Shift           AdminShiftSummary        `json:"shift"`
	Term            bool                     `json:"term"`
	ReturnOfShiftId string                   `json:"returnOfShiftId"`
	DriverSuspended bool                     `json:"driverSuspended"`
	Route           []AdminShiftStop         `json:"route"`
	Passengers      []AdminShiftPassenger    `json:"passengers"`
	Announcements   []AdminShiftAnnouncement `json:"announcements"`
	Trips           []AdminShiftTrip         `json:"trips"`
	Attendance      []AdminShiftAttendance   `json:"attendance"`
}

type FinanceFilter struct {
	ServiceId string
	DriverId  string
	From      string
	To        string
}

type AdminFeePayment struct {
	ID            string     `json:"id"`
	ServiceId     string     `json:"serviceId"`
	ServiceName   string     `json:"serviceName"`
	Month         string     `json:"month"`
	PassengerId   string     `json:"passengerId"`
	PassengerName string     `json:"passengerName"`
	Amount        int64      `json:"amount"`
	PaidAt        time.Time  `json:"paidAt"`
	Status        string     `json:"status"`
	Note          string     `json:"note"`
	RecordedBy    string     `json:"recordedBy"`
	RecorderRole  string     `json:"recorderRole"`
	RecorderName  string     `json:"recorderName"`
	DecidedAt     *time.Time `json:"decidedAt"`
	DecisionNote  string     `json:"decisionNote"`
}

type AdminFeeTotals struct {
	Count     int64 `json:"count"`
	Confirmed int64 `json:"confirmed"`
	Claimed   int64 `json:"claimed"`
	Disputed  int64 `json:"disputed"`
}

type AdminFeesResponse struct {
	PageMeta
	Payments []AdminFeePayment `json:"payments"`
	Totals   AdminFeeTotals    `json:"totals"`
}

type AdminDriverPayment struct {
	ID                  string     `json:"id"`
	ServiceId           string     `json:"serviceId"`
	ServiceName         string     `json:"serviceName"`
	DriverId            string     `json:"driverId"`
	DriverName          string     `json:"driverName"`
	DriverMobile        string     `json:"driverMobile"`
	Amount              int64      `json:"amount"`
	PaidAt              time.Time  `json:"paidAt"`
	Note                string     `json:"note"`
	Acknowledgement     string     `json:"acknowledgement"`
	AcknowledgedAt      *time.Time `json:"acknowledgedAt"`
	AcknowledgementNote string     `json:"acknowledgementNote"`
}

type AdminDriverPaymentTotals struct {
	Count       int64 `json:"count"`
	Amount      int64 `json:"amount"`
	Received    int64 `json:"received"`
	Pending     int64 `json:"pending"`
	NotReceived int64 `json:"notReceived"`
}

type AdminDriverPaymentsResponse struct {
	PageMeta
	Payments []AdminDriverPayment     `json:"payments"`
	Totals   AdminDriverPaymentTotals `json:"totals"`
}

type ReportFilter struct {
	From    string
	To      string
	GroupBy string
	CSV     bool
}

type AdminReportSignups struct {
	Driver    int64 `json:"driver"`
	Passenger int64 `json:"passenger"`
}

type AdminReportFees struct {
	Confirmed int64 `json:"confirmed"`
	Claimed   int64 `json:"claimed"`
	Disputed  int64 `json:"disputed"`
}

type AdminReportPeriod struct {
	Period         string             `json:"period"`
	Rides          int64              `json:"rides"`
	Trips          int64              `json:"trips"`
	TripsCompleted int64              `json:"tripsCompleted"`
	Signups        AdminReportSignups `json:"signups"`
	Fees           AdminReportFees    `json:"fees"`
	DriverPayments int64              `json:"driverPayments"`
}

type AdminReportTopDriver struct {
	DriverId string `json:"driverId"`
	Name     string `json:"name"`
	Mobile   string `json:"mobile"`
	Rides    int64  `json:"rides"`
	Trips    int64  `json:"trips"`
}

type AdminReportTopService struct {
	ServiceId  string `json:"serviceId"`
	Name       string `json:"name"`
	OwnerName  string `json:"ownerName"`
	Trips      int64  `json:"trips"`
	Completed  int64  `json:"tripsCompleted"`
	Passengers int64  `json:"passengers"`
}

type AdminReportResponse struct {
	From        string                  `json:"from"`
	To          string                  `json:"to"`
	GroupBy     string                  `json:"groupBy"`
	Periods     []AdminReportPeriod     `json:"periods"`
	Totals      AdminReportPeriod       `json:"totals"`
	TopDrivers  []AdminReportTopDriver  `json:"topDrivers"`
	TopServices []AdminReportTopService `json:"topServices"`
}

type AdminDocumentItem struct {
	ID         string    `json:"id"`
	Label      string    `json:"label"`
	UploadedAt time.Time `json:"uploadedAt"`
}

////////////////////////////// AGENTS //////////////////////////////

// CreateAgentRequest is what the console sends, as a multipart form, to make an agent
// account: the details, and the two sides of their ID card in the fields idFront and
// idBack. The password is optional, one is made when it is left out and shown once.
type CreateAgentRequest struct {
	Name     string `form:"name"`
	Mobile   string `form:"mobile"`
	Address  string `form:"address"`
	Gender   string `form:"gender"`
	Password string `form:"password"`
}

type UpdateAgentRequest struct {
	Name    *string `json:"name"`
	Address *string `json:"address"`
}

type AgentStatusRequest struct {
	Status string `json:"status"`
}

// AgentRateValues is what is paid for the people brought in as one role
type AgentRateValues struct {
	RegistrationBonus int64 `json:"registrationBonus"`
	ActivityBonus     int64 `json:"activityBonus"`
	PeriodDays        int   `json:"periodDays"`
	ActivityCap       int   `json:"activityCap"`
}

// SetAgentRateRequest sets the rate for one role, for everybody when AgentId is left
// out and for that one agent alone when it is given
type SetAgentRateRequest struct {
	AgentId string `json:"agentId"`
	Role    string `json:"role"`
	AgentRateValues
}

// AgentRateItem says, for one role, what everybody gets, what this agent was given
// instead when they were given something, and so what they really get
type AgentRateItem struct {
	Role      string           `json:"role"`
	Default   AgentRateValues  `json:"default"`
	Custom    *AgentRateValues `json:"custom"`
	Effective AgentRateValues  `json:"effective"`
}

type AgentRatesResponse struct {
	AgentId string          `json:"agentId"`
	Rates   []AgentRateItem `json:"rates"`
}

type AgentPaymentRequest struct {
	AgentId string `json:"agentId"`
	Amount  int64  `json:"amount"`
	Note    string `json:"note"`
	// PaidOn is the day the money was handed over, today when left out
	PaidOn string `json:"paidOn"`
}

type AgentBonusRequest struct {
	AgentId string `json:"agentId"`
	Amount  int64  `json:"amount"`
	Note    string `json:"note"`
}

type AgentSupportReplyRequest struct {
	AgentId string `json:"agentId"`
	Message string `json:"message"`
}

type AgentSupportReadRequest struct {
	AgentId string `json:"agentId"`
	Read    *bool  `json:"read"`
}

// AgentItem is one agent as the console lists them
type AgentItem struct {
	ID            string    `json:"id"`
	Code          string    `json:"code"`
	ReferralLink  string    `json:"referralLink"`
	Name          string    `json:"name"`
	Mobile        string    `json:"mobile"`
	Address       string    `json:"address"`
	Status        string    `json:"status"`
	Referred      int64     `json:"referred"`
	Registered    int64     `json:"registered"`
	Earned        int64     `json:"earned"`
	Paid          int64     `json:"paid"`
	Due           int64     `json:"due"`
	UnreadSupport int64     `json:"unreadSupport"`
	CreatedAt     time.Time `json:"createdAt"`
}

type AgentsResponse struct {
	PageMeta
	Agents []AgentItem `json:"agents"`
}

// AgentDetailResponse is one agent in full
type AgentDetailResponse struct {
	AgentItem
	Drivers    int64           `json:"drivers"`
	Passengers int64           `json:"passengers"`
	HasIDCard  bool            `json:"hasIdCard"`
	CreatedBy  string          `json:"createdBy"`
	Rates      []AgentRateItem `json:"rates"`
}

// CreateAgentResponse is the new agent, and the password when the console did not
// choose one. It is shown here and nowhere else.
type CreateAgentResponse struct {
	AgentItem
	AddedToExisting   bool   `json:"addedToExisting"`
	TemporaryPassword string `json:"temporaryPassword,omitempty"`
}

// AgentReferralItem is one person an agent brought, with who brought them
type AgentReferralItem struct {
	ID           string     `json:"id"`
	UserId       string     `json:"userId"`
	Name         string     `json:"name"`
	Mobile       string     `json:"mobile"`
	Role         string     `json:"role"`
	Status       string     `json:"status"`
	AgentId      string     `json:"agentId"`
	AgentCode    string     `json:"agentCode"`
	AgentName    string     `json:"agentName"`
	Earned       int64      `json:"earned"`
	ReferredAt   time.Time  `json:"referredAt"`
	RegisteredAt *time.Time `json:"registeredAt"`
}

type AgentReferralsResponse struct {
	PageMeta
	Referrals []AgentReferralItem `json:"referrals"`
}

type AgentEarningItem struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Role         string    `json:"role"`
	Amount       int64     `json:"amount"`
	Note         string    `json:"note"`
	ReferralId   string    `json:"referralId"`
	ReferredName string    `json:"referredName"`
	CreatedBy    string    `json:"createdBy"`
	CreatedAt    time.Time `json:"createdAt"`
}

type AgentEarningsResponse struct {
	PageMeta
	Earned   int64              `json:"earned"`
	Paid     int64              `json:"paid"`
	Due      int64              `json:"due"`
	Earnings []AgentEarningItem `json:"earnings"`
}

type AgentPaymentItem struct {
	ID         string     `json:"id"`
	Amount     int64      `json:"amount"`
	Note       string     `json:"note"`
	PaidOn     time.Time  `json:"paidOn"`
	Status     string     `json:"status"`
	RecordedBy string     `json:"recordedBy"`
	VoidedAt   *time.Time `json:"voidedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type AgentPaymentsResponse struct {
	PageMeta
	Earned   int64              `json:"earned"`
	Paid     int64              `json:"paid"`
	Due      int64              `json:"due"`
	Payments []AgentPaymentItem `json:"payments"`
}

// AgentSupportThreadItem is one agent's conversation as the inbox lists it
type AgentSupportThreadItem struct {
	AgentId     string    `json:"agentId"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Mobile      string    `json:"mobile"`
	LastMessage string    `json:"lastMessage"`
	LastFrom    string    `json:"lastFrom"`
	LastAt      time.Time `json:"lastAt"`
	Unread      int64     `json:"unread"`
}

type AgentSupportThreadsResponse struct {
	PageMeta
	UnreadTotal int64                    `json:"unreadTotal"`
	Threads     []AgentSupportThreadItem `json:"threads"`
}

// AgentSupportMessageItem is one message. Read says the other side has opened it: the
// agent for what support wrote, support for what the agent wrote.
type AgentSupportMessageItem struct {
	ID         string    `json:"id"`
	From       string    `json:"from"`
	SenderName string    `json:"senderName"`
	Body       string    `json:"body"`
	Read       bool      `json:"read"`
	CreatedAt  time.Time `json:"createdAt"`
}

type AgentSupportThreadResponse struct {
	PageMeta
	AgentId  string                    `json:"agentId"`
	Name     string                    `json:"name"`
	Mobile   string                    `json:"mobile"`
	Messages []AgentSupportMessageItem `json:"messages"`
}

// AgentDocumentLink is a link to one side of an ID card that works for five minutes
type AgentDocumentLink struct {
	Side      string    `json:"side"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}
