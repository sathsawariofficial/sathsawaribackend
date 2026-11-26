package pickdrop

import (
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/utils"
	"time"
)

// EnableServiceRequest turns a driver into the owner of a Pick & Drop service. The
// vehicles are optional, a service can start with none and add them later.
type EnableServiceRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	VehicleIds  []string `json:"vehicleIds"`
	// the first advertisement, required so every service has at least one
	Advertisement AdvertisementRequest `json:"advertisement"`
}

type EnableServiceResponse struct {
	ServiceId string `json:"serviceId"`
	OpenURL   string `json:"openUrl"`
}

// RenameServiceRequest is an owner giving their Pick & Drop service a new name.
type RenameServiceRequest struct {
	Name string `json:"name"`
}

// VehicleIdsRequest carries the vehicles an owner adds or a member driver offers.
type VehicleIdsRequest struct {
	VehicleIds []string `json:"vehicleIds"`
}

// DriverJoinRequest is a driver asking to join a service. joinType driver, the default,
// joins as somebody who can drive the service's shifts, optionally proposing vehicles.
// joinType vehicles joins only through the vehicles proposed, at least one: the driver
// is never put behind the wheel of a shift, their vehicles are driven by others.
// Nothing is granted until the owner decides.
type DriverJoinRequest struct {
	ServiceId  string   `json:"serviceId"`
	JoinType   string   `json:"joinType"`
	VehicleIds []string `json:"vehicleIds"`
}

type PassengerJoinRequest struct {
	ServiceId string `json:"serviceId"`
}

type JoinRequestResponse struct {
	RequestId string `json:"requestId"`
}

// VehicleWithdrawnResponse says whether taking the vehicle back also withdrew the
// request to join, which happens when it was the last vehicle of a request to join
// with vehicles only that is still waiting.
type VehicleWithdrawnResponse struct {
	RequestWithdrawn bool `json:"requestWithdrawn"`
}

// RequestDecision is one line of the bulk decide api. requestId is the id of the
// request row itself, not of the driver, vehicle or passenger behind it.
type RequestDecision struct {
	Type      string `json:"type"`
	RequestId string `json:"requestId"`
	Action    string `json:"action"`
}

type DecideRequestsRequest struct {
	Decisions []RequestDecision `json:"decisions"`
}

// DecisionResult says what happened to one decision, and why when it did not take.
type DecisionResult struct {
	Type      string `json:"type"`
	RequestId string `json:"requestId"`
	Action    string `json:"action"`
	Applied   bool   `json:"applied"`
	Reason    string `json:"reason,omitempty"`
}

type DecideRequestsResponse struct {
	Applied []DecisionResult `json:"applied"`
	Skipped []DecisionResult `json:"skipped"`
}

type ServiceSummary struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	OwnerDriverId string `json:"ownerDriverId"`
	OwnerName     string `json:"ownerName"`
	OwnerMobile   string `json:"ownerMobile"`
	Status        string `json:"status"`
	// the service's share link, which keeps opening it for as long as the owner offers it
	OpenURL   string    `json:"openUrl,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// ServiceCounts is the owner's dashboard of their service. The advertisement limit
// is worked out from the approved vehicles every time, it is never stored.
type ServiceCounts struct {
	ApprovedDrivers int64 `json:"approvedDrivers"`
	// members who joined with vehicles only, they are not counted as drivers
	ApprovedVehicleOwners int64 `json:"approvedVehicleOwners"`
	ApprovedVehicles      int64 `json:"approvedVehicles"`
	ApprovedPassengers    int64 `json:"approvedPassengers"`
	PendingRequests       int64 `json:"pendingRequests"`
	ActiveShifts          int64 `json:"activeShifts"`
	Advertisements        int64 `json:"advertisements"`
	AdvertisementLimit    int64 `json:"advertisementLimit"`
}

type MembershipInfo struct {
	RequestId   string     `json:"requestId"`
	JoinType    string     `json:"joinType,omitempty"`
	Status      string     `json:"status"`
	RequestedAt time.Time  `json:"requestedAt"`
	DecidedAt   *time.Time `json:"decidedAt"`
	// on a rejected or removed membership, the date (YYYY-MM-DD) the service can be
	// asked again
	CanRequestAgainFrom string `json:"canRequestAgainFrom,omitempty"`
}

type MemberVehicle struct {
	RequestId     string     `json:"requestId"`
	VehicleId     string     `json:"vehicleId"`
	VehicleNumber string     `json:"vehicleNumber"`
	VehicleInfo   string     `json:"vehicleInfo"`
	NumberOfSeats int        `json:"numberOfSeats"`
	HasValidSeats bool       `json:"hasValidSeats"`
	Status        string     `json:"status"`
	RequestedAt   time.Time  `json:"requestedAt"`
	DecidedAt     *time.Time `json:"decidedAt"`
}

// MyServiceResponse is what Pick & Drop looks like to the calling driver: the service
// they own, the one they belong to or asked to join, or nothing at all.
type MyServiceResponse struct {
	Role       string          `json:"role"`
	Service    *ServiceSummary `json:"service"`
	Counts     *ServiceCounts  `json:"counts,omitempty"`
	Membership *MembershipInfo `json:"membership,omitempty"`
	Vehicles   []MemberVehicle `json:"vehicles"`
	// services the driver owned and disabled; their history stays readable by passing
	// the id as service_id to /shift/history, /shift/passengers/history and /shift/service/trips
	PastServices []PastService `json:"pastServices"`
	// for a driver who belongs nowhere: services that turned them down or removed them
	// and cannot be asked again before canRequestAgainFrom
	RejoinCooldowns []RejoinCooldown `json:"rejoinCooldowns"`
}

type RejoinCooldown struct {
	ServiceId           string `json:"serviceId"`
	ServiceName         string `json:"serviceName"`
	Status              string `json:"status"`
	CanRequestAgainFrom string `json:"canRequestAgainFrom"`
}

type PastService struct {
	Id         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	DisabledAt *time.Time `json:"disabledAt"`
}

type PassengerMembershipResponse struct {
	Role       string          `json:"role"`
	Service    *ServiceSummary `json:"service"`
	Membership *MembershipInfo `json:"membership,omitempty"`
}

// PassengerMembershipsResponse is every Pick & Drop service the caller belongs to or
// is waiting on. A passenger may hold several now, so this is a list where the
// single membership object used to be, most recently requested first, and an empty
// list rather than a "none" role when there are none.
type PassengerMembershipsResponse struct {
	Memberships []PassengerMembershipResponse `json:"memberships"`
}

// ServiceSearchItem is a service as it looks to somebody deciding whether to ask to
// join. MyStatus is owner, pending, approved, or empty when they have never asked.
type ServiceSearchItem struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	OwnerName      string    `json:"ownerName"`
	DriverCount    int64     `json:"driverCount"`
	VehicleCount   int64     `json:"vehicleCount"`
	PassengerCount int64     `json:"passengerCount"`
	MyStatus       string    `json:"myStatus"`
	OpenURL        string    `json:"openUrl,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

type ServiceSearchResponse struct {
	TotalPages int                 `json:"totalPages"`
	Services   []ServiceSearchItem `json:"services"`
}

type DriverRequestItem struct {
	RequestId    string          `json:"requestId"`
	DriverId     string          `json:"driverId"`
	DriverName   string          `json:"driverName"`
	DriverMobile string          `json:"driverMobile"`
	Rating       string          `json:"rating"`
	JoinType     string          `json:"joinType"`
	Status       string          `json:"status"`
	RequestedAt  time.Time       `json:"requestedAt"`
	DecidedAt    *time.Time      `json:"decidedAt"`
	Vehicles     []MemberVehicle `json:"vehicles"`
}

type VehicleRequestItem struct {
	RequestId     string     `json:"requestId"`
	VehicleId     string     `json:"vehicleId"`
	VehicleNumber string     `json:"vehicleNumber"`
	VehicleInfo   string     `json:"vehicleInfo"`
	NumberOfSeats int        `json:"numberOfSeats"`
	HasValidSeats bool       `json:"hasValidSeats"`
	HasAC         bool       `json:"hasAC"`
	HasHeating    bool       `json:"hasHeating"`
	DriverId      string     `json:"driverId"`
	DriverName    string     `json:"driverName"`
	DriverMobile  string     `json:"driverMobile"`
	OwnerJoinType string     `json:"ownerJoinType"`
	Status        string     `json:"status"`
	RequestedAt   time.Time  `json:"requestedAt"`
	DecidedAt     *time.Time `json:"decidedAt"`
}

type PassengerRequestItem struct {
	RequestId       string            `json:"requestId"`
	PassengerId     string            `json:"passengerId"`
	PassengerName   string            `json:"passengerName"`
	PassengerMobile string            `json:"passengerMobile"`
	Gender          string            `json:"gender"`
	Status          string            `json:"status"`
	RequestedAt     time.Time         `json:"requestedAt"`
	DecidedAt       *time.Time        `json:"decidedAt"`
	WeeklyDemand    []AvailabilityDay `json:"weeklyDemand,omitempty"`
}

// JoinRequestsResponse lists one kind of request, requests holds driver, vehicle or
// passenger items according to type.
type JoinRequestsResponse struct {
	TotalPages int    `json:"totalPages"`
	Type       string `json:"type"`
	Requests   any    `json:"requests"`
}

type JoinRequestDetailResponse struct {
	Type    string `json:"type"`
	Request any    `json:"request"`
}

// AvailabilityDay is one day of a passenger's weekly requirement.
type AvailabilityDay struct {
	DayOfWeek  int                   `json:"dayOfWeek"`
	IsRequired bool                  `json:"isRequired"`
	Locations  []utils.RouteLocation `json:"locations"`
}

// AvailabilityFilter narrows the available lists down to who is free for the shift
// the owner is about to build. Without it every approved member is listed and
// isAvailable is left out.
type AvailabilityFilter struct {
	DaysOfWeek     []int
	StartDate      string
	EndDate        string
	StartTime      string
	EndTime        string
	ExcludeShiftId string
}

func (filter AvailabilityFilter) Enabled() bool {
	return len(filter.DaysOfWeek) > 0
}

type AvailableDriverItem struct {
	DriverId     string     `json:"driverId"`
	DriverName   string     `json:"driverName"`
	DriverMobile string     `json:"driverMobile"`
	Rating       string     `json:"rating"`
	IsOwner      bool       `json:"isOwner"`
	JoinedAt     *time.Time `json:"joinedAt"`
	ActiveShifts int64      `json:"activeShifts"`
	IsAvailable  *bool      `json:"isAvailable,omitempty"`
	Conflict     string     `json:"conflict,omitempty"`
}

type AvailableDriversResponse struct {
	TotalPages int                   `json:"totalPages"`
	Drivers    []AvailableDriverItem `json:"drivers"`
}

type AvailableVehicleItem struct {
	VehicleId     string `json:"vehicleId"`
	VehicleNumber string `json:"vehicleNumber"`
	VehicleInfo   string `json:"vehicleInfo"`
	NumberOfSeats int    `json:"numberOfSeats"`
	HasValidSeats bool   `json:"hasValidSeats"`
	HasAC         bool   `json:"hasAC"`
	HasHeating    bool   `json:"hasHeating"`
	DriverId      string `json:"driverId"`
	DriverName    string `json:"driverName"`
	// owner, driver or vehicles: a vehicle whose owner joined with vehicles only needs
	// somebody else behind the wheel
	OwnerJoinType string     `json:"ownerJoinType"`
	JoinedAt      *time.Time `json:"joinedAt"`
	ActiveShifts  int64      `json:"activeShifts"`
	IsAvailable   *bool      `json:"isAvailable,omitempty"`
	Conflict      string     `json:"conflict,omitempty"`
}

type AvailableVehiclesResponse struct {
	TotalPages int                    `json:"totalPages"`
	Vehicles   []AvailableVehicleItem `json:"vehicles"`
}

type AvailablePassengerItem struct {
	PassengerId     string            `json:"passengerId"`
	PassengerName   string            `json:"passengerName"`
	PassengerMobile string            `json:"passengerMobile"`
	Gender          string            `json:"gender"`
	JoinedAt        *time.Time        `json:"joinedAt"`
	ActiveShifts    int64             `json:"activeShifts"`
	WeeklyDemand    []AvailabilityDay `json:"weeklyDemand"`
	IsAvailable     *bool             `json:"isAvailable,omitempty"`
	Conflict        string            `json:"conflict,omitempty"`
}

type AvailablePassengersResponse struct {
	TotalPages int                      `json:"totalPages"`
	Passengers []AvailablePassengerItem `json:"passengers"`
}

// AdvertisementRequest is a route an owner puts out for passengers to find. Its
// locations are a preview of the route only, carrying no time of their own; the
// start and end time describe the advertisement as a whole.
type AdvertisementRequest struct {
	Title       string                `json:"title"`
	Description string                `json:"description"`
	Fare        float64               `json:"fare"`
	DaysOfWeek  []int                 `json:"daysOfWeek"`
	StartTime   string                `json:"startTime"`
	EndTime     string                `json:"endTime"`
	Locations   []utils.RouteLocation `json:"locations"`
}

type AdvertisementResponse struct {
	AdvertisementId string `json:"advertisementId"`
}

// AdvertisementSearch is what a passenger narrows the advertisements down by. The
// time window works like the ride search: the advertised route has to fit inside it.
type AdvertisementSearch struct {
	Search    string
	DayOfWeek int
	StartTime string
	EndTime   string
}

type AdvertisementItem struct {
	ID           string                `json:"id"`
	ServiceId    string                `json:"serviceId"`
	ServiceName  string                `json:"serviceName"`
	OwnerName    string                `json:"ownerName"`
	OwnerMobile  string                `json:"ownerMobile"`
	Title        string                `json:"title"`
	Description  string                `json:"description"`
	Fare         float64               `json:"fare"`
	DaysOfWeek   []int                 `json:"daysOfWeek"`
	StartTime    string                `json:"startTime"`
	EndTime      string                `json:"endTime"`
	VehicleCount int64                 `json:"vehicleCount"`
	Locations    []utils.RouteLocation `json:"locations"`
	CreatedAt    time.Time             `json:"createdAt"`
}

type MyAdvertisementsResponse struct {
	TotalPages         int                 `json:"totalPages"`
	AdvertisementCount int64               `json:"advertisementCount"`
	AdvertisementLimit int64               `json:"advertisementLimit"`
	Advertisements     []AdvertisementItem `json:"advertisements"`
}

type AdvertisementSearchResponse struct {
	TotalPages     int                 `json:"totalPages"`
	Advertisements []AdvertisementItem `json:"advertisements"`
}

// PaymentInput is what every recorded payment carries: whole rupees, when it was paid
// as "YYYY-MM-DD HH:MM" in Pakistan time (now when left out, never in the future) and
// an optional note of up to 200 characters.
type PaymentInput struct {
	Amount int64  `json:"amount"`
	PaidAt string `json:"paidAt"`
	Note   string `json:"note"`
	// PaidAt read by the validation
	paidAt time.Time
}

// FeePaymentRequest is a passenger, or a parent for a sub account, telling the owner
// they paid toward a month's fee. It can never be changed afterwards, paying in parts
// is one request per part.
type FeePaymentRequest struct {
	ServiceId string `json:"serviceId"`
	Month     string `json:"month"`
	PaymentInput
}

// OwnerFeePaymentRequest is the owner writing down a payment a passenger made to them,
// cash in hand for instance. It is confirmed from the start.
type OwnerFeePaymentRequest struct {
	PassengerId string `json:"passengerId"`
	Month       string `json:"month"`
	PaymentInput
}

// DriverPaymentRequest is the owner writing down a payment they made to a driver.
type DriverPaymentRequest struct {
	DriverId string `json:"driverId"`
	PaymentInput
}

type PaymentRecordedResponse struct {
	PaymentId string `json:"paymentId"`
}

// PassengerFee is one passenger's monthly fee. Zero takes the fee away.
type PassengerFee struct {
	PassengerId string `json:"passengerId"`
	Amount      int64  `json:"amount"`
}

// SetFeesRequest sets the monthly fee of several passengers at once, in force from
// fromMonth (this month when left out) until it is set again from a later month.
type SetFeesRequest struct {
	FromMonth string         `json:"fromMonth"`
	Fees      []PassengerFee `json:"fees"`
}

type SetFeesResponse struct {
	FromMonth string `json:"fromMonth"`
	Updated   int    `json:"updated"`
}

// FeeDecision is the owner confirming a payment a passenger claimed, or disputing it
// with an optional note saying why.
type FeeDecision struct {
	PaymentId string `json:"paymentId"`
	Action    string `json:"action"`
	Note      string `json:"note"`
}

type DecideFeesRequest struct {
	Decisions []FeeDecision `json:"decisions"`
}

type FeeDecisionResult struct {
	PaymentId string `json:"paymentId"`
	Action    string `json:"action"`
	Applied   bool   `json:"applied"`
	Reason    string `json:"reason,omitempty"`
}

type DecideFeesResponse struct {
	Applied []FeeDecisionResult `json:"applied"`
	Skipped []FeeDecisionResult `json:"skipped"`
}

type FeeReminderRequest struct {
	Month string `json:"month"`
}

type FeeReminderResponse struct {
	Month    string `json:"month"`
	Reminded int    `json:"reminded"`
}

// AcknowledgePaymentRequest is a driver saying whether a payment the owner recorded
// reached them, with an optional note.
type AcknowledgePaymentRequest struct {
	PaymentId       string `json:"paymentId"`
	Acknowledgement string `json:"acknowledgement"`
	Note            string `json:"note"`
}

// FeePaymentItem is one payment toward a month's fee. recordedBy says who wrote it
// down, the passenger or the owner, and recorderName who that was, the parent when
// they paid for a sub account.
type FeePaymentItem struct {
	PaymentId    string     `json:"paymentId"`
	Month        string     `json:"month"`
	Amount       int64      `json:"amount"`
	PaidAt       time.Time  `json:"paidAt"`
	Note         string     `json:"note"`
	Status       string     `json:"status"`
	RecordedBy   string     `json:"recordedBy"`
	RecorderName string     `json:"recorderName"`
	DecidedAt    *time.Time `json:"decidedAt"`
	DecisionNote string     `json:"decisionNote"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// FeeAmounts is where one passenger's month stands. paid counts every payment not
// disputed, confirmed or not; unconfirmed is the part of it still waiting on the
// owner. outstanding is what is left of the fee, zero when no fee is set.
type FeeAmounts struct {
	Fee         int64  `json:"fee"`
	Paid        int64  `json:"paid"`
	Confirmed   int64  `json:"confirmed"`
	Unconfirmed int64  `json:"unconfirmed"`
	Disputed    int64  `json:"disputed"`
	Outstanding int64  `json:"outstanding"`
	Status      string `json:"status"`
}

// FeeRosterItem is one passenger in the owner's list of a month.
type FeeRosterItem struct {
	PassengerId     string `json:"passengerId"`
	PassengerName   string `json:"passengerName"`
	PassengerMobile string `json:"passengerMobile"`
	IsDeleted       bool   `json:"isDeleted"`
	FeeAmounts
	AwaitingConfirmation int64            `json:"awaitingConfirmation"`
	LastPaidAt           *time.Time       `json:"lastPaidAt"`
	Payments             []FeePaymentItem `json:"payments"`
}

// FeeRosterSummary counts the whole month, whatever filter the page was read with.
type FeeRosterSummary struct {
	Passengers  int64 `json:"passengers"`
	Paid        int64 `json:"paid"`
	Partial     int64 `json:"partial"`
	Pending     int64 `json:"pending"`
	NoFee       int64 `json:"noFee"`
	Unconfirmed int64 `json:"unconfirmed"`
	Expected    int64 `json:"expectedAmount"`
	Collected   int64 `json:"confirmedAmount"`
	Claimed     int64 `json:"unconfirmedAmount"`
	Outstanding int64 `json:"outstandingAmount"`
}

type FeeRosterResponse struct {
	TotalPages int              `json:"totalPages"`
	ServiceId  string           `json:"serviceId"`
	Month      string           `json:"month"`
	Summary    FeeRosterSummary `json:"summary"`
	Passengers []FeeRosterItem  `json:"passengers"`
}

// FeeMonthItem is one month of one passenger's fees, newest first.
type FeeMonthItem struct {
	Month string `json:"month"`
	FeeAmounts
	Payments []FeePaymentItem `json:"payments"`
}

// PassengerFeesSummary adds up every month, not only the page.
type PassengerFeesSummary struct {
	Months        int   `json:"months"`
	PendingMonths int   `json:"pendingMonths"`
	Paid          int64 `json:"paidAmount"`
	Outstanding   int64 `json:"outstandingAmount"`
}

// PassengerFeesResponse is one passenger's months in one service, what the passenger
// reads about themselves and what the owner reads about one passenger.
type PassengerFeesResponse struct {
	TotalPages    int                  `json:"totalPages"`
	ServiceId     string               `json:"serviceId"`
	ServiceName   string               `json:"serviceName"`
	PassengerId   string               `json:"passengerId"`
	PassengerName string               `json:"passengerName"`
	Summary       PassengerFeesSummary `json:"summary"`
	Months        []FeeMonthItem       `json:"months"`
}

type DriverPaymentItem struct {
	PaymentId           string     `json:"paymentId"`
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
	CreatedAt           time.Time  `json:"createdAt"`
}

// DriverPaymentsSummary adds up every payment the list was filtered to, not only the
// page: how many there are, how much they come to, and how much of it the driver has
// said reached them, did not reach them, or has said nothing about yet.
type DriverPaymentsSummary struct {
	Payments    int64 `json:"payments"`
	Total       int64 `json:"totalAmount"`
	Received    int64 `json:"receivedAmount"`
	NotReceived int64 `json:"notReceivedAmount"`
	Pending     int64 `json:"pendingAmount"`
}

type DriverPaymentsResponse struct {
	TotalPages int                   `json:"totalPages"`
	Summary    DriverPaymentsSummary `json:"summary"`
	Payments   []DriverPaymentItem   `json:"payments"`
}

// FeeRosterFilter narrows the owner's list of a month to one standing and a name.
type FeeRosterFilter struct {
	Month  string
	Status string
	Search string
}

// DriverPaymentFilter narrows a list of driver payments to one driver, what they said
// about it, and the days it was paid on, both ends included.
type DriverPaymentFilter struct {
	DriverId        string
	Acknowledgement string
	StartDate       string
	EndDate         string
}

// notice is a notification worked out inside a transaction, sent only once that
// transaction has committed. Data is added to the service id every notice carries.
type notice struct {
	UserId   string
	UserType string
	Type     string
	Title    string
	Message  string
	Data     map[string]string
}

// serviceCountsRow is the scan target of the single counting query behind an
// owner's view of their service.
type serviceCountsRow struct {
	ApprovedDrivers       int64
	ApprovedVehicleOwners int64
	ApprovedVehicles      int64
	// approved vehicles with their seats set, what the advertisement limit counts
	SeatedVehicles     int64
	ApprovedPassengers int64
	PendingRequests    int64
	ActiveShifts       int64
	Advertisements     int64
}

type myServiceData struct {
	PastServices []postgress.PickDropService
	Role         string
	Service      *postgress.PickDropServiceDetails
	Counts       *serviceCountsRow
	Membership   *postgress.PickDropDriver
	Vehicles     []postgress.PickDropVehicleDetails
	Cooldowns    []driverCooldown
}

type driverCooldown struct {
	ServiceId   string
	ServiceName string
	Status      string
	Until       time.Time
}

type passengerMembershipData struct {
	Role       string
	Service    *postgress.PickDropServiceDetails
	Membership *postgress.PickDropPassenger
	// set on a rejected or removed membership still inside its cooldown
	RejoinAllowed *time.Time
}

// feeRosterTotalsRow is the scan target of the query counting a whole month, matching
// is how many passengers the page's filter leaves.
type feeRosterTotalsRow struct {
	Passengers  int64
	Matching    int64
	Paid        int64
	Partial     int64
	Pending     int64
	NoFee       int64
	Unconfirmed int64
	Expected    int64
	Confirmed   int64
	Claimed     int64
	Outstanding int64
	// passengers who still owe part or all of a fee that is set
	Owing int64
}

// feeMonthRow is what one passenger paid toward one month, by where it stands.
type feeMonthRow struct {
	Month     string
	Confirmed int64
	Claimed   int64
	Disputed  int64
}

type driverPaymentTotalsRow struct {
	Payments    int64
	Total       int64
	Received    int64
	NotReceived int64
	Pending     int64
}

type passengerFeesData struct {
	Service   postgress.PickDropService
	Passenger string
	Name      string
	Months    []feeMonth
	Page      []feeMonth
	Payments  []postgress.FeePaymentDetails
	TotalRows int64
}

// feeMonth is one month of a passenger, worked out from the fee in force and the
// payment totals of that month.
type feeMonth struct {
	Month     string
	Fee       int64
	Confirmed int64
	Claimed   int64
	Disputed  int64
}

// OwnerDashboardResponse is everything the owner of a Pick & Drop service opens their
// dashboard tab for, in one call: who belongs and who is waiting, how today's trips are
// going, the last week, this month's money, how passengers rate the drivers, and the
// few things waiting on the owner. Every figure is worked out in Pakistan time.
type OwnerDashboardResponse struct {
	Date           string                `json:"date"`
	Month          string                `json:"month"`
	ServiceId      string                `json:"serviceId"`
	ServiceName    string                `json:"serviceName"`
	Members        DashboardMembers      `json:"members"`
	Requests       DashboardRequests     `json:"requests"`
	Today          DashboardToday        `json:"today"`
	NextTrip       *DashboardTripBrief   `json:"nextTrip"`
	LastDays       DashboardTrend        `json:"lastDays"`
	Fees           DashboardFees         `json:"fees"`
	DriverPayments DashboardDriverPayout `json:"driverPayments"`
	Rating         DashboardRating       `json:"rating"`
	Attention      []AttentionItem       `json:"attention"`
}

// DashboardMembers is who belongs to the service now, and the seats its active shifts
// carry: freeSeats is what the owner can still fill.
type DashboardMembers struct {
	Drivers       int64 `json:"drivers"`
	VehicleOwners int64 `json:"vehicleOwners"`
	Vehicles      int64 `json:"vehicles"`
	Passengers    int64 `json:"passengers"`
	ActiveShifts  int64 `json:"activeShifts"`
	SeatCapacity  int64 `json:"seatCapacity"`
	OccupiedSeats int64 `json:"occupiedSeats"`
	FreeSeats     int64 `json:"freeSeats"`
}

// DashboardRequests is the requests to join still waiting on the owner.
type DashboardRequests struct {
	Drivers    int64 `json:"drivers"`
	Vehicles   int64 `json:"vehicles"`
	Passengers int64 `json:"passengers"`
	Total      int64 `json:"total"`
}

// DashboardToday is today's trips. notStarted counts the trips whose time has come
// that nobody has started yet; onTheRoad lists the ones under way. The passengers are
// counted once each however many of today's trips they are on.
type DashboardToday struct {
	Trips                DashboardTripCounts `json:"trips"`
	PassengersTravelling int64               `json:"passengersTravelling"`
	PassengersAbsent     int64               `json:"passengersAbsent"`
	OnTheRoad            []DashboardRoadTrip `json:"onTheRoad"`
	// the trips whose start time has passed that nobody started, with who to call
	LateTrips []DashboardLateTrip `json:"lateTrips"`
}

// DashboardLateTrip is a trip of today due already that its driver has not started.
type DashboardLateTrip struct {
	ShiftId       string            `json:"shiftId"`
	ShiftName     string            `json:"shiftName"`
	DriverName    string            `json:"driverName"`
	DriverMobile  string            `json:"driverMobile"`
	VehicleNumber string            `json:"vehicleNumber"`
	Date          string            `json:"date"`
	StartTime     string            `json:"startTime"`
	Actions       []DashboardAction `json:"actions"`
}

type DashboardTripCounts struct {
	Total      int64 `json:"total"`
	Scheduled  int64 `json:"scheduled"`
	NotStarted int64 `json:"notStarted"`
	InTransit  int64 `json:"inTransit"`
	Completed  int64 `json:"completed"`
	Missed     int64 `json:"missed"`
}

// DashboardRoadTrip is a trip under way: who is driving it and how far it has got.
type DashboardRoadTrip struct {
	ShiftId         string            `json:"shiftId"`
	ShiftName       string            `json:"shiftName"`
	DriverName      string            `json:"driverName"`
	DriverMobile    string            `json:"driverMobile"`
	VehicleNumber   string            `json:"vehicleNumber"`
	StartedAt       *time.Time        `json:"startedAt"`
	ReachedSequence int               `json:"reachedSequence"`
	StopCount       int               `json:"stopCount"`
	Date            string            `json:"date"`
	Actions         []DashboardAction `json:"actions"`
}

// DashboardTripBrief is the next trip of the service still to start, today or later.
type DashboardTripBrief struct {
	ShiftId       string            `json:"shiftId"`
	ShiftName     string            `json:"shiftName"`
	DriverName    string            `json:"driverName"`
	VehicleNumber string            `json:"vehicleNumber"`
	Date          string            `json:"date"`
	StartTime     string            `json:"startTime"`
	EndTime       string            `json:"endTime"`
	Actions       []DashboardAction `json:"actions"`
}

// DashboardTrend is how the trips of the last days ended, today included.
// completionRate is the share of them completed, in percent, 0 with no trips.
type DashboardTrend struct {
	Days           int   `json:"days"`
	Completed      int64 `json:"completed"`
	AutoCompleted  int64 `json:"autoCompleted"`
	Missed         int64 `json:"missed"`
	CompletionRate int64 `json:"completionRate"`
}

// DashboardFees is this month's fees, as the month list on the Fees screen adds them up.
type DashboardFees struct {
	Expected             int64 `json:"expectedAmount"`
	Confirmed            int64 `json:"confirmedAmount"`
	Unconfirmed          int64 `json:"unconfirmedAmount"`
	Outstanding          int64 `json:"outstandingAmount"`
	PassengersPaid       int64 `json:"passengersPaid"`
	PassengersPartial    int64 `json:"passengersPartial"`
	PassengersPending    int64 `json:"passengersPending"`
	PassengersNoFee      int64 `json:"passengersNoFee"`
	PassengersOwing      int64 `json:"passengersOwing"`
	PassengersWithClaims int64 `json:"passengersWithClaims"`
}

// DashboardDriverPayout is what the owner paid drivers this month, by what the drivers
// said, and every payment still marked not received whenever it was paid.
type DashboardDriverPayout struct {
	Payments          int64 `json:"payments"`
	PaidAmount        int64 `json:"paidAmount"`
	ReceivedAmount    int64 `json:"receivedAmount"`
	NotReceivedAmount int64 `json:"notReceivedAmount"`
	PendingAmount     int64 `json:"pendingAmount"`
	OpenNotReceived   int64 `json:"openNotReceived"`
}

// DashboardRating is how passengers rated the shift trips of the service lately.
type DashboardRating struct {
	Days    int     `json:"days"`
	Average float64 `json:"average"`
	Count   int64   `json:"count"`
}

// AttentionItem is one thing waiting on the owner, see constants.Attention_*, with
// what they can do about it.
type AttentionItem struct {
	Type    string            `json:"type"`
	Count   int64             `json:"count"`
	Amount  int64             `json:"amount,omitempty"`
	Message string            `json:"message"`
	Actions []DashboardAction `json:"actions"`
}

// DashboardAction is one thing the reader can do from the dashboard, a request the app
// sends exactly as given: kind is constants.Action_Kind_*, path carries its query, body
// is sent as JSON when present (for a form, the part already known).
type DashboardAction struct {
	Kind   string      `json:"kind"`
	Label  string      `json:"label"`
	Method string      `json:"method"`
	Path   string      `json:"path"`
	Body   interface{} `json:"body,omitempty"`
}

// ownerDashboardRow is every count of the dashboard but the fees, read in one query.
type ownerDashboardRow struct {
	PendingDrivers       int64
	PendingVehicles      int64
	PendingPassengers    int64
	SeatCapacity         int64
	OccupiedSeats        int64
	TripsToday           int64
	ScheduledToday       int64
	NotStartedToday      int64
	InTransitToday       int64
	CompletedToday       int64
	MissedToday          int64
	PassengersTravelling int64
	PassengersAbsent     int64
	CompletedRecent      int64
	AutoCompletedRecent  int64
	MissedRecent         int64
	Payouts              int64
	PaidOut              int64
	PayoutReceived       int64
	PayoutNotReceived    int64
	PayoutPending        int64
	OpenNotReceived      int64
	RatingAverage        float64
	RatingCount          int64
}

type ownerDashboardData struct {
	Today     string
	Month     string
	Service   postgress.PickDropService
	Members   serviceCountsRow
	Counts    ownerDashboardRow
	Fees      feeRosterTotalsRow
	OnTheRoad []postgress.ShiftOccurrence
	LateTrips []postgress.ShiftOccurrence
	NextTrip  *postgress.ShiftOccurrence
	// this month's reminder was sent within its cooldown, so reminding again would be
	// refused and the dashboard does not offer it
	RemindedRecently bool
}
