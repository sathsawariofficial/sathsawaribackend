package ride

import "rideshare/pkgs/database/postgress"

type RideCreationRequest struct {
	VehicleId            string   `json:"vehicleId"`
	StartDatetime        string   `json:"startDatetime"`
	EstimatedEndDatetime string   `json:"estimatedEndDatetime"`
	NumberOfSeats        int      `json:"numberOfSeats"`
	StartLocation        string   `json:"startLocation"`
	EndLocation          string   `json:"endLocation"`
	RoutePoints          []string `json:"routePoints"`
	Fare                 float64  `json:"fare"`
	RouteDetails         string   `json:"routeDetails"`
	IsRecurring          bool     `json:"isRecurring"`
	MakeTemplate         bool     `json:"makeTemplate"`
	Frequency            int      `json:"frequency"`  // for how long will this happen
	Period               int      `json:"period"`     // whats the period like daily, weekly, monthly
	DaysOfWeek           []int    `json:"daysOfWeek"` // if monthly or weekly than for how many days of the week
	EXTDriverId          string   `json:"-"`
}

type RideResponse struct {
	RideId string `json:"rideId"`
}

type RidesDetailsResponse struct {
	TotalPages int           `json:"totalPages"`
	Rides      []RideDetails `json:"rides"`
}

type DriverRideResponse struct {
	DriverId   string        `json:"driverId"`
	Message    string        `json:"message"`
	TotalPages int           `json:"totalPages"`
	Rides      []RideDetails `json:"rides"`
}

type RideDetailsWithChildrenResponse struct {
	Ride       RideDetails   `json:"ride"`
	ChildRides []RideDetails `json:"childRides"`
}

type CreateRideResponse struct {
	Id      string `json:"id"`
	IsPro   bool   `json:"isPro"`
	OpenURL string `json:"openUrl"`
}

type RideDetails struct {
	ID           string `json:"id,omitempty"`
	DriverID     string `json:"driverId,omitempty"`
	DriverName   string `json:"driverName,omitempty"`
	DriverMobile string `json:"driverMobile,omitempty"`
	Rating       string `json:"rating,omitempty"`
	// DriverVerified is the verified badge, present only when the driver has it
	DriverVerified       bool     `json:"driverVerified,omitempty"`
	VehicleId            string   `json:"vehicleId,omitempty"`
	VehicleNumber        string   `json:"vehicleNumber,omitempty"`
	VehicleInfo          string   `json:"vehicleInfo,omitempty"`
	StartDatetime        string   `json:"startDatetime,omitempty"`
	EstimatedEndDatetime string   `json:"estimatedEndDatetime,omitempty"`
	NumberOfSeats        int      `json:"numberOfSeats,omitempty"`
	SeatsTaken           int      `json:"seatsTaken,omitempty"`
	StartLocation        string   `json:"startLocation,omitempty"`
	EndLocation          string   `json:"endLocation,omitempty"`
	RoutePoints          []string `json:"routePoints,omitempty"`
	Code                 string   `json:"code,omitempty"`
	Fare                 float64  `json:"fare,omitempty"`
	RouteDetails         string   `json:"routeDetails,omitempty"`
	ParentRideId         string   `json:"parent_id,omitempty"`
	IsActive             bool     `json:"isActive,omitempty"`
	OpenURL              string   `json:"openUrl,omitempty"`
}

// UpdateRideRequest changes only what is sent. The time and the places can be changed
// until 30 minutes before the ride starts, and riders holding a seat are told.
type UpdateRideRequest struct {
	Status               *string   `json:"status"`
	NumberOfSeats        int       `json:"numberOfSeats"`
	StartDatetime        *string   `json:"startDatetime"`
	EstimatedEndDatetime *string   `json:"estimatedEndDatetime"`
	StartLocation        *string   `json:"startLocation"`
	EndLocation          *string   `json:"endLocation"`
	RoutePoints          *[]string `json:"routePoints"`
	RouteDetails         *string   `json:"routeDetails"`
	Fare                 *float64  `json:"fare"`
}

// EditsRide says whether the request moves the ride in time or in space, which is
// what the 30 minute rule is about, as opposed to its seats or its status.
func (request UpdateRideRequest) EditsRide() bool {
	return request.StartDatetime != nil || request.EstimatedEndDatetime != nil || request.StartLocation != nil ||
		request.EndLocation != nil || request.RoutePoints != nil || request.RouteDetails != nil || request.Fare != nil
}

// MovesRide says whether the request changes when or where the ride goes, which is
// what riders are told about, apart from the fare.
func (request UpdateRideRequest) MovesRide() bool {
	return request.StartDatetime != nil || request.EstimatedEndDatetime != nil || request.StartLocation != nil ||
		request.EndLocation != nil || request.RoutePoints != nil || request.RouteDetails != nil
}

type BookSeatRequest struct {
	RideId        string `json:"rideId"`
	PassengerId   string `json:"passengerId"`
	Name          string `json:"name"`
	MobileNumber  string `json:"mobileNumber"`
	NumberOfSeats int    `json:"numberOfSeats"`
}

type BookSeats struct {
	RideId       string `json:"rideId"`
	PassengerId  string `json:"passengerId,omitempty"`
	Name         string `json:"name,omitempty"`
	MobileNumber string `json:"mobileNumber,omitempty"`
}

type RideTemplate struct {
	ID                   string  `json:"id"`
	RideID               string  `json:"rideId"`
	DriverID             string  `json:"driverId"`
	VehicleID            string  `json:"vehicleId"`
	VehicleNumber        string  `json:"vehicleNumber"`
	VehicleInfo          string  `json:"vehicleInfo"`
	StartDatetime        string  `json:"startDatetime"`
	EstimatedEndDatetime string  `json:"estimatedEndDatetime"`
	NumberOfSeats        int     `json:"numberOfSeats"`
	SeatsTaken           int     `json:"seatsTaken"`
	StartLocation        string  `json:"startLocation"`
	EndLocation          string  `json:"endLocation"`
	Fare                 float64 `json:"fare"`
	RouteDetails         string  `json:"routeDetails"`
}

type SeriesRideInfo struct {
	RideId               string `json:"rideId"`
	StartDatetime        string `json:"startDatetime"`
	EstimatedEndDatetime string `json:"estimatedEndDatetime"`
	NumberOfSeats        int    `json:"numberOfSeats"`
	SeatsTaken           int    `json:"seatsTaken"`
}

type SkippedRideInfo struct {
	SeriesRideInfo
	ReasonCode string `json:"reasonCode"`
	Message    string `json:"message"`
}

type CancelRideSeriesResponse struct {
	RootRideId   string            `json:"rootRideId"`
	DeletedRides []SeriesRideInfo  `json:"deletedRides"`
	SkippedRides []SkippedRideInfo `json:"skippedRides"`
}

// SkippedRide pairs a ride that was not deleted by CancelRideSeries with the
// reason it was skipped.
type SkippedRide struct {
	Ride       postgress.Ride
	ReasonCode string
	Message    string
}
