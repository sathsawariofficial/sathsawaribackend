package agent

import (
	"errors"
	"fmt"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/utils"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

// pageOf reads the page and the page size every list takes. A size that is not a whole
// number above zero is refused, one that is too large is cut down.
func pageOf(ctx *gin.Context) (page, limit int, err error) {
	page, _ = utils.GetPageNumber(ctx)
	limit = defaultLimit

	if raw := ctx.Query("limit"); raw != "" {
		value, convErr := strconv.Atoi(raw)
		if convErr != nil || value < 1 {
			return 0, 0, fmt.Errorf(constants.Invalid_Data, "limit")
		}

		limit = min(value, maxLimit)
	}

	return
}

func ValidateReferralFilters(role, status string) error {
	if role != "" && !constants.NewAgentBonusRole(role) {
		return fmt.Errorf(constants.Invalid_Data, "role")
	}

	if status != "" && status != constants.Agent_Referral_Pending && status != constants.Agent_Referral_Registered {
		return fmt.Errorf(constants.Invalid_Data, "status")
	}

	return nil
}

func ValidateEarningKind(kind string) error {
	switch kind {
	case "", constants.Agent_Earning_Registration, constants.Agent_Earning_Activity, constants.Agent_Earning_Manual:
		return nil
	default:
		return fmt.Errorf(constants.Invalid_Data, "kind")
	}
}

func ValidateSupportMessage(request *SupportMessageRequest) error {
	request.Message = strings.TrimSpace(request.Message)

	if request.Message == "" {
		return fmt.Errorf(constants.Missing_Data, "Message")
	}

	if utf8.RuneCountInString(request.Message) > constants.Agent_Message_Max_Len {
		return fmt.Errorf("the message can be at most %d characters", constants.Agent_Message_Max_Len)
	}

	return utils.RefuseMarkup("Message", request.Message)
}

func ValidateReferralCode(code string) error {
	if code == "" || len(code) > 20 {
		return errors.New(constants.Agent_Code_Invalid)
	}

	return nil
}
