package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/utils"
)

func loginAdminResp(adminSessionId string, admin postgress.UserAccount) utils.APIResponse {
	adminDetails := AdminLoginResponse{
		Token: adminSessionId,
		Admin: adminLogin(admin),
	}

	code := http.StatusOK
	message := fmt.Sprintf(constants.Loggedin_Successfully, "Admin")

	return utils.APIResponse{
		Code:    code,
		Message: message,
		Data:    adminDetails,
	}
}

// whether an account may work right now: the account and the driver role both have to be on
func effectiveStatus(accountStatus, roleStatus string) string {
	if accountStatus == constants.Status_Active && roleStatus == constants.Status_Active {
		return constants.Status_Active
	}

	return constants.Status_InActive
}

func mapDriverVehicle(vehicle postgress.Vehicle) Vehicle {
	return Vehicle{
		ID:            vehicle.ID,
		DriverId:      vehicle.DriverId,
		VehicleNumber: vehicle.VehicleNumber,
		VehicleInfo:   vehicle.VehicleInfo,
		Seats:         vehicle.NumberOfSeats,
		Status:        vehicle.Status,
		Picture:       utils.MediaURL(vehicle.Picture),
		CreatedAt:     vehicle.CreatedAt,
	}
}

func driverDetailsResp(drivers []AdminDriverRow, meta PageMeta) utils.APIResponse {
	driverDetails := []DriverWithVehicle{}

	for _, driver := range drivers {
		vehicles := []Vehicle{}
		for _, vehicle := range driver.Vehicles {
			vehicles = append(vehicles, mapDriverVehicle(vehicle))
		}

		driverDetails = append(driverDetails, DriverWithVehicle{
			ID:            driver.ID,
			UserId:        driver.ID,
			DriverName:    driver.Name,
			DriverMobile:  driver.Mobile,
			Rating:        driver.Rating,
			NumberOfVotes: driver.NumberOfVotes,
			Verified:      driver.Verified,
			Status:        effectiveStatus(driver.Status, driver.RoleStatus),
			CreatedAt:     driver.CreatedAt,
			Vehicles:      vehicles,
		})
	}

	return okResp(DriverDetailsResponse{PageMeta: meta, Drivers: driverDetails})
}

func vechileDetailsResp(vehicles []adminVehicleRow, meta PageMeta) utils.APIResponse {
	items := []AdminVehicleItem{}

	for _, row := range vehicles {
		items = append(items, AdminVehicleItem{
			ID:            row.ID,
			DriverId:      row.DriverId,
			OwnerName:     row.OwnerName,
			OwnerMobile:   row.OwnerMobile,
			DriverName:    row.OwnerName,
			VehicleNumber: row.VehicleNumber,
			VehicleInfo:   row.VehicleInfo,
			Seats:         row.NumberOfSeats,
			HasAc:         row.HasAC,
			HasHeating:    row.HasHeating,
			Picture:       utils.MediaURL(row.Picture),
			Status:        row.Status,
			CreatedAt:     row.CreatedAt,
			UpdatedAt:     row.UpdatedAt,
		})
	}

	return okResp(VehicleDetailsResponse{PageMeta: meta, Vehicles: items})
}

func mapRide(row adminRideRow) RideDetail {
	return RideDetail{
		ID:                   row.ID,
		DriverId:             row.DriverID,
		DriverName:           row.DriverName,
		DriverMobile:         row.DriverMobile,
		Rating:               row.Rating,
		DriverVerified:       row.DriverVerified,
		VehicleId:            row.VehicleID,
		VehicleNumber:        row.VehicleNumber,
		VehicleInfo:          row.VehicleInfo,
		StartDatetime:        row.StartDatetime,
		EstimatedEndDatetime: row.EstimatedEndDatetime,
		NumberOfSeats:        row.NumberOfSeats,
		SeatsTaken:           row.SeatsTaken,
		StartLocation:        row.StartLocation,
		EndLocation:          row.EndLocation,
		Fare:                 row.Fare,
		RouteDetails:         row.RouteDetails,
		IsActive:             row.Status == rideStatusActive,
		Status:               row.Status,
		CreatedAt:            row.CreatedAt,
	}
}

func rideDetailsResp(rides []adminRideRow, meta PageMeta) utils.APIResponse {
	items := []RideDetail{}
	for _, ride := range rides {
		items = append(items, mapRide(ride))
	}

	return okResp(RideDetailsResponse{PageMeta: meta, Rides: items})
}

func createApprochInfoResp(approches []ApprochInfo, meta PageMeta) utils.APIResponse {
	if approches == nil {
		approches = []ApprochInfo{}
	}

	return okResp(ApprochInfoResponse{PageMeta: meta, Approaches: approches})
}

func platformOverviewResp(o postgress.PlatformOverview) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminOverviewResponse{
			Drivers:             AdminCountPair{Total: o.TotalDrivers, Live: o.ActiveDrivers, Label: "active"},
			Passengers:          AdminCountPair{Total: o.TotalPassengers, Live: o.ActivePassengers, Label: "active"},
			Vehicles:            AdminCountPair{Total: o.TotalVehicles, Live: o.SeatedVehicles, Label: "seats recorded"},
			Rides:               AdminCountPair{Total: o.TotalRides, Live: o.ActiveRides, Label: "active"},
			Services:            AdminCountPair{Total: o.TotalServices, Live: o.ActiveServices, Label: "active"},
			Shifts:              AdminCountPair{Total: o.TotalShifts, Live: o.ActiveShifts, Label: "active"},
			Advertisements:      o.TotalAdvertisements,
			OpenShiftRequests:   o.OpenShiftRequests,
			PendingJoinRequests: o.PendingJoinRequests,
		},
	}
}

func mapPassengerDetail(passenger postgress.UserAccount) AdminPassengerDetail {
	return AdminPassengerDetail{
		ID:              passenger.ID,
		PassengerName:   passenger.Name,
		PassengerMobile: passenger.Mobile,
		Gender:          passenger.Gender,
		Status:          passenger.Status,
		AccountType:     passenger.AccountType,
		ParentID:        passenger.ParentID,
		CreatedAt:       passenger.CreatedAt,
	}
}

func passengersResp(passengers []postgress.UserAccount, meta PageMeta) utils.APIResponse {
	details := []AdminPassengerDetail{}
	for _, passenger := range passengers {
		details = append(details, mapPassengerDetail(passenger))
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminPassengerListResponse{
			PageMeta:   meta,
			Passengers: details,
		},
	}
}

func passengerProfileResp(passenger postgress.UserAccount) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminPassengerProfileResponse{
			Passenger: mapPassengerDetail(passenger),
		},
	}
}

////////////////////////////// PICK & DROP OVERSIGHT //////////////////////////////

func mapServiceSummary(row postgress.PickDropServiceDetails) AdminServiceSummary {
	return AdminServiceSummary{
		ID:             row.ID,
		Name:           row.Name,
		Description:    row.Description,
		OwnerDriverId:  row.OwnerDriverID,
		OwnerName:      row.OwnerName,
		OwnerMobile:    row.OwnerMobile,
		Status:         row.Status,
		DriverCount:    row.DriverCount,
		VehicleCount:   row.VehicleCount,
		PassengerCount: row.PassengerCount,
		ShiftCount:     row.ShiftCount,
		CreatedAt:      row.CreatedAt,
	}
}

func servicesResp(services []postgress.PickDropServiceDetails, meta PageMeta) utils.APIResponse {
	details := []AdminServiceSummary{}
	for _, row := range services {
		details = append(details, mapServiceSummary(row))
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminServicesResponse{
			PageMeta: meta,
			Services: details,
		},
	}
}

func mapShiftSummary(row postgress.ShiftDetails) AdminShiftSummary {
	days := make([]int, 0, len(row.DaysOfWeek))
	for _, d := range row.DaysOfWeek {
		days = append(days, int(d))
	}

	return AdminShiftSummary{
		ID:               row.ID,
		Name:             row.Name,
		ServiceId:        row.ServiceID,
		ServiceName:      row.ServiceName,
		ServiceOwnerId:   row.OwnerDriverID,
		DriverId:         row.DriverID,
		DriverName:       row.DriverName,
		DriverMobile:     row.DriverMobile,
		VehicleId:        row.VehicleID,
		VehicleNumber:    row.VehicleNumber,
		VehicleOwnerId:   row.VehicleOwnerID,
		VehicleOwnerName: row.VehicleOwnerName,
		DaysOfWeek:       days,
		StartDate:        row.StartDate,
		EndDate:          row.EndDate,
		StartTime:        row.StartTime,
		EndTime:          row.EndTime,
		SeatCapacity:     row.SeatCapacity,
		OccupiedSeats:    row.OccupiedSeats,
		Status:           row.Status,
		CreatedAt:        row.CreatedAt,
	}
}

func serviceDetailResp(service postgress.PickDropServiceDetails, counts pickDropServiceCountsRow, shifts []postgress.ShiftDetails) utils.APIResponse {
	summaries := []AdminShiftSummary{}
	for _, row := range shifts {
		summaries = append(summaries, mapShiftSummary(row))
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminServiceDetailResponse{
			Service: mapServiceSummary(service),
			Counts: AdminServiceCounts{
				ApprovedDrivers:       counts.ApprovedDrivers,
				ApprovedVehicleOwners: counts.ApprovedVehicleOwners,
				ApprovedVehicles:      counts.ApprovedVehicles,
				ApprovedPassengers:    counts.ApprovedPassengers,
				PendingRequests:       counts.PendingRequests,
				ActiveShifts:          counts.ActiveShifts,
			},
			Shifts: summaries,
		},
	}
}

func shiftsResp(shifts []postgress.ShiftDetails, meta PageMeta) utils.APIResponse {
	details := []AdminShiftSummary{}
	for _, row := range shifts {
		details = append(details, mapShiftSummary(row))
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminShiftsResponse{
			PageMeta: meta,
			Shifts:   details,
		},
	}
}

func shiftRequestsResp(requests []postgress.ShiftRequestDetails, meta PageMeta) utils.APIResponse {
	details := []AdminShiftRequestItem{}
	for _, row := range requests {
		days := make([]int, 0, len(row.DaysOfWeek))
		for _, d := range row.DaysOfWeek {
			days = append(days, int(d))
		}

		details = append(details, AdminShiftRequestItem{
			ID:            row.ID,
			PassengerId:   row.PassengerID,
			PassengerName: row.PassengerName,
			ServiceId:     row.ServiceID,
			ServiceName:   row.ServiceName,
			ContactNumber: row.ContactNumber,
			Note:          row.Note,
			DaysOfWeek:    days,
			StartTime:     row.StartTime,
			EndTime:       row.EndTime,
			CreatedAt:     row.CreatedAt,
		})
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminShiftRequestsResponse{
			PageMeta: meta,
			Requests: details,
		},
	}
}

func advertisementsResp(ads []postgress.AdvertisementDetails, meta PageMeta) utils.APIResponse {
	details := []AdminAdvertisementItem{}
	for _, row := range ads {
		days := make([]int, 0, len(row.DaysOfWeek))
		for _, d := range row.DaysOfWeek {
			days = append(days, int(d))
		}

		details = append(details, AdminAdvertisementItem{
			ID:            row.ID,
			ServiceId:     row.ServiceID,
			ServiceName:   row.ServiceName,
			OwnerDriverId: row.OwnerDriverID,
			OwnerName:     row.OwnerName,
			OwnerMobile:   row.OwnerMobile,
			Title:         row.Title,
			Description:   row.Description,
			Fare:          row.Fare,
			DaysOfWeek:    days,
			StartTime:     row.StartTime,
			EndTime:       row.EndTime,
			VehicleCount:  row.VehicleCount,
			CreatedAt:     row.CreatedAt,
		})
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminAdvertisementsResponse{
			PageMeta:       meta,
			Advertisements: details,
		},
	}
}

func verificationsResp(rows []postgress.VerificationDetails, meta PageMeta) utils.APIResponse {
	items := []AdminVerificationItem{}
	for _, row := range rows {
		items = append(items, AdminVerificationItem{
			ID:            row.ID,
			UserId:        row.UserID,
			UserName:      row.UserName,
			UserMobile:    row.UserMobile,
			Role:          row.Role,
			Kind:          row.Kind,
			Status:        row.Status,
			Message:       row.Message,
			ReviewNote:    row.ReviewNote,
			ReviewedBy:    row.ReviewedBy,
			ReviewedAt:    row.ReviewedAt,
			Rating:        row.Rating,
			NumberOfVotes: row.NumberOfVotes,
			Verified:      row.Verified,
			Documents:     documentItems(row.Documents),
			CreatedAt:     row.CreatedAt,
		})
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: VerificationsResponse{
			PageMeta:      meta,
			Verifications: items,
		},
	}
}

////////////////////////////// ADMIN ACCOUNTS, AUDIT, COMPLAINTS, SETTINGS //////////////////////////////

func okResp(data any) utils.APIResponse {
	return utils.APIResponse{Code: http.StatusOK, Message: constants.Success, Data: data}
}

func adminsResp(admins []AdminAccountItem, meta PageMeta) utils.APIResponse {
	if admins == nil {
		admins = []AdminAccountItem{}
	}

	return okResp(AdminAccountsResponse{PageMeta: meta, Admins: admins})
}

func auditResp(rows []postgress.AuditLogDetails, meta PageMeta) utils.APIResponse {
	entries := []AuditEntryItem{}
	for _, row := range rows {
		entries = append(entries, AuditEntryItem{
			ID: row.ID, AdminId: row.AdminID, AdminUsername: row.AdminUsername, AdminName: row.AdminName,
			Action: row.Action, TargetType: row.TargetType, TargetId: row.TargetID,
			Detail: row.Detail, Ip: row.IP, CreatedAt: row.CreatedAt,
		})
	}

	return okResp(AuditResponse{PageMeta: meta, Entries: entries})
}

func mapComplaint(row postgress.ComplaintDetails) AdminComplaintItem {
	return AdminComplaintItem{
		ID: row.ID, UserId: row.UserID, UserName: row.UserName, UserMobile: row.UserMobile,
		Role: row.Role, Category: row.Category, Subject: row.Subject, Message: row.Message,
		RideId: row.RideID, Status: row.Status, AssignedTo: row.AssignedTo, AssignedToName: row.AssignedToName,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, ResolvedAt: row.ResolvedAt,
	}
}

func complaintsResp(rows []postgress.ComplaintDetails, meta PageMeta) utils.APIResponse {
	complaints := []AdminComplaintItem{}
	for _, row := range rows {
		complaints = append(complaints, mapComplaint(row))
	}

	return okResp(AdminComplaintsResponse{PageMeta: meta, Complaints: complaints})
}

func complaintDetailResp(complaint postgress.ComplaintDetails, messages []postgress.ComplaintMessageDetails) utils.APIResponse {
	thread := []ComplaintThreadEntry{}
	for _, message := range messages {
		thread = append(thread, ComplaintThreadEntry{
			ID: message.ID, Kind: message.Kind, Internal: message.Kind == constants.Complaint_Msg_Note, AuthorId: message.AuthorID,
			AuthorName: message.AuthorName, Body: message.Body, CreatedAt: message.CreatedAt,
		})
	}

	return okResp(AdminComplaintDetailResponse{Complaint: mapComplaint(complaint), Messages: thread})
}

func settingsResp(values map[string]any) utils.APIResponse {
	definitions := []SettingDefinition{}
	for _, def := range constants.Settings {
		definition := SettingDefinition{Key: def.Key, Kind: def.Kind, Label: def.Label, Description: def.Description, Default: def.Default, Min: def.Min, Max: def.Max}
		if def.Kind == "text" {
			definition.MaxLength = int(def.Max)
		}
		definitions = append(definitions, definition)
	}

	return okResp(SettingsResponse{Settings: values, Definitions: definitions})
}

func broadcastHistoryResp(rows []postgress.BroadcastHistoryItem, meta PageMeta) utils.APIResponse {
	messages := []BroadcastHistoryItem{}
	for _, row := range rows {
		messages = append(messages, BroadcastHistoryItem{
			ID: row.ID, Kind: row.Kind, Audience: row.Audience, Type: row.Type, Title: row.Title,
			Message: row.Message, Link: row.Link, Sent: row.Processed, ScheduleAt: row.ScheduledAt,
			SentBy: row.CreatedBy, SentByName: row.SenderName, CreatedAt: row.CreatedAt,
		})
	}

	return okResp(BroadcastHistoryResponse{PageMeta: meta, Messages: messages})
}

// documentItems is what a request carries without where it is kept
func documentItems(stored string) []AdminDocumentItem {
	items := []AdminDocumentItem{}

	var documents []database.VerificationDocument
	if json.Unmarshal([]byte(stored), &documents) == nil {
		for _, document := range documents {
			items = append(items, AdminDocumentItem{ID: document.ID, Label: document.Label, UploadedAt: document.UploadedAt})
		}
	}

	return items
}
