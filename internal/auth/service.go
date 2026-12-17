package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	lru "github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	jwtSecretKeyValueKey         = "auth.jwt_secret"
	lockedPasswordHash           = "!"
	minPasswordLength            = 8
	maxPasswordLength            = 72
	maxUsernameLength            = 64
	maxAPIKeyNameLength          = 100
	apiKeyLastUsedUpdateInterval = 5 * time.Minute
)

var (
	usernameRegexp  = regexp.MustCompile(`^[a-zA-Z0-9._@+-]+$`)
	dummyBcryptHash = mustDummyBcryptHash()
)

func mustDummyBcryptHash() string {
	hashed, err := bcrypt.GenerateFromPassword([]byte("bitmagnet-dummy-timing-guard"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}

	return string(hashed)
}

type Status struct {
	Enabled            bool
	AllowAnonymousRead bool
	HasUsers           bool
	ProxyEnabled       bool
}

type User struct {
	ID        string
	Username  string
	Role      Role
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type APIKey struct {
	ID         string
	UserID     string
	Username   string
	Name       string
	KeyPrefix  string
	Role       Role
	LastUsedAt *time.Time
	ExpiresAt  *time.Time
	CreatedAt  time.Time
}

type CreateUserInput struct {
	Username string
	Password string
	Role     Role
}

type UpdateUserInput struct {
	ID      string
	Role    *Role
	Enabled *bool
}

type CreateAPIKeyInput struct {
	Name      string
	Role      Role
	ExpiresAt *time.Time
}

type CreateAPIKeyResult struct {
	APIKey APIKey
	Token  string
}

type Service interface {
	Config() Config
	Status(ctx context.Context) (Status, error)
	EnsureInitialAdmin(ctx context.Context) error
	SetupInitialAdmin(ctx context.Context, username, password string) (User, string, error)
	Login(ctx context.Context, username, password string) (User, string, error)
	RevokeToken(ctx context.Context, rawToken string) error
	Authenticate(ctx context.Context, req Request) (Identity, error)

	ListUsers(ctx context.Context) ([]User, error)
	GetUser(ctx context.Context, id string) (User, error)
	GetUserByUsername(ctx context.Context, username string) (User, error)
	CreateUser(ctx context.Context, input CreateUserInput) (User, error)
	UpdateUser(ctx context.Context, input UpdateUserInput) (User, error)
	DeleteUser(ctx context.Context, id string) error
	ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error
	SetPasswordByUsername(ctx context.Context, username, newPassword string) error

	ListAPIKeys(ctx context.Context, userID string, allUsers bool) ([]APIKey, error)
	CreateAPIKey(ctx context.Context, actor Identity, input CreateAPIKeyInput) (CreateAPIKeyResult, error)
	DeleteAPIKey(ctx context.Context, actor Identity, id string) error
}

type cachedAPIKey struct {
	secretHash string
	secret     string
}

type service struct {
	cfg             Config
	dao             *dao.Query
	now             func() time.Time
	secretMu        sync.Mutex
	jwtSecret       []byte
	proxyAuth       *ProxyAuthenticator
	loginLimiter    concurrency.KeyedLimiter
	verifiedAPIKeys *lru.LRU[string, cachedAPIKey]
	revokedTokens   *lru.LRU[string, time.Time]
}

func NewService(cfg Config, q *dao.Query) Service {
	proxyAuth, err := NewProxyAuthenticator(cfg.Proxy)
	if err != nil {
		// Fail closed if callers construct Service directly with invalid proxy config;
		// authfx still validates config eagerly at application startup.
		proxyAuth = nil
	}

	revocationTTL := max(cfg.TokenDuration, 7*24*time.Hour)

	return &service{
		cfg:             cfg,
		dao:             q,
		now:             time.Now,
		proxyAuth:       proxyAuth,
		loginLimiter:    concurrency.NewKeyedLimiter(rate.Every(6*time.Second), 10, 10_000, 15*time.Minute),
		verifiedAPIKeys: lru.NewLRU[string, cachedAPIKey](1024, nil, 5*time.Minute),
		revokedTokens:   lru.NewLRU[string, time.Time](4096, nil, revocationTTL),
	}
}

func (s *service) Config() Config {
	return s.cfg
}

func (s *service) Status(ctx context.Context) (Status, error) {
	count, err := s.dao.AuthUser.WithContext(ctx).Count()
	if err != nil {
		return Status{}, err
	}

	return Status{
		Enabled:            s.cfg.Enabled,
		AllowAnonymousRead: s.cfg.AllowAnonymousRead,
		HasUsers:           count > 0,
		ProxyEnabled:       s.cfg.Enabled && s.cfg.Proxy.Enabled,
	}, nil
}

func (s *service) EnsureInitialAdmin(ctx context.Context) error {
	if !s.cfg.Enabled {
		return nil
	}

	username := strings.TrimSpace(s.cfg.InitialAdminUsername)
	password := s.cfg.InitialAdminPassword

	if username == "" || password == "" {
		return nil
	}

	count, err := s.dao.AuthUser.WithContext(ctx).Count()
	if err != nil {
		return err
	}

	if count > 0 {
		return nil
	}

	_, createErr := s.CreateUser(ctx, CreateUserInput{
		Username: username,
		Password: password,
		Role:     RoleAdmin,
	})
	if errors.Is(createErr, ErrConflict) {
		return nil
	}

	return createErr
}

func (s *service) SetupInitialAdmin(ctx context.Context, username, password string) (User, string, error) {
	if !s.cfg.Enabled {
		return User{}, "", fmt.Errorf("%w: authentication is not enabled", ErrInvalidInput)
	}

	var created User

	txErr := s.dao.Transaction(func(tx *dao.Query) error {
		if lockErr := acquireAuthUsersLock(ctx, tx); lockErr != nil {
			return lockErr
		}

		count, err := tx.AuthUser.WithContext(ctx).Count()
		if err != nil {
			return err
		}

		if count > 0 {
			return fmt.Errorf("%w: initial admin user has already been configured", ErrConflict)
		}

		var createErr error
		created, createErr = s.createUserWithDAO(ctx, tx, CreateUserInput{
			Username: username,
			Password: password,
			Role:     RoleAdmin,
		})

		return createErr
	})
	if txErr != nil {
		return User{}, "", txErr
	}

	token, tokenErr := s.issueToken(ctx, created)
	if tokenErr != nil {
		return User{}, "", tokenErr
	}

	return created, token, nil
}

func (s *service) Login(ctx context.Context, username, password string) (User, string, error) {
	trimmed := strings.TrimSpace(username)
	if trimmed == "" || password == "" {
		return User{}, "", ErrInvalidCredentials
	}

	lowerUsername := strings.ToLower(trimmed)
	if s.loginLimiter != nil && !s.loginLimiter.Allow(lowerUsername) {
		return User{}, "", ErrInvalidCredentials
	}

	row, err := s.dao.AuthUser.WithContext(ctx).
		Where(s.dao.AuthUser.Username.Lower().Eq(lowerUsername)).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			_ = VerifySecret(dummyBcryptHash, password)
			return User{}, "", ErrInvalidCredentials
		}

		return User{}, "", err
	}

	if !row.Enabled {
		_ = VerifySecret(dummyBcryptHash, password)
		return User{}, "", ErrInvalidCredentials
	}

	if !VerifySecret(row.PasswordHash, password) {
		return User{}, "", ErrInvalidCredentials
	}

	user := userFromModel(*row)

	token, tokenErr := s.issueToken(ctx, user)
	if tokenErr != nil {
		return User{}, "", tokenErr
	}

	return user, token, nil
}

func (s *service) Authenticate(ctx context.Context, req Request) (Identity, error) {
	if !s.cfg.Enabled {
		return Identity{
			Authenticated: true,
			AuthMethod:    "disabled",
			Role:          RoleAdmin,
		}, nil
	}

	if bearer := strings.TrimSpace(req.BearerToken); bearer != "" {
		if strings.HasPrefix(bearer, apiKeyTokenPrefix) {
			if id, ok, err := s.authenticateAPIKey(ctx, bearer); err != nil {
				return Identity{}, err
			} else if ok {
				return id, nil
			}
		} else if id, ok, err := s.authenticateJWT(ctx, bearer); err != nil {
			return Identity{}, err
		} else if ok {
			return id, nil
		}
	}

	if apiKey := strings.TrimSpace(req.APIKey); apiKey != "" {
		if id, ok, err := s.authenticateAPIKey(ctx, apiKey); err != nil {
			return Identity{}, err
		} else if ok {
			return id, nil
		}
	}

	if s.cfg.Proxy.Enabled {
		if id, ok, err := s.authenticateProxy(ctx, req); err != nil {
			return Identity{}, err
		} else if ok {
			return id, nil
		}
	}

	if s.cfg.AllowAnonymousRead {
		return Identity{
			Authenticated: false,
			AuthMethod:    "anonymous",
			Role:          RoleReadOnly,
		}, nil
	}

	return Identity{
		Authenticated: false,
		AuthMethod:    "anonymous",
		Role:          RoleAnonymous,
	}, nil
}

func (s *service) authenticateJWT(ctx context.Context, token string) (Identity, bool, error) {
	secret, err := s.resolveJWTSecret(ctx)
	if err != nil {
		return Identity{}, false, err
	}

	claims, err := VerifyToken(secret, token, s.now().UTC())
	if err != nil {
		if errors.Is(err, errInvalidToken) || errors.Is(err, errExpiredToken) {
			return Identity{}, false, nil
		}

		return Identity{}, false, err
	}

	if s.isTokenRevoked(tokenRevocationKey(claims, token)) {
		return Identity{}, false, nil
	}

	row, err := s.dao.AuthUser.WithContext(ctx).
		Where(s.dao.AuthUser.ID.Eq(claims.Sub)).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Identity{}, false, nil
		}

		return Identity{}, false, err
	}

	if !row.Enabled {
		return Identity{}, false, nil
	}

	if claims.IatNano > 0 {
		if claims.IatNano < row.UpdatedAt.UTC().UnixNano() {
			return Identity{}, false, nil
		}
	} else if claims.Iat < row.UpdatedAt.Truncate(time.Second).Unix() {
		return Identity{}, false, nil
	}

	return Identity{
		Authenticated: true,
		AuthMethod:    "jwt",
		UserID:        row.ID,
		Username:      row.Username,
		Role:          Role(row.Role),
	}, true, nil
}

func (s *service) verifyAPIKey(keyID, secretHash, secret string) bool {
	if s.verifiedAPIKeys != nil {
		if cached, ok := s.verifiedAPIKeys.Get(keyID); ok &&
			cached.secretHash == secretHash &&
			subtle.ConstantTimeCompare([]byte(cached.secret), []byte(secret)) == 1 {
			return true
		}
	}

	if !VerifySecret(secretHash, secret) {
		return false
	}

	if s.verifiedAPIKeys != nil {
		s.verifiedAPIKeys.Add(keyID, cachedAPIKey{
			secretHash: secretHash,
			secret:     secret,
		})
	}

	return true
}

func (s *service) authenticateAPIKey(ctx context.Context, rawToken string) (Identity, bool, error) {
	keyID, secret, ok := ParseAPIKeyToken(rawToken)
	if !ok {
		return Identity{}, false, nil
	}

	keyRow, err := s.dao.AuthAPIKey.WithContext(ctx).
		Where(s.dao.AuthAPIKey.ID.Eq(keyID)).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Identity{}, false, nil
		}

		return Identity{}, false, err
	}

	now := s.now().UTC()
	if keyRow.ExpiresAt.Valid && !keyRow.ExpiresAt.Time.After(now) {
		return Identity{}, false, nil
	}

	if !s.verifyAPIKey(keyRow.ID, keyRow.SecretHash, secret) {
		return Identity{}, false, nil
	}

	userRow, userErr := s.dao.AuthUser.WithContext(ctx).
		Where(s.dao.AuthUser.ID.Eq(keyRow.UserID)).
		First()
	if userErr != nil {
		if errors.Is(userErr, gorm.ErrRecordNotFound) {
			return Identity{}, false, nil
		}

		return Identity{}, false, userErr
	}

	if !userRow.Enabled {
		return Identity{}, false, nil
	}

	if !keyRow.LastUsedAt.Valid || now.Sub(keyRow.LastUsedAt.Time) >= apiKeyLastUsedUpdateInterval {
		_, _ = s.dao.AuthAPIKey.WithContext(ctx).
			Where(s.dao.AuthAPIKey.ID.Eq(keyRow.ID)).
			UpdateColumns(map[string]any{
				"last_used_at": now,
			})
	}

	effective := EffectiveRole(Role(userRow.Role), Role(keyRow.Role))

	return Identity{
		Authenticated: true,
		AuthMethod:    "api_key",
		UserID:        userRow.ID,
		Username:      userRow.Username,
		Role:          effective,
		APIKeyID:      keyRow.ID,
	}, true, nil
}

func (s *service) authenticateProxy(ctx context.Context, req Request) (Identity, bool, error) {
	if s.proxyAuth == nil {
		return Identity{}, false, nil
	}

	username, ok := s.proxyAuth.Extract(req)
	if !ok {
		return Identity{}, false, nil
	}

	if s.dao == nil {
		return Identity{
			Authenticated: true,
			AuthMethod:    authMethodProxy,
			Username:      username,
			Role:          s.proxyAuth.ResolveRole(req.Headers, username, nil),
		}, true, nil
	}

	row, err := s.dao.AuthUser.WithContext(ctx).
		Where(s.dao.AuthUser.Username.Lower().Eq(strings.ToLower(username))).
		First()
	if err == nil {
		if !row.Enabled {
			return Identity{}, false, nil
		}

		dbRole := Role(row.Role)

		return Identity{
			Authenticated: true,
			AuthMethod:    authMethodProxy,
			UserID:        row.ID,
			Username:      row.Username,
			Role:          s.proxyAuth.ResolveRole(req.Headers, row.Username, &dbRole),
		}, true, nil
	}

	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return Identity{}, false, err
	}

	role := s.proxyAuth.ResolveRole(req.Headers, username, nil)

	if s.cfg.Proxy.AutoProvision {
		if validUser, validErr := validateUsername(username); validErr == nil {
			provisioned, provErr := s.autoProvisionProxyUser(ctx, validUser, role)
			if provErr != nil {
				return Identity{}, false, provErr
			}

			if !provisioned.Enabled {
				return Identity{}, false, nil
			}

			return Identity{
				Authenticated: true,
				AuthMethod:    authMethodProxy,
				UserID:        provisioned.ID,
				Username:      provisioned.Username,
				Role:          role,
			}, true, nil
		}
	}

	return Identity{
		Authenticated: true,
		AuthMethod:    authMethodProxy,
		Username:      username,
		Role:          role,
	}, true, nil
}

func (s *service) autoProvisionProxyUser(ctx context.Context, username string, role Role) (User, error) {
	now := s.now().UTC()
	record := model.AuthUser{
		Username:     username,
		PasswordHash: lockedPasswordHash,
		Role:         role.String(),
		Enabled:      true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.dao.AuthUser.WithContext(ctx).Create(&record); err != nil {
		if !isUniqueViolation(err) {
			return User{}, err
		}

		existing, findErr := s.dao.AuthUser.WithContext(ctx).
			Where(s.dao.AuthUser.Username.Lower().Eq(strings.ToLower(username))).
			First()
		if findErr != nil {
			return User{}, findErr
		}

		return userFromModel(*existing), nil
	}

	return userFromModel(record), nil
}

func (s *service) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.dao.AuthUser.WithContext(ctx).
		Order(s.dao.AuthUser.CreatedAt.Asc(), s.dao.AuthUser.Username.Asc()).
		Find()
	if err != nil {
		return nil, err
	}

	users := make([]User, 0, len(rows))
	for _, row := range rows {
		users = append(users, userFromModel(*row))
	}

	return users, nil
}

func (s *service) GetUser(ctx context.Context, id string) (User, error) {
	row, err := s.dao.AuthUser.WithContext(ctx).
		Where(s.dao.AuthUser.ID.Eq(id)).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, ErrNotFound
		}

		return User{}, err
	}

	return userFromModel(*row), nil
}

func (s *service) GetUserByUsername(ctx context.Context, username string) (User, error) {
	trimmed := strings.TrimSpace(username)
	if trimmed == "" {
		return User{}, ErrNotFound
	}

	row, err := s.dao.AuthUser.WithContext(ctx).
		Where(s.dao.AuthUser.Username.Lower().Eq(strings.ToLower(trimmed))).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return User{}, ErrNotFound
		}

		return User{}, err
	}

	return userFromModel(*row), nil
}

func (s *service) CreateUser(ctx context.Context, input CreateUserInput) (User, error) {
	return s.createUserWithDAO(ctx, s.dao, input)
}

func (s *service) createUserWithDAO(ctx context.Context, q *dao.Query, input CreateUserInput) (User, error) {
	username, err := validateUsername(input.Username)
	if err != nil {
		return User{}, err
	}

	passwordHash, err := hashPassword(input.Password)
	if err != nil {
		return User{}, err
	}

	role := input.Role
	if role == "" {
		role = RoleReadOnly
	}

	parsedRole, err := ParseRole(role.String())
	if err != nil {
		return User{}, err
	}

	now := s.now().UTC()
	record := model.AuthUser{
		Username:     username,
		PasswordHash: passwordHash,
		Role:         parsedRole.String(),
		Enabled:      true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if createErr := q.AuthUser.WithContext(ctx).Create(&record); createErr != nil {
		if isUniqueViolation(createErr) {
			return User{}, fmt.Errorf("%w: username %q is already taken", ErrConflict, username)
		}

		return User{}, createErr
	}

	return userFromModel(record), nil
}

func (s *service) UpdateUser(ctx context.Context, input UpdateUserInput) (User, error) {
	if strings.TrimSpace(input.ID) == "" {
		return User{}, fmt.Errorf("%w: id is required", ErrInvalidInput)
	}

	var updated User

	txErr := s.dao.Transaction(func(tx *dao.Query) error {
		if lockErr := acquireAuthUsersLock(ctx, tx); lockErr != nil {
			return lockErr
		}

		existing, err := tx.AuthUser.WithContext(ctx).
			Where(tx.AuthUser.ID.Eq(input.ID)).
			First()
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}

			return err
		}

		nextRole := Role(existing.Role)
		nextEnabled := existing.Enabled

		if input.Role != nil {
			parsedRole, roleErr := ParseRole(input.Role.String())
			if roleErr != nil {
				return roleErr
			}

			nextRole = parsedRole
		}

		if input.Enabled != nil {
			nextEnabled = *input.Enabled
		}

		wasEnabledAdmin := existing.Enabled && existing.Role == RoleAdmin.String()
		willBeEnabledAdmin := nextEnabled && nextRole == RoleAdmin

		if wasEnabledAdmin && !willBeEnabledAdmin {
			otherAdmins, countErr := tx.AuthUser.WithContext(ctx).
				Where(
					tx.AuthUser.ID.Neq(existing.ID),
					tx.AuthUser.Role.Eq(RoleAdmin.String()),
					tx.AuthUser.Enabled.Is(true),
				).
				Count()
			if countErr != nil {
				return countErr
			}

			if otherAdmins == 0 {
				return ErrLastAdmin
			}
		}

		now := nextUpdatedAt(s.now().UTC(), existing.UpdatedAt.UTC())
		updates := map[string]any{
			"role":       nextRole.String(),
			"enabled":    nextEnabled,
			"updated_at": now,
		}

		if _, updateErr := tx.AuthUser.WithContext(ctx).
			Where(tx.AuthUser.ID.Eq(existing.ID)).
			UpdateColumns(updates); updateErr != nil {
			return updateErr
		}

		existing.Role = nextRole.String()
		existing.Enabled = nextEnabled
		existing.UpdatedAt = now
		updated = userFromModel(*existing)

		return nil
	})
	if txErr != nil {
		return User{}, txErr
	}

	return updated, nil
}

func (s *service) DeleteUser(ctx context.Context, id string) error {
	return s.dao.Transaction(func(tx *dao.Query) error {
		if lockErr := acquireAuthUsersLock(ctx, tx); lockErr != nil {
			return lockErr
		}

		existing, err := tx.AuthUser.WithContext(ctx).
			Where(tx.AuthUser.ID.Eq(id)).
			First()
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}

			return err
		}

		if existing.Enabled && existing.Role == RoleAdmin.String() {
			otherAdmins, countErr := tx.AuthUser.WithContext(ctx).
				Where(
					tx.AuthUser.ID.Neq(existing.ID),
					tx.AuthUser.Role.Eq(RoleAdmin.String()),
					tx.AuthUser.Enabled.Is(true),
				).
				Count()
			if countErr != nil {
				return countErr
			}

			if otherAdmins == 0 {
				return ErrLastAdmin
			}
		}

		info, delErr := tx.AuthUser.WithContext(ctx).
			Where(tx.AuthUser.ID.Eq(id)).
			Delete()
		if delErr != nil {
			return delErr
		}

		if info.RowsAffected == 0 {
			return ErrNotFound
		}

		return nil
	})
}

func acquireAuthUsersLock(ctx context.Context, tx *dao.Query) error {
	return tx.AuthUser.WithContext(ctx).UnderlyingDB().
		Exec("SELECT pg_advisory_xact_lock(hashtextextended('bitmagnet:auth_users', 0))").
		Error
}

func (s *service) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	row, err := s.dao.AuthUser.WithContext(ctx).
		Where(s.dao.AuthUser.ID.Eq(userID)).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}

		return err
	}

	if !VerifySecret(row.PasswordHash, currentPassword) {
		return ErrInvalidCredentials
	}

	return s.updatePasswordHash(ctx, row.ID, newPassword, row.UpdatedAt)
}

func (s *service) SetPasswordByUsername(ctx context.Context, username, newPassword string) error {
	trimmed := strings.TrimSpace(username)
	if trimmed == "" {
		return ErrNotFound
	}

	row, err := s.dao.AuthUser.WithContext(ctx).
		Where(s.dao.AuthUser.Username.Lower().Eq(strings.ToLower(trimmed))).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}

		return err
	}

	return s.updatePasswordHash(ctx, row.ID, newPassword, row.UpdatedAt)
}

func (s *service) updatePasswordHash(
	ctx context.Context,
	userID, newPassword string,
	prevUpdatedAt time.Time,
) error {
	passwordHash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}

	_, updateErr := s.dao.AuthUser.WithContext(ctx).
		Where(s.dao.AuthUser.ID.Eq(userID)).
		UpdateColumns(map[string]any{
			"password_hash": passwordHash,
			"updated_at":    nextUpdatedAt(s.now().UTC(), prevUpdatedAt.UTC()),
		})

	return updateErr
}

func (s *service) ListAPIKeys(ctx context.Context, userID string, allUsers bool) ([]APIKey, error) {
	q := s.dao.AuthAPIKey.WithContext(ctx)
	if !allUsers {
		q = q.Where(s.dao.AuthAPIKey.UserID.Eq(userID))
	}

	rows, err := q.Order(s.dao.AuthAPIKey.CreatedAt.Desc()).Find()
	if err != nil {
		return nil, err
	}

	usernames, err := s.userNameMap(ctx)
	if err != nil {
		return nil, err
	}

	keys := make([]APIKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, apiKeyFromModel(*row, usernames[row.UserID]))
	}

	return keys, nil
}

func (s *service) CreateAPIKey(
	ctx context.Context,
	actor Identity,
	input CreateAPIKeyInput,
) (CreateAPIKeyResult, error) {
	if actor.UserID == "" {
		return CreateAPIKeyResult{}, ErrUnauthorized
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return CreateAPIKeyResult{}, fmt.Errorf("%w: api key name is required", ErrInvalidInput)
	}

	if len(name) > maxAPIKeyNameLength {
		return CreateAPIKeyResult{}, fmt.Errorf(
			"%w: api key name must be at most %d characters",
			ErrInvalidInput,
			maxAPIKeyNameLength,
		)
	}

	requestedRole := input.Role
	if requestedRole == "" {
		requestedRole = RoleReadOnly
	}

	parsedRole, err := ParseRole(requestedRole.String())
	if err != nil {
		return CreateAPIKeyResult{}, err
	}

	effectiveRole := EffectiveRole(actor.Role, parsedRole)

	if parsedRole == RoleAdmin && !actor.IsAdmin() {
		return CreateAPIKeyResult{}, ErrForbidden
	}

	secret, keyPrefix, secretHash, err := GenerateAPIKeySecret()
	if err != nil {
		return CreateAPIKeyResult{}, err
	}

	now := s.now().UTC()
	record := model.AuthAPIKey{
		UserID:     actor.UserID,
		Name:       name,
		KeyPrefix:  keyPrefix,
		SecretHash: secretHash,
		Role:       effectiveRole.String(),
		CreatedAt:  now,
	}

	if input.ExpiresAt != nil {
		if !input.ExpiresAt.After(now) {
			return CreateAPIKeyResult{}, fmt.Errorf("%w: expiresAt must be in the future", ErrInvalidInput)
		}

		record.ExpiresAt.Valid = true
		record.ExpiresAt.Time = input.ExpiresAt.UTC()
	}

	if createErr := s.dao.AuthAPIKey.WithContext(ctx).Create(&record); createErr != nil {
		return CreateAPIKeyResult{}, createErr
	}

	return CreateAPIKeyResult{
		APIKey: apiKeyFromModel(record, actor.Username),
		Token:  FormatAPIKeyToken(record.ID, secret),
	}, nil
}

func (s *service) DeleteAPIKey(ctx context.Context, actor Identity, id string) error {
	row, err := s.dao.AuthAPIKey.WithContext(ctx).
		Where(s.dao.AuthAPIKey.ID.Eq(id)).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}

		return err
	}

	if !actor.IsAdmin() && row.UserID != actor.UserID {
		return ErrForbidden
	}

	info, delErr := s.dao.AuthAPIKey.WithContext(ctx).
		Where(s.dao.AuthAPIKey.ID.Eq(id)).
		Delete()
	if delErr != nil {
		return delErr
	}

	if info.RowsAffected == 0 {
		return ErrNotFound
	}

	if s.verifiedAPIKeys != nil {
		s.verifiedAPIKeys.Remove(id)
	}

	return nil
}

func (s *service) RevokeToken(ctx context.Context, rawToken string) error {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" || s.revokedTokens == nil {
		return nil
	}

	secret, err := s.resolveJWTSecret(ctx)
	if err != nil {
		return err
	}

	claims, err := VerifyToken(secret, trimmed, s.now().UTC())
	if err != nil {
		if errors.Is(err, errInvalidToken) || errors.Is(err, errExpiredToken) {
			return nil
		}

		return err
	}

	s.revokedTokens.Add(tokenRevocationKey(claims, trimmed), time.Unix(claims.Exp, 0).UTC())

	return nil
}

func (s *service) isTokenRevoked(key string) bool {
	if s.revokedTokens == nil || key == "" {
		return false
	}

	exp, ok := s.revokedTokens.Get(key)
	if !ok {
		return false
	}

	if !exp.After(s.now().UTC()) {
		s.revokedTokens.Remove(key)
		return false
	}

	return true
}

func (s *service) issueToken(ctx context.Context, user User) (string, error) {
	secret, err := s.resolveJWTSecret(ctx)
	if err != nil {
		return "", err
	}

	duration := s.cfg.TokenDuration
	if duration <= 0 {
		duration = 7 * 24 * time.Hour
	}

	jti, err := generateTokenID()
	if err != nil {
		return "", err
	}

	now := s.now().UTC()

	return SignToken(secret, Claims{
		Sub:      user.ID,
		Username: user.Username,
		Role:     user.Role,
		Iss:      jwtIssuer,
		Jti:      jti,
		Iat:      now.Unix(),
		IatNano:  now.UnixNano(),
		Exp:      now.Add(duration).Unix(),
	})
}

func generateTokenID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("failed to generate token id: %w", err)
	}

	return hex.EncodeToString(buf), nil
}

func tokenRevocationKey(claims Claims, rawToken string) string {
	if claims.Jti != "" {
		return claims.Jti
	}

	sum := sha256.Sum256([]byte(rawToken))

	return hex.EncodeToString(sum[:])
}

func nextUpdatedAt(now, prev time.Time) time.Time {
	// Advance by 1us when updating within the same tick so Postgres timestamptz preserves monotonicity.
	if !now.After(prev) {
		return prev.Add(time.Microsecond)
	}

	return now
}

func (s *service) resolveJWTSecret(ctx context.Context) ([]byte, error) {
	if s.cfg.JWTSecret != "" {
		return []byte(s.cfg.JWTSecret), nil
	}

	s.secretMu.Lock()
	defer s.secretMu.Unlock()

	if len(s.jwtSecret) > 0 {
		return s.jwtSecret, nil
	}

	row, err := s.dao.KeyValue.WithContext(ctx).
		Where(s.dao.KeyValue.Key.Eq(jwtSecretKeyValueKey)).
		First()
	if err == nil && row.Value != "" {
		s.jwtSecret = []byte(row.Value)
		return s.jwtSecret, nil
	}

	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	buf := make([]byte, 32)
	if _, randErr := rand.Read(buf); randErr != nil {
		return nil, fmt.Errorf("failed to generate jwt secret: %w", randErr)
	}

	generated := hex.EncodeToString(buf)
	now := s.now().UTC()

	kv := model.KeyValue{
		Key:       jwtSecretKeyValueKey,
		Value:     generated,
		CreatedAt: now,
		UpdatedAt: now,
	}

	_ = s.dao.KeyValue.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&kv)

	row, err = s.dao.KeyValue.WithContext(ctx).
		Where(s.dao.KeyValue.Key.Eq(jwtSecretKeyValueKey)).
		First()
	if err != nil {
		return nil, err
	}

	s.jwtSecret = []byte(row.Value)

	return s.jwtSecret, nil
}

func (s *service) userNameMap(ctx context.Context) (map[string]string, error) {
	rows, err := s.dao.AuthUser.WithContext(ctx).
		Select(s.dao.AuthUser.ID, s.dao.AuthUser.Username).
		Find()
	if err != nil {
		return nil, err
	}

	names := make(map[string]string, len(rows))
	for _, row := range rows {
		names[row.ID] = row.Username
	}

	return names, nil
}

func validateUsername(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: username is required", ErrInvalidInput)
	}

	if len(trimmed) > maxUsernameLength {
		return "", fmt.Errorf("%w: username must be at most %d characters", ErrInvalidInput, maxUsernameLength)
	}

	if !usernameRegexp.MatchString(trimmed) {
		return "", fmt.Errorf(
			"%w: username may only contain letters, numbers, '.', '_', '@', '+', and '-'",
			ErrInvalidInput,
		)
	}

	return trimmed, nil
}

func hashPassword(password string) (string, error) {
	if len(password) < minPasswordLength {
		return "", fmt.Errorf("%w: password must be at least %d characters", ErrInvalidInput, minPasswordLength)
	}

	if len(password) > maxPasswordLength {
		return "", fmt.Errorf("%w: password must be at most %d bytes", ErrInvalidInput, maxPasswordLength)
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}

	return string(hashed), nil
}

func userFromModel(row model.AuthUser) User {
	return User{
		ID:        row.ID,
		Username:  row.Username,
		Role:      Role(row.Role),
		Enabled:   row.Enabled,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func apiKeyFromModel(row model.AuthAPIKey, username string) APIKey {
	out := APIKey{
		ID:        row.ID,
		UserID:    row.UserID,
		Username:  username,
		Name:      row.Name,
		KeyPrefix: row.KeyPrefix,
		Role:      Role(row.Role),
		CreatedAt: row.CreatedAt,
	}

	if row.LastUsedAt.Valid {
		t := row.LastUsedAt.Time
		out.LastUsedAt = &t
	}

	if row.ExpiresAt.Valid {
		t := row.ExpiresAt.Time
		out.ExpiresAt = &t
	}

	return out
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true
	}

	return strings.Contains(err.Error(), "duplicate key value")
}
