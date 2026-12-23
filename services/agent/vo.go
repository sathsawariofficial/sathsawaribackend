package agent

import (
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/utils"
)

func okResp(data any) utils.APIResponse {
	return utils.APIResponse{Code: http.StatusOK, Message: constants.Success, Data: data}
}
