/*
Copyright (C) 2023-2026 xingguangcuican6666

This file is part of new-api, which is licensed under the GNU Affero General
Public License v3.0. Original project: https://github.com/QuantumNous/new-api

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.
*/

package oauthserver

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

const TokenType = "Bearer"

type IssuedTokens struct {
	AccessToken  string
	RefreshToken string
	IDToken      string
	TokenType    string
	ExpiresIn    int
	Scope        string
}

func newRandomToken(prefix string) (string, error) {
	body, err := common.GenerateRandomCharsKey(48)
	if err != nil {
		return "", err
	}
	return prefix + body, nil
}

// ExchangeAuthorizationCode 的客户端锁、一次性消费、当前同意校验和令牌写入共用事务。
func ExchangeAuthorizationCode(client *model.OAuthClient, codeStr, redirectUri, verifier string) (*IssuedTokens, error) {
	if client == nil {
		return nil, ErrAuthorizeRequestInvalid
	}
	// 密钥初始化可能写入配置表，必须在授权事务外完成，避免单连接数据库死锁。
	key, kid, err := EnsureSigningKey()
	if err != nil {
		return nil, err
	}
	var out *IssuedTokens
	var replayed bool
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		current, err := model.GetOAuthClientByClientIdWithTx(tx, client.ClientId, true)
		if err != nil {
			return err
		}
		if current.IsPublic != client.IsPublic || current.SecretHash != client.SecretHash {
			return ErrAuthorizationInvalid
		}
		flow, err := model.ConsumeAuthFlowWithTx(tx, codeStr, model.AuthFlowMatch{Purpose: authFlowPurposeCode, Provider: current.ClientId}, nil)
		consumed := errors.Is(err, model.ErrAuthFlowConsumed)
		if err != nil && !consumed {
			return authorizationFlowError(err)
		}
		var code AuthorizationCode
		if err := common.UnmarshalJsonStr(flow.Payload, &code); err != nil {
			return ErrAuthorizeRequestInvalid
		}
		if code.GrantId == "" || code.ClientId != current.ClientId || code.UserId != flow.UserId || code.RedirectUri != redirectUri || !current.RedirectUriRegistered(redirectUri) {
			return ErrAuthorizeRequestInvalid
		}
		if (current.IsPublic && code.CodeChallenge == "") || (code.CodeChallenge != "" && (!ValidChallengeMethod(code.CodeChallengeMethod) || !VerifyCodeChallenge(verifier, code.CodeChallenge))) {
			return ErrAuthorizeRequestInvalid
		}
		if consumed {
			// 仅在客户端、redirect 和 PKCE 绑定全部通过后处理有效重放。
			if err := tx.Model(&model.OAuthToken{}).
				Where("grant_id = ? AND client_id = ? AND user_id = ?", code.GrantId, current.ClientId, code.UserId).
				Update("revoked", true).Error; err != nil {
				return err
			}
			replayed = true
			return nil
		}
		_, _, user, err := ValidateOAuthAuthorizationWithTx(tx, current.ClientId, code.UserId, code.ConsentId, code.Scopes, true)
		if err != nil {
			return err
		}
		access, err := newRandomToken("at_")
		if err != nil {
			return err
		}
		refresh, err := newRandomToken("rt_")
		if err != nil {
			return err
		}
		settings := system_setting.GetOAuthServerSettings()
		now := time.Now()
		record := &model.OAuthToken{GrantId: code.GrantId, ConsentId: code.ConsentId, ClientId: current.ClientId, UserId: code.UserId, Scopes: JoinScopes(code.Scopes), Nonce: code.Nonce, AuthTime: code.AuthTime, AccessExpiresAt: now.Add(time.Duration(settings.GetAccessTokenTTL()) * time.Second).Unix(), RefreshExpiresAt: now.Add(time.Duration(settings.GetRefreshTokenTTL()) * time.Second).Unix()}
		record.SetAccessToken(access)
		record.SetRefreshToken(refresh)
		out, err = assembleTokens(current, user, record, access, refresh, key, kid)
		if err != nil {
			return err
		}
		return tx.Create(record).Error
	})
	if err != nil {
		return nil, err
	}
	if replayed {
		return nil, ErrAuthorizeRequestInvalid
	}
	return out, nil
}

// RefreshGrant 只允许收窄；省略 scope 继承当前令牌，后继保留刷新族的绝对期限。
func RefreshGrant(client *model.OAuthClient, refreshToken string, requestedScope *string) (*IssuedTokens, error) {
	if client == nil {
		return nil, model.ErrOAuthTokenNotFound
	}
	key, kid, err := EnsureSigningKey()
	if err != nil {
		return nil, err
	}
	access, err := newRandomToken("at_")
	if err != nil {
		return nil, err
	}
	refresh, err := newRandomToken("rt_")
	if err != nil {
		return nil, err
	}
	settings := system_setting.GetOAuthServerSettings()
	rotation := &model.OAuthTokenRotation{AccessTokenPlain: access, RefreshTokenPlain: refresh, AccessExpiresAt: time.Now().Add(time.Duration(settings.GetAccessTokenTTL()) * time.Second).Unix()}
	var out *IssuedTokens
	_, err = model.RotateOAuthRefreshToken(refreshToken, client.ClientId, rotation, func(tx *gorm.DB, current *model.OAuthClient, token *model.OAuthToken) error {
		if current.IsPublic != client.IsPublic || current.SecretHash != client.SecretHash {
			return ErrAuthorizationInvalid
		}
		_, _, user, err := ValidateOAuthAuthorizationWithTx(tx, current.ClientId, token.UserId, token.ConsentId, token.GetScopes(), true)
		if err != nil {
			return err
		}
		scopes := token.GetScopes()
		if requestedScope != nil {
			scopes = ParseScopes(*requestedScope)
			if len(scopes) == 0 || !ScopesSubset(scopes, token.GetScopes()) {
				return ErrRefreshScopeInvalid
			}
		}
		rotation.Scopes = JoinScopes(scopes)
		next := *token
		next.Scopes = rotation.Scopes
		out, err = assembleTokens(current, user, &next, access, refresh, key, kid)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func assembleTokens(client *model.OAuthClient, user *model.User, record *model.OAuthToken, access, refresh string, key *rsa.PrivateKey, kid string) (*IssuedTokens, error) {
	out := &IssuedTokens{AccessToken: access, RefreshToken: refresh, TokenType: TokenType, ExpiresIn: system_setting.GetOAuthServerSettings().GetAccessTokenTTL(), Scope: record.Scopes}
	if ContainsScope(record.GetScopes(), ScopeOpenID) {
		var err error
		out.IDToken, err = signIDToken(client, user, record.GetScopes(), record.Nonce, record.AuthTime, key, kid)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func IssueIDToken(client *model.OAuthClient, userId int, scopes []string, nonce string, authTime int64) (string, error) {
	key, kid, err := EnsureSigningKey()
	if err != nil {
		return "", err
	}
	user, err := model.GetUserById(userId, false)
	if err != nil {
		return "", err
	}
	return signIDToken(client, user, scopes, nonce, authTime, key, kid)
}

func signIDToken(client *model.OAuthClient, user *model.User, scopes []string, nonce string, authTime int64, key *rsa.PrivateKey, kid string) (string, error) {
	settings := system_setting.GetOAuthServerSettings()
	now := time.Now()
	claims := jwt.MapClaims{"iss": settings.GetIssuer(), "sub": fmt.Sprintf("%d", user.Id), "aud": client.ClientId, "iat": now.Unix(), "exp": now.Add(time.Duration(settings.GetAccessTokenTTL()) * time.Second).Unix(), "auth_time": authTime}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	for k, v := range ClaimsForScopes(user, scopes) {
		claims[k] = v
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	return token.SignedString(key)
}

type ResolvedAuthorization struct {
	Token  *model.OAuthToken
	Client *model.OAuthClient
	User   *model.User
}

func IsAuthorizationError(err error) bool {
	return errors.Is(err, ErrClientUnavailable) || errors.Is(err, ErrScopeNotAllowed) || errors.Is(err, ErrSensitiveScopeNotTrusted) || errors.Is(err, ErrAuthorizationInvalid) || errors.Is(err, ErrUserDisabled) || errors.Is(err, model.ErrOAuthConsentInvalid) || errors.Is(err, model.ErrOAuthClientNotFound)
}

// ResolveAccessToken 对所有 scope 校验当前客户端、所有者与同意，不仅校验敏感 scope。
func ResolveAccessToken(accessToken string) (*ResolvedAuthorization, error) {
	record, err := model.FindActiveOAuthTokenByAccessToken(accessToken)
	if err != nil {
		return nil, err
	}
	client, _, user, err := ValidateOAuthAuthorizationWithTx(model.DB, record.ClientId, record.UserId, record.ConsentId, record.GetScopes(), false)
	if err != nil {
		if errors.Is(err, ErrUserDisabled) {
			return nil, err
		}
		if IsAuthorizationError(err) {
			return nil, model.ErrOAuthTokenNotFound
		}
		return nil, err
	}
	return &ResolvedAuthorization{Token: record, Client: client, User: user}, nil
}

func UserInfo(accessToken string) (map[string]any, error) {
	resolved, err := ResolveAccessToken(accessToken)
	if err != nil {
		return nil, err
	}
	if !ContainsScope(resolved.Token.GetScopes(), ScopeOpenID) {
		return nil, ErrScopeNotAllowed
	}
	claims := ClaimsForScopes(resolved.User, resolved.Token.GetScopes())
	claims["sub"] = fmt.Sprintf("%d", resolved.User.Id)
	return claims, nil
}
