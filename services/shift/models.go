package shift

import (
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/utils"
	"time"
)

// ShiftPassengerInput places one passenger on a shift, waiting at the stop of the
// route with this sequence number, counting from 1.
type ShiftPassengerInput struct {
	PassengerId      string `json:"passengerId"`
	LocationSequence int    `json:"locationSequence"`
}

// CreateShiftRequest builds one recurring shift. It runs on its days of the week
// from the start date, until the end date when one is given, from the time of its
// first location to the time of its last. It is one shift however many days it runs,
// and it is named after its vehicle's number.
type CreateShiftRequest struct {
	DriverId   string                `json:"driverId"`
	VehicleId  string                `json:"vehicleId"`
	DaysOfWeek []int                 `json:"daysOfWeek"`
	StartDate  string                `json:"startDate"`
	EndDate    string                `json:"endDate"`
	Locations  []utils.RouteLocation `json:"locations"`
	Passengers []ShiftPassengerInput `json:"passengers"`
	// a term shift is the long running kind, monthly or whatever the dates make it. It
	// needs an end date, its owner is warned as that nears and can extend it, and
	// passengers of the service can ask for a seat on it.
	Term bool `json:"term"`
	// returnShift builds the way back together with this shift
	ReturnShift *ReturnShiftInput `json:"returnShift"`
}

// CreateShiftFromPollRequest builds a shift from a chat poll. The vehicle is the
// poll's, the driver is the poll's unless one is named here, and a poll without one
// needs it. extraStops are stops nobody voted on, such as the school everybody is
// dropped at; they are placed among the poll's stops by their time.
type CreateShiftFromPollRequest struct {
	PollId              string                `json:"pollId"`
	DriverId            string                `json:"driverId"`
	DaysOfWeek          []int                 `json:"daysOfWeek"`
	StartDate           string                `json:"startDate"`
	EndDate             string                `json:"endDate"`
	Term                bool                  `json:"term"`
	ExtraStops          []utils.RouteLocation `json:"extraStops"`
	ExcludePassengerIds []string              `json:"excludePassengerIds"`
	ReturnShift         *ReturnShiftInput     `json:"returnShift"`
}

// pollPost is what the group a poll was in is told once a shift is built from it.
type pollPost struct {
	Group   postgress.ChatGroup
	Message postgress.ChatMessage
}

// ReturnShiftInput is the way back of a shift. It is a shift of its own with the same
// driver, vehicle, days, dates and kind (term or not) as the one it returns, only the
// route differs. Every passenger of the outbound shift is placed on it at the stop
// mirroring theirs, which is why a route carrying passengers needs the same number of
// stops. Once built it is edited and deleted like any other shift.
type ReturnShiftInput struct {
	Locations []utils.RouteLocation `json:"locations"`
}

type CreateShiftResponse struct {
	ShiftId string   `json:"shiftId"`
	Seats   SeatInfo `json:"seats"`
	OpenURL string   `json:"openUrl"`
	// set when a return shift was built too
	ReturnShiftId string `json:"returnShiftId,omitempty"`
	ReturnOpenURL string `json:"returnOpenUrl,omitempty"`
}

// UpdateShiftRequest edits a shift. Every field but the shift is optional and a
// field left out stays as it is. An empty endDate makes the shift open ended again,
// and locations replace the whole route. A new vehicle renames the shift after it.
type UpdateShiftRequest struct {
	ShiftId    string                `json:"shiftId"`
	DriverId   *string               `json:"driverId"`
	VehicleId  *string               `json:"vehicleId"`
	DaysOfWeek []int                 `json:"daysOfWeek"`
	StartDate  *string               `json:"startDate"`
	EndDate    *string               `json:"endDate"`
	Locations  []utils.RouteLocation `json:"locations"`

	// set by ExtendShift, which may only move the end of a term shift later
	extendOnly bool
}

// ExtendShiftRequest gives a term shift a later end date.
type ExtendShiftRequest struct {
	ShiftId string `json:"shiftId"`
	EndDate string `json:"endDate"`
}

// ShiftJoinInput is a passenger asking for a seat on a term shift, boarding at the stop
// of its route with this sequence number.
type ShiftJoinInput struct {
	ShiftId          string `json:"shiftId"`
	LocationSequence int    `json:"locationSequence"`
	Note             string `json:"note"`
}

type ShiftJoinResponse struct {
	RequestId string `json:"requestId"`
}

// ShiftJoinDecision approves or rejects one join request, a reason may go with a
// rejection.
type ShiftJoinDecision struct {
	RequestId string `json:"requestId"`
	Approve   bool   `json:"approve"`
	Reason    string `json:"reason"`
}

type DecideShiftJoinsRequest struct {
	Decisions []ShiftJoinDecision `json:"decisions"`
}

type ShiftJoinResult struct {
	RequestId string `json:"requestId"`
	Approved  bool   `json:"approved"`
	Applied   bool   `json:"applied"`
	Reason    string `json:"reason,omitempty"`
}

type DecideShiftJoinsResponse struct {
	Applied []ShiftJoinResult `json:"applied"`
	Skipped []ShiftJoinResult `json:"skipped"`
}

type ShiftJoinItem struct {
	ID               string     `json:"id"`
	ShiftId          string     `json:"shiftId"`
	ShiftName        string     `json:"shiftName"`
	ShiftStatus      string     `json:"shiftStatus"`
	ServiceId        string     `json:"serviceId"`
	ServiceName      string     `json:"serviceName"`
	PassengerId      string     `json:"passengerId"`
	PassengerName    string     `json:"passengerName"`
	PassengerMobile  string     `json:"passengerMobile,omitempty"`
	LocationSequence int        `json:"locationSequence"`
	Location         string     `json:"location"`
	Time             string     `json:"time"`
	Note             string     `json:"note"`
	Status           string     `json:"status"`
	Seats            SeatInfo   `json:"seats"`
	RequestedAt      time.Time  `json:"requestedAt"`
	DecidedAt        *time.Time `json:"decidedAt,omitempty"`
	DecisionNote     string     `json:"decisionNote,omitempty"`
}

type ShiftJoinsResponse struct {
	TotalPages int             `json:"totalPages"`
	Requests   []ShiftJoinItem `json:"requests"`
}

// UpdateShiftPassengersRequest adds, moves and removes passengers in one call, all
// judged against the seats the shift will have once every change lands.
type UpdateShiftPassengersRequest struct {
	ShiftId string                `json:"shiftId"`
	Add     []ShiftPassengerInput `json:"add"`
	Move    []ShiftPassengerInput `json:"move"`
	Remove  []string              `json:"remove"`
}

type UpdateShiftPassengersResponse struct {
	Added   []string `json:"added"`
	Moved   []string `json:"moved"`
	Removed []string `json:"removed"`
	Seats   SeatInfo `json:"seats"`
}

type SeatInfo struct {
	TotalSeats     int `json:"totalSeats"`
	OccupiedSeats  int `json:"occupiedSeats"`
	RemainingSeats int `json:"remainingSeats"`
}

// ShiftLocationDetail is one stop of a route. The same shape is frozen into every
// occurrence, which is why travel history can still show a route that later changed.
type ShiftLocationDetail struct {
	Sequence int     `json:"sequence"`
	Location string  `json:"location"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Time     string  `json:"time"`
}

type ShiftPassengerDetail struct {
	PassengerId      string     `json:"passengerId"`
	PassengerName    string     `json:"passengerName"`
	PassengerMobile  string     `json:"passengerMobile,omitempty"`
	LocationSequence int        `json:"locationSequence"`
	Location         string     `json:"location"`
	Time             string     `json:"time"`
	AddedAt          *time.Time `json:"addedAt,omitempty"`
}

type ShiftSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ServiceId    string `json:"serviceId"`
	ServiceName  string `json:"serviceName"`
	DriverId     string `json:"driverId"`
	DriverName   string `json:"driverName"`
	DriverMobile string `json:"driverMobile"`
	// the driver was suspended or switched driving off, the owner assigns another one
	DriverSuspended bool   `json:"driverSuspended"`
	VehicleId       string `json:"vehicleId"`
	VehicleNumber   string `json:"vehicleNumber"`
	VehicleInfo     string `json:"vehicleInfo"`
	// the driver who brought the vehicle, a member who joined with vehicles only is
	// never the driver of their own vehicle's shift
	VehicleOwnerId   string   `json:"vehicleOwnerId"`
	VehicleOwnerName string   `json:"vehicleOwnerName"`
	DaysOfWeek       []int    `json:"daysOfWeek"`
	StartDate        string   `json:"startDate"`
	EndDate          string   `json:"endDate"`
	StartTime        string   `json:"startTime"`
	EndTime          string   `json:"endTime"`
	Seats            SeatInfo `json:"seats"`
	Status           string   `json:"status"`
	// a long running shift: it has an end date, can be extended and takes join requests
	Term bool `json:"term"`
	// the shift this one is the way back for, empty when it is not a return shift
	ReturnOfShiftId string `json:"returnOfShiftId,omitempty"`
	// a term shift whose end is within the warning window, the owner should extend it
	EndingSoon bool `json:"endingSoon"`
	// how the passenger reading stands with it: "on_shift" or "request_pending", empty
	// when neither. canRequestSeat says they may ask for a seat right now. Both are
	// given to a passenger only.
	MyStatus       string `json:"myStatus,omitempty"`
	CanRequestSeat bool   `json:"canRequestSeat,omitempty"`
	NextOccurrence string `json:"nextOccurrence"`
	// the shift's share link, given while the shift is active
	OpenURL   string    `json:"openUrl,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// ShiftDetailResponse is a shift with its route, its passengers and its newest
// announcements, the older ones are paged through the announcements list. A passenger
// reading it gets myStop and nobody else's mobile number.
type ShiftDetailResponse struct {
	Shift             ShiftSummary           `json:"shift"`
	Route             []ShiftLocationDetail  `json:"route"`
	Passengers        []ShiftPassengerDetail `json:"passengers"`
	MyStop            *ShiftPassengerDetail  `json:"myStop,omitempty"`
	Announcements     []AnnouncementItem     `json:"announcements"`
	AnnouncementPages int                    `json:"announcementPages"`
}

type ShiftsResponse struct {
	TotalPages int            `json:"totalPages"`
	Shifts     []ShiftSummary `json:"shifts"`
}

type ShiftHistoryItem struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	DriverName    string     `json:"driverName"`
	VehicleNumber string     `json:"vehicleNumber"`
	DaysOfWeek    []int      `json:"daysOfWeek"`
	StartDate     string     `json:"startDate"`
	EndDate       string     `json:"endDate"`
	StartTime     string     `json:"startTime"`
	EndTime       string     `json:"endTime"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"createdAt"`
	DeletedAt     *time.Time `json:"deletedAt"`
}

type ShiftHistoryResponse struct {
	TotalPages int                `json:"totalPages"`
	Shifts     []ShiftHistoryItem `json:"shifts"`
}

// PassengerHistoryItem is one stint of one passenger on one shift, read from rows that
// are never deleted, so it outlives the passenger leaving and the shift being deleted.
type PassengerHistoryItem struct {
	ShiftPassengerId string     `json:"shiftPassengerId"`
	ShiftId          string     `json:"shiftId"`
	ShiftName        string     `json:"shiftName"`
	ShiftStatus      string     `json:"shiftStatus"`
	PassengerId      string     `json:"passengerId"`
	PassengerName    string     `json:"passengerName"`
	PassengerMobile  string     `json:"passengerMobile"`
	LocationSequence int        `json:"locationSequence"`
	Status           string     `json:"status"`
	RemovalReason    string     `json:"removalReason,omitempty"`
	JoinedServiceAt  *time.Time `json:"joinedServiceAt"`
	AddedAt          time.Time  `json:"addedAt"`
	RemovedAt        *time.Time `json:"removedAt"`
	TripsPresent     int64      `json:"tripsPresent"`
	TripsAbsent      int64      `json:"tripsAbsent"`
}

type PassengerHistoryResponse struct {
	TotalPages int                    `json:"totalPages"`
	History    []PassengerHistoryItem `json:"history"`
}

// TripSummary is one trip, one day a shift runs. Its status is scheduled until the
// driver starts it, in_transit while they drive it, completed at its last stop, and
// missed when nobody started it.
type TripSummary struct {
	OccurrenceId  string     `json:"occurrenceId"`
	ShiftId       string     `json:"shiftId"`
	ShiftName     string     `json:"shiftName"`
	ServiceId     string     `json:"serviceId"`
	ServiceName   string     `json:"serviceName"`
	Date          string     `json:"date"`
	StartTime     string     `json:"startTime"`
	EndTime       string     `json:"endTime"`
	DriverId      string     `json:"driverId"`
	DriverName    string     `json:"driverName"`
	DriverMobile  string     `json:"driverMobile"`
	VehicleNumber string     `json:"vehicleNumber"`
	Status        string     `json:"status"`
	StartedAt     *time.Time `json:"startedAt"`
	CompletedAt   *time.Time `json:"completedAt"`
	// completed by the system because the driver never marked the last stop
	AutoCompleted bool `json:"autoCompleted"`
	StopCount     int  `json:"stopCount"`
	// the last stop the driver marked, 0 and no reachedStop before the first
	ReachedSequence int                  `json:"reachedSequence"`
	ReachedStop     *ShiftLocationDetail `json:"reachedStop"`
	// where the driver heads next: the next stop somebody travels from, or the last
	// stop once nobody is left to pick up. Empty when the trip is over.
	NextStop     *ShiftLocationDetail `json:"nextStop"`
	PresentCount int64                `json:"presentCount"`
	AbsentCount  int64                `json:"absentCount"`
	// only on a passenger's own trips: their stop, whether they travel, their rating
	MyStop       *ShiftPassengerDetail `json:"myStop,omitempty"`
	MyAttendance string                `json:"myAttendance,omitempty"`
	MyRating     *int                  `json:"myRating,omitempty"`
}

type TripsResponse struct {
	TotalPages int           `json:"totalPages"`
	Trips      []TripSummary `json:"trips"`
}

// TripStop is one stop of a trip, how far the driver has got with it, pending, reached
// or skipped, and who travels from it that day.
type TripStop struct {
	Sequence   int               `json:"sequence"`
	Location   string            `json:"location"`
	Lat        float64           `json:"lat"`
	Lng        float64           `json:"lng"`
	Time       string            `json:"time"`
	Status     string            `json:"status"`
	ReachedAt  *time.Time        `json:"reachedAt"`
	Passengers []AttendanceEntry `json:"passengers"`
}

// TripDetailResponse is one trip with every stop, and the newest announcements of its
// shift. Absent lists everybody not travelling that day, in route order, whoever
// marked them. A passenger reading it gets their own stop and nobody else's number.
type TripDetailResponse struct {
	Trip              TripSummary        `json:"trip"`
	Stops             []TripStop         `json:"stops"`
	Absent            []AttendanceEntry  `json:"absent"`
	Announcements     []AnnouncementItem `json:"announcements"`
	AnnouncementPages int                `json:"announcementPages"`
}

// StartTripRequest starts the shift's trip that is due, from an hour before its start.
type StartTripRequest struct {
	ShiftId string `json:"shiftId"`
}

// ReachStopRequest marks a stop of the trip under way reached, by its sequence on the route.
type ReachStopRequest struct {
	ShiftId  string `json:"shiftId"`
	Sequence int    `json:"sequence"`
}

type AttendanceEntry struct {
	PassengerId      string     `json:"passengerId"`
	PassengerName    string     `json:"passengerName"`
	PassengerMobile  string     `json:"passengerMobile,omitempty"`
	LocationSequence int        `json:"locationSequence"`
	Location         string     `json:"location"`
	Time             string     `json:"time"`
	Status           string     `json:"status"`
	MarkedAt         *time.Time `json:"markedAt"`
	// passenger or driver, whoever changed it last; empty while nobody has
	MarkedBy string `json:"markedBy"`
	IsMe     bool   `json:"isMe,omitempty"`
}

// DriverAttendanceRequest is the driver of one trip marking some of its passengers
// absent, or travelling again, before the trip starts or while it is under way.
type DriverAttendanceRequest struct {
	ShiftId      string   `json:"shiftId"`
	Date         string   `json:"date"`
	PassengerIds []string `json:"passengerIds"`
	Status       string   `json:"status"`
}

// MarkAttendanceRequest marks the calling passenger absent, or present again, for one
// date the shift runs on.
type MarkAttendanceRequest struct {
	ShiftId string `json:"shiftId"`
	Date    string `json:"date"`
	Status  string `json:"status"`
}

type MarkAttendanceResponse struct {
	ShiftId string `json:"shiftId"`
	Date    string `json:"date"`
	Status  string `json:"status"`
	Changed bool   `json:"changed"`
}

// RateShiftTripRequest is what a passenger who travelled on one day of a shift says
// about the driver of that day.
type RateShiftTripRequest struct {
	ShiftId string `json:"shiftId"`
	Date    string `json:"date"`
	Rating  int    `json:"rating"`
	Comment string `json:"comment"`
}

type RateShiftTripResponse struct {
	ShiftId string `json:"shiftId"`
	Date    string `json:"date"`
	Rating  int    `json:"rating"`
}

// AnnouncementRequest is what the owner or the driver of a shift tells everybody on it.
type AnnouncementRequest struct {
	ShiftId string `json:"shiftId"`
	Message string `json:"message"`
}

type AnnouncementResponse struct {
	AnnouncementId string `json:"announcementId"`
	Recipients     int    `json:"recipients"`
}

type AnnouncementItem struct {
	ID         string `json:"id"`
	Message    string `json:"message"`
	AuthorId   string `json:"authorId"`
	AuthorName string `json:"authorName"`
	// owner or driver
	AuthorRole string    `json:"authorRole"`
	CreatedAt  time.Time `json:"createdAt"`
}

type AnnouncementsResponse struct {
	TotalPages    int                `json:"totalPages"`
	Announcements []AnnouncementItem `json:"announcements"`
}

// ShiftRequestInput is a passenger's recurring requirement put out for owners to find.
// serviceId is optional, a request addressed to one service is shown only to its owner.
type ShiftRequestInput struct {
	ServiceId     string                `json:"serviceId"`
	DaysOfWeek    []int                 `json:"daysOfWeek"`
	ContactNumber string                `json:"contactNumber"`
	Note          string                `json:"note"`
	Locations     []utils.RouteLocation `json:"locations"`
}

type ShiftRequestResponse struct {
	RequestId string `json:"requestId"`
	OpenURL   string `json:"openUrl"`
}

type ShiftRequestItem struct {
	ID            string                `json:"id"`
	ServiceId     string                `json:"serviceId"`
	ServiceName   string                `json:"serviceName"`
	PassengerName string                `json:"passengerName"`
	ContactNumber string                `json:"contactNumber"`
	Note          string                `json:"note"`
	DaysOfWeek    []int                 `json:"daysOfWeek"`
	StartTime     string                `json:"startTime"`
	EndTime       string                `json:"endTime"`
	Locations     []utils.RouteLocation `json:"locations"`
	OpenURL       string                `json:"openUrl"`
	CreatedAt     time.Time             `json:"createdAt"`
}

type ShiftRequestsResponse struct {
	TotalPages int                `json:"totalPages"`
	Requests   []ShiftRequestItem `json:"requests"`
}

// notice is a notification worked out inside a transaction, sent only once it commits.
type notice struct {
	UserId   string
	UserType string
	Type     string
	Title    string
	Message  string
}

// shiftContext is a shift together with everything its notifications need.
type shiftContext struct {
	Shift      postgress.Shift
	Service    postgress.PickDropService
	Driver     postgress.UserAccount
	Vehicle    postgress.Vehicle
	Locations  []postgress.ShiftLocation
	Passengers []postgress.ShiftPassenger
	Names      map[string]string
	// the driver or the vehicle was swapped while a trip of the shift was under way,
	// LiveRiders are the passengers travelling on that trip
	LiveTrip   bool
	LiveRiders []string
}

type passengerChange struct {
	shiftContext
	Added   []postgress.ShiftPassenger
	Moved   []postgress.ShiftPassenger
	Removed []postgress.ShiftPassenger
}

type attendanceChange struct {
	Changed       bool
	Occurrence    postgress.ShiftOccurrence
	Attendance    postgress.ShiftAttendance
	OwnerId       string
	PassengerName string
}

// driverAttendanceChange is what a driver's marking changed: the passengers whose
// attendance it flipped, and who to tell.
type driverAttendanceChange struct {
	Occurrence postgress.ShiftOccurrence
	Status     string
	Changed    []postgress.ShiftAttendance
	Names      map[string]string
	DriverName string
	OwnerId    string
}

// shiftView is a shift as its detail shows it, with one page of its announcements.
type shiftView struct {
	Details            postgress.ShiftDetails
	Locations          []postgress.ShiftLocation
	Passengers         []postgress.ShiftPassengerDetails
	Announcements      []postgress.ShiftAnnouncementDetails
	TotalAnnouncements int64
}

// tripChange is a trip its driver just moved along, with everything the notifications
// about it need: its frozen route, who travels from which stop, and the owner.
type tripChange struct {
	Occurrence postgress.ShiftOccurrence
	Route      []ShiftLocationDetail
	Travelling []postgress.ShiftAttendance
	OwnerId    string
	// the stop just reached, 0 when the trip was only started
	Reached   int
	Completed bool
	At        time.Time
}

type announcementResult struct {
	Announcement postgress.ShiftAnnouncement
	Recipients   []notice
}

// shiftListFilter narrows a shift list the way the ride search does: search matches the
// vehicle number or any place on the route, start_time keeps trips that start at or
// after it and end_time trips that are over by then.
type shiftListFilter struct {
	Status    string
	DayOfWeek int
	Search    string
	StartTime string
	EndTime   string
	// "true" keeps term shifts only, "false" the others, empty both
	Term string
}

// tripFilter narrows a trip list by status, all of them when none is asked for, by
// day and by shift.
type tripFilter struct {
	Status  string
	Date    string
	ShiftId string
}

type shiftRequestSearch struct {
	Search    string
	DayOfWeek int
	StartTime string
	EndTime   string
}

// TripLocationRequest is one point from the driver's phone, as a form in the shape the
// Traccar client SDK sends it, or the same names as JSON. Speed is in knots, timestamp
// in seconds since 1970. Which trip it belongs to is the one the driver is driving.
type TripLocationRequest struct {
	Latitude  *float64 `form:"lat" json:"lat"`
	Longitude *float64 `form:"lon" json:"lon"`
	Timestamp int64    `form:"timestamp" json:"timestamp"`
	Accuracy  float64  `form:"accuracy" json:"accuracy"`
	Speed     float64  `form:"speed" json:"speed"`
	Bearing   float64  `form:"bearing" json:"bearing"`
}

// TripLocation is where the driver of a trip last was.
type TripLocation struct {
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	Accuracy   float64   `json:"accuracy"`
	SpeedKmh   float64   `json:"speedKmh"`
	Bearing    float64   `json:"bearing"`
	RecordedAt time.Time `json:"recordedAt"`
}

// TripLocationResponse says whether a trip is being followed, until when, and where
// its driver last was. Location is null until the driver's phone has sent a point.
type TripLocationResponse struct {
	ShiftId      string        `json:"shiftId"`
	Date         string        `json:"date"`
	Status       string        `json:"status"`
	Sharing      bool          `json:"sharing"`
	SharingUntil *time.Time    `json:"sharingUntil"`
	Location     *TripLocation `json:"location"`
}

// storedTripLocation is a point as redis keeps it, with whose phone sent it, so that a
// trip handed to another driver does not show where the previous one is.
type storedTripLocation struct {
	DriverId string       `json:"driverId"`
	Location TripLocation `json:"location"`
}
