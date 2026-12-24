package website

import "github.com/gin-gonic/gin"

// Upstream holds the API handlers the site's own endpoints are answered by. They are
// handed in by main so that this package imports no other service.
type Upstream struct {
	Rides    gin.HandlerFunc
	Services gin.HandlerFunc
	Ride     gin.HandlerFunc
	Contact  gin.HandlerFunc
}

// apiRide is what the site reads out of the ride API. Fields it does not name, the
// driver's account id and booking code among them, never reach the public feed.
type apiRide struct {
	DriverName           string   `json:"driverName"`
	DriverMobile         string   `json:"driverMobile"`
	VehicleInfo          string   `json:"vehicleInfo"`
	VehicleNumber        string   `json:"vehicleNumber"`
	StartLocation        string   `json:"startLocation"`
	EndLocation          string   `json:"endLocation"`
	StartDatetime        string   `json:"startDatetime"`
	EstimatedEndDatetime string   `json:"estimatedEndDatetime"`
	RouteDetails         string   `json:"routeDetails"`
	RoutePoints          []string `json:"routePoints"`
	NumberOfSeats        int      `json:"numberOfSeats"`
	Fare                 float64  `json:"fare"`
	OpenURL              string   `json:"openUrl"`
}

type apiRides struct {
	TotalPages int       `json:"totalPages"`
	Rides      []apiRide `json:"rides"`
}

type apiSharedRide struct {
	Ride apiRide `json:"ride"`
}

type apiAdvertisement struct {
	ID          string   `json:"id"`
	ServiceId   string   `json:"serviceId"`
	ServiceName string   `json:"serviceName"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Fare        float64  `json:"fare"`
	DaysOfWeek  []int    `json:"daysOfWeek"`
	StartTime   string   `json:"startTime"`
	EndTime     string   `json:"endTime"`
	Locations   []adStop `json:"locations"`
	OpenURL     string   `json:"openUrl"`
}

type apiAdvertisements struct {
	TotalPages     int                `json:"totalPages"`
	Advertisements []apiAdvertisement `json:"advertisements"`
}

type FeedRide struct {
	Driver    string   `json:"driver"`
	Vehicle   string   `json:"vehicle"`
	Plate     string   `json:"plate"`
	Start     string   `json:"start"`
	End       string   `json:"end"`
	Departure string   `json:"departure"`
	Arrival   string   `json:"arrival"`
	Route     string   `json:"route"`
	Seats     int      `json:"seats"`
	Fare      float64  `json:"fare"`
	Stops     []string `json:"stops"`
	Link      *string  `json:"link"`
}

type RideFeedResponse struct {
	Rides []FeedRide `json:"rides"`
	Pages int        `json:"pages"`
}

type adStop struct {
	Location string `json:"location"`
	Time     string `json:"time"`
}

type FeedAdvertisement struct {
	ID          string   `json:"id"`
	Service     string   `json:"service"`
	Group       string   `json:"group"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Fare        float64  `json:"fare"`
	Days        []int    `json:"days"`
	Start       string   `json:"start"`
	End         string   `json:"end"`
	Stops       []adStop `json:"stops"`
	Link        *string  `json:"link"`
}

type ServiceFeedResponse struct {
	Pages int                 `json:"pages"`
	Ads   []FeedAdvertisement `json:"ads"`
}

type SharedRideResponse struct {
	Start     string   `json:"start"`
	End       string   `json:"end"`
	Departure string   `json:"departure"`
	Arrival   string   `json:"arrival"`
	Driver    string   `json:"driver"`
	Phone     *string  `json:"phone"`
	Vehicle   string   `json:"vehicle"`
	Plate     string   `json:"plate"`
	Seats     int      `json:"seats"`
	Fare      float64  `json:"fare"`
	Route     string   `json:"route"`
	Stops     []string `json:"stops"`
}

type ContactRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Number  string `json:"number"`
	Message string `json:"message"`
	Type    string `json:"type"`
}

type ContactResponse struct {
	Sent bool `json:"sent"`
}
