package driver

import (
	"rideshare/pkgs/database/postgress"
	"time"
)

// VehicleRegistrationRequest carries the seating details a fleet needs. They stay
// optional so a carpool only vehicle can still be registered without them, but a
// vehicle cannot join a group until it says how many seats it has.
// VehicleRegistrationRequest is sent as JSON, or as a multipart form when the car's
// picture goes with it in the field picture, which is how the app registers a car it
// has just photographed.
type VehicleRegistrationRequest struct {
	VehicleNumber string `json:"vehicleNumber" form:"vehicleNumber"`
	VehicleInfo   string `json:"vehicleInfo" form:"vehicleInfo"`
	NumberOfSeats int    `json:"numberOfSeats" form:"numberOfSeats"`
	HasAC         bool   `json:"hasAC" form:"hasAC"`
	HasHeating    bool   `json:"hasHeating" form:"hasHeating"`
	Pin           string `json:"pin" form:"pin"`
	// Picture is the stored path of the picture that came with the request
	Picture string `json:"-" form:"-"`
}

// VehicleUpdateRequest takes the two comfort flags as pointers so that leaving them
// out is different from switching them off.
type VehicleUpdateRequest struct {
	VehicleId     string `json:"vehicleId"`
	VehicleNumber string `json:"vehicleNumber"`
	VehicleInfo   string `json:"vehicleInfo"`
	NumberOfSeats int    `json:"numberOfSeats"`
	HasAC         *bool  `json:"hasAC"`
	HasHeating    *bool  `json:"hasHeating"`
	Status        string `json:"status"`
	Pin           string `json:"pin"`
}

type VehicleRegistrationResponse struct {
	VehicleId string `json:"vehicleId"`
	// Picture is the address of the picture sent with the registration, if there was one
	Picture string `json:"picture"`
	OTP     string `json:"tempOTP"`
}

type VehicleUpdateResponse struct {
	VehicleId string `json:"vehicleId"`
}

type RateDriverRequest struct {
	DriverId     string `json:"driverId"`
	RideId       string `json:"rideId"`
	MobileNumber string `json:"mobileNumber"`
	Rating       int    `json:"rating"`
}

type DriverProfileInfoResponse struct {
	DriverDetails DriverDetails `json:"driverDetails"`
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

type VehiclesResponse struct {
	Vehicles []Vehicles `json:"vehicles"`
}

type Vehicles struct {
	ID            string `json:"id"`
	DriverId      string `json:"driverId"`
	VehicleNumber string `json:"vehicleNumber"`
	VehicleInfo   string `json:"vehicleInfo"`
	NumberOfSeats int    `json:"numberOfSeats"`
	HasAC         bool   `json:"hasAC"`
	HasHeating    bool   `json:"hasHeating"`
	Status        string `json:"status"`
	// Picture is the address of the car's picture, empty when it has none
	Picture string `json:"picture"`
}

// carries the pin in the body so it never shows up in a url or access log
type PinRequest struct {
	Pin string `json:"pin"`
}

type ChangePinRequest struct {
	OldPin string `json:"oldPin"`
	NewPin string `json:"newPin"`
}

type ChangePinResponse struct {
	OTP string `json:"tempOTP"`
}

type ForgotPinResponse struct {
	OTP string `json:"tempOTP"`
}

type BookSeatRequest struct {
	RideId       string `json:"rideId"`
	Name         string `json:"name"`
	MobileNumber string `json:"mobileNumber"`
	Code         string `json:"code"`
	Seats        int    `json:"seats"`
	IsBook       bool   `json:"isBook"`
}

type BookSeatResponse struct {
	BookingId string `json:"bookingId"`
}
type BookedSeat struct {
	ID           string `json:"id"`
	BookingID    string `json:"bookingId"`
	MobileNumber string `json:"mobileNumber"`
	Name         string `json:"name"`
	Seats        int    `json:"seats"`
	Reserved     bool   `json:"reserved"`
}

type BookedSeatsResponse struct {
	Bookings []BookedSeat `json:"bookings"`
}

// NotificationSettingsRequest is a driver's whole place notification setting: while
// enabled, ride requests taking in one of the places are pushed to the driver. What is
// sent replaces what was saved before.
type NotificationSettingsRequest struct {
	Enabled bool     `json:"enabled"`
	Places  []string `json:"places"`
}

// WeeklyTipsRequest turns the weekly nudge to post rides on or off.
type WeeklyTipsRequest struct {
	Enabled bool `json:"enabled"`
}

type WeeklyTipsResponse struct {
	Enabled bool `json:"enabled"`
}

type NotificationSettingsResponse struct {
	Enabled bool     `json:"enabled"`
	Places  []string `json:"places"`
}

// RatingItem is one review a driver received. It says what the trip was and what was
// said, never who said it.
type RatingItem struct {
	Id        string    `json:"id"`
	Source    string    `json:"source"`
	Rating    int       `json:"rating"`
	Comment   string    `json:"comment"`
	TripName  string    `json:"tripName"`
	TripDate  string    `json:"tripDate"`
	CreatedAt time.Time `json:"createdAt"`
}

type DriverRatingsResponse struct {
	Rating     string       `json:"rating"`
	Votes      int          `json:"votes"`
	TotalPages int          `json:"totalPages"`
	Ratings    []RatingItem `json:"ratings"`
}

// DashboardResponse is everything a driver opens their dashboard tab for, in one call:
// the rides they offer, the Pick & Drop trips they drive, what owners paid them, how
// they are rated, and the few things waiting on them. Every figure is worked out in
// Pakistan time.
type DashboardResponse struct {
	Date           string            `json:"date"`
	Month          string            `json:"month"`
	ActiveVehicles int64             `json:"activeVehicles"`
	Rides          DashboardRides    `json:"rides"`
	Shifts         DashboardShifts   `json:"shifts"`
	Payments       DashboardPayments `json:"payments"`
	Rating         DashboardRating   `json:"rating"`
	Attention      []AttentionItem   `json:"attention"`
}

// DashboardRides is the ride share side. Upcoming rides are the active ones still to
// start, inProgress the ones between their start and their end. A ride closed after its
// end counts as completed in the month it started; a cancelled one as cancelled.
type DashboardRides struct {
	InProgress        int64              `json:"inProgress"`
	Upcoming          int64              `json:"upcoming"`
	Today             int64              `json:"today"`
	SeatsOffered      int64              `json:"seatsOffered"`
	SeatsBooked       int64              `json:"seatsBooked"`
	BookingsToConfirm int64              `json:"bookingsToConfirm"`
	OpenRideRequests  int64              `json:"openRideRequests"`
	NextRide          *DashboardRide     `json:"nextRide"`
	ThisMonth         DashboardRideMonth `json:"thisMonth"`
}

// DashboardRide is the ride under way, or else the next one to start.
type DashboardRide struct {
	RideId               string  `json:"rideId"`
	InProgress           bool    `json:"inProgress"`
	StartDatetime        string  `json:"startDatetime"`
	EstimatedEndDatetime string  `json:"estimatedEndDatetime"`
	StartLocation        string  `json:"startLocation"`
	EndLocation          string  `json:"endLocation"`
	NumberOfSeats        int     `json:"numberOfSeats"`
	SeatsTaken           int     `json:"seatsTaken"`
	Fare                 float64 `json:"fare"`
	VehicleNumber        string  `json:"vehicleNumber"`
	// what the driver can do with the ride from the dashboard
	Actions []DashboardAction `json:"actions"`
}

// DashboardRideMonth adds up the rides that started this month. estimatedFares is the
// fare times the seats booked, what the riders owe if everybody paid, since fares are
// paid outside the app.
type DashboardRideMonth struct {
	Completed      int64   `json:"completed"`
	Cancelled      int64   `json:"cancelled"`
	SeatsSold      int64   `json:"seatsSold"`
	EstimatedFares float64 `json:"estimatedFares"`
}

// DashboardShifts is the Pick & Drop trips the driver drives. All zero, with no next
// trip, for somebody who drives no shift.
type DashboardShifts struct {
	ActiveShifts       int64          `json:"activeShifts"`
	TripsToday         int64          `json:"tripsToday"`
	CompletedToday     int64          `json:"completedToday"`
	InTransit          int64          `json:"inTransit"`
	CompletedThisMonth int64          `json:"completedThisMonth"`
	MissedThisMonth    int64          `json:"missedThisMonth"`
	NextTrip           *DashboardTrip `json:"nextTrip"`
}

// DashboardTrip is the trip under way, or else the next one to drive. canStart says it
// can be started now, from an hour before it is due.
type DashboardTrip struct {
	ShiftId       string `json:"shiftId"`
	ShiftName     string `json:"shiftName"`
	ServiceName   string `json:"serviceName"`
	Date          string `json:"date"`
	StartTime     string `json:"startTime"`
	EndTime       string `json:"endTime"`
	Status        string `json:"status"`
	VehicleNumber string `json:"vehicleNumber"`
	CanStart      bool   `json:"canStart"`
	// what the driver can do with the trip from the dashboard
	Actions []DashboardAction `json:"actions"`
}

// DashboardPayments is what Pick & Drop owners paid the driver: the payments still
// waiting for them to say whether they arrived, and what reached them this month.
type DashboardPayments struct {
	ToAcknowledge       int64 `json:"toAcknowledge"`
	ToAcknowledgeAmount int64 `json:"toAcknowledgeAmount"`
	ReceivedThisMonth   int64 `json:"receivedThisMonth"`
}

// DashboardRating is the driver's rating overall, the last 30 days of it, and the
// latest reviews.
type DashboardRating struct {
	Average       string       `json:"average"`
	Votes         int          `json:"votes"`
	RecentAverage float64      `json:"recentAverage"`
	RecentCount   int64        `json:"recentCount"`
	LatestReviews []RatingItem `json:"latestReviews"`
}

// AttentionItem is one thing waiting on the driver, see constants.Attention_*, with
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

// PendingBooking is a booking on one of the driver's active rides they have not
// reserved yet, with the ride it is on. bookingId is what reserving takes.
type PendingBooking struct {
	BookingId     string `json:"bookingId"`
	Name          string `json:"name"`
	MobileNumber  string `json:"mobileNumber"`
	Seats         int    `json:"seats"`
	RideId        string `json:"rideId"`
	StartDatetime string `json:"startDatetime"`
	StartLocation string `json:"startLocation"`
	EndLocation   string `json:"endLocation"`
	VehicleNumber string `json:"vehicleNumber"`
}

type PendingBookingsResponse struct {
	TotalPages int              `json:"totalPages"`
	Bookings   []PendingBooking `json:"bookings"`
}

// ReserveBookingsRequest reserves several bookings at once, up to 100.
type ReserveBookingsRequest struct {
	BookingIds []string `json:"bookingIds"`
}

// ReserveBookingResult is one booking of a reserve call: applied, or skipped with why.
type ReserveBookingResult struct {
	BookingId string `json:"bookingId"`
	Applied   bool   `json:"applied"`
	Reason    string `json:"reason,omitempty"`
}

type ReserveBookingsResponse struct {
	Applied []ReserveBookingResult `json:"applied"`
	Skipped []ReserveBookingResult `json:"skipped"`
}

type pendingBookingRow struct {
	BookingID     string
	Name          string
	MobileNumber  string
	Seats         int
	RideID        string
	StartDatetime string
	StartLocation string
	EndLocation   string
	VehicleNumber string
}

// dashboardCountsRow is every count of the dashboard, read in one query.
type dashboardCountsRow struct {
	InProgress          int64
	Upcoming            int64
	Today               int64
	SeatsOffered        int64
	SeatsBooked         int64
	BookingsToConfirm   int64
	OpenRideRequests    int64
	CompletedRides      int64
	CancelledRides      int64
	SeatsSold           int64
	EstimatedFares      float64
	ActiveVehicles      int64
	ActiveShifts        int64
	TripsToday          int64
	CompletedToday      int64
	InTransit           int64
	CompletedTrips      int64
	MissedTrips         int64
	ToAcknowledge       int64
	ToAcknowledgeAmount int64
	ReceivedThisMonth   int64
	RecentAverage       float64
	RecentCount         int64
}

type dashboardRideRow struct {
	ID                   string
	StartDatetime        string
	EstimatedEndDatetime string
	StartLocation        string
	EndLocation          string
	NumberOfSeats        int
	SeatsTaken           int
	Fare                 float64
	VehicleNumber        string
}

type dashboardData struct {
	Today    string
	Month    string
	Now      string
	Counts   dashboardCountsRow
	NextRide *dashboardRideRow
	NextTrip *postgress.ShiftOccurrence
	Driver   postgress.UserAccount
	Reviews  []postgress.DriverRatingDetails
	// the bookings waiting to be reserved, at most a bulk call's worth, which is what
	// the dashboard's reserve all sends
	PendingBookingIds []string
}

// VerificationApplyRequest asks for the verified badge. Kind defaults to identity, the
// only kind there is today; the day documents are checked they travel in this body.
type VerificationApplyRequest struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// VerificationRequestItem is one verification request as its driver reads it.
type VerificationRequestItem struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Message    string     `json:"message"`
	ReviewNote string     `json:"reviewNote,omitempty"`
	ReviewedAt *time.Time `json:"reviewedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	// what was sent with it, never where it is kept
	Documents []VerificationDocumentItem `json:"documents"`
}

type VerificationDocumentItem struct {
	ID         string    `json:"id"`
	Label      string    `json:"label"`
	UploadedAt time.Time `json:"uploadedAt"`
}

// VerificationStatusResponse is where a driver stands: verified or not, whether they
// may ask now, and the latest request they made, whatever became of it.
type VerificationStatusResponse struct {
	Verified   bool                     `json:"verified"`
	VerifiedAt *time.Time               `json:"verifiedAt,omitempty"`
	CanApply   bool                     `json:"canApply"`
	Request    *VerificationRequestItem `json:"request,omitempty"`
}
