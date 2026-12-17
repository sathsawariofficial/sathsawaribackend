package constants

const (
	DEFAULT_SESSION = "default_session"
	WROKER_SESSION  = "worker_session"
)

// Socket Request Type
const (
	SR_PLACE_SEARCH = "PLACE_SEARCH"
)

const (
	DEFAULT_SHORT_CODE_LEN = 8
	DEFAULT_APP_HASH       = "aqfUly2KTch"
	URL_SHORTNER_SEED      = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	APP_BASE_URL           = "https://sathsawari.com/"
	RIDE_BASE_URL          = APP_BASE_URL + "r/"
	RIDE_REQUEST_BASE_URL  = APP_BASE_URL + "rq/"
	// shifts and shift requests are linked like rides, for as long as they are live. A
	// Pick & Drop service's link is its own for as long as the owner offers the service.
	SHIFT_BASE_URL         = APP_BASE_URL + "s/"
	SHIFT_REQUEST_BASE_URL = APP_BASE_URL + "sr/"
	PICKDROP_BASE_URL      = APP_BASE_URL + "p/"
	PICKDROP_AD_BASE_URL   = APP_BASE_URL + "ad/"
)

// place alerts
const (
	// settings read per page while looking up who follows a place
	DEFAULT_PLACE_ALERT_PAGE_SIZE = 500
	// pushes sent to firebase at once while a place alert fans out
	DEFAULT_PLACE_ALERT_SENDERS = 8
)
