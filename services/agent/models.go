package agent

import "time"

// PageMeta is what every list the agent app reads says about where it is in the list
type PageMeta struct {
	TotalPages int   `json:"totalPages"`
	TotalCount int64 `json:"totalCount"`
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
}

// AgentRateItem is what the agent earns for the people they bring in as one role
type AgentRateItem struct {
	Role              string `json:"role"`
	RegistrationBonus int64  `json:"registrationBonus"`
	ActivityBonus     int64  `json:"activityBonus"`
	PeriodDays        int    `json:"periodDays"`
	ActivityCap       int    `json:"activityCap"`
}

// AgentMeResponse is the agent's own home screen: who they are, the link to share, how
// many people they brought, and what they have earned, been paid and are still owed
type AgentMeResponse struct {
	ID            string          `json:"id"`
	Code          string          `json:"code"`
	ReferralLink  string          `json:"referralLink"`
	Name          string          `json:"name"`
	Mobile        string          `json:"mobile"`
	Address       string          `json:"address"`
	Status        string          `json:"status"`
	HasIDCard     bool            `json:"hasIdCard"`
	Referred      int64           `json:"referred"`
	Registered    int64           `json:"registered"`
	Pending       int64           `json:"pending"`
	Drivers       int64           `json:"drivers"`
	Passengers    int64           `json:"passengers"`
	Earned        int64           `json:"earned"`
	Paid          int64           `json:"paid"`
	Due           int64           `json:"due"`
	Rates         []AgentRateItem `json:"rates"`
	UnreadSupport int64           `json:"unreadSupport"`
	CreatedAt     time.Time       `json:"createdAt"`
}

// ReferralItem is one person the agent brought. The number is masked, the agent has
// the name and what was earned from them, which is proof enough.
type ReferralItem struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Mobile       string     `json:"mobile"`
	Role         string     `json:"role"`
	Status       string     `json:"status"`
	Earned       int64      `json:"earned"`
	ReferredAt   time.Time  `json:"referredAt"`
	RegisteredAt *time.Time `json:"registeredAt"`
}

type ReferralsResponse struct {
	PageMeta
	Referrals []ReferralItem `json:"referrals"`
}

type EarningItem struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Role         string    `json:"role"`
	Amount       int64     `json:"amount"`
	Note         string    `json:"note"`
	ReferralId   string    `json:"referralId"`
	ReferredName string    `json:"referredName"`
	CreatedAt    time.Time `json:"createdAt"`
}

type EarningsResponse struct {
	PageMeta
	Earned   int64         `json:"earned"`
	Earnings []EarningItem `json:"earnings"`
}

type PaymentItem struct {
	ID        string    `json:"id"`
	Amount    int64     `json:"amount"`
	Note      string    `json:"note"`
	PaidOn    time.Time `json:"paidOn"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type PaymentsResponse struct {
	PageMeta
	Paid     int64         `json:"paid"`
	Due      int64         `json:"due"`
	Payments []PaymentItem `json:"payments"`
}

// SupportMessageRequest is what an agent writes to support
type SupportMessageRequest struct {
	Message string `json:"message"`
}

// SupportMessageItem is one message in the agent's conversation with support. For a
// message the agent wrote, Read says support has opened it.
type SupportMessageItem struct {
	ID        string    `json:"id"`
	From      string    `json:"from"`
	Body      string    `json:"body"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"createdAt"`
}

type SupportResponse struct {
	PageMeta
	Messages []SupportMessageItem `json:"messages"`
}

// ReferralCheckResponse is what the sign up screen shows for a code before it is used
type ReferralCheckResponse struct {
	Valid     bool   `json:"valid"`
	Code      string `json:"code"`
	AgentName string `json:"agentName"`
}
