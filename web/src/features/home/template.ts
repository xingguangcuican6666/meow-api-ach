import { z } from 'zod'

const link = z.object({
  name: z.string().trim().min(1),
  href: z
    .string()
    .url()
    .regex(/^https?:\/\//i),
  description: z.string().optional(),
})
const schema = z.object({
  title: z.string(),
  accent: z.string(),
  intro: z.string(),
  clients: z.array(link),
  friends: z.array(link),
})
export type HomeTemplate = z.infer<typeof schema>
export const defaultTemplate: HomeTemplate = {
  title: '',
  accent: '',
  intro: '',
  clients: [
    { name: 'Cherry Studio', href: 'https://cherry-ai.com/' },
    { name: 'CC Switch', href: 'https://ccswitch.io/' },
  ],
  friends: [
    { name: '亿信互联', href: 'https://www.qiezic.com/', description: '' },
  ],
}
export const templatePrefix = 'meowarch:v5\n'
export function parseTemplate(content: string): HomeTemplate | null {
  if (!content.trim()) return defaultTemplate
  if (!content.startsWith(templatePrefix)) return null
  try {
    return schema.parse(JSON.parse(content.slice(templatePrefix.length)))
  } catch {
    return null
  }
}
