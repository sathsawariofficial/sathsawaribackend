package chat

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"slices"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// publishGroupChanged tells open apps to read a group again: its members, plus anybody
// named who has just stopped being one.
func publishGroupChanged(sessionId, groupId string, extra ...string) {
	audience, err := database.ChatAudience(database.DatabaseConn.Postgres, groupId)
	if err != nil {
		logger.LogError(sessionId, "failed to read the chat audience error: "+err.Error())
		return
	}

	ids := utils.ChatSocketUserIds(audience)
	for _, id := range extra {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}

	utils.PublishChatEvent(sessionId, ids, constants.Chat_Event_Group_Updated, map[string]string{constants.NOTIFICATION_KEY_GROUP_ID: groupId})
}

func publishPoll(sessionId string, db *gorm.DB, poll postgress.ChatPoll) {
	audience, err := database.ChatAudience(db, poll.GroupID)
	if err != nil {
		logger.LogError(sessionId, "failed to read the chat audience error: "+err.Error())
		return
	}

	view, err := pollView(db, poll, "")
	if err != nil {
		logger.LogError(sessionId, "failed to read the poll error: "+err.Error())
		return
	}

	utils.PublishChatEvent(sessionId, utils.ChatSocketUserIds(audience), constants.Chat_Event_Poll_Updated, view)
}

func tellMember(ctx *gin.Context, sessionId, notificationType, userId, role, groupId, title, message string) {
	utils.SendUserNotification(ctx, sessionId, notificationType, userId, role, title, message,
		map[string]string{constants.NOTIFICATION_KEY_GROUP_ID: groupId})
}

// markReadToNow starts somebody new to a group off with nothing unread.
func markReadToNow(tx *gorm.DB, groupId, userId string) error {
	return tx.Exec(`
		INSERT INTO chat_reads (group_id, user_id, read_seq, updated_at)
		SELECT ?, ?, COALESCE(MAX(seq), 0), now() FROM chat_messages WHERE group_id = ?
		ON CONFLICT (group_id, user_id) DO UPDATE SET read_seq = EXCLUDED.read_seq, updated_at = now()`,
		groupId, userId, groupId).Error
}

////////////////////////////// GROUPS //////////////////////////////

func CreateGroup(ctx *gin.Context, sessionId, userId string, request CreateGroupRequest) (groupId string, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	var added []postgress.ChatGroupMember
	group := postgress.ChatGroup{
		ID:          database.GenerateUUID(),
		Name:        request.Name,
		Description: request.Description,
		Status:      constants.Chat_Group_Status_Active,
		CreatedBy:   userId,
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		service, e := ownedService(tx, userId)
		if e != nil {
			return e
		}
		group.ServiceID = service.ID

		var count int64
		if e = tx.Model(&postgress.ChatGroup{}).
			Where("service_id = ? AND status = ?", service.ID, constants.Chat_Group_Status_Active).
			Count(&count).Error; e != nil {
			return e
		}
		if count >= constants.Chat_Groups_Per_Service {
			return utils.Refuse(fmt.Sprintf(constants.Chat_Limit_Reached, constants.Chat_Groups_Per_Service, "groups"))
		}

		if e = tx.Create(&group).Error; e != nil {
			return e
		}

		added, e = addMembers(tx, service.ID, group.ID, userId, request.MemberIds)
		return e
	})
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "group"))
		return
	}

	for _, member := range added {
		tellMember(ctx, sessionId, constants.NOTIFICATION_TYPE_CHAT_GROUP, member.UserID, member.Role, group.ID,
			constants.NOTIFICATION_TITLE_CHAT_ADDED, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_CHAT_ADDED, group.Name))
	}
	publishGroupChanged(sessionId, group.ID)

	return group.ID, nil
}

func UpdateGroup(ctx *gin.Context, sessionId, userId string, request UpdateGroupRequest) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	if _, err = ownerAccess(db, userId, request.GroupId); err == nil {
		updates := map[string]interface{}{"updated_at": time.Now()}
		if request.Name != nil {
			updates["name"] = *request.Name
		}
		if request.Description != nil {
			updates["description"] = *request.Description
		}
		err = db.Model(&postgress.ChatGroup{}).Where("id = ?", request.GroupId).Updates(updates).Error
	}
	if err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "group"))
	}

	publishGroupChanged(sessionId, request.GroupId)

	return nil
}

func DeleteGroup(ctx *gin.Context, sessionId, userId, groupId string) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	if _, err = ownerAccess(db, userId, groupId); err == nil {
		err = db.Model(&postgress.ChatGroup{}).Where("id = ?", groupId).
			Updates(map[string]interface{}{"status": constants.Chat_Group_Status_Deleted, "updated_at": time.Now()}).Error
	}
	if err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "group"))
	}

	publishGroupChanged(sessionId, groupId)

	return nil
}

// ListGroups is every group of every service the caller owns, drives for or rides
// with, whether they are in it or not, so that they can ask to join.
func ListGroups(ctx *gin.Context, sessionId, userId string) (groups []GroupSummary, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	groups = []GroupSummary{}
	var rows []groupAccess

	err = groupQuery(db, userId).
		Where(`(s.owner_driver_id = ?
			OR EXISTS (SELECT 1 FROM pick_drop_passengers p WHERE p.service_id = g.service_id AND p.passenger_id = ? AND p.status = 'approved')
			OR EXISTS (SELECT 1 FROM pick_drop_drivers d WHERE d.service_id = g.service_id AND d.driver_id = ? AND d.status = 'approved'))`,
			userId, userId, userId).
		Order("(SELECT MAX(x.seq) FROM chat_messages x WHERE x.group_id = g.id) DESC NULLS LAST, g.created_at DESC").
		Scan(&rows).Error
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the groups"))
		return
	}

	for _, row := range rows {
		row.Standing = standingOf(row, userId)
		summary := summaryOf(row)

		if row.Standing == constants.Chat_Standing_Owner || row.Standing == constants.Chat_Member_Approved {
			if err = describeActivity(db, userId, &summary); err != nil {
				err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the groups"))
				return
			}
		}

		groups = append(groups, summary)
	}

	return
}

// readMarker is how far userId has read a group and the first message of somebody else
// beyond that, 0 when there is none.
func readMarker(db *gorm.DB, groupId, userId string, lastRead, firstUnread *int64) error {
	if err := db.Raw(`SELECT COALESCE((SELECT read_seq FROM chat_reads WHERE group_id = ? AND user_id = ?), 0)`,
		groupId, userId).Scan(lastRead).Error; err != nil {
		return err
	}

	return db.Raw(`SELECT COALESCE(MIN(seq), 0) FROM chat_messages
		WHERE group_id = ? AND sender_id <> ? AND deleted_at IS NULL AND seq > ?`,
		groupId, userId, *lastRead).Scan(firstUnread).Error
}

// describeActivity adds what only somebody in a group sees of it.
func describeActivity(db *gorm.DB, userId string, summary *GroupSummary) error {
	if err := db.Raw(`
		SELECT COUNT(*) FROM chat_messages
		WHERE group_id = ? AND sender_id <> ? AND deleted_at IS NULL
			AND seq > COALESCE((SELECT read_seq FROM chat_reads WHERE group_id = ? AND user_id = ?), 0)`,
		summary.Id, userId, summary.Id, userId).Scan(&summary.UnreadCount).Error; err != nil {
		return err
	}
	if err := readMarker(db, summary.Id, userId, &summary.LastReadSeq, &summary.FirstUnreadSeq); err != nil {
		return err
	}

	messages, _, err := readMessages(db, summary.Id, 0, 0, 1)
	if err != nil {
		return err
	}

	views, err := messageViews(db, messages)
	if err != nil {
		return err
	}
	if len(views) > 0 {
		summary.LastMessage = &views[0]
	}

	return nil
}

func GetGroup(ctx *gin.Context, sessionId, userId, groupId string) (resp GroupDetailResponse, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	access, err := accessTo(db, userId, groupId)
	if err == nil {
		resp.Group = summaryOf(access)

		if access.Standing == constants.Chat_Standing_Owner || access.Standing == constants.Chat_Member_Approved {
			if err = describeActivity(db, userId, &resp.Group); err == nil {
				if utils.IsStringEmpty(access.RideID) {
					resp.Members, err = listMembers(db, access, access.Standing == constants.Chat_Standing_Owner)
				} else {
					// somebody who has not booked is not shown to the driver by number
					resp.Members, err = listRideMembers(db, access, access.Standing == constants.Chat_Standing_Owner && utils.IsStringEmpty(access.PassengerID))
				}
			}
			if err == nil && utils.IsStringEmpty(access.RideID) {
				resp.Shifts, err = linkedShifts(db, groupId)
			}
		}
	}
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the group"))
	}

	return
}

////////////////////////////// RIDE CHATS //////////////////////////////

// ListRideChats is the chat of every open ride the caller drives or holds a seat on,
// opened on the way if it was not yet. Chats are not made when a seat is booked, so
// this and GetRideChat are where they come to exist.
func ListRideChats(ctx *gin.Context, sessionId, userId string) (chats []GroupSummary, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	chats = []GroupSummary{}

	var rideIds []string
	err = db.Raw(`
		SELECT r.id FROM rides r
		WHERE r.is_active = true
			AND EXISTS (SELECT 1 FROM ride_bookings b WHERE b.ride_id = r.id)
			AND (r.driver_id = ?
				OR EXISTS (SELECT 1 FROM ride_bookings b JOIN users u ON u.mobile = b.mobile_number AND u.status = 'active'
					WHERE b.ride_id = r.id AND u.id = ?)
				OR EXISTS (SELECT 1 FROM ride_bookings b
					JOIN users parent ON parent.mobile = b.mobile_number AND parent.status = 'active'
					JOIN users child ON child.parent_id = parent.id AND child.status = 'active'
					WHERE b.ride_id = r.id AND child.id = ? AND `+database.RideSeatIsChilds+`))
		ORDER BY r.start_datetime, r.id
		LIMIT ?`, userId, userId, userId, constants.Chat_Ride_Chats_Max).Pluck("id", &rideIds).Error

	for index := 0; err == nil && index < len(rideIds); index++ {
		var groupId string
		if groupId, err = ensureRideChat(db, userId, rideIds[index]); err != nil {
			// the ride closed or the seat was cancelled since it was listed
			if errors.As(err, new(constants.Refusal)) {
				err = nil
			}
			continue
		}

		var access groupAccess
		if access, err = rideAccess(db, userId, groupId); err != nil {
			if errors.As(err, new(constants.Refusal)) {
				err = nil
			}
			continue
		}

		summary := summaryOf(access)
		if err = describeActivity(db, userId, &summary); err == nil {
			chats = append(chats, summary)
		}
	}

	// the chats a passenger started before booking, as the driver they went to and as the
	// passenger who started them
	var inquiryIds []string
	if err == nil {
		err = db.Raw(`
			SELECT g.id FROM chat_groups g
			JOIN rides r ON r.id = g.ride_id AND r.is_active = true
			WHERE g.passenger_id <> '' AND g.status = ? AND (g.created_by = ? OR g.passenger_id = ?)
			ORDER BY g.created_at, g.id
			LIMIT ?`, constants.Chat_Group_Status_Active, userId, userId, constants.Chat_Ride_Chats_Max).Pluck("id", &inquiryIds).Error
	}
	for index := 0; err == nil && index < len(inquiryIds); index++ {
		var access groupAccess
		if access, err = rideAccess(db, userId, inquiryIds[index]); err != nil {
			if errors.As(err, new(constants.Refusal)) {
				err = nil
			}
			continue
		}

		summary := summaryOf(access)
		if err = describeActivity(db, userId, &summary); err == nil {
			chats = append(chats, summary)
		}
	}
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the ride chats"))
		return
	}

	// the busiest first, a chat nobody has written in after the ones somebody has
	sort.SliceStable(chats, func(a, b int) bool {
		return chatActivity(chats[a]).After(chatActivity(chats[b]))
	})

	return
}

func chatActivity(summary GroupSummary) time.Time {
	if summary.LastMessage != nil {
		return summary.LastMessage.CreatedAt
	}

	return time.Time{}
}

// StartInquiry opens the one to one chat of a passenger who has not booked with the
// driver of a ride, and gives it as GetRideChat gives a ride chat. Asking again gives
// the same chat.
func StartInquiry(ctx *gin.Context, sessionId, userId string, request StartInquiryRequest) (resp GroupDetailResponse, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	groupId, err := startInquiry(db, userId, request.RideId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "start the chat"))
		return
	}

	return GetGroup(ctx, sessionId, userId, groupId)
}

// BlockInquiry is the driver of a ride refusing any more messages in one inquiry chat.
// The chat stays readable, the passenger cannot write in it nor open another for the
// same ride. It changes nothing about booking.
func BlockInquiry(ctx *gin.Context, sessionId, userId string, request BlockInquiryRequest) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	access, err := accessTo(db, userId, request.GroupId)
	if err == nil && utils.IsStringEmpty(access.PassengerID) {
		err = utils.Refuse(constants.Chat_Group_Not_Found)
	}
	if err == nil && access.Standing != constants.Chat_Standing_Owner {
		err = utils.Refuse(constants.Chat_Inquiry_Driver_Only)
	}
	if err == nil {
		err = db.Exec(`UPDATE chat_groups SET blocked_at = COALESCE(blocked_at, now()), updated_at = now() WHERE id = ?`, request.GroupId).Error
	}
	if err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "block the passenger"))
	}

	publishGroupChanged(sessionId, request.GroupId)

	return nil
}

// GetRideChat is the chat of one ride, opened if it was not yet, with who is in it.
func GetRideChat(ctx *gin.Context, sessionId, userId, rideId string) (resp GroupDetailResponse, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	groupId, err := ensureRideChat(db, userId, rideId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the ride chat"))
		return
	}

	return GetGroup(ctx, sessionId, userId, groupId)
}

////////////////////////////// JOINING AND MEMBERS //////////////////////////////

func RequestJoin(ctx *gin.Context, sessionId, userId, groupId string) (requestId string, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	var access groupAccess
	var member postgress.ChatGroupMember

	err = db.Transaction(func(tx *gorm.DB) error {
		var e error
		if access, e = accessTo(tx, userId, groupId); e != nil {
			return e
		}
		if access.Standing != constants.Chat_Standing_None {
			return utils.Refuse(constants.Chat_Already_Asked)
		}

		role, e := serviceMemberRole(tx, access.ServiceID, userId)
		if e != nil {
			return e
		}

		// a place taken on a side of the service they are no longer on counts for
		// nothing, and is closed so that they can ask again
		if e = tx.Model(&postgress.ChatGroupMember{}).
			Where("group_id = ? AND user_id = ? AND status = ?", groupId, userId, constants.Chat_Member_Approved).
			Updates(map[string]interface{}{"status": constants.Chat_Member_Left, "ended_by": userId, "ended_at": time.Now()}).Error; e != nil {
			return e
		}

		member = newMember(groupId, userId, role, constants.Chat_Member_Pending, "")
		// the partial unique index turns a second ask racing this one into nothing
		created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&member)
		if created.Error != nil {
			return created.Error
		}
		if created.RowsAffected == 0 {
			return utils.Refuse(constants.Chat_Already_Asked)
		}

		return nil
	})
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "ask to join the group"))
		return
	}

	tellMember(ctx, sessionId, constants.NOTIFICATION_TYPE_CHAT_JOIN_REQUEST, access.OwnerID, constants.Role_Driver, groupId,
		constants.NOTIFICATION_TITLE_CHAT_JOIN_REQUEST,
		fmt.Sprintf(constants.NOTIFICATION_MESSAGE_CHAT_JOIN_REQUEST, userName(database.DatabaseConn.Postgres, userId), access.GroupName))

	return member.ID, nil
}

// WithdrawJoin takes back a request the owner has not answered yet.
func WithdrawJoin(ctx *gin.Context, sessionId, userId, groupId string) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	if _, err = endMember(db, groupId, userId, userId, constants.Chat_Member_Withdrawn, constants.Chat_Member_Pending); err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "withdraw the request"))
	}

	publishGroupChanged(sessionId, groupId, userId)

	return nil
}

func LeaveGroup(ctx *gin.Context, sessionId, userId, groupId string) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	if _, err = endMember(db, groupId, userId, userId, constants.Chat_Member_Left, constants.Chat_Member_Approved); err != nil {
		if errors.As(err, new(constants.Refusal)) {
			err = utils.Refuse(constants.Chat_Not_Member)
		}
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "leave the group"))
	}

	publishGroupChanged(sessionId, groupId, userId)

	return nil
}

func RemoveMember(ctx *gin.Context, sessionId, userId, groupId, memberId string) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	access, err := ownerAccess(db, userId, groupId)
	var member postgress.ChatGroupMember
	if err == nil {
		member, err = endMember(db, groupId, memberId, userId, constants.Chat_Member_Removed,
			constants.Chat_Member_Approved, constants.Chat_Member_Pending)
	}
	if err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "remove the member"))
	}

	tellMember(ctx, sessionId, constants.NOTIFICATION_TYPE_CHAT_GROUP, memberId, member.Role, groupId,
		constants.NOTIFICATION_TITLE_CHAT_REMOVED, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_CHAT_REMOVED, access.GroupName))
	publishGroupChanged(sessionId, groupId, memberId)

	return nil
}

func AddMembers(ctx *gin.Context, sessionId, userId string, request AddMembersRequest) (added int, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	var access groupAccess
	var members []postgress.ChatGroupMember

	err = db.Transaction(func(tx *gorm.DB) error {
		var e error
		if access, e = ownerAccess(tx, userId, request.GroupId); e != nil {
			return e
		}

		if members, e = addMembers(tx, access.ServiceID, request.GroupId, userId, request.UserIds); e != nil {
			return e
		}

		for _, member := range members {
			if e = markReadToNow(tx, request.GroupId, member.UserID); e != nil {
				return e
			}
		}

		return nil
	})
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "add the members"))
		return
	}

	for _, member := range members {
		tellMember(ctx, sessionId, constants.NOTIFICATION_TYPE_CHAT_GROUP, member.UserID, member.Role, request.GroupId,
			constants.NOTIFICATION_TITLE_CHAT_ADDED, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_CHAT_ADDED, access.GroupName))
	}
	publishGroupChanged(sessionId, request.GroupId)

	return len(members), nil
}

func GetJoinRequests(ctx *gin.Context, sessionId, userId, groupId string) (requests []JoinRequestItem, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	requests = []JoinRequestItem{}

	access, err := ownerAccess(db, userId, groupId)
	if err == nil {
		// whoever has since left the service is no longer somebody to decide about
		err = db.Raw(`
			SELECT m.id AS request_id, m.user_id, u.name, COALESCE(u.mobile, parents.mobile, '') AS mobile,
				m.role, m.requested_at
			FROM chat_group_members m
			JOIN users u ON u.id = m.user_id
			LEFT JOIN users parents ON parents.id = u.parent_id
			WHERE m.group_id = ? AND m.status = ?
				AND (EXISTS (SELECT 1 FROM pick_drop_passengers p WHERE p.service_id = ? AND p.passenger_id = m.user_id AND p.status = 'approved')
					OR EXISTS (SELECT 1 FROM pick_drop_drivers d WHERE d.service_id = ? AND d.driver_id = m.user_id AND d.status = 'approved'))
			ORDER BY m.requested_at`,
			groupId, constants.Chat_Member_Pending, access.ServiceID, access.ServiceID).Scan(&requests).Error
	}
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the requests"))
	}

	return
}

func DecideJoinRequests(ctx *gin.Context, sessionId, userId string, request DecideRequestsRequest) (results []DecisionResult, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	access, err := ownerAccess(db, userId, request.GroupId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "requests"))
		return
	}

	// each request is decided on its own, one gone stale does not hold up the rest
	for _, decision := range request.Decisions {
		result := DecisionResult{RequestId: decision.RequestId, Approved: decision.Approve}
		var member postgress.ChatGroupMember

		e := db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND group_id = ? AND status = ?", decision.RequestId, request.GroupId, constants.Chat_Member_Pending).
				Take(&member).Error; e != nil {
				if isNotFound(e) {
					return utils.Refuse(constants.Chat_Request_Not_Found)
				}
				return e
			}

			status := constants.Chat_Member_Rejected
			role := member.Role
			if decision.Approve {
				var e error
				if role, e = serviceMemberRole(tx, access.ServiceID, member.UserID); e != nil {
					return e
				}
				if utils.IsStringEmpty(role) {
					return utils.Refuse(fmt.Sprintf(constants.Chat_Not_Service_Member, userName(tx, member.UserID)))
				}
				status = constants.Chat_Member_Approved
				if e = markReadToNow(tx, request.GroupId, member.UserID); e != nil {
					return e
				}
			}

			now := time.Now()
			return tx.Model(&postgress.ChatGroupMember{}).Where("id = ?", member.ID).Updates(map[string]interface{}{
				"status": status, "role": role, "decided_by": userId, "decided_at": &now, "updated_at": now,
			}).Error
		})
		if e != nil {
			result.Reason = utils.ClientError(sessionId, e, fmt.Sprintf(constants.Update_Failed, "request")).Error()
			results = append(results, result)
			continue
		}

		result.Applied = true
		results = append(results, result)

		title, message := constants.NOTIFICATION_TITLE_CHAT_APPROVED, constants.NOTIFICATION_MESSAGE_CHAT_APPROVED
		if !decision.Approve {
			title, message = constants.NOTIFICATION_TITLE_CHAT_REJECTED, constants.NOTIFICATION_MESSAGE_CHAT_REJECTED
		}
		tellMember(ctx, sessionId, constants.NOTIFICATION_TYPE_CHAT_JOIN_DECISION, member.UserID, member.Role, request.GroupId,
			title, fmt.Sprintf(message, access.GroupName))
		publishGroupChanged(sessionId, request.GroupId, member.UserID)
	}

	return
}

// GetCandidates is the people of the service the owner can still add to a group.
func GetCandidates(ctx *gin.Context, sessionId, userId, groupId string) (candidates []CandidateItem, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	candidates = []CandidateItem{}

	access, err := ownerAccess(db, userId, groupId)
	if err == nil {
		err = db.Raw(`
			SELECT DISTINCT ON (u.name, u.id) u.id AS user_id, u.name, COALESCE(u.mobile, parents.mobile, '') AS mobile, side.role,
				EXISTS (SELECT 1 FROM chat_group_members q WHERE q.group_id = ? AND q.user_id = u.id AND q.status = 'pending') AS requested
			FROM (
				SELECT passenger_id AS user_id, 'passenger' AS role, 1 AS rank FROM pick_drop_passengers WHERE service_id = ? AND status = 'approved'
				UNION ALL
				SELECT driver_id, 'driver', 2 FROM pick_drop_drivers WHERE service_id = ? AND status = 'approved'
			) side
			JOIN users u ON u.id = side.user_id AND u.status = 'active'
			JOIN user_roles r ON r.user_id = u.id AND r.role = side.role AND r.status = 'active'
			LEFT JOIN users parents ON parents.id = u.parent_id
			WHERE u.id <> ?
				AND NOT EXISTS (SELECT 1 FROM chat_group_members m JOIN chat_groups g ON g.id = m.group_id
					WHERE m.group_id = ? AND m.user_id = u.id AND `+database.ChatMemberStandsCondition()+`)
			ORDER BY u.name, u.id, side.rank`,
			groupId, access.ServiceID, access.ServiceID, userId, groupId).Scan(&candidates).Error
	}
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the members who can be added"))
	}

	return
}

////////////////////////////// SHIFTS OF A GROUP //////////////////////////////

// LinkShift ties an existing shift to a group, which then hears its trips.
func LinkShift(ctx *gin.Context, sessionId, userId string, request GroupShiftRequest) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	access, err := ownerAccess(db, userId, request.GroupId)
	if err == nil {
		var count int64
		err = db.Model(&postgress.Shift{}).
			Where("id = ? AND service_id = ? AND status = ?", request.ShiftId, access.ServiceID, constants.Shift_Status_Active).
			Count(&count).Error
		if err == nil && count == 0 {
			err = utils.Refuse(constants.Shift_Not_Found)
		}
	}
	if err == nil {
		err = db.Clauses(clause.OnConflict{DoNothing: true}).
			Create(&postgress.ChatGroupShift{GroupID: request.GroupId, ShiftID: request.ShiftId, CreatedBy: userId}).Error
	}
	if err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "link the shift"))
	}

	publishGroupChanged(sessionId, request.GroupId)

	return nil
}

func UnlinkShift(ctx *gin.Context, sessionId, userId, groupId, shiftId string) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	if _, err = ownerAccess(db, userId, groupId); err == nil {
		result := db.Where("group_id = ? AND shift_id = ?", groupId, shiftId).Delete(&postgress.ChatGroupShift{})
		if err = result.Error; err == nil && result.RowsAffected == 0 {
			err = utils.Refuse(constants.Chat_Shift_Not_Linked)
		}
	}
	if err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "unlink the shift"))
	}

	publishGroupChanged(sessionId, groupId)

	return nil
}

////////////////////////////// MESSAGES //////////////////////////////

func GetMessages(ctx *gin.Context, sessionId, userId, groupId string, before, after int64, limit int) (resp MessagesResponse, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	resp = MessagesResponse{Messages: []utils.ChatMessageView{}, Polls: []PollView{}}

	_, err = memberAccess(db, userId, groupId)
	if err == nil {
		err = readMarker(db, groupId, userId, &resp.LastReadSeq, &resp.FirstUnreadSeq)
	}
	var messages []postgress.ChatMessage
	if err == nil {
		messages, resp.HasMore, err = readMessages(db, groupId, before, after, limit)
	}
	if err == nil {
		resp.Messages, err = messageViews(db, messages)
	}

	pollIds := []string{}
	for _, message := range messages {
		if !utils.IsStringEmpty(message.PollID) && message.DeletedAt == nil {
			pollIds = append(pollIds, message.PollID)
		}
	}

	var polls []postgress.ChatPoll
	if err == nil && len(pollIds) > 0 {
		err = db.Where("id IN ?", pollIds).Order("created_at").Find(&polls).Error
	}
	for index := 0; err == nil && index < len(polls); index++ {
		var view PollView
		if view, err = pollView(db, polls[index], userId); err == nil {
			resp.Polls = append(resp.Polls, view)
		}
	}

	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the messages"))
	}

	return
}

// allowedToSend caps how fast one person can post, so one cannot bury a group or flood
// everybody's phone. A redis that cannot answer does not stop the chat.
func allowedToSend(sessionId, userId string) bool {
	key := "chat_rate:" + userId
	rdb := database.DatabaseConn.RedisConn

	count, err := rdb.Incr(key).Result()
	if err != nil {
		logger.LogError(sessionId, err)
		return true
	}
	if count == 1 {
		rdb.Expire(key, constants.Chat_Send_Window_Seconds*time.Second)
	}

	return count <= constants.Chat_Send_Limit
}

// SendMessage posts a text message. Sending again with the same client message id gives
// back the message already posted.
func SendMessage(ctx *gin.Context, sessionId, userId string, request SendMessageRequest) (view utils.ChatMessageView, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	access, err := memberAccess(db, userId, request.GroupId)
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "send the message"))
		return
	}

	if access.Blocked {
		err = utils.ClientError(sessionId, inquiryRefusal(constants.Chat_Code_Blocked, constants.Chat_Inquiry_Blocked),
			fmt.Sprintf(constants.Failed_To_Do_Job, "send the message"))
		return
	}

	sent := func() (message postgress.ChatMessage, found bool) {
		if utils.IsStringEmpty(request.ClientMessageId) {
			return
		}
		e := db.Where("group_id = ? AND sender_id = ? AND client_message_id = ?", request.GroupId, userId, request.ClientMessageId).
			Take(&message).Error
		return message, e == nil
	}

	if message, found := sent(); found {
		return utils.ChatMessageViewOf(message, userName(db, userId)), nil
	}

	if !allowedToSend(sessionId, userId) {
		err = errors.New(constants.Chat_Sending_Too_Fast)
		return
	}

	message := postgress.ChatMessage{
		GroupID:         request.GroupId,
		SenderID:        userId,
		Kind:            constants.Chat_Message_Text,
		Body:            request.Text,
		ClientMessageID: request.ClientMessageId,
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		return database.PostChatMessage(tx, &message)
	})
	if err != nil {
		// two sends of one message arriving together: the second finds the first
		if first, found := sent(); found {
			return utils.ChatMessageViewOf(first, userName(db, userId)), nil
		}
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "send the message"))
		return
	}

	name := userName(db, userId)
	utils.DeliverChatMessage(sessionId, postgress.ChatGroup{ID: access.GroupID, Name: access.GroupName, RideID: access.RideID, PassengerID: access.PassengerID},
		message, name, name+": "+message.Body, map[string]bool{userId: true})

	return utils.ChatMessageViewOf(message, name), nil
}

// DeleteMessage removes what a message said, for its sender or for the owner.
func DeleteMessage(ctx *gin.Context, sessionId, userId, messageId string) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	var message postgress.ChatMessage

	if err = db.Where("id = ? AND deleted_at IS NULL", messageId).Take(&message).Error; err != nil {
		if isNotFound(err) {
			err = utils.Refuse(constants.Chat_Message_Not_Found)
		}
	} else if _, err = memberAccess(db, userId, message.GroupID); err == nil {
		// everybody, a service's owner and a ride's driver too, can only take back their own words
		if message.SenderID != userId {
			err = utils.Refuse(constants.Operation_Not_Permitted)
		}
	}
	if err == nil {
		now := time.Now()
		message.DeletedAt, message.DeletedBy = &now, userId
		err = db.Transaction(func(tx *gorm.DB) error {
			// a poll nobody can see any more takes no more votes
			if !utils.IsStringEmpty(message.PollID) {
				if e := tx.Model(&postgress.ChatPoll{}).Where("id = ? AND status = ?", message.PollID, constants.Chat_Poll_Open).
					Updates(map[string]interface{}{"status": constants.Chat_Poll_Closed, "closed_at": &now, "updated_at": now}).Error; e != nil {
					return e
				}
			}

			return tx.Model(&postgress.ChatMessage{}).Where("id = ?", messageId).
				Updates(map[string]interface{}{"deleted_at": &now, "deleted_by": userId}).Error
		})
	}
	if err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "message"))
	}

	if audience, e := database.ChatAudience(db, message.GroupID); e != nil {
		logger.LogError(sessionId, e)
	} else {
		utils.PublishChatEvent(sessionId, utils.ChatSocketUserIds(audience), constants.Chat_Event_Message_Deleted,
			utils.ChatMessageViewOf(message, userName(db, message.SenderID)))
	}

	return nil
}

// MarkRead records how far the caller has read a group. It never moves back.
func MarkRead(ctx *gin.Context, sessionId, userId string, request ReadRequest) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	if _, err = memberAccess(db, userId, request.GroupId); err == nil {
		err = db.Exec(`
			INSERT INTO chat_reads (group_id, user_id, read_seq, updated_at)
			SELECT ?, ?, LEAST(?, COALESCE(MAX(seq), 0)), now() FROM chat_messages WHERE group_id = ?
			ON CONFLICT (group_id, user_id) DO UPDATE
				SET read_seq = GREATEST(chat_reads.read_seq, EXCLUDED.read_seq), updated_at = now()`,
			request.GroupId, userId, request.Seq, request.GroupId).Error
	}
	if err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "read position"))
	}

	return nil
}

////////////////////////////// POLLS //////////////////////////////

func CreatePoll(ctx *gin.Context, sessionId, userId string, request CreatePollRequest) (view PollView, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	var access groupAccess
	var poll postgress.ChatPoll
	var message postgress.ChatMessage

	err = db.Transaction(func(tx *gorm.DB) error {
		var e error
		if access, e = ownerAccess(tx, userId, request.GroupId); e != nil {
			return e
		}

		if !utils.IsStringEmpty(request.TemplateId) {
			template, e := templateOf(tx, request.GroupId, request.TemplateId)
			if e != nil {
				return e
			}
			saved := templateItem(template)
			if utils.IsStringEmpty(request.Question) {
				request.Question = saved.Question
			}
			if utils.IsStringEmpty(request.VehicleId) {
				request.VehicleId = saved.VehicleId
			}
			if utils.IsStringEmpty(request.DriverId) {
				request.DriverId = saved.DriverId
			}
			if len(request.Options) == 0 {
				request.Options = saved.Options
			}
		}

		if e = validatePollContent(&request.Question, request.VehicleId, request.DriverId, request.Options); e != nil {
			return utils.Refuse(e.Error())
		}

		var service postgress.PickDropService
		if service, e = ownedService(tx, userId); e != nil {
			return e
		}
		if e = checkPollVehicle(tx, service, request.VehicleId, request.DriverId); e != nil {
			return e
		}

		poll = postgress.ChatPoll{
			ID:        database.GenerateUUID(),
			GroupID:   request.GroupId,
			Question:  request.Question,
			VehicleID: request.VehicleId,
			DriverID:  request.DriverId,
			Status:    constants.Chat_Poll_Open,
			ClosesAt:  request.closesAt,
			CreatedBy: userId,
		}
		if e = tx.Create(&poll).Error; e != nil {
			return e
		}

		options := make([]postgress.ChatPollOption, 0, len(request.Options))
		for index, option := range request.Options {
			options = append(options, postgress.ChatPollOption{
				ID: database.GenerateUUID(), PollID: poll.ID, Position: index + 1,
				Text: option.Text, Time: option.Time, Lat: option.Lat, Lng: option.Lng,
			})
		}
		if e = tx.Create(&options).Error; e != nil {
			return e
		}

		message = postgress.ChatMessage{
			GroupID:  request.GroupId,
			SenderID: userId,
			Kind:     constants.Chat_Message_Poll,
			Body:     poll.Question,
			PollID:   poll.ID,
		}
		if e = database.PostChatMessage(tx, &message); e != nil {
			return e
		}

		if !utils.IsStringEmpty(request.SaveAsTemplate) {
			_, e = saveTemplate(tx, userId, request.GroupId, request.SaveAsTemplate, poll.Question, poll.VehicleID, poll.DriverID, request.Options)
		}

		return e
	})
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "poll"))
		return
	}

	// the socket gets the message as it happens, the push goes out as a notification of
	// its own, which is kept, since a poll waits on the person for an answer
	utils.DeliverChatMessage(sessionId, postgress.ChatGroup{ID: access.GroupID, Name: access.GroupName},
		message, userName(db, userId), "", nil)

	audience, e := database.ChatAudience(db, request.GroupId)
	if e != nil {
		logger.LogError(sessionId, e)
	}
	for _, recipient := range audience {
		if recipient.UserID == userId {
			continue
		}
		utils.SendUserNotification(ctx, sessionId, constants.NOTIFICATION_TYPE_CHAT_POLL, recipient.UserID, recipient.Role,
			access.GroupName, fmt.Sprintf(constants.NOTIFICATION_MESSAGE_CHAT_POLL, poll.Question),
			map[string]string{constants.NOTIFICATION_KEY_GROUP_ID: access.GroupID, constants.NOTIFICATION_KEY_POLL_ID: poll.ID})
	}

	if view, err = pollView(db, poll, userId); err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the poll"))
	}

	return
}

func GetPoll(ctx *gin.Context, sessionId, userId, pollId string) (view PollView, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	poll, _, err := pollFor(db, userId, pollId)
	if err == nil {
		view, err = pollView(db, poll, userId)
	}
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the poll"))
	}

	return
}

// changeVote runs a change to the caller's vote with the poll locked, so that two
// people can never both take the last seat.
func changeVote(ctx *gin.Context, userId, pollId string, change func(tx *gorm.DB, poll postgress.ChatPoll) error) (view PollView, poll postgress.ChatPoll, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	err = db.Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", pollId).Take(&poll).Error; e != nil {
			if isNotFound(e) {
				return utils.Refuse(constants.Chat_Poll_Not_Found)
			}
			return e
		}

		access, e := memberAccess(tx, userId, poll.GroupID)
		if e != nil {
			return e
		}
		if access.Standing == constants.Chat_Standing_Owner {
			return utils.Refuse(constants.Chat_Only_Passengers_Vote)
		}

		if !pollOpen(poll) {
			return utils.Refuse(constants.Chat_Poll_Is_Closed)
		}

		return change(tx, poll)
	})
	if err != nil {
		return
	}

	view, err = pollView(db, poll, userId)

	return
}

// Vote picks one stop, or moves the caller's pick to another. A poll takes no more
// voters than its vehicle has seats.
func Vote(ctx *gin.Context, sessionId, userId string, request VoteRequest) (view PollView, err error) {
	view, poll, err := changeVote(ctx, userId, request.PollId, func(tx *gorm.DB, poll postgress.ChatPoll) error {
		var passengers int64
		if e := tx.Model(&postgress.ChatGroupMember{}).
			Where("group_id = ? AND user_id = ? AND role = ? AND status = ?", poll.GroupID, userId, constants.Role_Passenger, constants.Chat_Member_Approved).
			Count(&passengers).Error; e != nil {
			return e
		}
		if passengers == 0 {
			return utils.Refuse(constants.Chat_Only_Passengers_Vote)
		}

		var options int64
		if e := tx.Model(&postgress.ChatPollOption{}).Where("id = ? AND poll_id = ?", request.OptionId, poll.ID).Count(&options).Error; e != nil {
			return e
		}
		if options == 0 {
			return utils.Refuse(constants.Chat_Poll_Option_Missing)
		}

		votes, e := database.ChatPollVotes(tx, poll.ID)
		if e != nil {
			return e
		}
		taken := 0
		standing := []string{userId}
		for _, vote := range votes {
			if vote.UserID != userId {
				taken++
				standing = append(standing, vote.UserID)
			}
		}

		var vehicle postgress.Vehicle
		if e = tx.Where("id = ?", poll.VehicleID).Take(&vehicle).Error; e != nil {
			return e
		}
		if taken >= vehicle.NumberOfSeats {
			return utils.Refuse(fmt.Sprintf(constants.Chat_Poll_Full, vehicle.NumberOfSeats))
		}

		// the vote of somebody no longer in the group is not counted, but would be
		// again if they came back. Where this vote leaves it no seat, it is dropped
		var others int64
		if e = tx.Model(&postgress.ChatPollVote{}).Where("poll_id = ? AND user_id <> ?", poll.ID, userId).Count(&others).Error; e != nil {
			return e
		}
		if int(others) >= vehicle.NumberOfSeats {
			if e = tx.Where("poll_id = ? AND user_id NOT IN ?", poll.ID, standing).Delete(&postgress.ChatPollVote{}).Error; e != nil {
				return e
			}
		}

		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "poll_id"}, {Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"option_id", "updated_at"}),
		}).Create(&postgress.ChatPollVote{PollID: poll.ID, UserID: userId, OptionID: request.OptionId}).Error
	})
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "vote"))
		return
	}

	publishPoll(sessionId, database.DatabaseConn.Postgres, poll)

	return
}

func RetractVote(ctx *gin.Context, sessionId, userId, pollId string) (view PollView, err error) {
	view, poll, err := changeVote(ctx, userId, pollId, func(tx *gorm.DB, poll postgress.ChatPoll) error {
		return tx.Where("poll_id = ? AND user_id = ?", poll.ID, userId).Delete(&postgress.ChatPollVote{}).Error
	})
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "take back the vote"))
		return
	}

	publishPoll(sessionId, database.DatabaseConn.Postgres, poll)

	return
}

func ClosePoll(ctx *gin.Context, sessionId, userId, pollId string) (view PollView, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	poll, _, err := pollFor(db, userId, pollId)
	if err == nil {
		if _, err = ownerAccess(db, userId, poll.GroupID); err == nil && poll.Status != constants.Chat_Poll_Open {
			err = utils.Refuse(constants.Chat_Poll_Is_Closed)
		}
	}
	if err == nil {
		now := time.Now()
		poll.Status, poll.ClosedAt = constants.Chat_Poll_Closed, &now
		err = db.Model(&postgress.ChatPoll{}).Where("id = ?", pollId).
			Updates(map[string]interface{}{"status": poll.Status, "closed_at": &now, "updated_at": now}).Error
	}
	if err == nil {
		view, err = pollView(db, poll, userId)
	}
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Update_Failed, "poll"))
		return
	}

	publishPoll(sessionId, db, poll)

	return
}

////////////////////////////// TEMPLATES //////////////////////////////

func SaveTemplate(ctx *gin.Context, sessionId, userId string, request SaveTemplateRequest) (item TemplateItem, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	err = db.Transaction(func(tx *gorm.DB) error {
		if _, e := ownerAccess(tx, userId, request.GroupId); e != nil {
			return e
		}

		if !utils.IsStringEmpty(request.PollId) {
			var poll postgress.ChatPoll
			if e := tx.Where("id = ? AND group_id = ?", request.PollId, request.GroupId).Take(&poll).Error; e != nil {
				if isNotFound(e) {
					return utils.Refuse(constants.Chat_Poll_Not_Found)
				}
				return e
			}

			var options []postgress.ChatPollOption
			if e := tx.Where("poll_id = ?", poll.ID).Order("position").Find(&options).Error; e != nil {
				return e
			}

			request.Question, request.VehicleId, request.DriverId = poll.Question, poll.VehicleID, poll.DriverID
			request.Options = make([]PollOptionInput, 0, len(options))
			for _, option := range options {
				request.Options = append(request.Options, PollOptionInput{Text: option.Text, Time: option.Time, Lat: option.Lat, Lng: option.Lng})
			}
		} else {
			service, e := ownedService(tx, userId)
			if e != nil {
				return e
			}
			if e = checkPollVehicle(tx, service, request.VehicleId, request.DriverId); e != nil {
				return e
			}
		}

		template, e := saveTemplate(tx, userId, request.GroupId, request.Name, request.Question, request.VehicleId, request.DriverId, request.Options)
		if e != nil {
			return e
		}
		item = templateItem(template)

		return nil
	})
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Creation_Failed, "template"))
	}

	return
}

func GetTemplates(ctx *gin.Context, sessionId, userId, groupId string) (items []TemplateItem, err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	items = []TemplateItem{}
	var templates []postgress.ChatPollTemplate

	if _, err = ownerAccess(db, userId, groupId); err == nil {
		err = db.Where("group_id = ?", groupId).Order("created_at DESC").Find(&templates).Error
	}
	if err != nil {
		err = utils.ClientError(sessionId, err, fmt.Sprintf(constants.Failed_To_Do_Job, "get the templates"))
		return
	}

	for _, template := range templates {
		items = append(items, templateItem(template))
	}

	return
}

func DeleteTemplate(ctx *gin.Context, sessionId, userId, templateId string) (err error) {
	db, cancel := withDB(ctx)
	defer cancel()

	var template postgress.ChatPollTemplate
	if err = db.Where("id = ?", templateId).Take(&template).Error; err != nil {
		if isNotFound(err) {
			err = utils.Refuse(constants.Chat_Template_Not_Found)
		}
	} else if _, err = ownerAccess(db, userId, template.GroupID); err == nil {
		err = db.Where("id = ?", templateId).Delete(&postgress.ChatPollTemplate{}).Error
	}
	if err != nil {
		return utils.ClientError(sessionId, err, fmt.Sprintf(constants.DELETE_Failed, "template"))
	}

	return nil
}
