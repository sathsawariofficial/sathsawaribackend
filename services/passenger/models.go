package passenger

import "rideshare/pkgs/utils"

type BookSeatRequest struct {
	RideId       string `json:"rideId"`
	Name         string `json:"name"`
	MobileNumber string `json:"mobileNumber"`
	Seats        int    `json:"seats"`
	Code         string `json:"code"`
}

type CancelSeatRequest struct {
	BookingId    string `json:"bookingId"`
	MobileNumber string `json:"mobileNumber"`
}

type BookSeatResponse struct {
	BookingId string `json:"bookingId"`
}

type RideRequest struct {
	StartDatetime        string `json:"startDatetime"`
	EstimatedEndDatetime string `json:"estimatedEndDatetime"`
	NumberOfSeats        int    `json:"numberOfSeats"`
	StartLocation        string `json:"startLocation"`
	EndLocation          string `json:"endLocation"`
	RouteDetails         string `json:"routeDetails"`
	ContactNumber        string `json:"contactNumber"`
}

type RideRequestResponse struct {
	OpenURL   string `json:"openUrl"`
	RequestId string `json:"requestId"`
}

type GetRideRequest struct {
	StartDatetime        string `json:"startDatetime"`
	EstimatedEndDatetime string `json:"estimatedEndDatetime"`
	StartLocation        string `json:"startLocation"`
	EndLocation          string `json:"endLocation"`
}

type RideRequestDetails struct {
	ID                   string `json:"id"`
	ContactNumber        string `json:"contactNumber"`
	StartDatetime        string `json:"startDatetime"`
	EstimatedEndDatetime string `json:"estimatedEndDatetime"`
	NumberOfSeats        int    `json:"numberOfSeats"`
	StartLocation        string `json:"startLocation"`
	EndLocation          string `json:"endLocation"`
	RouteDetails         string `json:"routeDetails"`
	OpenURL              string `json:"openUrl"`
}

type RidesRequestsDetailsResponse struct {
	TotalPages int                  `json:"totalPages"`
	Rides      []RideRequestDetails `json:"rides"`
}

// AvailabilityDay is one day of a Pick & Drop passenger's weekly requirement: whether
// they need the service that day and, when they do, up to six places each with the
// time they need to be there.
type AvailabilityDay struct {
	DayOfWeek  int                   `json:"dayOfWeek"`
	IsRequired bool                  `json:"isRequired"`
	Locations  []utils.RouteLocation `json:"locations"`
}

// AvailabilityRequest replaces the days it carries in one call, a day left out stays
// as it was.
type AvailabilityRequest struct {
	Days []AvailabilityDay `json:"days"`
}

// AvailabilityResponse always carries the whole week, Monday to Sunday.
type AvailabilityResponse struct {
	ServiceId string            `json:"serviceId"`
	Days      []AvailabilityDay `json:"days"`
}

// NotificationSettingsRequest is the whole place notification setting of a passenger's
// device: while enabled, rides taking in one of the places are pushed to the fcm. What
// is sent replaces what was saved before.
type NotificationSettingsRequest struct {
	DeviceId string   `json:"deviceId"`
	FCM      string   `json:"fcm"`
	Enabled  bool     `json:"enabled"`
	Places   []string `json:"places"`
}

type NotificationSettingsResponse struct {
	DeviceId string   `json:"deviceId"`
	Enabled  bool     `json:"enabled"`
	Places   []string `json:"places"`
}

// RateRideRequest is what a passenger who booked a seat on a ride says about its driver.
type RateRideRequest struct {
	RideId  string `json:"rideId"`
	Rating  int    `json:"rating"`
	Comment string `json:"comment"`
}

type RateRideResponse struct {
	RideId string `json:"rideId"`
	Rating int    `json:"rating"`
}

// AccountTypeRequest switches the caller's own account type. Standard is the ordinary
// account, and every type that can have sub accounts (parent, for now) is the other
// choice. Going back to standard needs the sub accounts to be removed first.
type AccountTypeRequest struct {
	AccountType string `json:"accountType"`
}

type AccountTypeResponse struct {
	AccountType string `json:"accountType"`
	// MaxSubAccounts is how many sub accounts this type allows, zero for one that
	// cannot have any
	MaxSubAccounts int `json:"maxSubAccounts"`
}

// CreateSubAccountRequest makes a managed account for somebody the parent travels
// for, a child for instance. It has no number and no password of its own, because it
// is never signed into: the parent names it in the X-Sub-Account header.
type CreateSubAccountRequest struct {
	Name   string       `json:"name"`
	Gender utils.Gender `json:"gender"`
}

type UpdateSubAccountRequest struct {
	SubAccountId string       `json:"subAccountId"`
	Name         string       `json:"name"`
	Gender       utils.Gender `json:"gender"`
}

type SubAccountInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Gender      string `json:"gender"`
	Status      string `json:"status"`
	AccountType string `json:"accountType"`
	CreatedAt   string `json:"createdAt"`
}

type SubAccountsResponse struct {
	AccountType    string           `json:"accountType"`
	MaxSubAccounts int              `json:"maxSubAccounts"`
	Count          int              `json:"count"`
	SubAccounts    []SubAccountInfo `json:"subAccounts"`
}
