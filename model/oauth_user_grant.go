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

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OAuthUserGrant records the scopes a user has consented to for a client. It
// lets returning users skip the consent screen when they request no new scopes,
// powers the user's "authorized applications" list, and is the unit revoked when
// a user disconnects an app.
type OAuthUserGrant struct {
	Id        int64  `json:"id" gorm:"primaryKey"`
	UserId    int    `json:"user_id" gorm:"uniqueIndex:idx_oauth_grant_user_client;not null"`
	ClientId  string `json:"client_id" gorm:"uniqueIndex:idx_oauth_grant_user_client;type:varchar(64);not null"`
	ConsentId string `json:"-" gorm:"type:varchar(64);index"`
	Scopes    string `json:"scopes" gorm:"type:varchar(512)"`
	CreatedAt int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (OAuthUserGrant) TableName() string {
	return "oauth_user_grants"
}

func (g *OAuthUserGrant) GetScopes() []string {
	return strings.Fields(g.Scopes)
}

var (
	ErrOAuthConsentInvalid = errors.New("oauth consent is invalid or no longer current")
)

// GetOAuthUserGrant returns the grant for a user/client pair, or nil when none
// exists (a nil, nil result means "no prior consent").
func GetOAuthUserGrant(userId int, clientId string) (*OAuthUserGrant, error) {
	return GetOAuthUserGrantWithTx(DB, userId, clientId, false)
}

// GetOAuthUserGrantWithTx loads and optionally locks a user's current consent.
func GetOAuthUserGrantWithTx(tx *gorm.DB, userId int, clientId string, lock bool) (*OAuthUserGrant, error) {
	if tx == nil || userId <= 0 || clientId == "" {
		return nil, ErrOAuthConsentInvalid
	}
	var grant OAuthUserGrant
	query := tx.Where("user_id = ? AND client_id = ?", userId, clientId)
	if lock {
		query = lockForUpdate(query)
	}
	err := query.First(&grant).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &grant, nil
}

// SaveOAuthUserGrantWithTx atomically replaces a user's consent. Existing token
// families and pending/code flows are invalidated when the consent generation
// changes, so a revoked authorization cannot be revived by a stale code.
func SaveOAuthUserGrantWithTx(tx *gorm.DB, userId int, clientId string, scopes []string, consentId string) error {
	if tx == nil || userId <= 0 || clientId == "" || consentId == "" {
		return ErrOAuthConsentInvalid
	}
	client, err := GetOAuthClientByClientIdWithTx(tx, clientId, true)
	if err != nil {
		return err
	}
	// Scope 策略由 oauthserver 的唯一目录校验；此层只保证代际替换的原子性。
	if !client.IsEnabled() {
		return ErrOAuthConsentInvalid
	}
	var user User
	if err := lockForUpdate(tx).First(&user, userId).Error; err != nil {
		return err
	}
	if user.Status != common.UserStatusEnabled {
		return ErrOAuthConsentInvalid
	}
	current, err := GetOAuthUserGrantWithTx(tx, userId, clientId, true)
	if err != nil {
		return err
	}
	if current != nil && current.ConsentId != consentId {
		if err := tx.Model(&OAuthToken{}).
			Where("user_id = ? AND client_id = ? AND revoked = ?", userId, clientId, false).
			Update("revoked", true).Error; err != nil {
			return err
		}
		if err := RevokeOAuthServerFlows(tx, clientId, &userId); err != nil {
			return err
		}
	}
	grant := OAuthUserGrant{
		UserId:    userId,
		ClientId:  clientId,
		ConsentId: consentId,
		Scopes:    strings.Join(scopes, " "),
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "client_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"consent_id", "scopes", "updated_at"}),
	}).Create(&grant).Error
}

// UpsertOAuthUserGrant records consent for an exact scope set. New authorization
// flows should call SaveOAuthUserGrantWithTx with their consent generation.
func UpsertOAuthUserGrant(userId int, clientId string, scopes []string) error {
	consentId, err := common.GenerateRandomKey(32)
	if err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		return SaveOAuthUserGrantWithTx(tx, userId, clientId, scopes, consentId)
	})
}

// ListOAuthUserGrants returns every grant a user has, newest updated first.
func ListOAuthUserGrants(userId int) ([]*OAuthUserGrant, error) {
	var grants []*OAuthUserGrant
	err := DB.Where("user_id = ?", userId).Order("updated_at desc").Find(&grants).Error
	return grants, err
}

// DeleteOAuthUserGrant removes a user's consent for a client and, in one
// transaction, revokes every OAuth token issued under it AND deletes any relay
// API keys the application minted for this user via the former POST /oauth2/keys
// bridge. Deleting those keys is the gateway's own responsibility on disconnect —
// it is never delegated to the application — so a revoked app loses API access
// immediately. (The bridge is gone and such keys are revoked at startup, so this
// cascade now only guards against any legacy row.)
func DeleteOAuthUserGrant(userId int, clientId string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if _, err := GetOAuthClientByClientIdWithTx(tx, clientId, true); err != nil && !errors.Is(err, ErrOAuthClientNotFound) {
			return err
		}
		if err := tx.Model(&OAuthToken{}).
			Where("user_id = ? AND client_id = ? AND revoked = ?", userId, clientId, false).
			Update("revoked", true).Error; err != nil {
			return err
		}
		if err := RevokeOAuthServerFlows(tx, clientId, &userId); err != nil {
			return err
		}
		if _, err := deleteTokensByOAuthClientTx(tx, clientId, &userId); err != nil {
			return err
		}
		return tx.Where("user_id = ? AND client_id = ?", userId, clientId).
			Delete(&OAuthUserGrant{}).Error
	})
}

// UpdateOAuthClientPolicy persists security-sensitive client settings together
// with revocation of grants, tokens, and pending flows made unsafe by the change.
func UpdateOAuthClientPolicy(client *OAuthClient, apply func(*OAuthClient) error) error {
	if client == nil || apply == nil {
		return errors.New("OAuth client policy update is required")
	}
	target := client
	err := DB.Transaction(func(tx *gorm.DB) error {
		current, err := GetOAuthClientByClientIdWithTx(tx, client.ClientId, true)
		if err != nil {
			return err
		}
		if current.Id != client.Id {
			return ErrOAuthClientNotFound
		}
		next := *current
		if err := apply(&next); err != nil {
			return err
		}
		if err := next.validate(); err != nil {
			return err
		}
		if next.IsPublic {
			next.SecretHash = ""
		}
		client = &next
		currentScopes := current.GetScopes()
		newScopes := client.GetScopes()
		removed := make(map[string]struct{})
		for _, scope := range currentScopes {
			found := false
			for _, candidate := range newScopes {
				if candidate == scope {
					found = true
					break
				}
			}
			if !found {
				removed[scope] = struct{}{}
			}
		}
		securityChanged := current.Status != client.Status || (current.Trusted && !client.Trusted) || len(removed) > 0
		if err := tx.Model(&OAuthClient{}).Where("id = ?", client.Id).
			Omit("id", "created_at", "owner_user_id").Save(client).Error; err != nil {
			return err
		}
		if !securityChanged {
			return nil
		}

		var grants []OAuthUserGrant
		if err := lockForUpdate(tx).Where("client_id = ?", client.ClientId).Find(&grants).Error; err != nil {
			return err
		}
		for _, grant := range grants {
			unsafe := current.Status != client.Status || (current.Trusted && !client.Trusted)
			if !unsafe {
				for scope := range removed {
					for _, granted := range grant.GetScopes() {
						if granted == scope {
							unsafe = true
							break
						}
					}
					if unsafe {
						break
					}
				}
			}
			if !unsafe {
				continue
			}
			if err := tx.Model(&OAuthToken{}).
				Where("user_id = ? AND client_id = ? AND revoked = ?", grant.UserId, client.ClientId, false).
				Update("revoked", true).Error; err != nil {
				return err
			}
			if err := RevokeOAuthServerFlows(tx, client.ClientId, &grant.UserId); err != nil {
				return err
			}
			if err := tx.Where("id = ?", grant.Id).Delete(&OAuthUserGrant{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		*target = *client
	}
	return err
}
