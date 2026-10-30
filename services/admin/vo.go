package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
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

func driverDetailsResp(drivers []AdminDriverRow, totalRows int64) utils.APIResponse {
	driverDetails := []DriverWithVehicle{}

	for _, driver := range drivers {

		vehicles := []Vehicle{}
		for _, vehicle := range driver.Vehicles {
			vehicles = append(vehicles, Vehicle{
				ID:            vehicle.ID,
				DriverId:      vehicle.DriverId,
				VehicleNumber: vehicle.VehicleNumber,
				VehicleInfo:   vehicle.VehicleInfo,
				Status:        vehicle.Status,
				Picture:       utils.MediaURL(vehicle.Picture),
			})
		}

		driverDetails = append(driverDetails, DriverWithVehicle{
			ID:            driver.ID,
			DriverName:    driver.Name,
			DriverMobile:  driver.Mobile,
			Rating:        driver.Rating,
			NumberOfVotes: driver.NumberOfVotes,
			Verified:      driver.Verified,
			Status:        driver.Status,
			Vehicles:      vehicles,
		})
	}

	driverDetailsResp := utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: DriverDetailsResponse{
			TotalPages: utils.CalculatePagesize(totalRows),
			Details:    driverDetails,
		},
	}

	return driverDetailsResp
}

func vechileDetailsResp(vehicles []postgress.Vehicle, totalRows int64) utils.APIResponse {
	vehicleDetails := []Vehicle{}

	for _, vehicle := range vehicles {
		vehicleDetails = append(vehicleDetails, Vehicle{
			ID:            vehicle.ID,
			DriverId:      vehicle.DriverId,
			VehicleNumber: vehicle.VehicleNumber,
			VehicleInfo:   vehicle.VehicleInfo,
			Status:        vehicle.Status,
		})
	}

	vehicleDetailsResp := utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: VehicleDetailsResponse{
			TotalPages: utils.CalculatePagesize(totalRows),
			Vehicles:   vehicleDetails,
		},
	}

	return vehicleDetailsResp
}

func rideDetailsResp(rides []postgress.RideDetails, totalRows int64) utils.APIResponse {
	rideDetails := []RideDetail{}

	for _, ride := range rides {
		rideDetails = append(rideDetails, RideDetail{
			ID:                   ride.ID,
			DriverID:             ride.DriverID,
			DriverName:           ride.DriverName,
			DriverMobile:         ride.DriverMobile,
			Rating:               ride.Rating,
			VehicleNumber:        ride.VehicleNumber,
			VehicleInfo:          ride.VehicleInfo,
			StartDatetime:        ride.StartDatetime,
			EstimatedEndDatetime: ride.EstimatedEndDatetime,
			NumberOfSeats:        ride.NumberOfSeats,
			SeatsTaken:           ride.SeatsTaken,
			StartLocation:        ride.StartLocation,
			EndLocation:          ride.EndLocation,
			Fare:                 ride.Fare,
			RouteDetails:         ride.RouteDetails,
			IsActive:             ride.IsActive,
		})
	}

	rideDetailsResp := utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: RideDetailsResponse{
			TotalPages: utils.CalculatePagesize(totalRows),
			Rides:      rideDetails,
		},
	}

	return rideDetailsResp
}

func createApprochInfoResp(approches []postgress.ApprochInfo, totalRows int64) utils.APIResponse {
	var approcheDetails []ApprochInfo

	for _, approch := range approches {
		approcheDetails = append(approcheDetails, ApprochInfo{
			Name:      approch.Name,
			Number:    approch.Number,
			Email:     approch.Email,
			Message:   approch.Message,
			Type:      approch.Type,
			CreatedAt: approch.CreatedAt,
		})
	}

	approchInfoResp := utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: ApprochInfoResponse{
			TotalPages: utils.CalculatePagesize(totalRows),
			Approches:  approcheDetails,
		},
	}

	return approchInfoResp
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

func passengersResp(passengers []postgress.UserAccount, totalRows int64) utils.APIResponse {
	details := []AdminPassengerDetail{}
	for _, passenger := range passengers {
		details = append(details, mapPassengerDetail(passenger))
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminPassengerListResponse{
			TotalPages: utils.CalculatePagesize(totalRows),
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

func servicesResp(services []postgress.PickDropServiceDetails, totalRows int64) utils.APIResponse {
	details := []AdminServiceSummary{}
	for _, row := range services {
		details = append(details, mapServiceSummary(row))
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminServicesResponse{
			TotalPages: utils.CalculatePagesize(totalRows),
			Services:   details,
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

func shiftsResp(shifts []postgress.ShiftDetails, totalRows int64) utils.APIResponse {
	details := []AdminShiftSummary{}
	for _, row := range shifts {
		details = append(details, mapShiftSummary(row))
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: AdminShiftsResponse{
			TotalPages: utils.CalculatePagesize(totalRows),
			Shifts:     details,
		},
	}
}

func shiftRequestsResp(requests []postgress.ShiftRequestDetails, totalRows int64) utils.APIResponse {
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
			TotalPages: utils.CalculatePagesize(totalRows),
			Requests:   details,
		},
	}
}

func advertisementsResp(ads []postgress.AdvertisementDetails, totalRows int64) utils.APIResponse {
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
			TotalPages:     utils.CalculatePagesize(totalRows),
			Advertisements: details,
		},
	}
}

func verificationsResp(rows []postgress.VerificationDetails, totalRows int64) utils.APIResponse {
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
			Documents:     json.RawMessage(row.Documents),
			CreatedAt:     row.CreatedAt,
		})
	}

	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: constants.Success,
		Data: VerificationsResponse{
			TotalPages:    utils.CalculatePagesize(totalRows),
			Verifications: items,
		},
	}
}

////////////////////////////// ADMIN ACCOUNTS, AUDIT, COMPLAINTS, SETTINGS //////////////////////////////

func okResp(data any) utils.APIResponse {
	return utils.APIResponse{Code: http.StatusOK, Message: constants.Success, Data: data}
}

func adminsResp(admins []AdminAccountItem, totalRows int64) utils.APIResponse {
	if admins == nil {
		admins = []AdminAccountItem{}
	}

	return okResp(AdminAccountsResponse{TotalPages: utils.CalculatePagesize(totalRows), Admins: admins})
}

func auditResp(rows []postgress.AuditLogDetails, totalRows int64) utils.APIResponse {
	entries := []AuditEntryItem{}
	for _, row := range rows {
		entries = append(entries, AuditEntryItem{
			ID: row.ID, AdminId: row.AdminID, AdminUsername: row.AdminUsername, AdminName: row.AdminName,
			Action: row.Action, TargetType: row.TargetType, TargetId: row.TargetID,
			Detail: row.Detail, Ip: row.IP, CreatedAt: row.CreatedAt,
		})
	}

	return okResp(AuditResponse{TotalPages: utils.CalculatePagesize(totalRows), Entries: entries})
}

func mapComplaint(row postgress.ComplaintDetails) AdminComplaintItem {
	return AdminComplaintItem{
		ID: row.ID, UserId: row.UserID, UserName: row.UserName, UserMobile: row.UserMobile,
		Role: row.Role, Category: row.Category, Subject: row.Subject, Message: row.Message,
		RideId: row.RideID, Status: row.Status, AssignedTo: row.AssignedTo, AssignedToName: row.AssignedToName,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, ResolvedAt: row.ResolvedAt,
	}
}

func complaintsResp(rows []postgress.ComplaintDetails, totalRows int64) utils.APIResponse {
	complaints := []AdminComplaintItem{}
	for _, row := range rows {
		complaints = append(complaints, mapComplaint(row))
	}

	return okResp(AdminComplaintsResponse{TotalPages: utils.CalculatePagesize(totalRows), Complaints: complaints})
}

func complaintDetailResp(complaint postgress.ComplaintDetails, messages []postgress.ComplaintMessageDetails) utils.APIResponse {
	thread := []ComplaintThreadEntry{}
	for _, message := range messages {
		thread = append(thread, ComplaintThreadEntry{
			ID: message.ID, Kind: message.Kind, AuthorId: message.AuthorID,
			AuthorName: message.AuthorName, Body: message.Body, CreatedAt: message.CreatedAt,
		})
	}

	return okResp(AdminComplaintDetailResponse{Complaint: mapComplaint(complaint), Thread: thread})
}

func settingsResp(values map[string]any) utils.APIResponse {
	definitions := []SettingDefinition{}
	for _, def := range constants.Settings {
		definitions = append(definitions, SettingDefinition{Key: def.Key, Kind: def.Kind, Default: def.Default, Min: def.Min, Max: def.Max})
	}

	return okResp(SettingsResponse{Settings: values, Definitions: definitions})
}

func broadcastHistoryResp(rows []postgress.BroadcastHistoryItem, totalRows int64) utils.APIResponse {
	messages := []BroadcastHistoryItem{}
	for _, row := range rows {
		messages = append(messages, BroadcastHistoryItem{
			ID: row.ID, Kind: row.Kind, Audience: row.Audience, Type: row.Type, Title: row.Title,
			Message: row.Message, Link: row.Link, Sent: row.Processed, ScheduledAt: row.ScheduledAt,
			SentBy: row.CreatedBy, SentByName: row.SenderName, CreatedAt: row.CreatedAt,
		})
	}

	return okResp(BroadcastHistoryResponse{TotalPages: utils.CalculatePagesize(totalRows), Messages: messages})
}
