package middleware

import (
	"context"
	"errors"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/database"
	"rideshare/pkgs/logger"
)

// checkUserAccess is the last word on whether a request may go through. The token
// already said the holder has the role, but a token outlives the account it was
// minted for: an admin can suspend somebody, or they can switch a role off
// themselves, between signing in and asking for something. So the account and the
// role are both read fresh, and both have to be active.
//
// A role is named only for a route that belongs to one. Where no role is named the
// account alone is checked, which is what the endpoints every signed in person
// shares need.
func checkUserAccess(ctx context.Context, userId, role string) error {
	if role == "" {
		user, err := database.GetUserById(ctx, userId)
		if err != nil {
			logger.LogError(Middleware_Session, err)
			return errors.New(constants.Operation_Not_Permitted)
		}

		if user.Status != constants.Status_Active {
			logger.LogError(Middleware_Session, "account is "+user.Status)
			return errors.New(constants.Operation_Not_Permitted)
		}

		return nil
	}

	if _, err := database.GetActiveUserAccount(ctx, userId, role); err != nil {
		logger.LogError(Middleware_Session, err)
		return errors.New(constants.Operation_Not_Permitted)
	}

	return nil
}
