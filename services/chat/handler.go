package chat

import (
	"errors"
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
)

// Every chat endpoint is for whoever is signed in. What they may do is decided by what
// they are to the group, so the routes carry no role of their own, and a parent can act
// as a sub account through the X-Sub-Account header.

// begin opens a handler: its session id and who is asking.
func begin(ctx *gin.Context, name string) (sessionId, userId string) {
	sessionId = xid.New().String()
	logger.LogInfo("Request received in "+name, sessionId)

	return sessionId, ctx.GetString(constants.User_KEY)
}

func refuse(ctx *gin.Context, sessionId string, err error) {
	logger.LogError(sessionId, err)

	// a few refusals carry a reason the app switches on
	var refusal constants.Refusal
	errors.As(err, &refusal)

	ctx.JSON(http.StatusBadRequest, utils.APIResponse{
		Code:      http.StatusBadRequest,
		Message:   err.Error(),
		ErrorCode: refusal.Code,
	})
}

func finish(ctx *gin.Context, sessionId, name, message string, data any) {
	logger.LogInfo("Response returned from "+name, sessionId)
	ctx.JSON(http.StatusOK, successResp(message, data))
}

// body binds and validates a request, answering for itself when either fails.
func body[T any](ctx *gin.Context, sessionId string, validate func(*T) error) (request T, ok bool) {
	if err := ctx.ShouldBindJSON(&request); err != nil {
		logger.LogError(sessionId, "binding error: "+err.Error())
		ctx.JSON(http.StatusBadRequest, utils.APIResponse{
			Code:    http.StatusBadRequest,
			Message: fmt.Sprintf(constants.Invalid_Data, "request"),
		})
		return
	}

	if err := validate(&request); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	return request, true
}

// queryId reads an id from the query, answering for itself when it is not one.
func queryId(ctx *gin.Context, sessionId, key, label string) (id string, ok bool) {
	id = ctx.Query(key)
	if err := ValidateId(id, label); err != nil {
		refuse(ctx, sessionId, err)
		return "", false
	}

	return id, true
}

// queryNumber reads an optional non negative number, zero when it is left out.
func queryNumber(ctx *gin.Context, key string) (int64, error) {
	raw := ctx.Query(key)
	if raw == "" {
		return 0, nil
	}

	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf(constants.Invalid_Data, key)
	}

	return value, nil
}

// the owner of a service opens a group
func CreateGroupHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "CreateGroupHandler")

	request, ok := body(ctx, sessionId, ValidateCreateGroup)
	if !ok {
		return
	}

	resp, err := CreateGroup(ctx, sessionId, userId, request)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "CreateGroupHandler", fmt.Sprintf(constants.Created_Successfully, "Group"), gin.H{"groupId": resp})
}

// the owner renames a group
func UpdateGroupHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "UpdateGroupHandler")

	request, ok := body(ctx, sessionId, ValidateUpdateGroup)
	if !ok {
		return
	}

	if err := UpdateGroup(ctx, sessionId, userId, request); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "UpdateGroupHandler", fmt.Sprintf(constants.Updated_Successfully, "Group"), nil)
}

// the owner closes a group
func DeleteGroupHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "DeleteGroupHandler")

	id, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}

	if err := DeleteGroup(ctx, sessionId, userId, id); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "DeleteGroupHandler", constants.Success, nil)
}

// every group of the caller's services, theirs or not
func ListGroupsHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "ListGroupsHandler")

	resp, err := ListGroups(ctx, sessionId, userId)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "ListGroupsHandler", constants.Success, gin.H{"groups": resp})
}

// a group, with its members and shifts for somebody in it
func GetGroupHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "GetGroupHandler")

	id, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}

	resp, err := GetGroup(ctx, sessionId, userId, id)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "GetGroupHandler", constants.Success, resp)
}

// the chats of the open carpool rides the caller drives or holds a seat on
func ListRideChatsHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "ListRideChatsHandler")

	resp, err := ListRideChats(ctx, sessionId, userId)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "ListRideChatsHandler", constants.Success, gin.H{"groups": resp})
}

// the chat of one carpool ride, with who is in it
func GetRideChatHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "GetRideChatHandler")

	id, ok := queryId(ctx, sessionId, "ride_id", "ride id")
	if !ok {
		return
	}

	resp, err := GetRideChat(ctx, sessionId, userId, id)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "GetRideChatHandler", constants.Success, resp)
}

// a passenger who has not booked opens a private chat with the driver of a ride
func StartInquiryHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "StartInquiryHandler")

	request, ok := body(ctx, sessionId, ValidateStartInquiry)
	if !ok {
		return
	}

	resp, err := StartInquiry(ctx, sessionId, userId, request)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "StartInquiryHandler", constants.Success, resp)
}

// the driver of a ride stops taking messages from a passenger in their inquiry chat
func BlockInquiryHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "BlockInquiryHandler")

	request, ok := body(ctx, sessionId, ValidateBlockInquiry)
	if !ok {
		return
	}

	if err := BlockInquiry(ctx, sessionId, userId, request); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "BlockInquiryHandler", constants.Success, nil)
}

// a member of the service asks to be let into a group
func RequestJoinHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "RequestJoinHandler")

	request, ok := body(ctx, sessionId, ValidateGroupId)
	if !ok {
		return
	}

	resp, err := RequestJoin(ctx, sessionId, userId, request.GroupId)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "RequestJoinHandler", fmt.Sprintf(constants.Created_Successfully, "Request"), gin.H{"requestId": resp})
}

// taking back a request that has not been answered
func WithdrawJoinHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "WithdrawJoinHandler")

	id, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}

	if err := WithdrawJoin(ctx, sessionId, userId, id); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "WithdrawJoinHandler", constants.Success, nil)
}

// a member leaves a group
func LeaveGroupHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "LeaveGroupHandler")

	id, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}

	if err := LeaveGroup(ctx, sessionId, userId, id); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "LeaveGroupHandler", constants.Success, nil)
}

// the owner reads who is asking to join a group
func GetJoinRequestsHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "GetJoinRequestsHandler")

	groupId, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}

	resp, err := GetJoinRequests(ctx, sessionId, userId, groupId)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "GetJoinRequestsHandler", constants.Success, gin.H{"requests": resp})
}

// the owner lets people in or turns them down
func DecideJoinRequestsHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "DecideJoinRequestsHandler")

	request, ok := body(ctx, sessionId, ValidateDecideRequests)
	if !ok {
		return
	}

	resp, err := DecideJoinRequests(ctx, sessionId, userId, request)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "DecideJoinRequestsHandler", fmt.Sprintf(constants.Updated_Successfully, "Requests"), gin.H{"results": resp})
}

// the owner reads who of the service can still be added to a group
func GetCandidatesHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "GetCandidatesHandler")

	groupId, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}

	resp, err := GetCandidates(ctx, sessionId, userId, groupId)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "GetCandidatesHandler", constants.Success, gin.H{"candidates": resp})
}

// the owner adds people of the service to a group
func AddMembersHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "AddMembersHandler")

	request, ok := body(ctx, sessionId, ValidateAddMembers)
	if !ok {
		return
	}

	resp, err := AddMembers(ctx, sessionId, userId, request)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "AddMembersHandler", fmt.Sprintf(constants.Updated_Successfully, "Members"), gin.H{"added": resp})
}

// the owner takes somebody out of a group
func RemoveMemberHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "RemoveMemberHandler")

	groupId, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}
	memberId, ok := queryId(ctx, sessionId, "user_id", "user id")
	if !ok {
		return
	}

	if err := RemoveMember(ctx, sessionId, userId, groupId, memberId); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "RemoveMemberHandler", constants.Success, nil)
}

// the owner ties a shift to a group, which then hears its trips
func LinkShiftHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "LinkShiftHandler")

	request, ok := body(ctx, sessionId, ValidateGroupShift)
	if !ok {
		return
	}

	if err := LinkShift(ctx, sessionId, userId, request); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "LinkShiftHandler", fmt.Sprintf(constants.Updated_Successfully, "Group"), nil)
}

// the owner unties a shift from a group
func UnlinkShiftHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "UnlinkShiftHandler")

	groupId, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}
	shiftId, ok := queryId(ctx, sessionId, constants.Shift_Key, "shift id")
	if !ok {
		return
	}

	if err := UnlinkShift(ctx, sessionId, userId, groupId, shiftId); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "UnlinkShiftHandler", constants.Success, nil)
}

// a group's conversation, newest first page by default, before= to scroll back and
// after= to catch up
func GetMessagesHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "GetMessagesHandler")

	groupId, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}

	var numbers [3]int64
	for index, key := range []string{"before", "after", "limit"} {
		value, err := queryNumber(ctx, key)
		if err != nil {
			refuse(ctx, sessionId, err)
			return
		}
		numbers[index] = value
	}

	limit := int(min(numbers[2], constants.Chat_Messages_Page_Max))
	if limit == 0 {
		limit = constants.Chat_Messages_Page_Size
	}

	resp, err := GetMessages(ctx, sessionId, userId, groupId, numbers[0], numbers[1], limit)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "GetMessagesHandler", constants.Success, resp)
}

// a member writes to a group
func SendMessageHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "SendMessageHandler")

	request, ok := body(ctx, sessionId, ValidateSendMessage)
	if !ok {
		return
	}

	resp, err := SendMessage(ctx, sessionId, userId, request)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "SendMessageHandler", constants.Success, resp)
}

// the sender or the owner removes a message
func DeleteMessageHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "DeleteMessageHandler")

	id, ok := queryId(ctx, sessionId, "message_id", "message id")
	if !ok {
		return
	}

	if err := DeleteMessage(ctx, sessionId, userId, id); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "DeleteMessageHandler", constants.Success, nil)
}

// how far the caller has read a group
func MarkReadHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "MarkReadHandler")

	request, ok := body(ctx, sessionId, ValidateRead)
	if !ok {
		return
	}

	if err := MarkRead(ctx, sessionId, userId, request); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "MarkReadHandler", constants.Success, nil)
}

// the owner posts a poll
func CreatePollHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "CreatePollHandler")

	request, ok := body(ctx, sessionId, ValidateCreatePoll)
	if !ok {
		return
	}

	resp, err := CreatePoll(ctx, sessionId, userId, request)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "CreatePollHandler", fmt.Sprintf(constants.Created_Successfully, "Poll"), resp)
}

// a poll and who picked what
func GetPollHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "GetPollHandler")

	id, ok := queryId(ctx, sessionId, "poll_id", "poll id")
	if !ok {
		return
	}

	resp, err := GetPoll(ctx, sessionId, userId, id)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "GetPollHandler", constants.Success, resp)
}

// a passenger picks their stop
func VoteHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "VoteHandler")

	request, ok := body(ctx, sessionId, ValidateVote)
	if !ok {
		return
	}

	resp, err := Vote(ctx, sessionId, userId, request)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "VoteHandler", constants.Success, resp)
}

// a passenger takes their pick back
func RetractVoteHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "RetractVoteHandler")

	id, ok := queryId(ctx, sessionId, "poll_id", "poll id")
	if !ok {
		return
	}

	resp, err := RetractVote(ctx, sessionId, userId, id)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "RetractVoteHandler", constants.Success, resp)
}

// the owner stops a poll taking votes
func ClosePollHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "ClosePollHandler")

	request, ok := body(ctx, sessionId, ValidatePollId)
	if !ok {
		return
	}

	resp, err := ClosePoll(ctx, sessionId, userId, request.PollId)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "ClosePollHandler", fmt.Sprintf(constants.Updated_Successfully, "Poll"), resp)
}

// the owner keeps a poll to post again
func SaveTemplateHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "SaveTemplateHandler")

	request, ok := body(ctx, sessionId, ValidateSaveTemplate)
	if !ok {
		return
	}

	resp, err := SaveTemplate(ctx, sessionId, userId, request)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "SaveTemplateHandler", fmt.Sprintf(constants.Created_Successfully, "Template"), resp)
}

// the owner reads the polls saved in a group
func GetTemplatesHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "GetTemplatesHandler")

	groupId, ok := queryId(ctx, sessionId, "group_id", "group id")
	if !ok {
		return
	}

	resp, err := GetTemplates(ctx, sessionId, userId, groupId)
	if err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "GetTemplatesHandler", constants.Success, gin.H{"templates": resp})
}

// the owner drops a saved poll
func DeleteTemplateHandler(ctx *gin.Context) {
	sessionId, userId := begin(ctx, "DeleteTemplateHandler")

	id, ok := queryId(ctx, sessionId, "template_id", "template id")
	if !ok {
		return
	}

	if err := DeleteTemplate(ctx, sessionId, userId, id); err != nil {
		refuse(ctx, sessionId, err)
		return
	}

	finish(ctx, sessionId, "DeleteTemplateHandler", constants.Success, nil)
}
