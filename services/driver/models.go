package driver

import "time"

// VehicleRegistrationRequest carries the seating details a fleet needs. They stay
// optional so a carpool only vehicle can still be registered without them, but a
// vehicle cannot join a group until it says how many seats it has.
type VehicleRegistrationRequest struct {
	VehicleNumber string `json:"vehicleNumber"`
	VehicleInfo   string `json:"vehicleInfo"`
	NumberOfSeats int    `json:"numberOfSeats"`
	HasAC         bool   `json:"hasAC"`
	HasHeating    bool   `json:"hasHeating"`
	Pin           string `json:"pin"`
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
	OTP       string `json:"tempOTP"`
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
