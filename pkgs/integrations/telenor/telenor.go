// Package telenor wraps the Telenor Corporate Call & SMS API (auth + quick message).
package telenor

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"rideshare/pkgs/configuration"
	httpcall "rideshare/pkgs/externalCall/http"
	"rideshare/pkgs/logger"
)

// session is shared by every caller; sessionMu guards it
var (
	sessionMu        sync.Mutex
	sessionID        string
	sessionExpiresAt time.Time
)

// Enabled reports whether Telenor credentials are configured
func Enabled() bool {
	cfg := configuration.ConfigurationData.Integerations.Telenor
	return cfg.URL != "" && cfg.MSISDN != "" && cfg.Password != ""
}

// SendSMS sends a quick message to a single number (international format, e.g. 923xxxxxxxxx)
// and returns the message id
func SendSMS(ctx context.Context, sessionId, to, text string) (messageID string, err error) {
	logger.LogInfo("Request received in Telenor SendSMS", sessionId)
	logger.LogDebug("Request received in Telenor SendSMS", sessionId, fmt.Sprintf("to: %s, text: %s", to, text))

	if !Enabled() {
		err = errors.New("telenor is not configured")
		logger.LogError(sessionId, err)
		return
	}

	for attempt := 0; attempt < 2; attempt++ {
		var sid string
		sid, err = getSession(ctx, sessionId, attempt > 0)
		if err != nil {
			logger.LogError(sessionId, err)
			return
		}

		params := url.Values{}
		params.Set("session_id", sid)
		params.Set("to", to)
		params.Set("text", text)
		if mask := configuration.ConfigurationData.Integerations.Telenor.Mask; mask != "" {
			params.Set("mask", mask)
		}

		var res corpSMSResponse
		res, err = call(ctx, sessionId, sendSMSPath, params)
		if err != nil {
			logger.LogError(sessionId, err)
			return
		}
		if strings.EqualFold(res.Response, responseOK) {
			touchSession(sid)
			messageID = res.Data
			logger.LogInfo("Response returned from Telenor SendSMS", sessionId)
			logger.LogDebug("Response returned from Telenor SendSMS", sessionId, fmt.Sprintf("message id: %s", messageID))
			return
		}

		err = fmt.Errorf("telenor send sms failed: error code %s", describeErrCode(res.Data))
		logger.LogError(sessionId, err)
		// session was dropped on their side, log in again and retry once
		if res.Data != errCodeInvalidSession {
			return
		}
		logger.LogWarning(sessionId, "telenor session rejected, logging in again and retrying")
	}
	return
}

// QueryMessage returns whether the gateway has sent the message (Appendix B: 1 sent, 0 not sent)
func QueryMessage(ctx context.Context, sessionId, messageID string) (sent bool, err error) {
	logger.LogInfo("Request received in Telenor QueryMessage", sessionId)
	logger.LogDebug("Request received in Telenor QueryMessage", sessionId, fmt.Sprintf("message id: %s", messageID))

	if !Enabled() {
		err = errors.New("telenor is not configured")
		logger.LogError(sessionId, err)
		return
	}

	for attempt := 0; attempt < 2; attempt++ {
		var sid string
		sid, err = getSession(ctx, sessionId, attempt > 0)
		if err != nil {
			logger.LogError(sessionId, err)
			return
		}

		params := url.Values{}
		params.Set("session_id", sid)
		params.Set("msg_id", messageID)

		var res corpSMSResponse
		res, err = call(ctx, sessionId, queryPath, params)
		if err != nil {
			logger.LogError(sessionId, err)
			return
		}
		if strings.EqualFold(res.Response, responseOK) {
			touchSession(sid)
			sent = res.Data == msgStatusSent
			logger.LogInfo("Response returned from Telenor QueryMessage", sessionId)
			return
		}

		err = fmt.Errorf("telenor query message failed: error code %s", describeErrCode(res.Data))
		logger.LogError(sessionId, err)
		if res.Data != errCodeInvalidSession {
			return
		}
		logger.LogWarning(sessionId, "telenor session rejected, logging in again and retrying")
	}
	return
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] > 127 {
			return false
		}
	}
	return true
}

// getSession returns a live session id, logging in again when none exists, it is
// about to expire, or the caller forces it
func getSession(ctx context.Context, sessionId string, force bool) (string, error) {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	if !force && sessionID != "" && time.Now().Add(renewalMargin).Before(sessionExpiresAt) {
		logger.LogDebug("Reusing Telenor session", sessionId, fmt.Sprintf("expires at: %s", sessionExpiresAt.Format(time.RFC3339)))
		return sessionID, nil
	}

	logger.LogInfo("Request received in Telenor getSession", sessionId)
	logger.LogDebug("Request received in Telenor getSession", sessionId, fmt.Sprintf("forced: %t, previous expiry: %s", force, sessionExpiresAt.Format(time.RFC3339)))

	cfg := configuration.ConfigurationData.Integerations.Telenor
	params := url.Values{}
	params.Set("msisdn", cfg.MSISDN)
	params.Set("password", cfg.Password)

	res, err := call(ctx, sessionId, authPath, params)
	if err != nil {
		return "", err
	}
	if res.Response != responseOK || res.Data == "" {
		sessionID = ""
		return "", fmt.Errorf("telenor auth failed: error code %s", describeErrCode(res.Data))
	}

	sessionID = res.Data
	sessionExpiresAt = time.Now().Add(sessionTTL)
	logger.LogInfo("Response returned from Telenor getSession", sessionId)
	logger.LogDebug("Response returned from Telenor getSession", sessionId, fmt.Sprintf("new session expires at: %s", sessionExpiresAt.Format(time.RFC3339)))
	return sessionID, nil
}

// touchSession pushes the expiry out after a successful call, since the session is
// refreshed by activity
func touchSession(sid string) {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	if sessionID == sid {
		sessionExpiresAt = time.Now().Add(sessionTTL)
	}
}

func call(ctx context.Context, sessionId, path string, params url.Values) (res corpSMSResponse, err error) {
	base := strings.TrimRight(configuration.ConfigurationData.Integerations.Telenor.URL, "/")
	endpoint := base + "/" + path + "?" + params.Encode()

	// credentials and session ids stay out of the logs
	safe := url.Values{}
	var callSession string
	for k, v := range params {
		switch k {
		case "password":
			safe.Set(k, "***")
		case "session_id":
			if len(v) > 0 {
				callSession = v[0]
			}
		default:
			safe[k] = v
		}
	}
	logger.LogDebug("Telenor request", sessionId, fmt.Sprintf("%s?%s", path, safe.Encode()))

	body, err := httpcall.MakeRequest(ctx, httpcall.RequestOptions{
		Method:    http.MethodGet,
		Path:      endpoint,
		Headers:   map[string]string{},
		SessionID: callSession,
	})
	if err != nil {
		return
	}

	if err = xml.Unmarshal(body, &res); err != nil {
		err = fmt.Errorf("telenor %s: invalid response: %w", path, err)
		return
	}
	res.Data = strings.TrimSpace(res.Data)
	res.Response = strings.TrimSpace(res.Response)
	// the gateway answers "Error" / "Error 102" where the docs say "ERROR" / "102"
	if !strings.EqualFold(res.Response, responseOK) {
		res.Data = strings.TrimSpace(strings.TrimPrefix(res.Data, "Error"))
	}

	// the auth body carries the session id, so only its outcome is logged
	if path == authPath {
		logger.LogDebug("Telenor response", sessionId, fmt.Sprintf("%s: response: %s", path, res.Response))
	} else {
		logger.LogDebug("Telenor response", sessionId, string(body))
	}
	return
}
