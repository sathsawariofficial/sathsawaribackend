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
		MyStatus:    access.Standing,
		// the owner is in the group without a member row
		MemberCount: access.MemberCount + 1,
		CreatedAt:   access.CreatedAt,
	}

	if access.Standing == constants.Chat_Standing_Owner {
		summary.PendingRequests = access.PendingRequests
	}

	return summary
}
