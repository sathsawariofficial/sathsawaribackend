package telenor

import "time"

const (
	authPath    = "auth.jsp"
	sendSMSPath = "sendsms.jsp"
	queryPath   = "querymsg.jsp"

	// sessions die after 30 minutes of inactivity; renew a little early
	sessionTTL    = 30 * time.Minute
	renewalMargin = time.Minute

	responseOK = "OK"

	errCodeInvalidSession = "102"
)

// error codes from the API's Appendix A that SendSMS can run into
var errCodeMessages = map[string]string{
	"100": "out of credit",
	"101": "field or input parameter missing",
	"102": "invalid session id or session expired",
	"103": "invalid mask",
	"104": "invalid operator id",
	"200": "failed login, msisdn and password do not match",
	"201": "unknown msisdn, check format 92345xxxxxxx",
	"211": "unknown message id",
	"300": "account blocked or suspended",
	"304": "api throughput limit reached",
	"305": "sms/recipients exceed allowed throughput",
}

// message status values from Appendix B
const (
	msgStatusNotSent = "0"
	msgStatusSent    = "1"
)

func describeErrCode(code string) string {
	if msg, ok := errCodeMessages[code]; ok {
		return code + " (" + msg + ")"
	}
	return code
}
