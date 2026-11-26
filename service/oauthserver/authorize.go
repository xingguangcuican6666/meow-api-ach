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
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"gorm.io/gorm"
)

const (
	authFlowPurposeAuthorize = model.AuthFlowPurposeOAuthAuthorizeV2
	authFlowPurposeCode      = model.AuthFlowPurposeOAuthCodeV2
)

var ErrAuthorizeRequestInvalid = errors.New("oauth authorization request is invalid or expired")

// PendingAuthorize 在同意页首次读取时绑定用户，批准或拒绝时只能由该用户消费。
type PendingAuthorize struct {
	ResponseType        string   `json:"response_type"`
	ClientId            string   `json:"client_id"`
	RedirectUri         string   `json:"redirect_uri"`
	Scopes              []string `json:"scopes"`
	State               string   `json:"state"`
	Nonce               string   `json:"nonce"`
	CodeChallenge       string   `json:"code_challenge"`
	CodeChallengeMethod string   `json:"code_challenge_method"`
}

type AuthorizationCode struct {
	GrantId             string   `json:"grant_id"`
	ClientId            string   `json:"client_id"`
	ConsentId           string   `json:"consent_id"`
	RedirectUri         string   `json:"redirect_uri"`
	Scopes              []string `json:"scopes"`
	Nonce               string   `json:"nonce"`
	CodeChallenge       string   `json:"code_challenge"`
	CodeChallengeMethod string   `json:"code_challenge_method"`
	UserId              int      `json:"user_id"`
	AuthTime            int64    `json:"auth_time"`
}

type ConsentContext struct {
	Pending           *PendingAuthorize
	Client            *model.OAuthClient
	AlreadyAuthorized bool
}

// authorizationFlowError 仅转换已知的无效凭证错误，保留数据库故障供调用方返回 500。
func authorizationFlowError(err error) error {
	if errors.Is(err, model.ErrAuthFlowInvalid) || errors.Is(err, model.ErrAuthFlowConsumed) || errors.Is(err, model.ErrAuthFlowExpired) {
		return ErrAuthorizeRequestInvalid
	}
	return err
}

func validatePending(client *model.OAuthClient, p *PendingAuthorize) error {
	if p == nil || p.ResponseType != "code" || p.ClientId != client.ClientId || !client.RedirectUriRegistered(p.RedirectUri) {
		return ErrAuthorizeRequestInvalid
	}
	if err := ValidateClientScopes(client, p.Scopes); err != nil {
		return err
	}
	if (client.IsPublic && p.CodeChallenge == "") || (p.CodeChallenge != "" && !ValidChallengeMethod(p.CodeChallengeMethod)) {
		return ErrAuthorizeRequestInvalid
	}
	return nil
}

func StorePendingAuthorize(p PendingAuthorize, ttlSeconds int) (string, error) {
	var token string
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		client, err := model.GetOAuthClientByClientIdWithTx(tx, p.ClientId, true)
		if err != nil {
			return err
		}
		if err := validatePending(client, &p); err != nil {
			return err
		}
		payload, err := common.Marshal(p)
		if err != nil {
			return err
		}
		token, _, err = model.CreateAuthFlowWithTx(tx, model.AuthFlowCreate{Purpose: authFlowPurposeAuthorize, Provider: p.ClientId, Payload: string(payload), ExpiresAt: time.Now().Add(time.Duration(ttlSeconds) * time.Second)})
		return err
	})
	return token, err
}

func LoadPendingAuthorize(requestToken string) (*PendingAuthorize, error) {
	flow, err := model.GetAuthFlow(requestToken, model.AuthFlowMatch{Purpose: authFlowPurposeAuthorize})
	if err != nil {
		return nil, authorizationFlowError(err)
	}
	var p PendingAuthorize
	if err := common.UnmarshalJsonStr(flow.Payload, &p); err != nil || p.ClientId != flow.Provider {
		return nil, ErrAuthorizeRequestInvalid
	}
	return &p, nil
}

func LoadConsentContext(requestToken string, userId int) (*ConsentContext, error) {
	p, err := LoadPendingAuthorize(requestToken)
	if err != nil {
		return nil, err
	}
	var out *ConsentContext
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		client, err := model.GetOAuthClientByClientIdWithTx(tx, p.ClientId, true)
		if err != nil {
			return err
		}
		if err := validatePending(client, p); err != nil {
			return err
		}
		flow, err := model.GetAuthFlowWithTx(tx, requestToken, model.AuthFlowMatch{Purpose: authFlowPurposeAuthorize, Provider: client.ClientId})
		if err != nil {
			return authorizationFlowError(err)
		}
		if userId <= 0 || (flow.UserId != 0 && flow.UserId != userId) {
			return ErrAuthorizeRequestInvalid
		}
		var user model.User
		if err := tx.First(&user, userId).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAuthorizationInvalid
			}
			return err
		}
		if user.Status != common.UserStatusEnabled {
			return ErrUserDisabled
		}
		if flow.UserId == 0 {
			result := tx.Model(&model.AuthFlow{}).Where("id = ? AND user_id = 0 AND consumed_at IS NULL", flow.Id).Update("user_id", userId)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrAuthorizeRequestInvalid
			}
		}
		grant, err := model.GetOAuthUserGrantWithTx(tx, userId, client.ClientId, true)
		if err != nil {
			return err
		}
		out = &ConsentContext{Pending: p, Client: client, AlreadyAuthorized: grant != nil && grant.ConsentId != "" && ValidateOAuthAuthorization(client, grant, &user, grant.ConsentId, p.Scopes) == nil}
		return nil
	})
	return out, err
}

// ApproveConsent 在同一客户端锁和事务内消费请求、更新同意并签发授权码。
func ApproveConsent(requestToken string, userId int) (*PendingAuthorize, string, error) {
	p, err := LoadPendingAuthorize(requestToken)
	if err != nil {
		return nil, "", err
	}
	var code string
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		client, err := model.GetOAuthClientByClientIdWithTx(tx, p.ClientId, true)
		if err != nil {
			return err
		}
		if err := validatePending(client, p); err != nil {
			return err
		}
		if userId <= 0 {
			return ErrAuthorizeRequestInvalid
		}
		_, err = model.ConsumeAuthFlowWithTx(tx, requestToken, model.AuthFlowMatch{Purpose: authFlowPurposeAuthorize, Provider: client.ClientId, UserId: userId}, nil)
		if err != nil {
			return authorizationFlowError(err)
		}
		var user model.User
		if err := tx.First(&user, userId).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAuthorizationInvalid
			}
			return err
		}
		if user.Status != common.UserStatusEnabled {
			return ErrUserDisabled
		}
		grant, err := model.GetOAuthUserGrantWithTx(tx, userId, client.ClientId, true)
		if err != nil {
			return err
		}
		consentId := ""
		if grant != nil && grant.ConsentId != "" && ScopesSubset(p.Scopes, grant.GetScopes()) {
			consentId = grant.ConsentId
		} else {
			consentId, err = common.GenerateRandomKey(32)
			if err != nil {
				return err
			}
			if err := model.SaveOAuthUserGrantWithTx(tx, userId, client.ClientId, p.Scopes, consentId); err != nil {
				return err
			}
		}
		code, err = StoreAuthorizationCodeWithTx(tx, AuthorizationCode{ClientId: client.ClientId, ConsentId: consentId, RedirectUri: p.RedirectUri, Scopes: p.Scopes, Nonce: p.Nonce, CodeChallenge: p.CodeChallenge, CodeChallengeMethod: p.CodeChallengeMethod, UserId: userId, AuthTime: time.Now().Unix()}, system_setting.GetOAuthServerSettings().GetAuthorizationCodeTTL())
		return err
	})
	return p, code, err
}

func DenyConsent(requestToken string, userId int) (*PendingAuthorize, error) {
	p, err := LoadPendingAuthorize(requestToken)
	if err != nil {
		return nil, err
	}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		client, err := model.GetOAuthClientByClientIdWithTx(tx, p.ClientId, true)
		if err != nil {
			return err
		}
		if err := validatePending(client, p); err != nil {
			return err
		}
		if userId <= 0 {
			return ErrAuthorizeRequestInvalid
		}
		_, err = model.ConsumeAuthFlowWithTx(tx, requestToken, model.AuthFlowMatch{Purpose: authFlowPurposeAuthorize, Provider: client.ClientId, UserId: userId}, nil)
		return authorizationFlowError(err)
	})
	return p, err
}

func StoreAuthorizationCodeWithTx(tx *gorm.DB, code AuthorizationCode, ttlSeconds int) (string, error) {
	if tx == nil || code.ConsentId == "" || code.UserId <= 0 {
		return "", model.ErrOAuthConsentInvalid
	}
	code.GrantId = common.GetUUID()
	payload, err := common.Marshal(code)
	if err != nil {
		return "", err
	}
	token, _, err := model.CreateAuthFlowWithTx(tx, model.AuthFlowCreate{Purpose: authFlowPurposeCode, Provider: code.ClientId, UserId: code.UserId, Payload: string(payload), ExpiresAt: time.Now().Add(time.Duration(ttlSeconds) * time.Second)})
	return token, err
}
