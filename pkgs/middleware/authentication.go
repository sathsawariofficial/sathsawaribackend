package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/database/redis"
	"rideshare/pkgs/logger"
	"rideshare/pkgs/utils"
	"strings"

	"github.com/gin-gonic/gin"
)

// Public guards the endpoints anybody may reach with the short lived open token,
// registration and login among them. Nobody is signed in, so no user is put on the
// context.
func Public() gin.HandlerFunc {
	return authenticate(constants.OPEN_TOKEN, "")
}

// PublicOrSignedIn guards a public endpoint that tells a signed in caller more than it
// tells anybody else, the ride's own driver its booking code among them. The open token
// is enough to get in. A signed in session is accepted too, and then the user is put on
// the context as Authenticated would put them.
func PublicOrSignedIn() gin.HandlerFunc {
	return authenticate(constants.NO_TOKEN_TYPE, "")
}

// Authenticated guards what every signed in person may reach whatever they are,
// their own profile and their own password among them. The role they hold does not
// come into it, only that the account is theirs and is active.
func Authenticated() gin.HandlerFunc {
	return authenticate(constants.USER_TOKEN, "")
}

// RequireRole guards a route that belongs to one side of the product. The holder has
// to hold that role, their token must not have been narrowed to a different one, and
// both the account and the role have to still be active. Adding a role to the
// platform needs nothing here beyond using its name.
func RequireRole(role string) gin.HandlerFunc {
	return authenticate(constants.USER_TOKEN, role)
}

// RequirePermission guards a console route by what the admin's own role allows. It
// goes after RequireRole(admin), which puts the admin on the context, and reads the
// role fresh each time so that changing somebody's role takes effect on their next
// request rather than at their next login.
func RequirePermission(permission string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		role, err := database.GetAdminRole(ctx, ctx.GetString(constants.User_KEY))
		if err != nil || !constants.AdminCan(role, permission) {
			logger.LogError(Middleware_Session, fmt.Sprintf("admin role %q lacks %s", role, permission))
			ctx.AbortWithStatusJSON(http.StatusForbidden, utils.APIResponse{
				Code:    http.StatusForbidden,
				Message: constants.Permission_Denied,
			})
			return
		}

		ctx.Set(constants.Admin_Role_KEY, role)
		ctx.Next()
	}
}

func authenticate(expectedTokenType, requiredRole string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// Get the Authorization header
		authHeader := ctx.GetHeader("Authorization")
		sessionId := Middleware_Session
		logger.LogInfo("Request received in Authentication [middleware]", sessionId)

		// Check if the header is present and starts with "Bearer "
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			err := fmt.Errorf("authorization header is missing or invalid")
			logger.LogError(sessionId, "login session id: "+err.Error())
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, utils.APIResponse{
				Code:    http.StatusUnauthorized,
				Message: err.Error(),
			})
			return
		}

		// Extract the jwt token (which follows "Bearer ")
		token := strings.TrimPrefix(authHeader, "Bearer ")

		if token == "" {
			err := fmt.Errorf("token is missing in the authorization header")
			logger.LogError(sessionId, "login token not found: "+err.Error())
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, utils.APIResponse{
				Code:    http.StatusUnauthorized,
				Message: err.Error(),
			})
			return
		}

		claims, err := utils.VerifyJWT(sessionId, token)
		if err != nil {
			err = errors.New(constants.Invalid_Session)
			logger.LogError(sessionId, "failed to encrypt user id from token: "+err.Error())
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, utils.APIResponse{
				Code:    http.StatusUnauthorized,
				Message: err.Error(),
			})
			return
		}

		if expectedTokenType != constants.NO_TOKEN_TYPE && claims.TokenType != expectedTokenType {
			err = errors.New(constants.Invalid_Session)
			logger.LogError(sessionId, "invalid token token: "+claims.TokenType)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, utils.APIResponse{
				Code:    http.StatusUnauthorized,
				Message: err.Error(),
			})
			return
		}

		// the role the route asks for has to be one the token says its holder wears
		if requiredRole != "" && !claims.Allows(requiredRole) {
			err = errors.New(constants.Operation_Not_Permitted)
			logger.LogError(sessionId, fmt.Sprintf("token holds %v, route needs %s", claims.Roles, requiredRole))
			ctx.AbortWithStatusJSON(http.StatusForbidden, utils.APIResponse{
				Code:    http.StatusForbidden,
				Message: err.Error(),
			})
			return
		}

		if !utils.IsStringEmpty(claims.EncryptedUserId) {
			_, err = redis.GetRedisValue(database.DatabaseConn.RedisConn, claims.EncryptedUserId)
			if err != nil {
				logger.LogError(sessionId, "session not found error: "+err.Error())
				err = fmt.Errorf(constants.Unable_To_Do_Job, "verify user")
				ctx.AbortWithStatusJSON(http.StatusUnauthorized, utils.APIResponse{
					Code:    http.StatusUnauthorized,
					Message: err.Error(),
				})
				return
			}

			userId, err := utils.DecryptAES(sessionId, claims.EncryptedUserId)
			if err != nil {
				err = errors.New(constants.Invalid_Session)
				logger.LogError(sessionId, "failed to decrypt user id: "+err.Error())
				ctx.AbortWithStatusJSON(http.StatusUnauthorized, utils.APIResponse{
					Code:    http.StatusUnauthorized,
					Message: err.Error(),
				})
				return
			}

			err = checkUserAccess(ctx, userId, requiredRole)
			if err != nil {
				logger.LogError(sessionId, "get user error: "+err.Error())
				err = errors.New(constants.Operation_Not_Permitted)
				ctx.AbortWithStatusJSON(http.StatusUnauthorized, utils.APIResponse{
					Code:    http.StatusUnauthorized,
					Message: err.Error(),
				})
				return
			}

			logger.LogInfo("forwarding request to handler", sessionId)

			ctx.Set(constants.Sessoin_KEY, token)
			ctx.Set(constants.User_KEY, userId)
			ctx.Set(constants.Encrypted_User_KEY, claims.EncryptedUserId)
			ctx.Set(constants.Roles_KEY, claims.Roles)
			// the role this particular request is being made in, which a handler
			// serving more than one role needs to know
			ctx.Set(constants.Acting_Role_KEY, actingRole(claims, requiredRole))
		}

		ctx.Next()

		logger.LogInfo("Response returned from Authentication [middleware]", sessionId)
	}
}

// actingRole is the hat the holder is wearing for this request: the one the route
// asked for, or the one they narrowed their token to, or nothing when neither says.
func actingRole(claims utils.TokenClaims, requiredRole string) string {
	if requiredRole != "" {
		return requiredRole
	}

	return claims.ActiveRole
}

// ActingAs lets a parent do what a passenger does on behalf of one of their sub
// accounts. The parent signs in as themselves, and a request that names a sub account
// in the X-Sub-Account header is carried out as that sub account: from here down the
// handlers see the sub account's id as the user, so joining a Pick & Drop service, a
// seat on a shift, attendance and history all belong to the sub account without any of
// them knowing the difference.
//
// It has to come after Public, Authenticated or RequireRole, because it relies on them
// having put the signed in parent on the context. A request that names no sub account
// is left alone. One that names a sub account that is not the parent's, or that is
// switched off, is refused rather than quietly served as the parent.
func ActingAs() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		subAccountId := strings.TrimSpace(ctx.GetHeader(constants.Sub_Account_Header))
		if subAccountId == "" {
			ctx.Next()
			return
		}

		sessionId := Middleware_Session
		parentId := ctx.GetString(constants.User_KEY)

		deny := func(reason string) {
			logger.LogError(sessionId, reason)
			ctx.AbortWithStatusJSON(http.StatusForbidden, utils.APIResponse{
				Code:    http.StatusForbidden,
				Message: constants.Sub_Account_Not_Found,
			})
		}

		if parentId == "" {
			deny("a sub account was named without a signed in parent")
			return
		}

		parent, err := database.GetActiveUserAccount(ctx, parentId, constants.Role_Passenger)
		if err != nil {
			deny("parent cannot act as a passenger: " + err.Error())
			return
		}

		if _, canHaveSubAccounts := constants.SubAccountPolicyFor(parent.AccountType); !canHaveSubAccounts {
			deny("account type " + parent.AccountType + " has no sub accounts")
			return
		}

		subAccount, err := database.GetManagedSubAccount(ctx, parentId, subAccountId)
		if err != nil {
			deny("sub account " + subAccountId + " is not an active sub account of " + parentId)
			return
		}

		ctx.Set(constants.Parent_User_KEY, parentId)
		ctx.Set(constants.User_KEY, subAccount.ID)
		ctx.Set(constants.Acting_Role_KEY, constants.Role_Passenger)

		ctx.Next()
	}
}

func SocketAuth(oldCtx *context.Context, sessionId, token string) []byte {
	logger.LogInfo("Request received in SocketAuth", sessionId)

	if token == "" {
		err := fmt.Errorf("token is missing in the authorization header")
		logger.LogError(sessionId, "login token not found: "+err.Error())
		return utils.GeneralSocketResp(sessionId, http.StatusUnauthorized, err.Error())
	}

	claims, err := utils.VerifyJWT(sessionId, token)
	if err != nil {
		err = errors.New(constants.Invalid_Session)
		logger.LogError(sessionId, "failed to encrypt user id from token: "+err.Error())
		return utils.GeneralSocketResp(sessionId, http.StatusUnauthorized, constants.Operation_Not_Permitted)
	}

	if !utils.IsStringEmpty(claims.EncryptedUserId) {
		_, err = redis.GetRedisValue(database.DatabaseConn.RedisConn, claims.EncryptedUserId)
		if err != nil {
			logger.LogError(sessionId, "session not found error: "+err.Error())
			err = fmt.Errorf(constants.Unable_To_Do_Job, "verify user")
			return utils.GeneralSocketResp(sessionId, http.StatusUnauthorized, err.Error())
		}

		userId, err := utils.DecryptAES(sessionId, claims.EncryptedUserId)
		if err != nil {
			err = errors.New(constants.Invalid_Session)
			logger.LogError(sessionId, "failed to decrypt user id: "+err.Error())
			return utils.GeneralSocketResp(sessionId, http.StatusUnauthorized, err.Error())
		}

		err = checkUserAccess(*oldCtx, userId, "")
		if err != nil {
			logger.LogError(sessionId, "get user error: "+err.Error())
			err = errors.New(constants.Operation_Not_Permitted)
			return utils.GeneralSocketResp(sessionId, http.StatusUnauthorized, err.Error())
		}

		logger.LogInfo("forwarding request to handler", sessionId)

		ctx := context.WithValue(*oldCtx, constants.Sessoin_KEY, token)
		ctx = context.WithValue(ctx, constants.User_KEY, userId)
		ctx = context.WithValue(ctx, constants.Encrypted_User_KEY, claims.EncryptedUserId)
		oldCtx = &ctx
	}

	logger.LogInfo("Response returned from SocketAuth", sessionId)

	return nil
}

// SocketSession reads who a socket's token belongs to, for a connection that stays
// open: it has to be a signed in session that is still live, of an account that still
// works. The encrypted id is what SessionAlive checks as the connection goes on.
func SocketSession(ctx context.Context, sessionId, token string) (userId, encryptedUserId string, err error) {
	claims, err := utils.VerifyJWT(sessionId, token)
	if err != nil || claims.TokenType != constants.USER_TOKEN || utils.IsStringEmpty(claims.EncryptedUserId) {
		return "", "", errors.New(constants.Invalid_Session)
	}

	if userId, err = utils.DecryptAES(sessionId, claims.EncryptedUserId); err != nil {
		return "", "", errors.New(constants.Invalid_Session)
	}

	return userId, claims.EncryptedUserId, SessionAlive(ctx, userId, claims.EncryptedUserId)
}

// SessionHeld says whether the session is still there, which is all that logging out
// and a password change remove. It asks redis alone, cheap enough for every frame.
func SessionHeld(encryptedUserId string) error {
	if _, err := redis.GetRedisValue(database.DatabaseConn.RedisConn, encryptedUserId); err != nil {
		return errors.New(constants.Invalid_Session)
	}

	return nil
}

// SessionAlive says whether somebody is still signed in and allowed to act, which
// logging out, a password change and a suspension all end.
func SessionAlive(ctx context.Context, userId, encryptedUserId string) error {
	if err := SessionHeld(encryptedUserId); err != nil {
		return err
	}

	return checkUserAccess(ctx, userId, "")
}
