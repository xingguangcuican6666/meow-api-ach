package model

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MigrationIdentityFields struct {
	ID        int    `gorm:"primaryKey"`
	Name      string `gorm:"size:64;unique"`
	Reference string `gorm:"size:64;uniqueIndex"`
	Provider  string `gorm:"size:32;uniqueIndex:,composite:provider_subject"`
	Subject   string `gorm:"size:64;uniqueIndex:,composite:provider_subject"`
}

type migrationIdentityV1 struct {
	MigrationIdentityFields
	Digest string `gorm:"type:char(32)"`
}

type migrationIdentityV2 struct {
	MigrationIdentityFields
	Digest string `gorm:"type:char(64)"`
	Note   string `gorm:"size:128"`
}

type migrationConstraintV1 struct {
	ID   int    `gorm:"primaryKey"`
	Name string `gorm:"size:64"`
}

type migrationConstraintV2 struct {
	ID   int    `gorm:"primaryKey"`
	Name string `gorm:"size:64;unique"`
}

type migrationDecimalV1 struct {
	ID    int     `gorm:"primaryKey"`
	Price float64 `gorm:"type:decimal(10,6);default:0"`
}

type migrationDecimalV2 struct {
	ID    int     `gorm:"primaryKey"`
	Price float64 `gorm:"type:decimal(12,6);not null;default:0"`
}

type migrationDecimalV3 struct {
	ID    int     `gorm:"primaryKey"`
	Price float64 `gorm:"type:decimal(12,6);not null;default:1.25"`
}

// These are the complete persisted structs from git show 4d9a8003c:model/{oauth_client,
// oauth_token,oauth_user_grant,auth_flow}.go. Keep them independent of the current
// models: creating the old database with today's structs would hide upgrade bugs.
// Preserve the old boolean defaults here even though the current models removed
// them; upgrading those columns must converge before the no-churn assertions.
// In particular, neither the token nor the grant had a consent_id column.
type oauthScopeMigrationClientV1 struct {
	Id           int    `json:"id" gorm:"primaryKey"`
	ClientId     string `json:"client_id" gorm:"type:varchar(64);uniqueIndex;not null"`
	SecretHash   string `json:"-" gorm:"type:varchar(128)"`
	Name         string `json:"name" gorm:"type:varchar(128);not null"`
	Description  string `json:"description" gorm:"type:varchar(512);default:''"`
	Logo         string `json:"logo" gorm:"type:varchar(512);default:''"`
	Homepage     string `json:"homepage" gorm:"type:varchar(512);default:''"`
	RedirectUris string `json:"redirect_uris" gorm:"type:text"`
	Scopes       string `json:"scopes" gorm:"type:varchar(512);default:'openid profile email'"`
	IsPublic     bool   `json:"is_public" gorm:"default:false"`
	Trusted      bool   `json:"trusted"`
	Status       int    `json:"status" gorm:"default:1"`
	OwnerUserId  int    `json:"owner_user_id" gorm:"index;default:0"`
	CreatedAt    int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (oauthScopeMigrationClientV1) TableName() string { return "oauth_clients" }

type oauthScopeMigrationTokenV1 struct {
	Id               int64  `json:"id" gorm:"primaryKey"`
	GrantId          string `json:"grant_id" gorm:"type:varchar(64);index;not null"`
	ClientId         string `json:"client_id" gorm:"type:varchar(64);index;not null"`
	UserId           int    `json:"user_id" gorm:"index;not null"`
	AccessTokenHash  string `json:"-" gorm:"type:varchar(128);uniqueIndex"`
	RefreshTokenHash string `json:"-" gorm:"type:varchar(128);index"`
	Scopes           string `json:"scopes" gorm:"type:varchar(512)"`
	Nonce            string `json:"-" gorm:"type:varchar(128)"`
	AuthTime         int64  `json:"auth_time"`
	AccessExpiresAt  int64  `json:"access_expires_at"`
	RefreshExpiresAt int64  `json:"refresh_expires_at"`
	Revoked          bool   `json:"revoked" gorm:"index;default:false"`
	CreatedAt        int64  `json:"created_at" gorm:"autoCreateTime"`
}

func (oauthScopeMigrationTokenV1) TableName() string { return "oauth_tokens" }

type oauthScopeMigrationGrantV1 struct {
	Id        int64  `json:"id" gorm:"primaryKey"`
	UserId    int    `json:"user_id" gorm:"uniqueIndex:idx_oauth_grant_user_client;not null"`
	ClientId  string `json:"client_id" gorm:"uniqueIndex:idx_oauth_grant_user_client;type:varchar(64);not null"`
	Scopes    string `json:"scopes" gorm:"type:varchar(512)"`
	CreatedAt int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (oauthScopeMigrationGrantV1) TableName() string { return "oauth_user_grants" }

type oauthScopeMigrationFlowV1 struct {
	Id         int64      `json:"id" gorm:"primaryKey"`
	TokenHash  string     `json:"-" gorm:"type:char(64);not null;uniqueIndex"`
	Purpose    string     `json:"purpose" gorm:"type:varchar(32);not null;index:idx_auth_flow_purpose_expiry"`
	Provider   string     `json:"provider,omitempty" gorm:"type:varchar(64)"`
	Intent     string     `json:"intent,omitempty" gorm:"type:varchar(16)"`
	UserId     int        `json:"user_id,omitempty" gorm:"index"`
	SessionId  string     `json:"session_id,omitempty" gorm:"type:varchar(64);index"`
	Payload    string     `json:"-" gorm:"type:text"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at" gorm:"not null;index:idx_auth_flow_purpose_expiry"`
	ConsumedAt *time.Time `json:"consumed_at,omitempty" gorm:"index"`
}

func (oauthScopeMigrationFlowV1) TableName() string { return "auth_flows" }

type oauthScopeMigrationAuthSnapshot struct {
	Users     []User
	Sessions  []UserSession
	APIKeys   []Token
	Providers []CustomOAuthProvider
	Bindings  []UserOAuthBinding
}

func readOAuthScopeMigrationAuth(t *testing.T, db *gorm.DB) oauthScopeMigrationAuthSnapshot {
	t.Helper()
	var snapshot oauthScopeMigrationAuthSnapshot
	for _, records := range []any{&snapshot.Users, &snapshot.Sessions, &snapshot.APIKeys, &snapshot.Providers, &snapshot.Bindings} {
		require.NoError(t, db.Find(records).Error)
	}
	return snapshot
}

func testOAuthScopeTransitionMigration(t *testing.T, db *gorm.DB, recorder *migrationSQLRecorder, dialect string) {
	t.Helper()
	// db comes exclusively from the existing temp SQLite / TEST_*_DSN fixture,
	// never SQL_DSN or the process-wide model.DB. Rebuild only these auth tables.
	// Do not parallelize: run packages sharing TEST_*_DSN with go test -p 1.
	for _, startingSchema := range []string{"fresh", "legacy"} {
		t.Run(startingSchema, func(t *testing.T) {
			tables := []any{&OAuthToken{}, &OAuthUserGrant{}, &AuthFlow{}, &OAuthClient{}, &UserOAuthBinding{}, &CustomOAuthProvider{}, &Token{}, &UserSession{}, &User{}}
			require.NoError(t, db.Migrator().DropTable(tables...))
			t.Cleanup(func() { assert.NoError(t, db.Migrator().DropTable(tables...)) })
			require.NoError(t, db.AutoMigrate(&User{}, &UserSession{}, &Token{}, &CustomOAuthProvider{}, &UserOAuthBinding{}))

			const userID = 7
			const clientID = "scope-transition-client"
			const clientSecret = "scope-transition-test-client-secret"
			const createdAt = int64(1700000000)
			now := time.Date(2026, time.November, 26, 12, 0, 0, 0, time.UTC)
			pat := strings.Repeat("p", 32)
			patCreatedAt := createdAt + 1
			user := User{Id: userID, Username: "scope-migration-user", Password: "existing-password-hash", Status: common.UserStatusEnabled,
				AccessToken: &pat, AccessTokenCreatedAt: &patCreatedAt, AuthVersion: 4, GitHubId: "github-subject", OidcId: "oidc-subject", CreatedAt: createdAt}
			require.NoError(t, db.Create(&user).Error)
			session := UserSession{SID: "scope-transition-session", UserID: userID, Version: 3, UserAuthVersion: user.AuthVersion,
				Status: UserSessionStatusActive, RefreshHash: strings.Repeat("a", 64), PreviousRefreshHash: strings.Repeat("b", 64),
				PreviousValidUntil: now.Unix() + 60, LoginMethod: "password", CreatedAt: createdAt, LastActiveAt: createdAt + 60, ExpiresAt: now.Add(time.Hour).Unix()}
			require.NoError(t, db.Create(&session).Error)
			apiKey := Token{Id: 17, UserId: userID, Key: "scope-transition-direct-api-key", Status: common.TokenStatusEnabled,
				Name: "direct user API key", CreatedTime: createdAt, ExpiredTime: -1, UnlimitedQuota: true}
			require.NoError(t, db.Create(&apiKey).Error)
			provider := CustomOAuthProvider{Id: 13, Name: "External test provider", Slug: "scope-migration-external", Enabled: true,
				ClientId: "external-login-client", ClientSecret: "external-provider-test-secret", Scopes: "openid wallet.topup",
				AuthorizationEndpoint: "https://identity.example.test/authorize", TokenEndpoint: "https://identity.example.test/token",
				CreatedAt: now, UpdatedAt: now}
			require.NoError(t, db.Create(&provider).Error)
			binding := UserOAuthBinding{Id: 19, UserId: userID, ProviderId: provider.Id, ProviderUserId: "external-subject", CreatedAt: now}
			require.NoError(t, db.Create(&binding).Error)
			unrelatedAuth := readOAuthScopeMigrationAuth(t, db)

			scopeCases := []struct {
				before string
				after  string
			}{
				{"openid  wallet.topup wallet.write wallet.topup profile profile apikeys.manage", "openid wallet.write profile apikeys.manage"},
				{"wallet.topup.read wallet.topupper custom.wallet.topup wallet.topup:all\twallet.topup\twallet.write", "wallet.topup.read wallet.topupper custom.wallet.topup wallet.topup:all wallet.write"},
				{"openid profile email", "openid profile email"},
				{"account.read assets.manage wallet.write assets.manage account.read", "account.read assets.manage wallet.write"},
				{"wallet.topup", "wallet.write"},
				{"WALLET.TOPUP wallet.TOPUP wallet.topup-extra wallet.topup/read", "WALLET.TOPUP wallet.TOPUP wallet.topup-extra wallet.topup/read"},
				{"", ""},
			}
			clients := make([]oauthScopeMigrationClientV1, len(scopeCases))
			for i, scopes := range scopeCases {
				id := fmt.Sprintf("scope-transition-client-%d", i)
				if i == 0 {
					id = clientID
				}
				clients[i] = oauthScopeMigrationClientV1{Id: 31 + i, ClientId: id, SecretHash: hashOAuthSecret("client-secret", clientSecret),
					Name: fmt.Sprintf("scope transition client %d", i), Description: "existing registration", Logo: "https://app.example.test/logo.png",
					Homepage: "https://app.example.test", RedirectUris: `["https://app.example.test/callback","https://app.example.test/second?keep=1"]`,
					Scopes: scopes.before, IsPublic: i%2 != 0, Trusted: i%2 == 0, Status: OAuthClientStatusEnabled,
					OwnerUserId: userID + i, CreatedAt: createdAt, UpdatedAt: createdAt + 10}
				if i == 1 {
					clients[i].Status = OAuthClientStatusDisabled
				}
			}
			legacyTokens := []oauthScopeMigrationTokenV1{
				{Id: 41, GrantId: "legacy-wallet-family", ClientId: clientID, UserId: userID, AccessTokenHash: hashOAuthSecret("access-token", "legacy-wallet-access"),
					RefreshTokenHash: hashOAuthSecret("refresh-token", "legacy-wallet-refresh"), Scopes: "openid wallet.topup", Nonce: "old-nonce", AuthTime: createdAt,
					AccessExpiresAt: now.Add(time.Hour).Unix(), RefreshExpiresAt: now.Add(24 * time.Hour).Unix(), CreatedAt: createdAt},
				{Id: 42, GrantId: "legacy-identity-family", ClientId: clients[2].ClientId, UserId: userID, AccessTokenHash: hashOAuthSecret("access-token", "legacy-identity-access"),
					Scopes: "openid profile email", AccessExpiresAt: now.Add(time.Hour).Unix(), CreatedAt: createdAt},
				{Id: 43, GrantId: "legacy-revoked-family", ClientId: clientID, UserId: userID + 1, AccessTokenHash: hashOAuthSecret("access-token", "legacy-revoked-access"),
					RefreshTokenHash: hashOAuthSecret("refresh-token", "legacy-revoked-refresh"), Scopes: "apikeys.manage", Revoked: true, CreatedAt: createdAt},
			}
			preservedFlowRows := []oauthScopeMigrationFlowV1{
				{Purpose: "oauth", Provider: "github", Intent: "login"},
				{Purpose: "oauth", Provider: provider.Slug, Intent: "bind"},
				{Purpose: "2fa_login", Intent: "login"},
				{Purpose: "oauth_srv_code_external", Provider: provider.Slug, Intent: "login"},
				{Purpose: "oauth_srv_authorize_external", Provider: provider.Slug, Intent: "login"},
			}
			currentSchema := []any{&OAuthClient{}, &OAuthToken{}, &OAuthUserGrant{}, &AuthFlow{}}
			if startingSchema == "legacy" {
				require.NoError(t, db.AutoMigrate(&oauthScopeMigrationClientV1{}, &oauthScopeMigrationTokenV1{}, &oauthScopeMigrationGrantV1{}, &oauthScopeMigrationFlowV1{}))
				assert.False(t, db.Migrator().HasColumn(&oauthScopeMigrationTokenV1{}, "consent_id"))
				assert.False(t, db.Migrator().HasColumn(&oauthScopeMigrationGrantV1{}, "consent_id"))
			} else {
				// Fresh startup has no pre-existing OAuth tables or registrations.
				require.NoError(t, db.AutoMigrate(currentSchema...))
				require.NoError(t, migrateOAuthScopeTransition(db))
			}
			for i, client := range clients {
				if startingSchema == "fresh" {
					client.Scopes = scopeCases[i].after
				}
				require.NoError(t, db.Create(&client).Error)
				if scopeCases[i].before == "" {
					// GORM's registration default must not mask an explicitly
					// empty existing allowlist in the migration fixture.
					require.NoError(t, db.Model(&client).UpdateColumn("scopes", "").Error)
				}
			}
			for i, flow := range preservedFlowRows {
				flow.Id = int64(51 + i)
				flow.TokenHash = fmt.Sprintf("%064x", 51+i)
				flow.UserId, flow.SessionId = userID, session.SID
				flow.Payload = `{"state":"external-state","scopes":["wallet.topup"]}`
				flow.CreatedAt, flow.ExpiresAt = now, now.Add(time.Hour)
				require.NoError(t, db.Create(&flow).Error)
			}
			var preservedFlows []AuthFlow
			require.NoError(t, db.Order("id").Find(&preservedFlows).Error)
			if startingSchema == "legacy" {
				require.NoError(t, db.Create(&legacyTokens).Error)
				legacyGrants := []oauthScopeMigrationGrantV1{
					{Id: 41, UserId: userID, ClientId: clientID, Scopes: "openid wallet.topup", CreatedAt: createdAt, UpdatedAt: createdAt},
					{Id: 42, UserId: userID, ClientId: clients[2].ClientId, Scopes: "openid profile email", CreatedAt: createdAt, UpdatedAt: createdAt},
				}
				require.NoError(t, db.Create(&legacyGrants).Error)
				for i, purpose := range []string{"oauth_srv_authorize", "oauth_srv_code", "oauth_srv_authorize", "oauth_srv_code"} {
					scopes := "wallet.topup"
					if i >= 2 {
						scopes = "openid"
					}
					flow := oauthScopeMigrationFlowV1{Id: int64(61 + i), TokenHash: fmt.Sprintf("%064x", 61+i), Purpose: purpose,
						Payload:   fmt.Sprintf(`{"client_id":%q,"user_id":%d,"scopes":[%q]}`, clientID, userID, scopes),
						CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
					if purpose == "oauth_srv_code" {
						flow.UserId = userID
					}
					require.NoError(t, db.Create(&flow).Error)
				}
				require.NoError(t, db.AutoMigrate(currentSchema...))
				for _, target := range []any{&OAuthToken{}, &OAuthUserGrant{}} {
					var nullConsents int64
					require.NoError(t, db.Model(target).Where("consent_id IS NULL").Count(&nullConsents).Error)
					assert.Positive(t, nullConsents, "real pre-transition rows must receive nullable consent IDs")
				}
				require.NoError(t, migrateOAuthScopeTransition(db))
			}

			var savedClients []oauthScopeMigrationClientV1
			require.NoError(t, db.Order("id").Find(&savedClients).Error)
			require.Len(t, savedClients, len(clients))
			for i, saved := range savedClients {
				expected := clients[i]
				expected.Scopes = scopeCases[i].after
				assert.GreaterOrEqual(t, saved.UpdatedAt, expected.UpdatedAt)
				expected.UpdatedAt = saved.UpdatedAt
				assert.Equal(t, expected, saved, "client registration %s must survive with only its allowlist normalized", saved.ClientId)
				client := OAuthClient{SecretHash: saved.SecretHash}
				assert.True(t, client.ValidateSecret(clientSecret), "the existing client secret must still authenticate")
				assert.False(t, client.ValidateSecret("different-secret"))
			}
			var oldTokens []oauthScopeMigrationTokenV1
			require.NoError(t, db.Order("id").Find(&oldTokens).Error)
			if startingSchema == "legacy" {
				for i := range legacyTokens {
					legacyTokens[i].Revoked = true
				}
				assert.Equal(t, legacyTokens, oldTokens, "all legacy OAuth tokens, including OIDC-only tokens, must be revoked without losing their records")
			} else {
				assert.Empty(t, oldTokens)
			}
			var grantCount int64
			require.NoError(t, db.Model(&OAuthUserGrant{}).Count(&grantCount).Error)
			assert.Zero(t, grantCount, "legacy consents must not silently carry over to the new permission model")
			var flows []AuthFlow
			require.NoError(t, db.Order("id").Find(&flows).Error)
			assert.Equal(t, preservedFlows, flows, "only exact legacy authorization-server pending/code purposes may be deleted")
			assert.Equal(t, unrelatedAuth, readOAuthScopeMigrationAuth(t, db), "sessions, PATs, direct API keys and external-provider records must survive the first startup")

			for _, target := range []any{&OAuthToken{}, &OAuthUserGrant{}} {
				require.True(t, db.Migrator().HasColumn(target, "consent_id"))
				columns, err := db.Migrator().ColumnTypes(target)
				require.NoError(t, err)
				for _, column := range columns {
					if column.Name() == "consent_id" && dialect != "sqlite" {
						length, ok := column.Length()
						require.True(t, ok)
						assert.EqualValues(t, 64, length)
					}
				}
			}
			for _, indexes := range []struct {
				model any
				names []string
			}{
				{&OAuthClient{}, []string{"idx_oauth_clients_client_id", "idx_oauth_clients_owner_user_id"}},
				{&OAuthToken{}, []string{"idx_oauth_tokens_grant_id", "idx_oauth_tokens_consent_id", "idx_oauth_tokens_client_id", "idx_oauth_tokens_user_id", "idx_oauth_tokens_access_token_hash", "idx_oauth_tokens_refresh_token_hash", "idx_oauth_tokens_revoked"}},
				{&OAuthUserGrant{}, []string{"idx_oauth_grant_user_client", "idx_oauth_user_grants_consent_id"}},
				{&AuthFlow{}, []string{"idx_auth_flows_token_hash", "idx_auth_flow_purpose_expiry", "idx_auth_flows_user_id", "idx_auth_flows_session_id", "idx_auth_flows_consumed_at"}},
			} {
				for _, name := range indexes.names {
					assert.True(t, db.Migrator().HasIndex(indexes.model, name), "missing migration index %s", name)
				}
			}

			// Re-consent the very same user/client pair invalidated above. A later
			// startup must not mistake these new generations or v2 flows for v1.
			grant := OAuthUserGrant{Id: 101, UserId: userID, ClientId: clientID, ConsentId: "new-consent-generation", Scopes: "openid wallet.write", CreatedAt: createdAt, UpdatedAt: createdAt}
			require.NoError(t, db.Create(&grant).Error)
			for i := range 2 {
				token := OAuthToken{Id: int64(101 + i), GrantId: fmt.Sprintf("new-family-%d", i), ConsentId: grant.ConsentId, ClientId: clientID, UserId: userID,
					AccessTokenHash: hashOAuthSecret("access-token", fmt.Sprintf("new-access-%d", i)), RefreshTokenHash: hashOAuthSecret("refresh-token", fmt.Sprintf("new-refresh-%d", i)),
					Scopes: grant.Scopes, AccessExpiresAt: now.Add(time.Hour).Unix(), RefreshExpiresAt: now.Add(24 * time.Hour).Unix(), CreatedAt: createdAt}
				require.NoError(t, db.Create(&token).Error)
			}
			for i, purpose := range []string{AuthFlowPurposeOAuthAuthorizeV2, AuthFlowPurposeOAuthCodeV2} {
				flow := AuthFlow{Id: int64(101 + i), TokenHash: fmt.Sprintf("%064x", 101+i), Purpose: purpose, Provider: clientID, UserId: userID, SessionId: session.SID,
					Payload: `{"client_id":"scope-transition-client","consent_id":"new-consent-generation","scopes":["openid","wallet.write"]}`, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
				require.NoError(t, db.Create(&flow).Error)
			}
			// An explicitly empty consent_id (as opposed to the NULL added to
			// genuine legacy rows) must remain invalidated on later startups too.
			emptyConsentToken := OAuthToken{Id: 201, GrantId: "empty-consent-family", ClientId: clientID, UserId: userID + 1,
				AccessTokenHash: hashOAuthSecret("access-token", "empty-consent-access"), Scopes: "openid", AccessExpiresAt: now.Add(time.Hour).Unix(), CreatedAt: createdAt}
			require.NoError(t, db.Create(&emptyConsentToken).Error)
			require.NoError(t, db.Create(&OAuthUserGrant{Id: 201, UserId: userID + 1, ClientId: clientID, Scopes: "openid"}).Error)
			var expectedTokens []OAuthToken
			require.NoError(t, db.Order("id").Find(&expectedTokens).Error)
			for i := range expectedTokens {
				if expectedTokens[i].Id == emptyConsentToken.Id {
					expectedTokens[i].Revoked = true
				}
			}
			require.NoError(t, db.Order("id").Find(&flows).Error)

			duplicateClient := savedClients[0]
			duplicateClient.Id = 0
			assert.Error(t, db.Create(&duplicateClient).Error, "client IDs must remain unique")
			duplicateToken := expectedTokens[len(expectedTokens)-2]
			duplicateToken.Id = 0
			assert.Error(t, db.Create(&duplicateToken).Error, "access-token hashes must remain unique")
			duplicateGrant := grant
			duplicateGrant.Id, duplicateGrant.ConsentId = 0, "different-consent-generation"
			assert.Error(t, db.Create(&duplicateGrant).Error, "a user/client pair must still have exactly one current consent")
			duplicateFlow := flows[0]
			duplicateFlow.Id = 0
			assert.Error(t, db.Create(&duplicateFlow).Error, "auth-flow token hashes must remain unique")

			for startup := range 2 {
				t.Run(fmt.Sprintf("startup_%d", startup+2), func(t *testing.T) {
					recorder.reset()
					require.NoError(t, db.AutoMigrate(currentSchema...))
					require.NoError(t, migrateOAuthScopeTransition(db))
					assert.Empty(t, recorder.schemaMutations(), "repeated startup must not churn OAuth columns or indexes")
					var currentClients []oauthScopeMigrationClientV1
					require.NoError(t, db.Order("id").Find(&currentClients).Error)
					assert.Equal(t, savedClients, currentClients)
					var currentTokens []OAuthToken
					require.NoError(t, db.Order("id").Find(&currentTokens).Error)
					assert.Equal(t, expectedTokens, currentTokens, "new consent generations and both of their token families must survive")
					var currentGrants []OAuthUserGrant
					require.NoError(t, db.Order("id").Find(&currentGrants).Error)
					assert.Equal(t, []OAuthUserGrant{grant}, currentGrants)
					var currentFlows []AuthFlow
					require.NoError(t, db.Order("id").Find(&currentFlows).Error)
					assert.Equal(t, flows, currentFlows, "new pending requests/codes and unrelated authentication flows must survive")
					assert.Equal(t, unrelatedAuth, readOAuthScopeMigrationAuth(t, db))
				})
			}
		})
	}
}

// Read through frozen types so current models cannot hide released-only columns
// or the PAT table that is absent from the fork's current model declarations.
type oauthReleasedRC51AuthSnapshot struct {
	Users          []releasedRC51User
	Sessions       []releasedRC51UserSession
	PATs           []releasedRC51UserAccessToken
	APIKeys        []releasedRC51Token
	Providers      []releasedRC51CustomOAuthProvider
	Bindings       []releasedRC51UserOAuthBinding
	Flows          []releasedRC51AuthFlow
	IdentityClaims []releasedRC51ExternalIdentityClaim
	Passkeys       []releasedRC51PasskeyCredential
	TwoFA          []releasedRC51TwoFA
	BackupCodes    []releasedRC51TwoFABackupCode
	LoginKeys      []releasedRC51LoginEncryptionKey
	Options        []releasedRC51Option
}

func readOAuthReleasedRC51Auth(t *testing.T, db *gorm.DB) oauthReleasedRC51AuthSnapshot {
	t.Helper()
	snapshot, err := loadOAuthReleasedRC51Auth(db)
	require.NoError(t, err)
	return snapshot
}

// loadOAuthReleasedRC51Auth backs both the test helper above and the startup
// path exercised with model.DB swapped to the fixture database.
func loadOAuthReleasedRC51Auth(db *gorm.DB) (oauthReleasedRC51AuthSnapshot, error) {
	var snapshot oauthReleasedRC51AuthSnapshot
	for _, target := range []struct {
		records any
		order   string
	}{
		{&snapshot.Users, "id"}, {&snapshot.Sessions, "sid"},
		{&snapshot.PATs, "id"}, {&snapshot.APIKeys, "id"},
		{&snapshot.Providers, "id"}, {&snapshot.Bindings, "id"},
		{&snapshot.Flows, "id"}, {&snapshot.IdentityClaims, "id"},
		{&snapshot.Passkeys, "id"}, {&snapshot.TwoFA, "id"},
		{&snapshot.BackupCodes, "id"}, {&snapshot.LoginKeys, "id"},
		{&snapshot.Options, "key"},
	} {
		if err := db.Unscoped().Order(clause.OrderByColumn{Column: clause.Column{Name: target.order}}).Find(target.records).Error; err != nil {
			return snapshot, err
		}
	}
	return snapshot, nil
}

type oauthReleasedRC51Column struct {
	DatabaseType  string
	Length        int64
	HasLength     bool
	Nullable      bool
	HasNullable   bool
	PrimaryKey    bool
	HasPrimaryKey bool
	DefaultValue  string
	HasDefault    bool
}

func readOAuthReleasedRC51Columns(t *testing.T, db *gorm.DB, models []any) map[string]map[string]oauthReleasedRC51Column {
	t.Helper()
	result := make(map[string]map[string]oauthReleasedRC51Column, len(models))
	for _, model := range models {
		statement := &gorm.Statement{DB: db}
		require.NoError(t, statement.Parse(model))
		columns, err := db.Migrator().ColumnTypes(model)
		require.NoError(t, err)
		table := make(map[string]oauthReleasedRC51Column, len(columns))
		for _, column := range columns {
			state := oauthReleasedRC51Column{DatabaseType: column.DatabaseTypeName()}
			state.Length, state.HasLength = column.Length()
			state.Nullable, state.HasNullable = column.Nullable()
			state.PrimaryKey, state.HasPrimaryKey = column.PrimaryKey()
			state.DefaultValue, state.HasDefault = column.DefaultValue()
			table[column.Name()] = state
		}
		result[statement.Schema.Table] = table
	}
	return result
}

type oauthReleasedRC51Index struct {
	Columns       []string
	Unique        bool
	HasUnique     bool
	PrimaryKey    bool
	HasPrimaryKey bool
}

func readOAuthReleasedRC51Indexes(t *testing.T, db *gorm.DB, models []any) map[string]map[string]oauthReleasedRC51Index {
	t.Helper()
	result := make(map[string]map[string]oauthReleasedRC51Index, len(models))
	for _, model := range models {
		statement := &gorm.Statement{DB: db}
		require.NoError(t, statement.Parse(model))
		indexes, err := db.Migrator().GetIndexes(model)
		require.NoError(t, err)
		table := make(map[string]oauthReleasedRC51Index, len(indexes))
		for _, index := range indexes {
			state := oauthReleasedRC51Index{Columns: index.Columns()}
			state.Unique, state.HasUnique = index.Unique()
			state.PrimaryKey, state.HasPrimaryKey = index.PrimaryKey()
			table[index.Name()] = state
		}
		result[statement.Schema.Table] = table
	}
	return result
}

func testOAuthReleasedRC51Migration(t *testing.T, db *gorm.DB, recorder *migrationSQLRecorder) {
	t.Helper()
	// Latest released baseline at 2026-11-26: upstream v1.0.0-rc.51,
	// c9c6da2786b6a0912215127e78e28fbc6650c85f. This builds a representative
	// authentication subset with the frozen released declarations from
	// oauth_released_schema_test.go, then runs the release's own startup path
	// (scoped AutoMigrate, migrateOAuthScopeTransition,
	// InitializeUserAuthVersions, InitializeExternalIdentityClaims) against the
	// fixture database. Rows therefore start in their pre-startup state: a user
	// that predates auth_version and a Telegram id with no claim record.
	// Use only the caller's disposable SQLite / TEST_*_DSN database; model.DB is
	// swapped only around the startup calls and restored immediately.
	frozenModels := releasedRC51AuthModels()
	oauthModels := []any{&OAuthClient{}, &OAuthToken{}, &OAuthUserGrant{}}
	tables := append([]any{&OAuthToken{}, &OAuthUserGrant{}, &OAuthClient{}}, frozenModels...)
	require.NoError(t, db.Migrator().DropTable(tables...))
	t.Cleanup(func() { assert.NoError(t, db.Migrator().DropTable(tables...)) })
	require.NoError(t, db.AutoMigrate(frozenModels...))
	for _, model := range oauthModels {
		require.False(t, db.Migrator().HasTable(model), "rc.51 did not publish OAuth authorization-server tables")
	}
	require.False(t, db.Migrator().HasColumn(&Token{}, "oauth_client_id"))
	require.True(t, db.Migrator().HasColumn(&releasedRC51Token{}, "allow_user_quota_query"))
	for _, column := range []string{"groups", "can_create_oauth_app", "pending_ban_reason", "pending_ban_deadline"} {
		require.False(t, db.Migrator().HasColumn(&User{}, column), "current User columns must not leak into the released baseline")
	}

	const userID = 7
	now := time.Date(2026, time.November, 26, 12, 0, 0, 0, time.UTC)
	releasedAt := time.Date(2026, time.November, 13, 9, 30, 24, 0, time.UTC)
	createdAt := releasedAt.Unix()
	legacyToken := strings.Repeat("p", 32)
	rpID := "identity.example.test"
	allowIPs := "192.0.2.1"
	// Synthetic storage values are never passed to credential validation.
	// AuthVersion 0 is what a database created before auth_version existed holds
	// after the column is added, so InitializeUserAuthVersions has real work to do.
	user := releasedRC51User{Id: userID, Username: "released-rc51-user", Password: "fixture-password-hash", DisplayName: "Released user",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Email: "released@example.test", GitHubId: "github-subject",
		OidcId: "oidc-subject", TelegramId: "100007", AccessToken: &legacyToken, AccessTokenCreatedAt: &createdAt,
		AffCode: "rc51-invite", Setting: `{"language":"en"}`, CreatedAt: createdAt, LastLoginAt: now.Unix(), AuthVersion: 0}
	session := releasedRC51UserSession{SID: "released-rc51-session", UserID: userID, Version: 3, UserAuthVersion: user.AuthVersion,
		Status: "active", RefreshHash: strings.Repeat("a", 64), PreviousRefreshHash: strings.Repeat("b", 64),
		PreviousValidUntil: now.Add(time.Minute).Unix(), LoginMethod: "password", IP: "192.0.2.1", UserAgent: "rc51-fixture",
		CreatedAt: createdAt, LastActiveAt: now.Unix(), ExpiresAt: now.Add(24 * time.Hour).Unix()}
	pat := releasedRC51UserAccessToken{Id: 9, UserId: userID, Name: "released dashboard PAT", TokenHash: strings.Repeat("c", 64),
		TokenHint: "nap_test", Scopes: `["user.read","wallet.topup"]`, ExpiresAt: now.Add(24 * time.Hour).Unix(),
		LastUsedAt: now.Unix(), LastUsedIp: "192.0.2.2", CreatedAt: createdAt}
	apiKey := releasedRC51Token{Id: 17, UserId: userID, Key: "released-rc51-direct-api-key", Status: common.TokenStatusEnabled,
		Name: "direct user API key", CreatedTime: createdAt, AccessedTime: now.Unix(), ExpiredTime: -1, UnlimitedQuota: true,
		ModelLimitsEnabled: true, ModelLimits: "fixture-model", AllowIps: &allowIPs, Group: "default", AutoGroups: `["default"]`, AllowUserQuotaQuery: true}
	provider := releasedRC51CustomOAuthProvider{Id: 13, Name: "Released external provider", Slug: "released-rc51-external", Enabled: true,
		ClientId: "external-login-client", ClientSecret: "fixture-provider-secret", Scopes: "openid wallet.topup",
		AuthorizationEndpoint: "https://identity.example.test/authorize", TokenEndpoint: "https://identity.example.test/token",
		UserInfoEndpoint: "https://identity.example.test/userinfo", CreatedAt: releasedAt, UpdatedAt: releasedAt}
	binding := releasedRC51UserOAuthBinding{Id: 19, UserId: userID, ProviderId: provider.Id, ProviderUserId: "external-subject", CreatedAt: releasedAt}
	// No claim row here: InitializeExternalIdentityClaims backfills the Telegram
	// binding from users.telegram_id during startup, as it does in the release.
	passkey := releasedRC51PasskeyCredential{ID: 29, UserID: userID, RPID: &rpID, CredentialID: "Zml4dHVyZS1jcmVkZW50aWFs",
		PublicKey: "Zml4dHVyZS1wdWJsaWMta2V5", AttestationType: "none", SignCount: 5, UserPresent: true, UserVerified: true,
		Transports: `["internal"]`, Attachment: "platform", LastUsedAt: &now, CreatedAt: releasedAt, UpdatedAt: releasedAt}
	twoFA := releasedRC51TwoFA{Id: 31, UserId: userID, Secret: "fixture-encrypted-totp", IsEnabled: true,
		FailedAttempts: 2, LastUsedAt: &now, CreatedAt: releasedAt, UpdatedAt: releasedAt}
	backupCode := releasedRC51TwoFABackupCode{Id: 37, UserId: userID, CodeHash: "fixture-backup-code-hash", IsUsed: true, UsedAt: &now, CreatedAt: releasedAt}
	loginKey := releasedRC51LoginEncryptionKey{ID: 41, Slot: "active", PrivateKeyPEM: "fixture-only-not-a-private-key"}
	options := []releasedRC51Option{
		{Key: "LegacyAccessTokenRetireAt", Value: fmt.Sprint(releasedAt.Add(30 * 24 * time.Hour).Unix())},
		{Key: "GitHubOAuthEnabled", Value: "true"},
	}
	for _, row := range []any{&user, &session, &pat, &apiKey, &provider, &binding, &passkey, &twoFA, &backupCode, &loginKey, &options} {
		require.NoError(t, db.Create(row).Error)
	}
	for i, purpose := range []string{"oauth", "2fa_login", "security_proof", "plugin_login"} {
		flow := releasedRC51AuthFlow{Id: int64(51 + i), TokenHash: fmt.Sprintf("%064x", 51+i), Purpose: purpose, Provider: provider.Slug,
			Intent: "login", UserId: userID, SessionId: session.SID, Payload: `{"state":"released-state","scope":"wallet.topup"}`,
			CreatedAt: releasedAt, ExpiresAt: now.Add(time.Hour)}
		if purpose == "plugin_login" {
			flow.SessionId = "pat:9"
		}
		require.NoError(t, db.Create(&flow).Error)
	}
	releasedColumns := readOAuthReleasedRC51Columns(t, db, frozenModels)
	releasedIndexes := readOAuthReleasedRC51Indexes(t, db, frozenModels)

	// These are only the affected authentication models, in migrateDB's actual
	// AutoMigrate order, followed by the same initialization steps migrateDB runs
	// right after AutoMigrate. Do not run the whole current startup or
	// reinitialize unrelated released auth state.
	scopedStartupModels := []any{&Token{}, &User{}, &AuthFlow{}, &OAuthClient{}, &OAuthToken{}, &OAuthUserGrant{}}
	var expectedAuth oauthReleasedRC51AuthSnapshot

	newClient := OAuthClient{Id: 101, ClientId: "released-upgrade-client", Name: "Post-upgrade app", OwnerUserId: userID,
		RedirectUris: `["https://app.example.test/callback"]`, Scopes: "openid profile", Status: OAuthClientStatusEnabled,
		CreatedAt: now.Unix(), UpdatedAt: now.Unix()}
	newClient.SetSecret("released-upgrade-fixture-secret")
	newGrant := OAuthUserGrant{Id: 101, UserId: userID, ClientId: newClient.ClientId, ConsentId: "released-upgrade-consent",
		Scopes: "openid profile", CreatedAt: now.Unix(), UpdatedAt: now.Unix()}
	newToken := OAuthToken{Id: 101, GrantId: "released-upgrade-family", ConsentId: newGrant.ConsentId, ClientId: newClient.ClientId,
		UserId: userID, Scopes: newGrant.Scopes, AuthTime: now.Unix(), AccessExpiresAt: now.Add(time.Hour).Unix(),
		RefreshExpiresAt: now.Add(24 * time.Hour).Unix(), CreatedAt: now.Unix()}
	newToken.SetAccessToken("released-upgrade-fixture-access")
	newToken.SetRefreshToken("released-upgrade-fixture-refresh")

	for startup := range 3 {
		t.Run(fmt.Sprintf("startup_%d", startup+1), func(t *testing.T) {
			recorder.reset()
			require.NoError(t, db.AutoMigrate(scopedStartupModels...))
			require.NoError(t, migrateOAuthScopeTransition(db))
			// InitializeUserAuthVersions and InitializeExternalIdentityClaims read
			// the global model.DB, so point it at this fixture database only while
			// they run. AuthVersion starts at 0 and the Telegram claim at zero rows,
			// so both steps really execute here instead of being pre-seeded.
			runReleasedStartupInitializers := func(t *testing.T) {
				previousDB := DB
				DB = db
				defer func() { DB = previousDB }()
				require.NoError(t, InitializeUserAuthVersions())
				require.NoError(t, InitializeExternalIdentityClaims())
			}
			claimsBefore := len(readOAuthReleasedRC51Auth(t, db).IdentityClaims)
			runReleasedStartupInitializers(t)
			if startup > 0 {
				assert.Empty(t, recorder.schemaMutations(), "repeated scoped startup must not churn columns or indexes")
			}
			if startup == 0 {
				var afterAuthVersion []releasedRC51User
				require.NoError(t, db.Select("id", "auth_version").Order("id").Find(&afterAuthVersion).Error)
				require.Len(t, afterAuthVersion, 1, "fixture must start with exactly one user")
				require.Equal(t, int64(1), afterAuthVersion[0].AuthVersion, "startup must raise auth_version from 0")
				claimsAfter := len(readOAuthReleasedRC51Auth(t, db).IdentityClaims)
				require.Equal(t, claimsBefore+1, claimsAfter, "startup must backfill the Telegram identity claim")
				var backfilled releasedRC51ExternalIdentityClaim
				require.NoError(t, db.Unscoped().Where("provider = ? AND subject = ?", ExternalIdentityProviderTelegram, user.TelegramId).First(&backfilled).Error)
				require.Equal(t, userID, backfilled.UserId, "backfilled claim must belong to the existing Telegram user")
				expectedAuth = readOAuthReleasedRC51Auth(t, db)
			}
			assert.Equal(t, expectedAuth, readOAuthReleasedRC51Auth(t, db), "every released row and released-only value must survive")
			currentColumns := readOAuthReleasedRC51Columns(t, db, frozenModels)
			for table, columns := range releasedColumns {
				for name, expected := range columns {
					actual, exists := currentColumns[table][name]
					if assert.True(t, exists, "released column %s.%s must survive", table, name) {
						assert.Equal(t, expected, actual, "released column definition %s.%s must survive", table, name)
					}
				}
			}
			currentIndexes := readOAuthReleasedRC51Indexes(t, db, frozenModels)
			for table, indexes := range releasedIndexes {
				for name, expected := range indexes {
					actual, exists := currentIndexes[table][name]
					if assert.True(t, exists, "released index %s.%s must survive", table, name) {
						assert.Equal(t, expected, actual, "released index columns and uniqueness %s.%s must survive", table, name)
					}
				}
			}
			for _, model := range frozenModels {
				statement := &gorm.Statement{DB: db}
				require.NoError(t, statement.Parse(model))
				for _, index := range statement.Schema.ParseIndexes() {
					assert.True(t, db.Migrator().HasIndex(model, index.Name), "released index %s must survive", index.Name)
				}
				for _, constraint := range statement.Schema.ParseUniqueConstraints() {
					assert.True(t, db.Migrator().HasConstraint(model, constraint.Name), "released unique constraint %s must survive", constraint.Name)
				}
			}
			for _, model := range oauthModels {
				require.True(t, db.Migrator().HasTable(model))
				statement := &gorm.Statement{DB: db}
				require.NoError(t, statement.Parse(model))
				for _, column := range statement.Schema.DBNames {
					assert.True(t, db.Migrator().HasColumn(model, column), "new OAuth column %s.%s must exist", statement.Schema.Table, column)
				}
				for _, index := range statement.Schema.ParseIndexes() {
					assert.True(t, db.Migrator().HasIndex(model, index.Name), "new OAuth index %s must exist", index.Name)
				}
			}
			var migratedUser User
			require.NoError(t, db.First(&migratedUser, userID).Error)
			assert.False(t, migratedUser.CanCreateOAuthApp, "existing users must not silently gain app-registration privileges")
			var migratedKey Token
			require.NoError(t, db.First(&migratedKey, apiKey.Id).Error)
			assert.Empty(t, migratedKey.OAuthClientId, "direct API keys must not become OAuth bridge keys")
			if startup == 0 {
				for _, model := range oauthModels {
					var count int64
					require.NoError(t, db.Model(model).Count(&count).Error)
					assert.Zero(t, count, "upgrading the release must not invent OAuth authorizations")
				}
				for _, row := range []any{&newClient, &newGrant, &newToken} {
					require.NoError(t, db.Create(row).Error)
				}
				for i, purpose := range []string{AuthFlowPurposeOAuthAuthorizeV2, AuthFlowPurposeOAuthCodeV2} {
					flow := releasedRC51AuthFlow{Id: int64(101 + i), TokenHash: fmt.Sprintf("%064x", 101+i), Purpose: purpose,
						Provider: newClient.ClientId, UserId: userID, SessionId: session.SID,
						Payload:   `{"consent_id":"released-upgrade-consent","scopes":["openid","profile"]}`,
						CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
					require.NoError(t, db.Create(&flow).Error)
				}
				// Include the newly issued v2 flows in later full-row comparisons.
				expectedAuth = readOAuthReleasedRC51Auth(t, db)
			} else {
				var clients []OAuthClient
				var grants []OAuthUserGrant
				var tokens []OAuthToken
				require.NoError(t, db.Find(&clients).Error)
				require.NoError(t, db.Find(&grants).Error)
				require.NoError(t, db.Find(&tokens).Error)
				assert.Equal(t, []OAuthClient{newClient}, clients)
				assert.Equal(t, []OAuthUserGrant{newGrant}, grants)
				assert.Equal(t, []OAuthToken{newToken}, tokens, "the new live token family must survive repeated startup")
			}
		})
		if t.Failed() {
			return
		}
	}

	// Probe each independent unique key, not merely catalog names. Always roll
	// back an unexpectedly successful insert so one failure cannot contaminate
	// subsequent probes (including PostgreSQL's aborted-transaction behavior).
	duplicateUsername := user
	duplicateUsername.Id, duplicateUsername.AccessToken, duplicateUsername.AffCode = 0, nil, "other-invite"
	duplicateLegacyToken := user
	duplicateLegacyToken.Id, duplicateLegacyToken.Username, duplicateLegacyToken.AffCode = 0, "other-token-user", "other-token-invite"
	duplicateInvite := user
	duplicateInvite.Id, duplicateInvite.Username, duplicateInvite.AccessToken = 0, "other-invite-user", nil
	duplicatePAT := pat
	duplicatePAT.Id = 0
	duplicateAPIKey := apiKey
	duplicateAPIKey.Id = 0
	duplicateProvider := provider
	duplicateProvider.Id = 0
	duplicateFlow := expectedAuth.Flows[0]
	duplicateFlow.Id = 0
	duplicatePasskeyUser := passkey
	duplicatePasskeyUser.ID, duplicatePasskeyUser.CredentialID = 0, "different-credential"
	duplicatePasskeyCredential := passkey
	duplicatePasskeyCredential.ID, duplicatePasskeyCredential.UserID = 0, userID+1
	duplicateTwoFA := twoFA
	duplicateTwoFA.Id = 0
	duplicateLoginKey := loginKey
	duplicateLoginKey.ID = 0
	duplicateClient := newClient
	duplicateClient.Id = 0
	duplicateGrant := newGrant
	duplicateGrant.Id, duplicateGrant.ConsentId = 0, "different-consent"
	duplicateToken := newToken
	duplicateToken.Id, duplicateToken.RefreshTokenHash = 0, "different-refresh-hash"
	unexpectedInsert := errors.New("uniqueness probe unexpectedly inserted a row")
	for _, probe := range []struct {
		name string
		row  any
	}{
		{"username", &duplicateUsername}, {"legacy_access_token", &duplicateLegacyToken}, {"invite_code", &duplicateInvite},
		{"session_sid", &session}, {"pat_hash", &duplicatePAT}, {"direct_api_key", &duplicateAPIKey},
		{"provider_slug", &duplicateProvider}, {"auth_flow_hash", &duplicateFlow},
		{"binding_user_slot", &releasedRC51UserOAuthBinding{UserId: userID, ProviderId: provider.Id, ProviderUserId: "another-subject", CreatedAt: now}},
		{"binding_provider_subject", &releasedRC51UserOAuthBinding{UserId: userID + 1, ProviderId: provider.Id, ProviderUserId: binding.ProviderUserId, CreatedAt: now}},
		{"external_identity_user_slot", &releasedRC51ExternalIdentityClaim{Provider: ExternalIdentityProviderTelegram, Subject: "another-subject", UserId: userID, CreatedAt: now}},
		{"external_identity_subject", &releasedRC51ExternalIdentityClaim{Provider: ExternalIdentityProviderTelegram, Subject: user.TelegramId, UserId: userID + 1, CreatedAt: now}},
		{"passkey_user", &duplicatePasskeyUser}, {"passkey_credential", &duplicatePasskeyCredential},
		{"two_fa_user", &duplicateTwoFA}, {"login_key_slot", &duplicateLoginKey},
		{"option_key", &releasedRC51Option{Key: "LegacyAccessTokenRetireAt", Value: "1"}},
		{"oauth_client_id", &duplicateClient}, {"oauth_user_client", &duplicateGrant}, {"oauth_access_hash", &duplicateToken},
	} {
		t.Run("unique_"+probe.name, func(t *testing.T) {
			err := db.Transaction(func(tx *gorm.DB) error {
				if err := tx.Create(probe.row).Error; err != nil {
					return err
				}
				return unexpectedInsert
			})
			require.Error(t, err)
			assert.NotErrorIs(t, err, unexpectedInsert, "the database must enforce %s uniqueness", probe.name)
		})
	}
	assert.Equal(t, expectedAuth, readOAuthReleasedRC51Auth(t, db), "constraint probes must not mutate the retained authentication state")
}

func TestMigrationSchemaStability(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var dsn string
			switch dialect {
			case "sqlite":
				dsn = "local"
				previousPath := common.SQLitePath
				common.SQLitePath = filepath.Join(t.TempDir(), "migration.db")
				t.Cleanup(func() { common.SQLitePath = previousPath })
			case "mysql":
				dsn = os.Getenv("TEST_MYSQL_DSN")
			case "postgres":
				dsn = os.Getenv("TEST_POSTGRES_DSN")
			}
			if dsn == "" {
				t.Skip("test database DSN is not configured")
			}
			t.Setenv("MIGRATION_TEST_DSN", dsn)
			db, _, err := chooseDB("MIGRATION_TEST_DSN", false)
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { _ = sqlDB.Close() })
			recorder := &migrationSQLRecorder{}
			db = db.Session(&gorm.Session{Logger: recorder})

			t.Run("oauth_scope_transition", func(t *testing.T) {
				testOAuthScopeTransitionMigration(t, db, recorder, dialect)
				t.Run("released_rc51", func(t *testing.T) {
					testOAuthReleasedRC51Migration(t, db, recorder)
				})
			})

			t.Run("identity_and_indexes", func(t *testing.T) {
				const table = "migration_identity_test"
				t.Cleanup(func() { _ = db.Migrator().DropTable(table) })
				require.NoError(t, db.Table(table).AutoMigrate(&migrationIdentityV1{}))
				row := migrationIdentityV1{
					MigrationIdentityFields: MigrationIdentityFields{ID: 1, Name: "root", Reference: "token-reference", Provider: "oidc", Subject: "subject"},
					Digest:                  "old-digest",
				}
				require.NoError(t, db.Table(table).Create(&row).Error)
				recorder.reset()
				require.NoError(t, db.Table(table).AutoMigrate(&migrationIdentityV1{}))
				assert.Empty(t, recorder.schemaMutations())

				require.NoError(t, db.Table(table).AutoMigrate(&migrationIdentityV2{}))
				columns, err := db.Table(table).Migrator().ColumnTypes(&migrationIdentityV2{})
				require.NoError(t, err)
				for _, column := range columns {
					if column.Name() == "digest" {
						length, ok := column.Length()
						require.True(t, ok)
						assert.EqualValues(t, 64, length)
					}
				}
				assert.True(t, db.Table(table).Migrator().HasColumn(&migrationIdentityV2{}, "note"))
				recorder.reset()
				require.NoError(t, db.Table(table).AutoMigrate(&migrationIdentityV2{}))
				assert.Empty(t, recorder.schemaMutations())
				var saved migrationIdentityV2
				require.NoError(t, db.Table(table).First(&saved, 1).Error)
				assert.Equal(t, row.MigrationIdentityFields, saved.MigrationIdentityFields)
				expectedDigest := row.Digest
				if dialect == "postgres" {
					expectedDigest += strings.Repeat(" ", 64-len(row.Digest))
				}
				assert.Equal(t, expectedDigest, saved.Digest)
				for _, duplicate := range []migrationIdentityV2{
					{MigrationIdentityFields: MigrationIdentityFields{Name: "root", Reference: "other-1", Provider: "other", Subject: "1"}},
					{MigrationIdentityFields: MigrationIdentityFields{Name: "other-2", Reference: "token-reference", Provider: "other", Subject: "2"}},
					{MigrationIdentityFields: MigrationIdentityFields{Name: "other-3", Reference: "other-3", Provider: "oidc", Subject: "subject"}},
				} {
					assert.Error(t, db.Table(table).Create(&duplicate).Error)
				}
			})

			t.Run("unique_constraint_changes", func(t *testing.T) {
				const table = "migration_constraint_test"
				t.Cleanup(func() { _ = db.Migrator().DropTable(table) })
				require.NoError(t, db.Table(table).AutoMigrate(&migrationConstraintV1{}))
				require.NoError(t, db.Table(table).Create(&migrationConstraintV1{Name: "existing"}).Error)
				require.NoError(t, db.Table(table).AutoMigrate(&migrationConstraintV2{}))
				assert.Error(t, db.Table(table).Create(&migrationConstraintV2{Name: "existing"}).Error)
				recorder.reset()
				require.NoError(t, db.Table(table).AutoMigrate(&migrationConstraintV2{}))
				assert.Empty(t, recorder.schemaMutations())
				require.NoError(t, db.Table(table).AutoMigrate(&migrationConstraintV1{}))
				require.NoError(t, db.Table(table).Create(&migrationConstraintV1{Name: "existing"}).Error)
			})

			if dialect == "postgres" {
				t.Run("renamed_unique_constraints", func(t *testing.T) {
					const table = "migration_renamed_unique"
					t.Cleanup(func() { _ = db.Migrator().DropTable(table) })
					tableDB := db.Table(table).Session(&gorm.Session{})
					require.NoError(t, tableDB.AutoMigrate(&migrationConstraintV1{}))
					original := migrationConstraintV1{Name: "existing"}
					require.NoError(t, tableDB.Create(&original).Error)
					for _, name := range []string{"models_model_name_key", `imported "model" name`} {
						require.NoError(t, db.Exec("ALTER TABLE ? ADD CONSTRAINT ? UNIQUE (name)", clause.Table{Name: table}, clause.Column{Name: name}).Error)
					}
					require.NoError(t, db.Exec("ALTER TABLE ? ADD CONSTRAINT keep_composite UNIQUE (id, name)", clause.Table{Name: table}).Error)
					require.NoError(t, db.Exec("CREATE INDEX keep_name_lookup ON ? (name)", clause.Table{Name: table}).Error)
					// A unique field must keep the old names and still reject duplicates.
					require.NoError(t, tableDB.AutoMigrate(&migrationConstraintV2{}))
					require.Error(t, tableDB.Create(&migrationConstraintV2{Name: "existing"}).Error)
					require.NoError(t, db.Exec("CREATE TABLE migration_unique_reference (name varchar(64) REFERENCES migration_renamed_unique(name))").Error)
					t.Cleanup(func() { _ = db.Migrator().DropTable("migration_unique_reference") })
					require.NoError(t, db.Exec("INSERT INTO migration_unique_reference (name) VALUES (?)", "existing").Error)
					require.Error(t, tableDB.AutoMigrate(&migrationConstraintV1{}), "dependent foreign keys must not be cascaded away")
					for _, name := range []string{"models_model_name_key", `imported "model" name`} {
						assert.True(t, tableDB.Migrator().HasConstraint(&migrationConstraintV1{}, name), "all old constraints must survive rollback")
					}
					var references int64
					require.NoError(t, db.Table("migration_unique_reference").Count(&references).Error)
					assert.EqualValues(t, 1, references)
					require.NoError(t, db.Migrator().DropTable("migration_unique_reference"))
					// Removing column uniqueness must resolve both actual constraint names.
					require.NoError(t, tableDB.AutoMigrate(&migrationConstraintV1{}))
					recorder.reset()
					require.NoError(t, tableDB.AutoMigrate(&migrationConstraintV1{}))
					assert.Empty(t, recorder.schemaMutations())
					require.NoError(t, tableDB.Create(&migrationConstraintV1{Name: "existing"}).Error)
					assert.True(t, tableDB.Migrator().HasConstraint(&migrationConstraintV1{}, "keep_composite"))
					assert.True(t, tableDB.Migrator().HasIndex(&migrationConstraintV1{}, "keep_name_lookup"))
					var rows []migrationConstraintV1
					require.NoError(t, tableDB.Order("id").Find(&rows).Error)
					require.Len(t, rows, 2)
					assert.Equal(t, original, rows[0])
				})
			}

			if dialect == "mysql" {
				t.Run("decimal_default_and_real_changes", func(t *testing.T) {
					const table = "migration_decimal_test"
					t.Cleanup(func() { _ = db.Migrator().DropTable(table) })
					require.NoError(t, db.Table(table).AutoMigrate(&migrationDecimalV1{}))
					require.NoError(t, db.Table(table).Create(&migrationDecimalV1{ID: 1, Price: 12.345678}).Error)
					for _, target := range []any{&migrationDecimalV1{}, &migrationDecimalV2{}, &migrationDecimalV3{}} {
						require.NoError(t, db.Table(table).AutoMigrate(target))
						recorder.reset()
						require.NoError(t, db.Table(table).AutoMigrate(target))
						assert.Empty(t, recorder.schemaMutations())
					}
					columns, err := db.Table(table).Migrator().ColumnTypes(&migrationDecimalV3{})
					require.NoError(t, err)
					for _, column := range columns {
						if column.Name() == "price" {
							precision, scale, ok := column.DecimalSize()
							require.True(t, ok)
							assert.EqualValues(t, 12, precision)
							assert.EqualValues(t, 6, scale)
							nullable, ok := column.Nullable()
							require.True(t, ok)
							assert.False(t, nullable)
						}
					}
					require.NoError(t, db.Table(table).Create(&map[string]any{"id": 2}).Error)
					var prices []float64
					require.NoError(t, db.Table(table).Order("id").Pluck("price", &prices).Error)
					assert.Equal(t, []float64{12.345678, 1.25}, prices)
				})
			}
		})
	}
}
