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
import { useQuery } from '@tanstack/react-query'
import { Monitor, RotateCcw, Smartphone } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { SettingsPageFormActions } from '../components/settings-page-context'
import { useUpdateOption } from '../hooks/use-update-option'

type EmailTemplateLang = 'zh-CN' | 'zh-TW' | 'en'

type EmailTemplateDefaultsResponse = {
  success: boolean
  message: string
  data: {
    default_layout_html: string
    languages: EmailTemplateLang[]
    scenes: Array<{ id: string; category: string }>
    variables: Array<{ name: string; placeholder: string }>
    system_name: string
    logo_url: string
  }
}

type EmailTemplatePreviewResponse = {
  success: boolean
  message: string
  data?: {
    subject: string
    html: string
  }
}

type EmailTemplateSettingsPanelProps = {
  initialLayoutsJson: string
}

const SUPPORTED_LANGS: EmailTemplateLang[] = ['zh-CN', 'zh-TW', 'en']

const LANG_LABELS: Record<EmailTemplateLang, string> = {
  'zh-CN': '简体中文',
  'zh-TW': '繁體中文',
  en: 'English',
}

const SCENE_LABEL_KEYS: Record<string, string> = {
  verification: 'Email verification code',
  password_reset: 'Password reset',
  email_binding_new: 'Email binding (new address)',
  email_binding_old: 'Email binding (current address)',
  security_notice: 'Account security notice',
  quota_low: 'Wallet low balance reminder',
  subscription_quota_low: 'Subscription low balance reminder',
  channel_disabled: 'Channel auto-disabled',
  channel_enabled: 'Channel auto-enabled',
  channel_test_completed: 'Channel test completed',
  channel_upstream_update: 'Upstream model update notice',
  channel_plugin_scheduled: 'Plugin scheduled notice',
}

function resolveInitialLang(uiLanguage: string): EmailTemplateLang {
  const normalized = uiLanguage.toLowerCase().replaceAll('_', '-')
  if (
    normalized === 'zh-tw' ||
    normalized === 'zhtw' ||
    normalized === 'zh-hk'
  ) {
    return 'zh-TW'
  }
  if (normalized.startsWith('zh')) {
    return 'zh-CN'
  }
  return 'en'
}

function parseLayoutsJson(
  raw: string
): Partial<Record<EmailTemplateLang, string>> {
  const trimmed = raw.trim()
  if (!trimmed) return {}
  try {
    const parsed: unknown = JSON.parse(trimmed)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return {}
    }
    const result: Partial<Record<EmailTemplateLang, string>> = {}
    for (const lang of SUPPORTED_LANGS) {
      const value = (parsed as Record<string, unknown>)[lang]
      if (typeof value === 'string' && value.trim() !== '') {
        result[lang] = value
      }
    }
    return result
  } catch {
    return {}
  }
}

export function EmailTemplateSettingsPanel(
  props: EmailTemplateSettingsPanelProps
) {
  const { t, i18n } = useTranslation()
  const updateOption = useUpdateOption()
  const textareaRef = useRef<HTMLTextAreaElement | null>(null)

  const [activeLang, setActiveLang] = useState<EmailTemplateLang>(() =>
    resolveInitialLang(i18n.resolvedLanguage || i18n.language || 'en')
  )
  const [activeScene, setActiveScene] = useState<string>('verification')
  const [previewDevice, setPreviewDevice] = useState<'desktop' | 'mobile'>(
    'desktop'
  )
  const [customLayouts, setCustomLayouts] = useState<
    Partial<Record<EmailTemplateLang, string>>
  >(() => parseLayoutsJson(props.initialLayoutsJson))

  useEffect(() => {
    setCustomLayouts(parseLayoutsJson(props.initialLayoutsJson))
  }, [props.initialLayoutsJson])

  const defaultsQuery = useQuery({
    queryKey: ['email-template-defaults'],
    queryFn: async () => {
      const response = await api.get<EmailTemplateDefaultsResponse>(
        '/api/option/email-template/defaults'
      )
      return requireServerSuccess(response.data).data
    },
    staleTime: 5 * 60 * 1000,
  })

  const defaultLayoutHtml = defaultsQuery.data?.default_layout_html ?? ''
  const hasDraftEntry = Object.hasOwn(customLayouts, activeLang)
  const activeCustomHtml = customLayouts[activeLang]
  const isCustomized =
    typeof activeCustomHtml === 'string' &&
    activeCustomHtml.trim() !== '' &&
    activeCustomHtml !== defaultLayoutHtml
  const editorValue = hasDraftEntry
    ? (activeCustomHtml ?? '')
    : defaultLayoutHtml

  const [debouncedDraft, setDebouncedDraft] = useState<string>(
    activeCustomHtml ?? ''
  )
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedDraft(activeCustomHtml ?? '')
    }, 250)
    return () => window.clearTimeout(timer)
  }, [activeCustomHtml, activeLang])

  const previewQuery = useQuery({
    queryKey: [
      'email-template-preview',
      activeLang,
      activeScene,
      debouncedDraft,
    ],
    queryFn: async () => {
      const response = await api.post<EmailTemplatePreviewResponse>(
        '/api/option/email-template/preview',
        {
          lang: activeLang,
          scene: activeScene,
          layout_html: debouncedDraft,
          base_url: window.location.origin,
        }
      )
      const data = requireServerSuccess(response.data).data
      if (!data) {
        throw new Error(t('Failed to render email preview'))
      }
      return data
    },
    enabled: !defaultsQuery.isLoading,
    retry: false,
    meta: { errorToast: false },
  })

  const sceneItems = useMemo(() => {
    const scenes = defaultsQuery.data?.scenes ?? [
      { id: 'verification', category: 'account' },
    ]
    return scenes.map((scene) => ({
      value: scene.id,
      label: t(SCENE_LABEL_KEYS[scene.id] ?? scene.id),
    }))
  }, [defaultsQuery.data?.scenes, t])

  const handleEditorChange = (nextValue: string) => {
    setCustomLayouts((prev) => {
      const next = { ...prev }
      if (nextValue === defaultLayoutHtml) {
        delete next[activeLang]
      } else {
        next[activeLang] = nextValue
      }
      return next
    })
  }

  const handleResetLanguage = () => {
    setCustomLayouts((prev) => {
      const next = { ...prev }
      delete next[activeLang]
      return next
    })
  }

  const handleInsertVariable = (placeholder: string) => {
    const textarea = textareaRef.current
    const current = editorValue
    if (!textarea) {
      handleEditorChange(current + placeholder)
      return
    }
    const start = textarea.selectionStart ?? current.length
    const end = textarea.selectionEnd ?? current.length
    const nextValue = current.slice(0, start) + placeholder + current.slice(end)
    handleEditorChange(nextValue)
    window.requestAnimationFrame(() => {
      textarea.focus()
      const caret = start + placeholder.length
      textarea.setSelectionRange(caret, caret)
    })
  }

  const handleSave = async () => {
    const payload: Record<string, string> = {}
    for (const lang of SUPPORTED_LANGS) {
      const html = customLayouts[lang]
      if (html && html.trim() !== '' && html !== defaultLayoutHtml) {
        payload[lang] = html
      }
    }
    try {
      await updateOption.mutateAsync({
        key: 'email_template.layouts',
        value: JSON.stringify(payload),
      })
    } catch (error) {
      handleServerError(error)
    }
  }

  const previewErrorMessage =
    previewQuery.error instanceof Error ? previewQuery.error.message : ''

  return (
    <div className='space-y-5'>
      <SettingsPageFormActions
        onSave={handleSave}
        isSaving={updateOption.isPending}
      />

      <p className='text-muted-foreground text-sm'>
        {t(
          'All email notifications automatically share this branded HTML layout using your site name and logo. Customize per language if needed, or leave empty to use the built-in template.'
        )}
      </p>

      <div className='flex flex-wrap items-center justify-between gap-3'>
        <div
          className='flex flex-wrap items-center gap-2'
          role='group'
          aria-label={t('Template language')}
        >
          {SUPPORTED_LANGS.map((lang) => {
            const hasCustom = Boolean(customLayouts[lang]?.trim())
            const isSelected = activeLang === lang
            return (
              <Button
                key={lang}
                type='button'
                size='sm'
                variant={isSelected ? 'default' : 'outline'}
                onClick={() => setActiveLang(lang)}
                aria-pressed={isSelected}
              >
                <span>{LANG_LABELS[lang]}</span>
                {hasCustom && (
                  <Badge
                    variant={isSelected ? 'secondary' : 'outline'}
                    className='ml-1.5 px-1.5 py-0 text-[10px]'
                  >
                    {t('Custom')}
                  </Badge>
                )}
              </Button>
            )
          })}
        </div>

        <Button
          type='button'
          size='sm'
          variant='outline'
          disabled={!isCustomized || updateOption.isPending}
          onClick={handleResetLanguage}
        >
          <RotateCcw className='mr-1.5 size-3.5' aria-hidden='true' />
          {t('Reset to default')}
        </Button>
      </div>

      <div className='grid grid-cols-1 gap-6 xl:grid-cols-2'>
        <div className='flex flex-col gap-3'>
          <div className='flex items-center justify-between gap-2'>
            <Label htmlFor='email-template-html-editor'>
              {t('HTML layout template')}
            </Label>
            <Badge variant={isCustomized ? 'default' : 'secondary'}>
              {isCustomized ? t('Customized') : t('Built-in default')}
            </Badge>
          </div>

          <div className='flex flex-wrap items-center gap-1.5'>
            <span className='text-muted-foreground text-xs'>
              {t('Available variables')}:
            </span>
            {(defaultsQuery.data?.variables ?? []).map((variable) => (
              <Button
                key={variable.name}
                type='button'
                size='xs'
                variant='outline'
                className='font-mono text-xs'
                onClick={() => handleInsertVariable(variable.placeholder)}
              >
                {variable.placeholder}
              </Button>
            ))}
          </div>

          {defaultsQuery.isLoading ? (
            <Skeleton className='h-[440px] w-full rounded-lg' />
          ) : (
            <Textarea
              ref={textareaRef}
              id='email-template-html-editor'
              value={editorValue}
              onChange={(event) => handleEditorChange(event.target.value)}
              spellCheck={false}
              className='min-h-[440px] font-mono text-xs leading-relaxed'
              placeholder={t('Enter HTML email layout containing {{.Body}}...')}
            />
          )}

          {previewErrorMessage && (
            <Alert variant='destructive'>
              <AlertDescription>{previewErrorMessage}</AlertDescription>
            </Alert>
          )}
        </div>

        <div className='flex flex-col gap-3'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <div className='flex min-w-0 flex-1 items-center gap-2'>
              <Label className='shrink-0'>{t('Preview scenario')}</Label>
              <Select
                items={sceneItems}
                value={activeScene}
                onValueChange={(value) => {
                  if (value) setActiveScene(value)
                }}
              >
                <SelectTrigger className='w-full max-w-[260px]'>
                  <SelectValue placeholder={t('Select scenario')} />
                </SelectTrigger>
                <SelectContent alignItemWithTrigger={false}>
                  <SelectGroup>
                    {sceneItems.map((item) => (
                      <SelectItem key={item.value} value={item.value}>
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>

            <div
              className='flex items-center gap-1'
              role='group'
              aria-label={t('Preview viewport')}
            >
              <Button
                type='button'
                size='icon-sm'
                variant={previewDevice === 'desktop' ? 'secondary' : 'ghost'}
                onClick={() => setPreviewDevice('desktop')}
                aria-label={t('Desktop preview')}
                aria-pressed={previewDevice === 'desktop'}
              >
                <Monitor className='size-4' aria-hidden='true' />
              </Button>
              <Button
                type='button'
                size='icon-sm'
                variant={previewDevice === 'mobile' ? 'secondary' : 'ghost'}
                onClick={() => setPreviewDevice('mobile')}
                aria-label={t('Mobile preview')}
                aria-pressed={previewDevice === 'mobile'}
              >
                <Smartphone className='size-4' aria-hidden='true' />
              </Button>
            </div>
          </div>

          <div className='bg-muted/30 flex flex-col overflow-hidden rounded-lg border'>
            <div className='bg-muted/50 flex items-center gap-2 border-b px-3 py-2 text-xs'>
              <span className='text-muted-foreground shrink-0 font-medium'>
                {t('Subject')}:
              </span>
              <span className='truncate font-medium'>
                {previewQuery.data?.subject ?? '—'}
              </span>
            </div>
            <div className='flex justify-center bg-[#f4f6f9] p-3'>
              {previewQuery.isLoading && !previewQuery.data ? (
                <Skeleton className='h-[420px] w-full rounded-md' />
              ) : (
                <iframe
                  title={t('Email template preview')}
                  srcDoc={previewQuery.data?.html ?? ''}
                  sandbox=''
                  className={cn(
                    'h-[440px] rounded-md border bg-white transition-all',
                    previewDevice === 'mobile' ? 'w-[375px]' : 'w-full'
                  )}
                />
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
