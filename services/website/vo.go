package website

import (
	"slices"
	"strings"

	"rideshare/pkgs/constants"
)

// ownLink keeps a share link only when it is one of ours of the kind expected
func ownLink(link, base string) *string {
	if !strings.HasPrefix(link, base) {
		return nil
	}
	return &link
}

func rideFeedResp(data apiRides) RideFeedResponse {
	rides := []FeedRide{}
	for _, r := range data.Rides {
		stops := []string{}
		for _, p := range r.RoutePoints {
			if p != "" {
				stops = append(stops, p)
			}
		}
		rides = append(rides, FeedRide{
			Driver: r.DriverName, Vehicle: r.VehicleInfo, Plate: r.VehicleNumber,
			Start: r.StartLocation, End: r.EndLocation, Departure: r.StartDatetime,
			Arrival: r.EstimatedEndDatetime, Route: r.RouteDetails,
			Seats: r.NumberOfSeats, Fare: r.Fare, Stops: stops,
			Link: ownLink(r.OpenURL, constants.RIDE_BASE_URL),
		})
	}
	return RideFeedResponse{Rides: rides, Pages: max(data.TotalPages, 1)}
}

func serviceFeedResp(data apiAdvertisements) ServiceFeedResponse {
	ads := []FeedAdvertisement{}
	for _, ad := range data.Advertisements {
		days := append([]int{}, ad.DaysOfWeek...)
		slices.Sort(days)

		group := ad.ServiceId
		if group == "" {
			group = ad.ServiceName
		}

		ads = append(ads, FeedAdvertisement{
			ID: ad.ID, Service: strings.TrimSpace(ad.ServiceName), Group: group,
			Title: ad.Title, Description: ad.Description, Fare: ad.Fare,
			Days: slices.Compact(days), Start: ad.StartTime, End: ad.EndTime,
			Stops: append([]adStop{}, ad.Locations...),
			Link:  ownLink(ad.OpenURL, constants.PICKDROP_AD_BASE_URL),
		})
	}
	return ServiceFeedResponse{Pages: max(data.TotalPages, 1), Ads: ads}
}

func sharedRideResp(r apiRide) SharedRideResponse {
	var phone *string
	if number := separators.ReplaceAllString(r.DriverMobile, ""); phoneNumber.MatchString(number) {
		phone = &number
	}

	// the two ends are shown already, so they are not repeated among the stops
	stops := []string{}
	for _, p := range r.RoutePoints {
		stop := strings.TrimSpace(p)
		if stop != "" && !strings.EqualFold(stop, strings.TrimSpace(r.StartLocation)) &&
			!strings.EqualFold(stop, strings.TrimSpace(r.EndLocation)) {
			stops = append(stops, p)
		}
	}

	return SharedRideResponse{
		Start: r.StartLocation, End: r.EndLocation, Departure: r.StartDatetime,
		Arrival: r.EstimatedEndDatetime, Driver: r.DriverName, Phone: phone,
		Vehicle: r.VehicleInfo, Plate: r.VehicleNumber, Seats: r.NumberOfSeats,
		Fare: r.Fare, Route: r.RouteDetails, Stops: stops,
	}
}
