/*
Copyright (C) 2023-2026 QuantumNous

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

For commercial licensing, please contact support@quantumnous.com
*/
import type { ChannelAffinitySettings } from '../general/channel-affinity/types'
import type {
  ModelOperatorSettings,
  MultimodalRoutingSettings,
  SecuritySettings,
} from '../types'

export type RetrySettings = {
  RetryTimes: number
  AutomaticRetryStatusCodes: string
}
export type HealthSettings = {
  ChannelDisableThreshold: string
  AutomaticDisableChannelEnabled: boolean
  AutomaticEnableChannelEnabled: boolean
  AutomaticDisableKeywords: string
  AutomaticDisableStatusCodes: string
  'monitor_setting.auto_test_channel_enabled': boolean
  'monitor_setting.auto_test_channel_minutes': number
  'monitor_setting.channel_test_concurrency': number
  'monitor_setting.channel_test_mode':
    | 'scheduled_all'
    | 'auto_ban_only'
    | 'passive_recovery'
}
export type FilteringSettings = Pick<
  SecuritySettings,
  'CheckSensitiveEnabled' | 'CheckSensitiveOnPromptEnabled' | 'SensitiveWords'
>
export type RoutingHealthSettings = {
  'routing_setting.last_resort_mode': 'serve' | 'fail_fast'
  'routing_setting.cooldown_enabled': boolean
  'routing_setting.cooldown_failure_threshold': number
  'routing_setting.cooldown_base_seconds': number
  'routing_setting.cooldown_max_seconds': number
  'routing_setting.slow_first_byte_seconds': number
  'routing_setting.model_missing_cooldown_seconds': number
  'routing_setting.latency_weighting_enabled': boolean
  'routing_setting.breaker_enabled': boolean
  'routing_setting.breaker_failure_threshold': number
  'routing_setting.breaker_window_seconds': number
}
export type RequestPolicySettings = RetrySettings &
  HealthSettings &
  FilteringSettings &
  RoutingHealthSettings &
  Pick<ChannelAffinitySettings, keyof ChannelAffinitySettings> &
  ModelOperatorSettings &
  MultimodalRoutingSettings & { 'routing_setting.retry_times'?: number }

export const defaultRequestPolicySettings: RequestPolicySettings = {
  RetryTimes: 0,
  'routing_setting.retry_times': 0,
  AutomaticRetryStatusCodes:
    '100-199,300-399,401-407,409-499,500-503,505-523,525-599',
  ChannelDisableThreshold: '',
  AutomaticDisableChannelEnabled: false,
  AutomaticEnableChannelEnabled: false,
  AutomaticDisableKeywords: '',
  AutomaticDisableStatusCodes: '401',
  'monitor_setting.auto_test_channel_enabled': false,
  'monitor_setting.auto_test_channel_minutes': 10,
  'monitor_setting.channel_test_concurrency': 1,
  'monitor_setting.channel_test_mode': 'scheduled_all',
  'channel_affinity_setting.enabled': false,
  'channel_affinity_setting.session_mode': '',
  'channel_affinity_setting.switch_on_success': true,
  'channel_affinity_setting.keep_on_channel_disabled': false,
  'channel_affinity_setting.max_entries': 100000,
  'channel_affinity_setting.default_ttl_seconds': 3600,
  'channel_affinity_setting.rules': '[]',
  'model_operator_setting.enabled': false,
  'model_operator_setting.model_channel_map': '{}',
  'multimodal_routing_setting.enabled': false,
  'multimodal_routing_setting.model_channel_map': '{}',
  'routing_setting.last_resort_mode': 'serve',
  'routing_setting.cooldown_enabled': true,
  'routing_setting.cooldown_failure_threshold': 5,
  'routing_setting.cooldown_base_seconds': 30,
  'routing_setting.cooldown_max_seconds': 1800,
  'routing_setting.slow_first_byte_seconds': 90,
  'routing_setting.model_missing_cooldown_seconds': 3600,
  'routing_setting.latency_weighting_enabled': true,
  'routing_setting.breaker_enabled': true,
  'routing_setting.breaker_failure_threshold': 5,
  'routing_setting.breaker_window_seconds': 300,
  CheckSensitiveEnabled: false,
  CheckSensitiveOnPromptEnabled: false,
  SensitiveWords: '',
}
