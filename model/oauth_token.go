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

package model

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

var (
	ErrOAuthTokenNotFound     = errors.New("oauth token not found")
	ErrOAuthRefreshReused     = errors.New("oauth refresh token reuse detected")
	ErrOAuthRefreshExpired    = errors.New("oauth refresh token expired")
	ErrOAuthRefreshNotCurrent = errors.New("oauth refresh token is no longer current")
)

// OAuthToken 保存一个 AT/RT 对；GrantId 标识刷新族，ConsentId 标识用户同意代际。
type OAuthToken struct {
	Id               int64  `json:"id" gorm:"primaryKey"`
	GrantId          string `json:"grant_id" gorm:"type:varchar(64);index;not null"`
	ConsentId        string `json:"-" gorm:"type:varchar(64);index"`
	ClientId         string `json:"client_id" gorm:"type:varchar(64);index;not null"`
	UserId           int    `json:"user_id" gorm:"index;not null"`
	AccessTokenHash  string `json:"-" gorm:"type:varchar(128);uniqueIndex"`
	RefreshTokenHash string `json:"-" gorm:"type:varchar(128);index"`
	Scopes           string `json:"scopes" gorm:"type:varchar(512)"`
	Nonce            string `json:"-" gorm:"type:varchar(128)"`
	AuthTime         int64  `json:"auth_time"`
	AccessExpiresAt  int64  `json:"access_expires_at"`
	RefreshExpiresAt int64  `json:"refresh_expires_at"`
	Revoked          bool   `json:"revoked" gorm:"index"`
	CreatedAt        int64  `json:"created_at" gorm:"autoCreateTime"`
}

func (OAuthToken) TableName() string { return "oauth_tokens" }

func (t *OAuthToken) SetAccessToken(plaintext string) {
	t.AccessTokenHash = hashOAuthSecret("access-token", plaintext)
}

func (t *OAuthToken) SetRefreshToken(plaintext string) {
	if plaintext == "" {
		t.RefreshTokenHash = ""
		return
	}
	t.RefreshTokenHash = hashOAuthSecret("refresh-token", plaintext)
}

func (t *OAuthToken) Insert() error {
	if t == nil || t.GrantId == "" || t.ConsentId == "" || t.ClientId == "" || t.UserId <= 0 {
		return ErrOAuthConsentInvalid
	}
	return DB.Create(t).Error
}

func (t *OAuthToken) GetScopes() []string { return strings.Fields(t.Scopes) }

// FindActiveOAuthTokenByAccessToken 仅检查凭证本身；调用方还须验证当前客户端与同意。
func FindActiveOAuthTokenByAccessToken(accessToken string) (*OAuthToken, error) {
	if accessToken == "" {
		return nil, ErrOAuthTokenNotFound
	}
	var token OAuthToken
	if err := DB.Where("access_token_hash = ?", hashOAuthSecret("access-token", accessToken)).First(&token).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOAuthTokenNotFound
		}
		return nil, err
	}
	if token.Revoked || token.AccessExpiresAt <= time.Now().Unix() || token.ConsentId == "" {
		return nil, ErrOAuthTokenNotFound
	}
	return &token, nil
}

// OAuthTokenRotation 包含后继令牌材料；Scopes 由事务内的策略回调确认后设置。
type OAuthTokenRotation struct {
	AccessTokenPlain  string
	RefreshTokenPlain string
	AccessExpiresAt   int64
	Scopes            string
}

// RotateOAuthRefreshToken 先锁定客户端，再访问令牌。同一客户端下的签发、刷新、
// 撤销和策略变更采用相同锁顺序；重放撤销提交后才返回业务错误。
func RotateOAuthRefreshToken(refreshToken, clientId string, next *OAuthTokenRotation, validate func(*gorm.DB, *OAuthClient, *OAuthToken) error) (*OAuthToken, error) {
	if refreshToken == "" || clientId == "" || next == nil || validate == nil {
		return nil, ErrOAuthTokenNotFound
	}
	var issued *OAuthToken
	var replayed bool
	err := DB.Transaction(func(tx *gorm.DB) error {
		client, err := GetOAuthClientByClientIdWithTx(tx, clientId, true)
		if err != nil {
			return err
		}
		var current OAuthToken
		if err := lockForUpdate(tx).Where("refresh_token_hash = ? AND client_id = ?",
			hashOAuthSecret("refresh-token", refreshToken), clientId).First(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrOAuthTokenNotFound
			}
			return err
		}
		if current.Revoked {
			if err := tx.Model(&OAuthToken{}).Where("grant_id = ? AND client_id = ?", current.GrantId, clientId).
				Update("revoked", true).Error; err != nil {
				return err
			}
			replayed = true
			return nil
		}
		if current.RefreshExpiresAt <= time.Now().Unix() {
			return ErrOAuthRefreshExpired
		}
		if current.ConsentId == "" || current.GrantId == "" {
			return ErrOAuthConsentInvalid
		}
		if err := validate(tx, client, &current); err != nil {
			return err
		}
		result := tx.Model(&OAuthToken{}).Where("id = ? AND revoked = ?", current.Id, false).Update("revoked", true)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrOAuthRefreshNotCurrent
		}
		successor := &OAuthToken{
			GrantId: current.GrantId, ConsentId: current.ConsentId, ClientId: current.ClientId,
			UserId: current.UserId, Scopes: next.Scopes, Nonce: current.Nonce, AuthTime: current.AuthTime,
			AccessExpiresAt: next.AccessExpiresAt, RefreshExpiresAt: current.RefreshExpiresAt,
		}
		successor.SetAccessToken(next.AccessTokenPlain)
		successor.SetRefreshToken(next.RefreshTokenPlain)
		if err := tx.Create(successor).Error; err != nil {
			return err
		}
		issued = successor
		return nil
	})
	if err != nil {
		return nil, err
	}
	if replayed {
		return nil, ErrOAuthRefreshReused
	}
	return issued, nil
}

// RevokeOAuthTokenForClient 按客户端绑定撤销整个刷新族，未知凭证按 RFC 7009 成功返回。
func RevokeOAuthTokenForClient(clientId, presented string) error {
	if presented == "" || clientId == "" {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if _, err := GetOAuthClientByClientIdWithTx(tx, clientId, true); err != nil {
			if errors.Is(err, ErrOAuthClientNotFound) {
				return nil
			}
			return err
		}
		var token OAuthToken
		err := tx.Where("client_id = ? AND (access_token_hash = ? OR refresh_token_hash = ?)", clientId,
			hashOAuthSecret("access-token", presented), hashOAuthSecret("refresh-token", presented)).First(&token).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		return tx.Model(&OAuthToken{}).Where("grant_id = ? AND client_id = ?", token.GrantId, clientId).
			Update("revoked", true).Error
	})
}

func DeleteExpiredOAuthTokens(now time.Time) error {
	cutoff := now.Add(-24 * time.Hour).Unix()
	return DB.Where("refresh_expires_at < ? AND access_expires_at < ?", cutoff, cutoff).Delete(&OAuthToken{}).Error
}
