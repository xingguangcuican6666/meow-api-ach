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
import type { RelayChannelStatus } from '@/components/relay-ui/elements'

import { RESPONSE_TIME_THRESHOLDS } from '../constants'

/**
 * Map a channel's last response time onto the relay-ui health vocabulary. Only
 * the three graded buckets collapse: anything slower than the "fair" threshold
 * is reported as degraded, and a channel that was never tested stays unknown.
 */
export function relayChannelStatus(responseTime: number): RelayChannelStatus {
  if (!responseTime || responseTime <= 0) return 'unknown'
  if (responseTime <= RESPONSE_TIME_THRESHOLDS.FAIR) return 'healthy'
  return 'degraded'
}
