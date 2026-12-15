package gqlmodel

import (
	"context"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/auth"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlmodel/gen"
)

type AuthQuery struct {
	Auth auth.Service
}

type AuthMutation struct {
	Auth auth.Service
}

type AuthStatus struct {
	Enabled            bool
	AllowAnonymousRead bool
	HasUsers           bool
	ProxyEnabled       bool
}

type AuthUser struct {
	ID        string
	Username  string
	Role      gen.AuthRole
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type AuthAPIKey struct {
	ID         string
	UserID     string
	Username   string
	Name       string
	KeyPrefix  string
	Role       gen.AuthRole
	LastUsedAt *time.Time
	ExpiresAt  *time.Time
	CreatedAt  time.Time
}

type AuthMe struct {
	Authenticated bool
	AuthMethod    string
	Role          string
	Username      string
	User          *AuthUser
}

type AuthLoginResult struct {
	Token string
	User  AuthUser
}

type AuthCreateAPIKeyResult struct {
	APIKey AuthAPIKey
	Token  string
}

func RequireRead(ctx context.Context, svc auth.Service) error {
	if svc == nil || !svc.Config().Enabled {
		return nil
	}

	id, ok := auth.FromContext(ctx)
	if !ok || !id.CanRead() {
		return auth.ErrUnauthorized
	}

	return nil
}

func RequireAdmin(ctx context.Context, svc auth.Service) error {
	if svc == nil || !svc.Config().Enabled {
		return nil
	}

	id, ok := auth.FromContext(ctx)
	if !ok || !id.Authenticated {
		return auth.ErrUnauthorized
	}

	if !id.IsAdmin() {
		return auth.ErrForbidden
	}

	return nil
}

func currentIdentity(ctx context.Context, svc auth.Service) (auth.Identity, error) {
	if svc == nil || !svc.Config().Enabled {
		return auth.Identity{
			Authenticated: true,
			AuthMethod:    "disabled",
			Role:          auth.RoleAdmin,
		}, nil
	}

	id, ok := auth.FromContext(ctx)
	if !ok {
		if svc.Config().AllowAnonymousRead {
			return auth.Identity{
				Authenticated: false,
				AuthMethod:    "anonymous",
				Role:          auth.RoleReadOnly,
			}, nil
		}

		return auth.Identity{
			Authenticated: false,
			AuthMethod:    "anonymous",
			Role:          auth.RoleAnonymous,
		}, nil
	}

	return id, nil
}

func (q AuthQuery) Status(ctx context.Context) (AuthStatus, error) {
	st, err := q.Auth.Status(ctx)
	if err != nil {
		return AuthStatus{}, err
	}

	return AuthStatus{
		Enabled:            st.Enabled,
		AllowAnonymousRead: st.AllowAnonymousRead,
		HasUsers:           st.HasUsers,
		ProxyEnabled:       st.ProxyEnabled,
	}, nil
}

func (q AuthQuery) Me(ctx context.Context) (AuthMe, error) {
	id, err := currentIdentity(ctx, q.Auth)
	if err != nil {
		return AuthMe{}, err
	}

	me := AuthMe{
		Authenticated: id.Authenticated,
		AuthMethod:    id.AuthMethod,
		Role:          id.Role.String(),
		Username:      id.Username,
	}

	if id.Authenticated && id.UserID != "" {
		user, userErr := q.Auth.GetUser(ctx, id.UserID)
		if userErr == nil {
			gqlUser := toGQLAuthUser(user)
			me.User = &gqlUser
		}
	}

	return me, nil
}

func (q AuthQuery) Users(ctx context.Context) ([]AuthUser, error) {
	if err := RequireAdmin(ctx, q.Auth); err != nil {
		return nil, err
	}

	rows, err := q.Auth.ListUsers(ctx)
	if err != nil {
		return nil, err
	}

	users := make([]AuthUser, 0, len(rows))
	for _, row := range rows {
		users = append(users, toGQLAuthUser(row))
	}

	return users, nil
}

func (q AuthQuery) APIKeys(ctx context.Context, allUsers *bool) ([]AuthAPIKey, error) {
	id, err := currentIdentity(ctx, q.Auth)
	if err != nil {
		return nil, err
	}

	includeAll := allUsers != nil && *allUsers && id.IsAdmin()
	if !id.Authenticated || (id.UserID == "" && !includeAll) {
		return nil, auth.ErrUnauthorized
	}

	rows, listErr := q.Auth.ListAPIKeys(ctx, id.UserID, includeAll)
	if listErr != nil {
		return nil, listErr
	}

	keys := make([]AuthAPIKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, toGQLAuthAPIKey(row))
	}

	return keys, nil
}

func (m AuthMutation) SetupInitialAdmin(
	ctx context.Context,
	username string,
	password string,
) (AuthLoginResult, error) {
	user, token, err := m.Auth.SetupInitialAdmin(ctx, username, password)
	if err != nil {
		return AuthLoginResult{}, err
	}

	return AuthLoginResult{
		Token: token,
		User:  toGQLAuthUser(user),
	}, nil
}

func (m AuthMutation) Login(
	ctx context.Context,
	username string,
	password string,
) (AuthLoginResult, error) {
	user, token, err := m.Auth.Login(ctx, username, password)
	if err != nil {
		return AuthLoginResult{}, err
	}

	return AuthLoginResult{
		Token: token,
		User:  toGQLAuthUser(user),
	}, nil
}

func (m AuthMutation) CreateUser(
	ctx context.Context,
	input gen.AuthCreateUserInput,
) (AuthUser, error) {
	if err := RequireAdmin(ctx, m.Auth); err != nil {
		return AuthUser{}, err
	}

	role, err := auth.ParseRole(input.Role.String())
	if err != nil {
		return AuthUser{}, err
	}

	created, createErr := m.Auth.CreateUser(ctx, auth.CreateUserInput{
		Username: input.Username,
		Password: input.Password,
		Role:     role,
	})
	if createErr != nil {
		return AuthUser{}, createErr
	}

	return toGQLAuthUser(created), nil
}

func (m AuthMutation) UpdateUser(
	ctx context.Context,
	input gen.AuthUpdateUserInput,
) (AuthUser, error) {
	if err := RequireAdmin(ctx, m.Auth); err != nil {
		return AuthUser{}, err
	}

	updateInput := auth.UpdateUserInput{
		ID: input.ID,
	}

	if rolePtr, ok := input.Role.ValueOK(); ok && rolePtr != nil {
		parsed, err := auth.ParseRole(rolePtr.String())
		if err != nil {
			return AuthUser{}, err
		}

		updateInput.Role = &parsed
	}

	if enabledPtr, ok := input.Enabled.ValueOK(); ok && enabledPtr != nil {
		updateInput.Enabled = enabledPtr
	}

	updated, err := m.Auth.UpdateUser(ctx, updateInput)
	if err != nil {
		return AuthUser{}, err
	}

	return toGQLAuthUser(updated), nil
}

func (m AuthMutation) DeleteUser(ctx context.Context, id string) (*string, error) {
	if err := RequireAdmin(ctx, m.Auth); err != nil {
		return nil, err
	}

	return nil, m.Auth.DeleteUser(ctx, id)
}

func (m AuthMutation) ChangePassword(
	ctx context.Context,
	currentPassword string,
	newPassword string,
) (*string, error) {
	id, err := currentIdentity(ctx, m.Auth)
	if err != nil {
		return nil, err
	}

	if !id.Authenticated || id.UserID == "" {
		return nil, auth.ErrUnauthorized
	}

	return nil, m.Auth.ChangePassword(ctx, id.UserID, currentPassword, newPassword)
}

func (m AuthMutation) CreateAPIKey(
	ctx context.Context,
	input gen.AuthCreateAPIKeyInput,
) (AuthCreateAPIKeyResult, error) {
	id, err := currentIdentity(ctx, m.Auth)
	if err != nil {
		return AuthCreateAPIKeyResult{}, err
	}

	if !id.Authenticated || id.UserID == "" {
		return AuthCreateAPIKeyResult{}, auth.ErrUnauthorized
	}

	role, roleErr := auth.ParseRole(input.Role.String())
	if roleErr != nil {
		return AuthCreateAPIKeyResult{}, roleErr
	}

	createInput := auth.CreateAPIKeyInput{
		Name: input.Name,
		Role: role,
	}

	if expPtr, ok := input.ExpiresAt.ValueOK(); ok && expPtr != nil {
		createInput.ExpiresAt = expPtr
	}

	res, createErr := m.Auth.CreateAPIKey(ctx, id, createInput)
	if createErr != nil {
		return AuthCreateAPIKeyResult{}, createErr
	}

	return AuthCreateAPIKeyResult{
		APIKey: toGQLAuthAPIKey(res.APIKey),
		Token:  res.Token,
	}, nil
}

func (m AuthMutation) DeleteAPIKey(ctx context.Context, id string) (*string, error) {
	actor, err := currentIdentity(ctx, m.Auth)
	if err != nil {
		return nil, err
	}

	if !actor.Authenticated || (actor.UserID == "" && !actor.IsAdmin()) {
		return nil, auth.ErrUnauthorized
	}

	return nil, m.Auth.DeleteAPIKey(ctx, actor, id)
}

func toGQLAuthUser(u auth.User) AuthUser {
	return AuthUser{
		ID:        u.ID,
		Username:  u.Username,
		Role:      gen.AuthRole(u.Role),
		Enabled:   u.Enabled,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

func toGQLAuthAPIKey(k auth.APIKey) AuthAPIKey {
	return AuthAPIKey{
		ID:         k.ID,
		UserID:     k.UserID,
		Username:   k.Username,
		Name:       k.Name,
		KeyPrefix:  k.KeyPrefix,
		Role:       gen.AuthRole(k.Role),
		LastUsedAt: k.LastUsedAt,
		ExpiresAt:  k.ExpiresAt,
		CreatedAt:  k.CreatedAt,
	}
}
