import type { TFunction } from 'i18next'
import { z } from 'zod'

import { parseHttpStatusCodeRules } from '@/lib/http-status-code-rules'

export function createRoutingPolicySchema(t: TFunction) {
  return z.object({
    RetryTimes: z.number().int().min(0).max(99),
    AutomaticRetryStatusCodes: z
      .string()
      .refine(
        (value) => parseHttpStatusCodeRules(value).ok,
        t('Invalid status code rules')
      ),
    channel_affinity_setting: z.object({
      enabled: z.boolean(),
      session_mode: z.enum(['', 'off', 'prefer', 'strict']),
      switch_on_success: z.boolean(),
      keep_on_channel_disabled: z.boolean(),
      max_entries: z.number().int().min(0),
      default_ttl_seconds: z.number().int().min(0),
      rules: z.string().superRefine((value, context) => {
        try {
          const rules: unknown = JSON.parse(value)
          if (!Array.isArray(rules)) {
            context.addIssue({
              code: 'custom',
              message: t('Rules JSON must be an array'),
            })
          }
        } catch {
          context.addIssue({
            code: 'custom',
            message: t('Invalid rules JSON format'),
          })
        }
      }),
    }),
    model_operator_setting: z.object({
      enabled: z.boolean(),
      model_channel_map: z.string().superRefine((value, context) => {
        let parsed: unknown
        try {
          parsed = JSON.parse(value)
        } catch {
          context.addIssue({
            code: 'custom',
            message: t('Invalid JSON format'),
          })
          return
        }
        if (
          typeof parsed !== 'object' ||
          parsed === null ||
          Array.isArray(parsed)
        ) {
          context.addIssue({
            code: 'custom',
            message: t('Model operator map must be a JSON object'),
          })
          return
        }
        for (const [model, channelId] of Object.entries(parsed)) {
          if (!model.trim()) {
            context.addIssue({
              code: 'custom',
              message: t('Model name must not be empty'),
            })
            return
          }
          if (
            typeof channelId !== 'number' ||
            !Number.isInteger(channelId) ||
            channelId <= 0
          ) {
            context.addIssue({
              code: 'custom',
              message: t(
                'Channel id must be a positive integer for {{model}}',
                {
                  model,
                }
              ),
            })
            return
          }
        }
      }),
    }),
    multimodal_routing_setting: z.object({
      enabled: z.boolean(),
      model_channel_map: z.string().superRefine((value, context) => {
        let parsed: unknown
        try {
          parsed = JSON.parse(value)
        } catch {
          context.addIssue({
            code: 'custom',
            message: t('Invalid JSON format'),
          })
          return
        }
        if (
          typeof parsed !== 'object' ||
          parsed === null ||
          Array.isArray(parsed)
        ) {
          context.addIssue({
            code: 'custom',
            message: t('Multimodal routing map must be a JSON object'),
          })
          return
        }
        for (const [model, channelIds] of Object.entries(parsed)) {
          if (!model.trim()) {
            context.addIssue({
              code: 'custom',
              message: t('Model name must not be empty'),
            })
            return
          }
          if (!Array.isArray(channelIds) || channelIds.length === 0) {
            context.addIssue({
              code: 'custom',
              message: t('Add at least one channel for {{model}}', { model }),
            })
            return
          }
          const seen = new Set<number>()
          for (const channelId of channelIds) {
            if (
              typeof channelId !== 'number' ||
              !Number.isInteger(channelId) ||
              channelId <= 0
            ) {
              context.addIssue({
                code: 'custom',
                message: t(
                  'Channel id must be a positive integer for {{model}}',
                  { model }
                ),
              })
              return
            }
            if (seen.has(channelId)) {
              context.addIssue({
                code: 'custom',
                message: t('Channel {{id}} is listed twice for {{model}}', {
                  id: channelId,
                  model,
                }),
              })
              return
            }
            seen.add(channelId)
          }
        }
      }),
    }),
    routing_setting: z.object({
      last_resort_mode: z.enum(['serve', 'fail_fast']),
      cooldown_enabled: z.boolean(),
      cooldown_failure_threshold: z.number().int().min(1),
      cooldown_base_seconds: z.number().int().min(0),
      cooldown_max_seconds: z.number().int().min(0),
      slow_first_byte_seconds: z.number().int().min(0),
      model_missing_cooldown_seconds: z.number().int().min(0),
      latency_weighting_enabled: z.boolean(),
      breaker_enabled: z.boolean(),
      breaker_failure_threshold: z.number().int().min(1),
      breaker_window_seconds: z.number().int().min(1),
    }),
  })
}

export type RoutingPolicySchema = ReturnType<typeof createRoutingPolicySchema>

// The pause cap only constrains the initial pause when it is above zero; zero
// disables the cap, so the server accepts any base in that case.
export function withRoutingBaseCap(
  schema: RoutingPolicySchema,
  t: TFunction
): RoutingPolicySchema {
  return schema.superRefine((values, context) => {
    const routing = values.routing_setting
    if (routing.cooldown_max_seconds === 0) return
    if (routing.cooldown_base_seconds <= routing.cooldown_max_seconds) return
    context.addIssue({
      code: 'custom',
      path: ['routing_setting', 'cooldown_base_seconds'],
      message: t('The initial pause must not exceed the maximum pause'),
    })
  })
}

export type RoutingPolicyFormValues = z.infer<
  ReturnType<typeof createRoutingPolicySchema>
>

export function routingPolicyFormValues(
  options: Record<string, string>
): RoutingPolicyFormValues {
  return {
    RetryTimes: Number(
      options['routing_setting.retry_times'] ?? options.RetryTimes
    ),
    AutomaticRetryStatusCodes: options.AutomaticRetryStatusCodes,
    channel_affinity_setting: {
      enabled: options['channel_affinity_setting.enabled'] === 'true',
      session_mode: (options['channel_affinity_setting.session_mode'] ||
        '') as RoutingPolicyFormValues['channel_affinity_setting']['session_mode'],
      switch_on_success:
        options['channel_affinity_setting.switch_on_success'] === 'true',
      keep_on_channel_disabled:
        options['channel_affinity_setting.keep_on_channel_disabled'] === 'true',
      max_entries: Number(options['channel_affinity_setting.max_entries']),
      default_ttl_seconds: Number(
        options['channel_affinity_setting.default_ttl_seconds']
      ),
      rules: options['channel_affinity_setting.rules'] || '[]',
    },
    model_operator_setting: {
      enabled: options['model_operator_setting.enabled'] === 'true',
      model_channel_map:
        options['model_operator_setting.model_channel_map'] || '{}',
    },
    multimodal_routing_setting: {
      enabled: options['multimodal_routing_setting.enabled'] === 'true',
      model_channel_map:
        options['multimodal_routing_setting.model_channel_map'] || '{}',
    },
    routing_setting: {
      last_resort_mode: (options['routing_setting.last_resort_mode'] ||
        'serve') as RoutingPolicyFormValues['routing_setting']['last_resort_mode'],
      cooldown_enabled: options['routing_setting.cooldown_enabled'] !== 'false',
      cooldown_failure_threshold: Number(
        options['routing_setting.cooldown_failure_threshold']
      ),
      cooldown_base_seconds: Number(
        options['routing_setting.cooldown_base_seconds']
      ),
      cooldown_max_seconds: Number(
        options['routing_setting.cooldown_max_seconds']
      ),
      slow_first_byte_seconds: Number(
        options['routing_setting.slow_first_byte_seconds']
      ),
      model_missing_cooldown_seconds: Number(
        options['routing_setting.model_missing_cooldown_seconds']
      ),
      latency_weighting_enabled:
        options['routing_setting.latency_weighting_enabled'] !== 'false',
      breaker_enabled: options['routing_setting.breaker_enabled'] !== 'false',
      breaker_failure_threshold: Number(
        options['routing_setting.breaker_failure_threshold']
      ),
      breaker_window_seconds: Number(
        options['routing_setting.breaker_window_seconds']
      ),
    },
  }
}

export function routingPolicyOptions(
  values: RoutingPolicyFormValues
): Record<string, string> {
  return {
    'routing_setting.retry_times': String(values.RetryTimes),
    AutomaticRetryStatusCodes: values.AutomaticRetryStatusCodes,
    ...Object.fromEntries(
      Object.entries(values.channel_affinity_setting).map(([key, value]) => [
        `channel_affinity_setting.${key}`,
        String(value),
      ])
    ),
    ...Object.fromEntries(
      Object.entries(values.model_operator_setting).map(([key, value]) => [
        `model_operator_setting.${key}`,
        String(value),
      ])
    ),
    ...Object.fromEntries(
      Object.entries(values.multimodal_routing_setting).map(([key, value]) => [
        `multimodal_routing_setting.${key}`,
        String(value),
      ])
    ),
    ...Object.fromEntries(
      Object.entries(values.routing_setting).map(([key, value]) => [
        `routing_setting.${key}`,
        String(value),
      ])
    ),
  }
}
