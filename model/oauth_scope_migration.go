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
	"strings"

	"gorm.io/gorm"
)

const (
	oauthAuthorizePurposeV1 = "oauth_srv_authorize"
	oauthCodePurposeV1      = "oauth_srv_code"
)

// migrateOAuthScopeTransition invalidates authorization-server credentials and
// flows from the old scope model while retaining each client's registration.
// New consent IDs and flow purposes make subsequent startups idempotent.
func migrateOAuthScopeTransition(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var clients []OAuthClient
		if err := tx.Select("id", "scopes").Find(&clients).Error; err != nil {
			return err
		}
		for _, client := range clients {
			seen := make(map[string]struct{})
			scopes := make([]string, 0)
			for scope := range strings.FieldsSeq(client.Scopes) {
				if scope == "wallet.topup" {
					scope = "wallet.write"
				}
				if _, exists := seen[scope]; exists {
					continue
				}
				seen[scope] = struct{}{}
				scopes = append(scopes, scope)
			}
			updated := strings.Join(scopes, " ")
			if updated == client.Scopes {
				continue
			}
			if err := tx.Model(&OAuthClient{}).Where("id = ?", client.Id).Update("scopes", updated).Error; err != nil {
				return err
			}
		}

		if err := tx.Model(&OAuthToken{}).
			Where("consent_id IS NULL OR consent_id = ?", "").
			Update("revoked", true).Error; err != nil {
			return err
		}
		if err := tx.Where("consent_id IS NULL OR consent_id = ?", "").
			Delete(&OAuthUserGrant{}).Error; err != nil {
			return err
		}
		return tx.Where("purpose IN ?", []string{oauthAuthorizePurposeV1, oauthCodePurposeV1}).
			Delete(&AuthFlow{}).Error
	})
}
