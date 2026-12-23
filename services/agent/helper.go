package agent

import (
	"context"
	"errors"
	"math"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/postgress"
	"strings"
	"time"

	"gorm.io/gorm"
)

func timeoutContext(orgCtx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(orgCtx, time.Duration(configuration.ConfigurationData.Timeout)*time.Second)
}

func metaOf(totalRows int64, page, limit int) PageMeta {
	pages := int(math.Ceil(float64(totalRows) / float64(limit)))
	if pages == 0 {
		pages = 1
	}

	return PageMeta{TotalPages: pages, TotalCount: totalRows, Page: page, Limit: limit}
}

// maskMobile keeps enough of a number to tell people apart and hides the rest, the
// agent is shown who they brought and has no need of how to reach them
func maskMobile(mobile string) string {
	if len(mobile) <= 7 {
		return strings.Repeat("*", len(mobile))
	}

	return mobile[:3] + strings.Repeat("*", len(mobile)-6) + mobile[len(mobile)-3:]
}

func referralLink(code string) string {
	return constants.APP_BASE_URL + "a/" + code
}

// getAgentMe reads the agent's home screen in a handful of indexed queries
func getAgentMe(orgCtx context.Context, agentId string) (me AgentMeResponse, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var user postgress.User
	if err = db.Where("id = ?", agentId).Take(&user).Error; err != nil {
		return
	}

	var profile postgress.AgentProfile
	if err = db.Where("user_id = ?", agentId).Take(&profile).Error; err != nil {
		return
	}

	totals, err := database.GetAgentTotals(ctx, agentId)
	if err != nil {
		return
	}

	me = AgentMeResponse{
		ID: user.ID, Code: profile.Code, ReferralLink: referralLink(profile.Code), Name: user.Name,
		Address: profile.Address, Status: user.Status, CreatedAt: user.CreatedAt,
		Referred: totals.Referred, Registered: totals.Registered, Pending: totals.Referred - totals.Registered,
		Earned: totals.Earned, Paid: totals.Paid, Due: totals.Due,
		Rates: []AgentRateItem{},
	}
	if user.Mobile != nil {
		me.Mobile = *user.Mobile
	}

	var byRole []struct {
		Role  string
		Total int64
	}
	if err = db.Table("agent_referrals").Select("role, COUNT(*) AS total").
		Where("agent_id = ? AND status = ?", agentId, constants.Agent_Referral_Registered).
		Group("role").Scan(&byRole).Error; err != nil {
		return
	}

	for _, row := range byRole {
		switch row.Role {
		case constants.Role_Driver:
			me.Drivers = row.Total
		case constants.Role_Passenger:
			me.Passengers = row.Total
		}
	}

	for _, role := range constants.Agent_Bonus_Roles {
		rate := database.AgentRateFor(db, agentId, role)
		me.Rates = append(me.Rates, AgentRateItem{
			Role: role, RegistrationBonus: rate.RegistrationBonus, ActivityBonus: rate.ActivityBonus,
			PeriodDays: rate.PeriodDays, ActivityCap: rate.ActivityCap,
		})
	}

	var cards int64
	db.Model(&postgress.UserIDCard{}).Where("user_id = ?", agentId).Count(&cards)
	me.HasIDCard = cards > 0

	db.Model(&postgress.AgentSupportMessage{}).
		Where("agent_id = ? AND sender = ? AND agent_read_at IS NULL", agentId, constants.Agent_Message_From_Admin).
		Count(&me.UnreadSupport)

	return
}

func getReferrals(orgCtx context.Context, agentId, role, status string, page, limit int) (items []ReferralItem, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("agent_referrals").
		Where("agent_referrals.agent_id = ?", agentId)

	if role != "" {
		query = query.Where("agent_referrals.role = ?", role)
	}
	if status != "" {
		query = query.Where("agent_referrals.status = ?", status)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	var rows []struct {
		ID           string
		Name         string
		Mobile       string
		Role         string
		Status       string
		Earned       int64
		CreatedAt    time.Time
		RegisteredAt *time.Time
	}

	// a person who deleted their account is still somebody the agent brought, and
	// what they earned from them is still earned
	if err = query.
		Select(`agent_referrals.id AS id,
			COALESCE(users.name, 'Deleted account') AS name,
			COALESCE(users.mobile, '') AS mobile,
			agent_referrals.role AS role,
			agent_referrals.status AS status,
			COALESCE((SELECT SUM(amount) FROM agent_earnings WHERE agent_earnings.referral_id = agent_referrals.id), 0) AS earned,
			agent_referrals.created_at AS created_at,
			agent_referrals.registered_at AS registered_at`).
		Joins("LEFT JOIN users ON users.id = agent_referrals.user_id").
		Order("agent_referrals.created_at DESC, agent_referrals.id").
		Limit(limit).Offset((page - 1) * limit).
		Scan(&rows).Error; err != nil {
		return
	}

	items = make([]ReferralItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, ReferralItem{
			ID: row.ID, Name: row.Name, Mobile: maskMobile(row.Mobile), Role: row.Role, Status: row.Status,
			Earned: row.Earned, ReferredAt: row.CreatedAt, RegisteredAt: row.RegisteredAt,
		})
	}

	return
}

func getEarnings(orgCtx context.Context, agentId, kind string, page, limit int) (items []EarningItem, totalRows, earned int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("agent_earnings").
		Where("agent_earnings.agent_id = ?", agentId)

	if kind != "" {
		query = query.Where("agent_earnings.kind = ?", kind)
	}

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	if err = query.Session(&gorm.Session{}).Select("COALESCE(SUM(agent_earnings.amount), 0)").Scan(&earned).Error; err != nil {
		return
	}

	err = query.
		Select(`agent_earnings.id AS id, agent_earnings.kind AS kind, COALESCE(agent_earnings.role, '') AS role,
			agent_earnings.amount AS amount, agent_earnings.note AS note,
			agent_earnings.referral_id AS referral_id,
			COALESCE(users.name, '') AS referred_name,
			agent_earnings.created_at AS created_at`).
		Joins("LEFT JOIN agent_referrals ON agent_referrals.id = agent_earnings.referral_id").
		Joins("LEFT JOIN users ON users.id = agent_referrals.user_id").
		Order("agent_earnings.created_at DESC, agent_earnings.id").
		Limit(limit).Offset((page - 1) * limit).
		Scan(&items).Error

	return
}

func getPayments(orgCtx context.Context, agentId string, page, limit int) (items []PaymentItem, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	query := database.DatabaseConn.Postgres.WithContext(ctx).Table("agent_payments").Where("agent_id = ?", agentId)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	err = query.
		Select("id, amount, note, paid_on, status, created_at").
		Order("paid_on DESC, created_at DESC, id").
		Limit(limit).Offset((page - 1) * limit).
		Scan(&items).Error

	return
}

// getSupport reads one page of the agent's conversation, newest page first and each
// page oldest first so it reads as a chat. Opening it marks what support wrote read.
func getSupport(orgCtx context.Context, agentId string, page, limit int) (items []SupportMessageItem, totalRows int64, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)
	query := db.Model(&postgress.AgentSupportMessage{}).Where("agent_id = ?", agentId)

	if err = query.Session(&gorm.Session{}).Count(&totalRows).Error; err != nil {
		return
	}

	var rows []postgress.AgentSupportMessage
	if err = query.Order("created_at DESC, id DESC").Limit(limit).Offset((page - 1) * limit).Find(&rows).Error; err != nil {
		return
	}

	items = make([]SupportMessageItem, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		read := row.AdminReadAt != nil
		if row.Sender == constants.Agent_Message_From_Admin {
			read = row.AgentReadAt != nil
		}

		items = append(items, SupportMessageItem{ID: row.ID, From: row.Sender, Body: row.Body, Read: read, CreatedAt: row.CreatedAt})
	}

	err = db.Model(&postgress.AgentSupportMessage{}).
		Where("agent_id = ? AND sender = ? AND agent_read_at IS NULL", agentId, constants.Agent_Message_From_Admin).
		Update("agent_read_at", time.Now()).Error

	return
}

// supportSendLimit is how many messages an agent may send in an hour, which is far
// more than a person writes and stops a loop from filling the console's inbox
const supportSendLimit = 30

var errSupportRateLimited = errors.New("You have sent too many messages. Please wait a while before writing again")

func createSupportMessage(orgCtx context.Context, agentId, body string) (message postgress.AgentSupportMessage, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	db := database.DatabaseConn.Postgres.WithContext(ctx)

	var recent int64
	if err = db.Model(&postgress.AgentSupportMessage{}).
		Where("agent_id = ? AND sender = ? AND created_at > ?", agentId, constants.Agent_Message_From_Agent, time.Now().Add(-time.Hour)).
		Count(&recent).Error; err != nil {
		return
	}

	if recent >= supportSendLimit {
		return message, errSupportRateLimited
	}

	now := time.Now()
	message = postgress.AgentSupportMessage{
		ID: database.GenerateUUID(), AgentID: agentId, Sender: constants.Agent_Message_From_Agent,
		SenderID: agentId, Body: body, AgentReadAt: &now,
	}

	err = db.Create(&message).Error

	return
}

// lookupReferral says whether a code belongs to an agent, and whose it is
func lookupReferral(orgCtx context.Context, code string) (agentName string, normalized string, err error) {
	ctx, cancel := timeoutContext(orgCtx)
	defer cancel()

	profile, err := database.GetAgentByCode(ctx, code)
	if err != nil {
		return
	}

	var user postgress.User
	if err = database.DatabaseConn.Postgres.WithContext(ctx).Select("name").Where("id = ?", profile.UserID).Take(&user).Error; err != nil {
		return
	}

	return user.Name, profile.Code, nil
}
