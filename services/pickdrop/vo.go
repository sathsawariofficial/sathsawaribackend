package pickdrop

import (
	"fmt"
	"net/http"
	"net/url"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/utils"
)

func enableServiceResp(serviceId string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Created_Successfully, "Pick & Drop service"),
		Data: EnableServiceResponse{
			ServiceId: serviceId,
			OpenURL:   utils.CreateOpenRideLink(constants.LIKE_TYPE_PICKDROP_URL, utils.GenerateShortCode(serviceId)),
		},
	}
}

func joinRequestResp(requestId string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Request_Received_Successfully,
		Data: JoinRequestResponse{
			RequestId: requestId,
		},
	}
}

func vehicleWithdrawnResp(requestWithdrawn bool) utils.APIResponse {
	message := fmt.Sprintf(constants.Success_Info, "Vehicle withdrawn")
	if requestWithdrawn {
		message = fmt.Sprintf(constants.Success_Info, "Vehicle and join request withdrawn")
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: message,
		Data:    VehicleWithdrawnResponse{RequestWithdrawn: requestWithdrawn},
	}
}

func mapServiceSummary(details *postgress.PickDropServiceDetails) *ServiceSummary {
	if details == nil {
		return nil
	}

	return &ServiceSummary{
		ID:            details.ID,
		Name:          details.Name,
		Description:   details.Description,
		OwnerDriverId: details.OwnerDriverID,
		OwnerName:     details.OwnerName,
		OwnerMobile:   details.OwnerMobile,
		Status:        details.Status,
		OpenURL:       serviceLink(details.ShareCode, details.Status),
		CreatedAt:     details.CreatedAt,
	}
}

// serviceLink is the link that opens a service, which is its own for good. It is only
// given out while the owner offers the service, a disabled one has nothing to open.
func serviceLink(shareCode, status string) string {
	if shareCode == "" || status != constants.Status_Active {
		return ""
	}

	return utils.CreateOpenRideLink(constants.LIKE_TYPE_PICKDROP_URL, shareCode)
}

// advertisementLink is the link that opens an advertisement, its own for good.
func advertisementLink(shareCode string) string {
	if shareCode == "" {
		return ""
	}

	return utils.CreateOpenRideLink(constants.LIKE_TYPE_PICKDROP_AD_URL, shareCode)
}

func mapMemberVehicles(rows []postgress.PickDropVehicleDetails) []MemberVehicle {
	vehicles := []MemberVehicle{}

	for _, row := range rows {
		vehicles = append(vehicles, MemberVehicle{
			RequestId:     row.ID,
			VehicleId:     row.VehicleID,
			VehicleNumber: row.VehicleNumber,
			VehicleInfo:   row.VehicleInfo,
			NumberOfSeats: row.NumberOfSeats,
			HasValidSeats: row.NumberOfSeats >= constants.Number_Of_Seats_Min_Value,
			Status:        row.Status,
			RequestedAt:   row.RequestedAt,
			DecidedAt:     row.DecidedAt,
		})
	}

	return vehicles
}

func myServiceResp(data myServiceData) utils.APIResponse {
	resp := MyServiceResponse{
		Role:     data.Role,
		Service:  mapServiceSummary(data.Service),
		Vehicles: mapMemberVehicles(data.Vehicles),
	}

	resp.PastServices = make([]PastService, 0, len(data.PastServices))
	for _, past := range data.PastServices {
		resp.PastServices = append(resp.PastServices, PastService{Id: past.ID, Name: past.Name, CreatedAt: past.CreatedAt, DisabledAt: past.DisabledAt})
	}

	resp.RejoinCooldowns = make([]RejoinCooldown, 0, len(data.Cooldowns))
	for _, cooldown := range data.Cooldowns {
		resp.RejoinCooldowns = append(resp.RejoinCooldowns, RejoinCooldown{
			ServiceId:           cooldown.ServiceId,
			ServiceName:         cooldown.ServiceName,
			Status:              cooldown.Status,
			CanRequestAgainFrom: cooldown.Until.In(constants.Business_Location).Format(constants.Date_Layout),
		})
	}

	if data.Counts != nil {
		resp.Counts = &ServiceCounts{
			ApprovedDrivers:       data.Counts.ApprovedDrivers,
			ApprovedVehicleOwners: data.Counts.ApprovedVehicleOwners,
			ApprovedVehicles:      data.Counts.ApprovedVehicles,
			ApprovedPassengers:    data.Counts.ApprovedPassengers,
			PendingRequests:       data.Counts.PendingRequests,
			ActiveShifts:          data.Counts.ActiveShifts,
			Advertisements:        data.Counts.Advertisements,
			AdvertisementLimit:    data.Counts.SeatedVehicles * int64(constants.Advertisements_Per_Vehicle),
		}
	}

	if data.Membership != nil {
		resp.Membership = &MembershipInfo{
			RequestId:   data.Membership.ID,
			JoinType:    data.Membership.JoinType,
			Status:      data.Membership.Status,
			RequestedAt: data.Membership.RequestedAt,
			DecidedAt:   data.Membership.DecidedAt,
		}
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data:    resp,
	}
}

// passengerMembershipResp lists every service the caller belongs to or is waiting
// on, now that a passenger may hold more than one at once.
func passengerMembershipResp(data []passengerMembershipData) utils.APIResponse {
	memberships := []PassengerMembershipResponse{}

	for _, row := range data {
		item := PassengerMembershipResponse{
			Role:    row.Role,
			Service: mapServiceSummary(row.Service),
		}

		if row.Membership != nil {
			item.Membership = &MembershipInfo{
				RequestId:   row.Membership.ID,
				Status:      row.Membership.Status,
				RequestedAt: row.Membership.RequestedAt,
				DecidedAt:   row.Membership.DecidedAt,
			}
			if row.RejoinAllowed != nil {
				item.Membership.CanRequestAgainFrom = row.RejoinAllowed.In(constants.Business_Location).Format(constants.Date_Layout)
			}
		}

		memberships = append(memberships, item)
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: PassengerMembershipsResponse{
			Memberships: memberships,
		},
	}
}

func serviceSearchResp(rows []postgress.PickDropServiceDetails, totalRows int64) utils.APIResponse {
	services := []ServiceSearchItem{}

	for _, row := range rows {
		services = append(services, ServiceSearchItem{
			ID:             row.ID,
			Name:           row.Name,
			Description:    row.Description,
			OwnerName:      row.OwnerName,
			DriverCount:    row.DriverCount,
			VehicleCount:   row.VehicleCount,
			PassengerCount: row.PassengerCount,
			MyStatus:       row.MyStatus,
			OpenURL:        serviceLink(row.ShareCode, row.Status),
			CreatedAt:      row.CreatedAt,
		})
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: ServiceSearchResponse{
			TotalPages: utils.CalculatePagesize(totalRows),
			Services:   services,
		},
	}
}

// weeklyDemand stitches the availability days and their locations back together,
// keyed by passenger.
func weeklyDemand(days []postgress.PassengerAvailability, locations []postgress.PassengerAvailabilityLocation) map[string][]AvailabilityDay {
	byDay := map[string][]utils.RouteLocation{}
	for _, location := range locations {
		key := fmt.Sprintf("%s:%d", location.PassengerID, location.DayOfWeek)
		byDay[key] = append(byDay[key], utils.RouteLocation{
			Location: location.Location,
			Lat:      location.Lat,
			Lng:      location.Lng,
			Time:     location.Time,
		})
	}

	demand := map[string][]AvailabilityDay{}
	for _, day := range days {
		dayLocations := byDay[fmt.Sprintf("%s:%d", day.PassengerID, day.DayOfWeek)]
		if dayLocations == nil {
			dayLocations = []utils.RouteLocation{}
		}

		demand[day.PassengerID] = append(demand[day.PassengerID], AvailabilityDay{
			DayOfWeek:  day.DayOfWeek,
			IsRequired: day.IsRequired,
			Locations:  dayLocations,
		})
	}

	return demand
}

func mapDriverRequest(row postgress.PickDropDriverDetails, vehicles []postgress.PickDropVehicleDetails) DriverRequestItem {
	return DriverRequestItem{
		RequestId:    row.ID,
		DriverId:     row.DriverID,
		DriverName:   row.DriverName,
		DriverMobile: row.DriverMobile,
		Rating:       row.Rating,
		JoinType:     row.JoinType,
		Status:       row.Status,
		RequestedAt:  row.RequestedAt,
		DecidedAt:    row.DecidedAt,
		Vehicles:     mapMemberVehicles(vehicles),
	}
}

func mapVehicleRequest(row postgress.PickDropVehicleDetails) VehicleRequestItem {
	return VehicleRequestItem{
		RequestId:     row.ID,
		VehicleId:     row.VehicleID,
		VehicleNumber: row.VehicleNumber,
		VehicleInfo:   row.VehicleInfo,
		NumberOfSeats: row.NumberOfSeats,
		HasValidSeats: row.NumberOfSeats >= constants.Number_Of_Seats_Min_Value,
		HasAC:         row.HasAC,
		HasHeating:    row.HasHeating,
		DriverId:      row.DriverID,
		DriverName:    row.DriverName,
		DriverMobile:  row.DriverMobile,
		OwnerJoinType: row.OwnerJoinType,
		Status:        row.Status,
		RequestedAt:   row.RequestedAt,
		DecidedAt:     row.DecidedAt,
	}
}

func mapPassengerRequest(row postgress.PickDropPassengerDetails, demand []AvailabilityDay) PassengerRequestItem {
	return PassengerRequestItem{
		RequestId:       row.ID,
		PassengerId:     row.PassengerID,
		PassengerName:   row.PassengerName,
		PassengerMobile: row.PassengerMobile,
		Gender:          row.Gender,
		Status:          row.Status,
		RequestedAt:     row.RequestedAt,
		DecidedAt:       row.DecidedAt,
		WeeklyDemand:    demand,
	}
}

func driverRequestsPage(rows []postgress.PickDropDriverDetails, vehicles []postgress.PickDropVehicleDetails, totalRows int64) JoinRequestsResponse {
	byDriver := map[string][]postgress.PickDropVehicleDetails{}
	for _, vehicle := range vehicles {
		byDriver[vehicle.DriverID] = append(byDriver[vehicle.DriverID], vehicle)
	}

	requests := []DriverRequestItem{}
	for _, row := range rows {
		requests = append(requests, mapDriverRequest(row, byDriver[row.DriverID]))
	}

	return JoinRequestsResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Type:       constants.Request_Type_Driver,
		Requests:   requests,
	}
}

func vehicleRequestsPage(rows []postgress.PickDropVehicleDetails, totalRows int64) JoinRequestsResponse {
	requests := []VehicleRequestItem{}
	for _, row := range rows {
		requests = append(requests, mapVehicleRequest(row))
	}

	return JoinRequestsResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Type:       constants.Request_Type_Vehicle,
		Requests:   requests,
	}
}

func passengerRequestsPage(rows []postgress.PickDropPassengerDetails, totalRows int64) JoinRequestsResponse {
	requests := []PassengerRequestItem{}
	for _, row := range rows {
		requests = append(requests, mapPassengerRequest(row, nil))
	}

	return JoinRequestsResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Type:       constants.Request_Type_Passenger,
		Requests:   requests,
	}
}

func joinRequestsResp(resp JoinRequestsResponse) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data:    resp,
	}
}

func joinRequestDetailResp(resp JoinRequestDetailResponse) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data:    resp,
	}
}

func decideRequestsResp(applied, skipped []DecisionResult) utils.APIResponse {
	if applied == nil {
		applied = []DecisionResult{}
	}
	if skipped == nil {
		skipped = []DecisionResult{}
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Updated_Successfully, "Requests"),
		Data: DecideRequestsResponse{
			Applied: applied,
			Skipped: skipped,
		},
	}
}

// availability works out the isAvailable flag of one listed entry. It is only filled
// when the owner sent a schedule, and an entry that is not eligible at all, like a
// vehicle without seats, is never available whatever its schedule.
func availability(enabled bool, conflicts map[string]database.ShiftClash, id string, eligible bool, reason string) (*bool, string) {
	if !enabled {
		return nil, ""
	}

	available := eligible
	if clash, found := conflicts[id]; found {
		available = false
		reason = clash.Message()
	}

	if available {
		reason = ""
	}

	return &available, reason
}

func availableDriversPage(rows []postgress.AvailableDriverDetails, conflicts map[string]database.ShiftClash, enabled bool, totalRows int64) AvailableDriversResponse {
	drivers := []AvailableDriverItem{}

	for _, row := range rows {
		isAvailable, conflict := availability(enabled, conflicts, row.DriverID, true, "")

		drivers = append(drivers, AvailableDriverItem{
			DriverId:     row.DriverID,
			DriverName:   row.DriverName,
			DriverMobile: row.DriverMobile,
			Rating:       row.Rating,
			IsOwner:      row.IsOwner,
			JoinedAt:     row.JoinedAt,
			ActiveShifts: row.ActiveShifts,
			IsAvailable:  isAvailable,
			Conflict:     conflict,
		})
	}

	return AvailableDriversResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Drivers:    drivers,
	}
}

func availableVehiclesPage(rows []postgress.PickDropVehicleDetails, conflicts map[string]database.ShiftClash, enabled bool, totalRows int64) AvailableVehiclesResponse {
	vehicles := []AvailableVehicleItem{}

	for _, row := range rows {
		hasValidSeats := row.NumberOfSeats >= constants.Number_Of_Seats_Min_Value
		isAvailable, conflict := availability(enabled, conflicts, row.VehicleID, hasValidSeats, fmt.Sprintf(constants.Vehicle_Seats_Missing, row.VehicleNumber))

		vehicles = append(vehicles, AvailableVehicleItem{
			VehicleId:     row.VehicleID,
			VehicleNumber: row.VehicleNumber,
			VehicleInfo:   row.VehicleInfo,
			NumberOfSeats: row.NumberOfSeats,
			HasValidSeats: hasValidSeats,
			HasAC:         row.HasAC,
			HasHeating:    row.HasHeating,
			DriverId:      row.DriverID,
			DriverName:    row.DriverName,
			OwnerJoinType: row.OwnerJoinType,
			JoinedAt:      row.DecidedAt,
			ActiveShifts:  row.ActiveShifts,
			IsAvailable:   isAvailable,
			Conflict:      conflict,
		})
	}

	return AvailableVehiclesResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Vehicles:   vehicles,
	}
}

func availablePassengersPage(rows []postgress.PickDropPassengerDetails, demand map[string][]AvailabilityDay, conflicts map[string]database.ShiftClash, enabled bool, totalRows int64) AvailablePassengersResponse {
	passengers := []AvailablePassengerItem{}

	for _, row := range rows {
		isAvailable, conflict := availability(enabled, conflicts, row.PassengerID, true, "")

		days := demand[row.PassengerID]
		if days == nil {
			days = []AvailabilityDay{}
		}

		passengers = append(passengers, AvailablePassengerItem{
			PassengerId:     row.PassengerID,
			PassengerName:   row.PassengerName,
			PassengerMobile: row.PassengerMobile,
			Gender:          row.Gender,
			JoinedAt:        row.DecidedAt,
			ActiveShifts:    row.ActiveShifts,
			WeeklyDemand:    days,
			IsAvailable:     isAvailable,
			Conflict:        conflict,
		})
	}

	return AvailablePassengersResponse{
		TotalPages: utils.CalculatePagesize(totalRows),
		Passengers: passengers,
	}
}

func availableDriversResp(resp AvailableDriversResponse) utils.APIResponse {
	return utils.APIResponse{Code: http.StatusOK, Message: constants.Success, Data: resp}
}

func availableVehiclesResp(resp AvailableVehiclesResponse) utils.APIResponse {
	return utils.APIResponse{Code: http.StatusOK, Message: constants.Success, Data: resp}
}

func availablePassengersResp(resp AvailablePassengersResponse) utils.APIResponse {
	return utils.APIResponse{Code: http.StatusOK, Message: constants.Success, Data: resp}
}

func advertisementResp(adId, shareCode string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Created_Successfully, "Advertisement"),
		Data: AdvertisementResponse{
			AdvertisementId: adId,
			OpenURL:         advertisementLink(shareCode),
		},
	}
}

func mapAdvertisements(ads []postgress.AdvertisementDetails, locations []postgress.PickDropAdvertisementLocation) []AdvertisementItem {
	byAd := map[string][]utils.RouteLocation{}
	for _, location := range locations {
		byAd[location.AdvertisementID] = append(byAd[location.AdvertisementID], utils.RouteLocation{
			Location: location.Location,
			Lat:      location.Lat,
			Lng:      location.Lng,
			Time:     location.Time,
		})
	}

	items := []AdvertisementItem{}
	for _, ad := range ads {
		adLocations := byAd[ad.ID]
		if adLocations == nil {
			adLocations = []utils.RouteLocation{}
		}

		items = append(items, AdvertisementItem{
			ID:           ad.ID,
			ServiceId:    ad.ServiceID,
			ServiceName:  ad.ServiceName,
			OwnerName:    ad.OwnerName,
			OwnerMobile:  ad.OwnerMobile,
			Title:        ad.Title,
			Description:  ad.Description,
			Fare:         ad.Fare,
			DaysOfWeek:   database.IntsFromArray(ad.DaysOfWeek),
			StartTime:    ad.StartTime,
			EndTime:      ad.EndTime,
			VehicleCount: ad.VehicleCount,
			OpenURL:      advertisementLink(ad.ShareCode),
			Locations:    adLocations,
			CreatedAt:    ad.CreatedAt,
		})
	}

	return items
}

func myAdvertisementsResp(resp MyAdvertisementsResponse) utils.APIResponse {
	return utils.APIResponse{Code: http.StatusOK, Message: constants.Success, Data: resp}
}

func advertisementSearchResp(ads []postgress.AdvertisementDetails, locations []postgress.PickDropAdvertisementLocation, totalRows int64) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdvertisementSearchResponse{
			TotalPages:     utils.CalculatePagesize(totalRows),
			Advertisements: mapAdvertisements(ads, locations),
		},
	}
}

func paymentRecordedResp(paymentId string) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Added_Successfully, "Payment"),
		Data:    PaymentRecordedResponse{PaymentId: paymentId},
	}
}

func setFeesResp(request SetFeesRequest) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Updated_Successfully, "Fees"),
		Data:    SetFeesResponse{FromMonth: request.FromMonth, Updated: len(request.Fees)},
	}
}

func mapFeePayment(row postgress.FeePaymentDetails) FeePaymentItem {
	return FeePaymentItem{
		PaymentId:    row.ID,
		Month:        row.Month,
		Amount:       row.Amount,
		PaidAt:       row.PaidAt,
		Note:         row.Note,
		Status:       row.Status,
		RecordedBy:   row.RecorderRole,
		RecorderName: row.RecorderName,
		DecidedAt:    row.DecidedAt,
		DecisionNote: row.DecisionNote,
		CreatedAt:    row.CreatedAt,
	}
}

// groupFeePayments files payments under their passenger and month.
func groupFeePayments(payments []postgress.FeePaymentDetails) map[string][]FeePaymentItem {
	grouped := map[string][]FeePaymentItem{}
	for _, payment := range payments {
		key := payment.PassengerID + "|" + payment.Month
		grouped[key] = append(grouped[key], mapFeePayment(payment))
	}

	return grouped
}

func feePaymentsOf(grouped map[string][]FeePaymentItem, passengerId, month string) []FeePaymentItem {
	if items := grouped[passengerId+"|"+month]; items != nil {
		return items
	}

	return []FeePaymentItem{}
}

func feeRosterPage(serviceId, month string, rows []postgress.FeeRosterDetails, payments []postgress.FeePaymentDetails, totals feeRosterTotalsRow) FeeRosterResponse {
	grouped := groupFeePayments(payments)

	passengers := []FeeRosterItem{}
	for _, row := range rows {
		passengers = append(passengers, FeeRosterItem{
			PassengerId:          row.PassengerID,
			PassengerName:        row.PassengerName,
			PassengerMobile:      row.PassengerMobile,
			IsDeleted:            row.IsDeleted,
			FeeAmounts:           feeAmounts(row.Fee, row.ConfirmedAmount, row.ClaimedAmount, row.DisputedAmount),
			AwaitingConfirmation: row.AwaitingCount,
			LastPaidAt:           row.LastPaidAt,
			Payments:             feePaymentsOf(grouped, row.PassengerID, month),
		})
	}

	return FeeRosterResponse{
		TotalPages: utils.CalculatePagesize(totals.Matching),
		ServiceId:  serviceId,
		Month:      month,
		Summary: FeeRosterSummary{
			Passengers:  totals.Passengers,
			Paid:        totals.Paid,
			Partial:     totals.Partial,
			Pending:     totals.Pending,
			NoFee:       totals.NoFee,
			Unconfirmed: totals.Unconfirmed,
			Expected:    totals.Expected,
			Collected:   totals.Confirmed,
			Claimed:     totals.Claimed,
			Outstanding: totals.Outstanding,
		},
		Passengers: passengers,
	}
}

func passengerFeesPage(data passengerFeesData) PassengerFeesResponse {
	grouped := groupFeePayments(data.Payments)

	var summary PassengerFeesSummary
	for _, month := range data.Months {
		amounts := feeAmounts(month.Fee, month.Confirmed, month.Claimed, month.Disputed)

		summary.Months++
		summary.Paid += amounts.Paid
		summary.Outstanding += amounts.Outstanding
		if amounts.Outstanding > 0 {
			summary.PendingMonths++
		}
	}

	months := []FeeMonthItem{}
	for _, month := range data.Page {
		months = append(months, FeeMonthItem{
			Month:      month.Month,
			FeeAmounts: feeAmounts(month.Fee, month.Confirmed, month.Claimed, month.Disputed),
			Payments:   feePaymentsOf(grouped, data.Passenger, month.Month),
		})
	}

	return PassengerFeesResponse{
		TotalPages:    utils.CalculatePagesize(data.TotalRows),
		ServiceId:     data.Service.ID,
		ServiceName:   data.Service.Name,
		PassengerId:   data.Passenger,
		PassengerName: data.Name,
		Summary:       summary,
		Months:        months,
	}
}

func decideFeesResp(applied, skipped []FeeDecisionResult) utils.APIResponse {
	if applied == nil {
		applied = []FeeDecisionResult{}
	}
	if skipped == nil {
		skipped = []FeeDecisionResult{}
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Updated_Successfully, "Payments"),
		Data:    DecideFeesResponse{Applied: applied, Skipped: skipped},
	}
}

func feeReminderResp(month string, reminded int) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: fmt.Sprintf(constants.Success_Info, "Reminders sent"),
		Data:    FeeReminderResponse{Month: month, Reminded: reminded},
	}
}

func driverPaymentsPage(rows []postgress.DriverPaymentDetails, totals driverPaymentTotalsRow) DriverPaymentsResponse {
	payments := []DriverPaymentItem{}
	for _, row := range rows {
		payments = append(payments, DriverPaymentItem{
			PaymentId:           row.ID,
			ServiceId:           row.ServiceID,
			ServiceName:         row.ServiceName,
			DriverId:            row.DriverID,
			DriverName:          row.DriverName,
			DriverMobile:        row.DriverMobile,
			Amount:              row.Amount,
			PaidAt:              row.PaidAt,
			Note:                row.Note,
			Acknowledgement:     row.Acknowledgement,
			AcknowledgedAt:      row.AcknowledgedAt,
			AcknowledgementNote: row.AcknowledgementNote,
			CreatedAt:           row.CreatedAt,
		})
	}

	return DriverPaymentsResponse{
		TotalPages: utils.CalculatePagesize(totals.Payments),
		Summary: DriverPaymentsSummary{
			Payments:    totals.Payments,
			Total:       totals.Total,
			Received:    totals.Received,
			NotReceived: totals.NotReceived,
			Pending:     totals.Pending,
		},
		Payments: payments,
	}
}

func dataResp(data any) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data:    data,
	}
}

func ownerDashboardResp(data ownerDashboardData) utils.APIResponse {
	counts, members, fees := data.Counts, data.Members, data.Fees

	resp := OwnerDashboardResponse{
		Date:        data.Today,
		Month:       data.Month,
		ServiceId:   data.Service.ID,
		ServiceName: data.Service.Name,
		Members: DashboardMembers{
			Drivers:       members.ApprovedDrivers,
			VehicleOwners: members.ApprovedVehicleOwners,
			Vehicles:      members.ApprovedVehicles,
			Passengers:    members.ApprovedPassengers,
			ActiveShifts:  members.ActiveShifts,
			SeatCapacity:  counts.SeatCapacity,
			OccupiedSeats: counts.OccupiedSeats,
			FreeSeats:     max(counts.SeatCapacity-counts.OccupiedSeats, 0),
		},
		Requests: DashboardRequests{
			Drivers:    counts.PendingDrivers,
			Vehicles:   counts.PendingVehicles,
			Passengers: counts.PendingPassengers,
			Total:      counts.PendingDrivers + counts.PendingVehicles + counts.PendingPassengers,
		},
		Today: DashboardToday{
			Trips: DashboardTripCounts{
				Total:      counts.TripsToday,
				Scheduled:  counts.ScheduledToday,
				NotStarted: counts.NotStartedToday,
				InTransit:  counts.InTransitToday,
				Completed:  counts.CompletedToday,
				Missed:     counts.MissedToday,
			},
			PassengersTravelling: counts.PassengersTravelling,
			PassengersAbsent:     counts.PassengersAbsent,
			OnTheRoad:            []DashboardRoadTrip{},
		},
		LastDays: DashboardTrend{
			Days:          constants.Dashboard_Trend_Days,
			Completed:     counts.CompletedRecent,
			AutoCompleted: counts.AutoCompletedRecent,
			Missed:        counts.MissedRecent,
		},
		Fees: DashboardFees{
			Expected:             fees.Expected,
			Confirmed:            fees.Confirmed,
			Unconfirmed:          fees.Claimed,
			Outstanding:          fees.Outstanding,
			PassengersPaid:       fees.Paid,
			PassengersPartial:    fees.Partial,
			PassengersPending:    fees.Pending,
			PassengersNoFee:      fees.NoFee,
			PassengersOwing:      fees.Owing,
			PassengersWithClaims: fees.Unconfirmed,
		},
		DriverPayments: DashboardDriverPayout{
			Payments:          counts.Payouts,
			PaidAmount:        counts.PaidOut,
			ReceivedAmount:    counts.PayoutReceived,
			NotReceivedAmount: counts.PayoutNotReceived,
			PendingAmount:     counts.PayoutPending,
			OpenNotReceived:   counts.OpenNotReceived,
		},
		Rating: DashboardRating{
			Days:    constants.Dashboard_Rating_Days,
			Average: counts.RatingAverage,
			Count:   counts.RatingCount,
		},
		Attention: []AttentionItem{},
	}

	if ended := counts.CompletedRecent + counts.MissedRecent; ended > 0 {
		resp.LastDays.CompletionRate = counts.CompletedRecent * 100 / ended
	}

	for _, trip := range data.OnTheRoad {
		resp.Today.OnTheRoad = append(resp.Today.OnTheRoad, DashboardRoadTrip{
			ShiftId:         trip.ShiftID,
			ShiftName:       trip.ShiftName,
			DriverName:      trip.DriverName,
			DriverMobile:    trip.DriverMobile,
			VehicleNumber:   trip.VehicleNumber,
			StartedAt:       trip.StartedAt,
			ReachedSequence: trip.ReachedSequence,
			StopCount:       routeStopCount(trip.Route),
			Date:            trip.OccurrenceDate,
			Actions:         []DashboardAction{openTripAction(trip.ShiftID, trip.OccurrenceDate)},
		})
	}

	resp.Today.LateTrips = []DashboardLateTrip{}
	for _, trip := range data.LateTrips {
		resp.Today.LateTrips = append(resp.Today.LateTrips, DashboardLateTrip{
			ShiftId:       trip.ShiftID,
			ShiftName:     trip.ShiftName,
			DriverName:    trip.DriverName,
			DriverMobile:  trip.DriverMobile,
			VehicleNumber: trip.VehicleNumber,
			Date:          trip.OccurrenceDate,
			StartTime:     trip.StartTime,
			Actions:       []DashboardAction{openTripAction(trip.ShiftID, trip.OccurrenceDate), announceAction(trip.ShiftID)},
		})
	}

	if trip := data.NextTrip; trip != nil {
		resp.NextTrip = &DashboardTripBrief{
			ShiftId:       trip.ShiftID,
			ShiftName:     trip.ShiftName,
			DriverName:    trip.DriverName,
			VehicleNumber: trip.VehicleNumber,
			Date:          trip.OccurrenceDate,
			StartTime:     trip.StartTime,
			EndTime:       trip.EndTime,
			Actions:       []DashboardAction{openTripAction(trip.ShiftID, trip.OccurrenceDate), announceAction(trip.ShiftID)},
		}
	}

	attention := func(kind string, count, amount int64, message string, actions ...DashboardAction) {
		resp.Attention = append(resp.Attention, AttentionItem{Type: kind, Count: count, Amount: amount, Message: message, Actions: actions})
	}
	list := func(label, path string, query ...string) DashboardAction {
		return DashboardAction{Kind: constants.Action_Kind_List, Label: label, Method: http.MethodGet, Path: apiPath(path, query...)}
	}
	month := data.Month

	// most urgent first: a trip that is late now, then people waiting on a decision,
	// then money, then what already went wrong
	if n := counts.NotStartedToday; n > 0 {
		attention(constants.Attention_Trips_Not_Started, n, 0, fmt.Sprintf(constants.Attention_Message_Trips_Not_Started, n),
			list(constants.Action_Label_Late_Trips, "/shift/service/trips",
				constants.Date_Key, data.Today, constants.Status_Key, constants.Occurrence_Status_Scheduled, constants.Page_Key, "1"))
	}
	if n := resp.Requests.Total; n > 0 {
		actions := []DashboardAction{}
		for _, kind := range []struct {
			count       int64
			label, kind string
		}{
			{counts.PendingDrivers, constants.Action_Label_Review_Drivers, constants.Request_Type_Driver},
			{counts.PendingVehicles, constants.Action_Label_Review_Vehicles, constants.Request_Type_Vehicle},
			{counts.PendingPassengers, constants.Action_Label_Review_Passengers, constants.Request_Type_Passenger},
		} {
			if kind.count > 0 {
				actions = append(actions, list(kind.label, "/pickdrop/requests", constants.Type_Key, kind.kind, constants.Page_Key, "1"))
			}
		}
		attention(constants.Attention_Join_Requests, n, 0, fmt.Sprintf(constants.Attention_Message_Join_Requests, n), actions...)
	}
	if n := fees.Unconfirmed; n > 0 {
		attention(constants.Attention_Fee_Claims, n, fees.Claimed,
			fmt.Sprintf(constants.Attention_Message_Fee_Claims, n, monthLabel(month)),
			list(constants.Action_Label_Review_Claims, "/pickdrop/fees",
				constants.Month_Key, month, constants.Status_Key, constants.Fee_Month_Unconfirmed, constants.Page_Key, "1"))
	}
	if n := fees.Owing; n > 0 {
		actions := []DashboardAction{}
		if !data.RemindedRecently {
			actions = append(actions, DashboardAction{Kind: constants.Action_Kind_Request, Label: constants.Action_Label_Remind_All,
				Method: http.MethodPost, Path: apiPath("/pickdrop/fees/remind"), Body: map[string]interface{}{"month": month}})
		}
		actions = append(actions, list(constants.Action_Label_See_Owing, "/pickdrop/fees",
			constants.Month_Key, month, constants.Status_Key, constants.Fee_Month_All, constants.Page_Key, "1"))
		attention(constants.Attention_Fees_Outstanding, n, fees.Outstanding,
			fmt.Sprintf(constants.Attention_Message_Fees_Outstanding, rupees(fees.Outstanding), monthLabel(month), n), actions...)
	}
	if n := counts.OpenNotReceived; n > 0 {
		attention(constants.Attention_Payments_Not_Received, n, 0, fmt.Sprintf(constants.Attention_Message_Payments_Not_Received, n),
			list(constants.Action_Label_Review_Payments, "/pickdrop/driver/payments",
				constants.Status_Key, constants.Payment_Ack_Not_Received, constants.Page_Key, "1"))
	}
	if n := counts.MissedRecent; n > 0 {
		attention(constants.Attention_Missed_Trips, n, 0, fmt.Sprintf(constants.Attention_Message_Missed_Trips, n),
			list(constants.Action_Label_Missed_Trips, "/shift/service/trips",
				constants.Status_Key, constants.Occurrence_Status_Missed, constants.Page_Key, "1"))
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data:    resp,
	}
}

// openTripAction opens one day of a shift, the trip screen.
func openTripAction(shiftId, date string) DashboardAction {
	return DashboardAction{Kind: constants.Action_Kind_List, Label: constants.Action_Label_Open_Trip, Method: http.MethodGet,
		Path: apiPath("/shift/trip", constants.Shift_Key, shiftId, constants.Date_Key, date)}
}

// announceAction is a message to everybody on a shift, the form fills in the message.
func announceAction(shiftId string) DashboardAction {
	return DashboardAction{Kind: constants.Action_Kind_Form, Label: constants.Action_Label_Announce, Method: http.MethodPost,
		Path: apiPath("/shift/announcement"), Body: map[string]interface{}{"shiftId": shiftId}}
}

// apiPath is an endpoint of this API with its query, given as key, value pairs.
func apiPath(path string, query ...string) string {
	values := url.Values{}
	for i := 0; i+1 < len(query); i += 2 {
		values.Add(query[i], query[i+1])
	}

	if len(values) == 0 {
		return constants.Api_Prefix + path
	}

	return constants.Api_Prefix + path + "?" + values.Encode()
}
