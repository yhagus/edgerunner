package biz

// Failure identifies an application failure independently of the transport.
// Its text is the error code clients receive.
type Failure string

func (f Failure) Error() string { return string(f) }

// The failures the business and data layers report. internal/server maps
// each to a response status; any other error is an internal error.
const (
	// NotFound reports that the addressed resource does not exist.
	NotFound Failure = "NOT_FOUND"
	// Unauthenticated rejects a request without a valid access token.
	Unauthenticated Failure = "AUTH_UNAUTHENTICATED"
	// Forbidden rejects a request the caller may not make.
	Forbidden Failure = "AUTH_FORBIDDEN"
	// RegistrationDisabled rejects a self-registration when only
	// administrators create accounts.
	RegistrationDisabled Failure = "AUTH_REGISTRATION_DISABLED"
	// InvalidCredentials rejects a sign-in with an unknown email or wrong password.
	InvalidCredentials Failure = "AUTH_INVALID_CREDENTIALS"
	// EmailNotVerified rejects a sign-in before the account proved its email
	// address, when verification is required.
	EmailNotVerified Failure = "AUTH_EMAIL_NOT_VERIFIED"
	// AccountDeactivated rejects a sign-in with valid credentials to an
	// account an administrator deactivated.
	AccountDeactivated Failure = "AUTH_ACCOUNT_DEACTIVATED"
	// InvalidRefresh rejects a refresh token that cannot be rotated.
	InvalidRefresh Failure = "AUTH_INVALID_REFRESH_TOKEN"
	// InvalidToken rejects unknown, expired and already used single-use tokens.
	InvalidToken Failure = "AUTH_INVALID_TOKEN"
	// InvalidCurrentPassword rejects a password change whose current password is wrong.
	InvalidCurrentPassword Failure = "AUTH_INVALID_CURRENT_PASSWORD"
	// EmailTaken rejects an email address another account uses.
	EmailTaken Failure = "USER_EMAIL_TAKEN"
	// CannotDeleteSelf stops administrators from deleting their own account.
	CannotDeleteSelf Failure = "USER_CANNOT_DELETE_SELF"
	// CannotDeactivateSelf stops administrators from locking themselves out.
	CannotDeactivateSelf Failure = "USER_CANNOT_DEACTIVATE_SELF"
	// UnknownRole rejects a role assignment naming a role that does not exist.
	UnknownRole Failure = "UNKNOWN_ROLE"
	// RoleNameTaken rejects a role name another role uses.
	RoleNameTaken Failure = "ROLE_NAME_TAKEN"
	// RoleProtected stops renaming or deleting a system role.
	RoleProtected Failure = "ROLE_PROTECTED"
	// AuthProfileNameTaken rejects a name another shared Auth Profile uses, or
	// another personal one of the same user.
	AuthProfileNameTaken Failure = "AUTH_PROFILE_NAME_TAKEN"
	// InvalidEndpoint rejects an Auth Profile base URL that a runner must not
	// call or that carries more than an endpoint.
	InvalidEndpoint Failure = "AUTH_PROFILE_INVALID_ENDPOINT"
	// AuthTokenRequired rejects moving an Auth Profile to another endpoint
	// without entering a token for it.
	AuthTokenRequired Failure = "AUTH_PROFILE_TOKEN_REQUIRED"
	// DefaultModelNotAllowed rejects an Auth Profile whose default model is
	// not one of its allowed models.
	DefaultModelNotAllowed Failure = "AUTH_PROFILE_DEFAULT_MODEL_NOT_ALLOWED"
	// ModelNotAllowed rejects a model the chosen Auth Profile does not offer.
	ModelNotAllowed Failure = "AUTH_PROFILE_MODEL_NOT_ALLOWED"
	// UnknownPermission rejects a grant outside the permission catalog.
	UnknownPermission Failure = "UNKNOWN_PERMISSION"
	// RateLimited rejects a request over its throttle limit.
	RateLimited Failure = "RATE_LIMITED"
	// Unavailable reports that a dependency the operation needs is down.
	Unavailable Failure = "SERVICE_UNAVAILABLE"
)
