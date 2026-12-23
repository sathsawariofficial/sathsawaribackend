package chat

import (
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/utils"
)

func successResp(message string, data any) utils.APIResponse {
	return utils.APIResponse{
		Code:    http.StatusOK,
		Message: message,
		Data:    data,
	}
}

func summaryOf(access groupAccess) GroupSummary {
	summary := GroupSummary{
		Id:          access.GroupID,
		Name:        access.GroupName,
		Description: access.Description,
		ServiceId:   access.ServiceID,
		ServiceName: access.ServiceName,
		OwnerId:     access.OwnerID,
		Kind:        constants.Chat_Kind_Service,
		RideId:      access.RideID,
		MyStatus:    access.Standing,
		// the owner is in the group without a member row
		MemberCount: access.MemberCount + 1,
		CreatedAt:   access.CreatedAt,
	}

	if !utils.IsStringEmpty(access.RideID) {
		summary.Kind = constants.Chat_Kind_Ride
	}

	if !utils.IsStringEmpty(access.PassengerID) {
		summary.Kind = constants.Chat_Kind_Ride_Inquiry
		summary.PassengerId = access.PassengerID
		summary.PassengerName = access.PassengerName
		summary.DriverName = access.DriverName
		summary.Blocked = access.Blocked
	}

	if access.Standing == constants.Chat_Standing_Owner {
		summary.PendingRequests = access.PendingRequests
	}

	return summary
}
