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
import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'

import { SettingsCard } from '../components/settings-card'
import {
  SettingsControlChildren,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { safeNumberFieldProps } from '../utils/numeric-field'
import type { RoutingPolicyFormValues } from './routing-form'

type NumericFieldName =
  | 'routing_setting.cooldown_failure_threshold'
  | 'routing_setting.cooldown_base_seconds'
  | 'routing_setting.cooldown_max_seconds'
  | 'routing_setting.slow_first_byte_seconds'
  | 'routing_setting.model_missing_cooldown_seconds'
  | 'routing_setting.breaker_failure_threshold'
  | 'routing_setting.breaker_window_seconds'

type NumberFieldProps = {
  name: NumericFieldName
  label: string
  description: string
  disabled?: boolean
  min?: number
}

function RoutingNumberField(props: NumberFieldProps) {
  const form = useFormContext<RoutingPolicyFormValues>()
  return (
    <FormField
      control={form.control}
      name={props.name}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{props.label}</FormLabel>
          <FormControl>
            <Input
              type='number'
              min={props.min ?? 0}
              step={1}
              disabled={props.disabled}
              {...safeNumberFieldProps(field)}
            />
          </FormControl>
          <FormDescription>{props.description}</FormDescription>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

function RoutingSwitchField(props: {
  name:
    | 'routing_setting.cooldown_enabled'
    | 'routing_setting.breaker_enabled'
    | 'routing_setting.latency_weighting_enabled'
  label: string
  description: string
}) {
  const form = useFormContext<RoutingPolicyFormValues>()
  return (
    <FormField
      control={form.control}
      name={props.name}
      render={({ field }) => (
        <SettingsSwitchItem>
          <SettingsSwitchContent>
            <FormLabel>{props.label}</FormLabel>
            <FormDescription>{props.description}</FormDescription>
          </SettingsSwitchContent>
          <FormControl>
            <Switch checked={field.value} onCheckedChange={field.onChange} />
          </FormControl>
        </SettingsSwitchItem>
      )}
    />
  )
}

export function RoutingHealthSection() {
  const { t } = useTranslation()
  const form = useFormContext<RoutingPolicyFormValues>()
  const cooldownEnabled = useWatch({
    control: form.control,
    name: 'routing_setting.cooldown_enabled',
  })
  const breakerEnabled = useWatch({
    control: form.control,
    name: 'routing_setting.breaker_enabled',
  })
  return (
    <SettingsCard
      title={t('Routing health and fallback')}
      description={t(
        'How the channel selector reacts to failing or slow channels.'
      )}
      className='shadow-none'
    >
      <div className='space-y-6'>
        <div className='space-y-4'>
          <p className='text-muted-foreground text-sm'>
            {t(
              'A channel that keeps failing is paused for this model and retried after a delay. The delay doubles with each consecutive failure up to the cap.'
            )}
          </p>
          <RoutingSwitchField
            name='routing_setting.cooldown_enabled'
            label={t('Pause failing channels')}
            description={t(
              'Skip a channel for one model after it fails repeatedly.'
            )}
          />
          <SettingsControlChildren
            role='group'
            aria-label={t('Channel pause settings')}
            className='grid gap-x-5 gap-y-4 lg:grid-cols-2'
          >
            <RoutingNumberField
              name='routing_setting.cooldown_failure_threshold'
              label={t('Failures before pausing')}
              description={t(
                'Consecutive failures on the same channel and model before it is paused.'
              )}
              min={1}
              disabled={!cooldownEnabled}
            />
            <RoutingNumberField
              name='routing_setting.cooldown_base_seconds'
              label={t('Initial pause (seconds)')}
              description={t('The first pause after reaching the threshold.')}
              disabled={!cooldownEnabled}
            />
            <RoutingNumberField
              name='routing_setting.cooldown_max_seconds'
              label={t('Maximum pause (seconds)')}
              description={t(
                'Longest pause while a channel keeps failing. Zero means no cap.'
              )}
              disabled={!cooldownEnabled}
            />
            <RoutingNumberField
              name='routing_setting.model_missing_cooldown_seconds'
              label={t('Pause when the model is missing (seconds)')}
              description={t(
                'Used when the upstream reports that the model does not exist.'
              )}
              disabled={!cooldownEnabled}
            />
          </SettingsControlChildren>
        </div>

        <div className='space-y-4'>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Users are kept away from a channel that fails for them repeatedly, so a single user’s broken traffic cannot retry the same channel indefinitely.'
            )}
          </p>
          <RoutingSwitchField
            name='routing_setting.breaker_enabled'
            label={t('Per-user channel circuit breaker')}
            description={t('Skip a channel for a user after repeated failures.')}
          />
          <SettingsControlChildren
            role='group'
            aria-label={t('Circuit breaker settings')}
            className='grid gap-x-5 gap-y-4 lg:grid-cols-2'
          >
            <RoutingNumberField
              name='routing_setting.breaker_failure_threshold'
              label={t('Failures before breaking')}
              description={t(
                'Consecutive failures from one user on one channel before it is skipped for that user.'
              )}
              min={1}
              disabled={!breakerEnabled}
            />
            <RoutingNumberField
              name='routing_setting.breaker_window_seconds'
              label={t('Failure window (seconds)')}
              description={t(
                'Failures older than this window no longer count toward the breaker.'
              )}
              min={1}
              disabled={!breakerEnabled}
            />
          </SettingsControlChildren>
        </div>

        <div className='space-y-4'>
          <RoutingSwitchField
            name='routing_setting.latency_weighting_enabled'
            label={t('Prefer channels with faster first tokens')}
            description={t(
              'Slow channels keep working but are chosen less often, weighted by their recent time to first token.'
            )}
          />
          <RoutingNumberField
            name='routing_setting.slow_first_byte_seconds'
            label={t('Slow first token threshold (seconds)')}
            description={t(
              'An attempt that waits longer than this for the first response counts as a slow failure.'
            )}
          />
        </div>

        <div className='grid gap-4 lg:grid-cols-2'>
          <FormField
            control={form.control}
            name='routing_setting.last_resort_mode'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('When every channel is paused')}</FormLabel>
                <Select
                  items={[
                    { value: 'serve', label: t('Serve the least unhealthy') },
                    { value: 'fail_fast', label: t('Return an error') },
                  ]}
                  value={field.value}
                  onValueChange={field.onChange}
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      <SelectItem value='serve'>
                        {t('Serve the least unhealthy')}
                      </SelectItem>
                      <SelectItem value='fail_fast'>
                        {t('Return an error')}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {field.value === 'serve'
                    ? t(
                        'Requests keep working on the soonest-recovering channel instead of failing. Only requests with no matching channel at all still get an error.'
                      )
                    : t(
                        'Requests fail while every matching channel is paused, and resume once a channel recovers.'
                      )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </div>
      </div>
    </SettingsCard>
  )
}
