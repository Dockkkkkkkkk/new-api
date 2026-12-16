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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Database, Upload } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { createServerError } from '@/lib/server-error-message'

import { importModelCapabilities, seedModelCapabilities } from '../api'
import { MODEL_CAPABILITIES_QUERY_KEY } from '../constants'
import type {
  ModelCapabilityImportError,
  ModelCapabilityImportResult,
} from '../types'

interface CapabilityImportDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

type ImportMutationInput =
  | { source: 'json'; items: unknown[] }
  | { source: 'seed' }

const MAX_IMPORT_FILE_BYTES = 10 * 1024 * 1024

const IMPORT_PLACEHOLDER = `[
  {
    "model_name": "seedance-1.0-pro",
    "resource_pool": "video",
    "kind": "video",
    "input_modes": ["text_to_video", "reference_image"],
    "aspect_ratios": ["16:9", "9:16"],
    "verification": []
  }
]`

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}

function parseImportItems(text: string): unknown[] | null {
  try {
    const parsed: unknown = JSON.parse(text)
    if (Array.isArray(parsed)) return parsed
    if (isRecord(parsed) && Array.isArray(parsed.items)) return parsed.items
    return null
  } catch {
    return null
  }
}

function importErrorText(error: unknown): string {
  if (typeof error === 'string') return error
  if (isRecord(error)) {
    if (typeof error.message === 'string') return error.message
    if (typeof error.error === 'string') return error.error
  }
  try {
    return JSON.stringify(error)
  } catch {
    return String(error)
  }
}

function normalizeImportError(
  value: unknown,
  fallbackIndex: number
): ModelCapabilityImportError {
  if (isRecord(value)) {
    return {
      index: typeof value.index === 'number' ? value.index : fallbackIndex,
      model_name: typeof value.model_name === 'string' ? value.model_name : '',
      resource_pool:
        typeof value.resource_pool === 'string' ? value.resource_pool : '',
      message: importErrorText(value),
    }
  }
  return {
    index: fallbackIndex,
    model_name: '',
    resource_pool: '',
    message: importErrorText(value),
  }
}

function importErrorList(errors: unknown): ModelCapabilityImportError[] {
  if (Array.isArray(errors)) {
    return errors.map((error, position) =>
      normalizeImportError(error, position)
    )
  }
  return errors == null ? [] : [normalizeImportError(errors, 0)]
}

function formatImportError(error: ModelCapabilityImportError): string {
  const parts = [`#${error.index}`]
  if (error.model_name) parts.push(error.model_name)
  if (error.resource_pool) parts.push(`(${error.resource_pool})`)
  if (error.message) parts.push(error.message)
  return parts.join(' ')
}

export function CapabilityImportDialog(props: CapabilityImportDialogProps) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [jsonText, setJsonText] = useState('')
  const [fileName, setFileName] = useState('')
  const [overwrite, setOverwrite] = useState(false)
  const [parseError, setParseError] = useState('')

  const mutation = useMutation({
    meta: { errorToast: false },
    mutationFn: async (input: ImportMutationInput) => {
      const response =
        input.source === 'seed'
          ? await seedModelCapabilities(false)
          : await importModelCapabilities(input.items, overwrite)
      if (!response.success) {
        throw createServerError(
          response,
          t(
            input.source === 'seed'
              ? 'Failed to import built-in seed capabilities'
              : 'Failed to import model capabilities'
          )
        )
      }
      return response.data ?? { created: 0, updated: 0, skipped: 0, errors: [] }
    },
    onSuccess: async (result) => {
      await queryClient.invalidateQueries({
        queryKey: MODEL_CAPABILITIES_QUERY_KEY,
      })
      const errs = importErrorList(result.errors)
      if (errs.length > 0 && result.created === 0 && result.updated === 0) {
        toast.error(
          t('Import failed with {{count}} errors', {
            count: errs.length,
          })
        )
        return
      }
      if (errs.length > 0) {
        toast.warning(
          t(
            'Import finished with warnings: {{created}} created, {{updated}} updated, {{skipped}} skipped, {{errors}} errors',
            {
              created: result.created,
              updated: result.updated,
              skipped: result.skipped,
              errors: errs.length,
            }
          )
        )
        return
      }
      toast.success(
        t('Import finished: {{created}} created, {{updated}} updated, {{skipped}} skipped', {
          created: result.created,
          updated: result.updated,
          skipped: result.skipped,
        })
      )
    },
    onError: (error, input) => {
      handleServerError(
        error,
        t(
          input.source === 'seed'
            ? 'Failed to import built-in seed capabilities'
            : 'Failed to import model capabilities'
        )
      )
    },
  })

  const reset = () => {
    setJsonText('')
    setFileName('')
    setOverwrite(false)
    setParseError('')
    mutation.reset()
  }

  const close = (open: boolean) => {
    if (!open && mutation.isPending) return
    if (!open) reset()
    props.onOpenChange(open)
  }

  const handleFile = async (file: File) => {
    if (file.size > MAX_IMPORT_FILE_BYTES) {
      setParseError(t('Import file exceeds the 10 MiB limit.'))
      return
    }
    setFileName(file.name)
    setParseError('')
    mutation.reset()
    try {
      setJsonText(await file.text())
    } catch {
      setParseError(t('Failed to read the selected file.'))
    }
  }

  const submit = () => {
    mutation.reset()
    const items = parseImportItems(jsonText)
    if (!items) {
      setParseError(t('Paste a JSON array or an object with an "items" array.'))
      return
    }
    if (items.length === 0) {
      setParseError(t('Add at least one capability item to import.'))
      return
    }
    setParseError('')
    mutation.mutate({ source: 'json', items })
  }

  const importSeed = () => {
    mutation.reset()
    setParseError('')
    mutation.mutate({ source: 'seed' })
  }

  const seedPending =
    mutation.isPending && mutation.variables?.source === 'seed'
  const jsonPending =
    mutation.isPending && mutation.variables?.source === 'json'

  const result: ModelCapabilityImportResult | undefined = mutation.data
  const resultErrors = result ? importErrorList(result.errors) : []

  return (
    <Dialog
      open={props.open}
      onOpenChange={close}
      title={t('Import model capabilities')}
      description={t(
        'Paste a JSON array of capability rows or choose a .json file. Existing rows are updated only when overwrite is enabled.'
      )}
      contentClassName='sm:max-w-2xl'
      contentHeight='min(70vh, 760px)'
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            disabled={mutation.isPending || overwrite}
            onClick={importSeed}
          >
            {seedPending ? (
              <Spinner aria-hidden='true' />
            ) : (
              <Database aria-hidden='true' />
            )}
            {seedPending ? t('Importing...') : t('Import built-in seed')}
          </Button>
          <Button type='button' variant='outline' onClick={() => close(false)}>
            {result ? t('Close') : t('Cancel')}
          </Button>
          <Button
            type='button'
            disabled={mutation.isPending || jsonText.trim().length === 0}
            onClick={submit}
          >
            {jsonPending ? (
              <Spinner aria-hidden='true' />
            ) : (
              <Upload aria-hidden='true' />
            )}
            {jsonPending ? t('Importing...') : t('Import')}
          </Button>
        </>
      }
    >
      <div className='space-y-4'>
        <div className='space-y-1.5'>
          <Label htmlFor='capability-import-file'>{t('JSON file')}</Label>
          <Input
            id='capability-import-file'
            type='file'
            accept='.json,application/json'
            onChange={(event) => {
              const input = event.currentTarget
              const file = input.files?.[0]
              input.value = ''
              if (!file) return
              void handleFile(file)
            }}
          />
          {fileName ? (
            <p className='text-muted-foreground text-xs break-all'>
              {t('Selected file: {{name}}', { name: fileName })}
            </p>
          ) : null}
        </div>

        <div className='space-y-1.5'>
          <Label htmlFor='capability-import-json'>{t('JSON payload')}</Label>
          <Textarea
            id='capability-import-json'
            value={jsonText}
            rows={12}
            spellCheck={false}
            className='font-mono text-xs'
            placeholder={IMPORT_PLACEHOLDER}
            onChange={(event) => {
              setJsonText(event.target.value)
              setParseError('')
              mutation.reset()
            }}
          />
        </div>

        <div className='space-y-1.5'>
          <div className='flex items-center gap-2'>
            <Switch
              id='capability-import-overwrite'
              checked={overwrite}
              disabled={mutation.isPending}
              onCheckedChange={setOverwrite}
            />
            <Label htmlFor='capability-import-overwrite'>
              {t('Overwrite existing capabilities with the same model ID')}
            </Label>
          </div>
          {overwrite ? (
            <p className='text-muted-foreground text-xs'>
              {t(
                'Built-in seed import is unavailable while overwrite is enabled because it always skips existing rows.'
              )}
            </p>
          ) : null}
        </div>

        {parseError ? (
          <Alert variant='destructive'>
            <AlertDescription>{parseError}</AlertDescription>
          </Alert>
        ) : null}

        {result ? (
          <div className='space-y-3'>
            <div className='grid grid-cols-3 gap-2'>
              <div className='rounded-lg border p-3'>
                <p className='text-muted-foreground text-xs'>{t('Created')}</p>
                <p className='text-lg font-semibold tabular-nums'>
                  {formatNumber(result.created, locale)}
                </p>
              </div>
              <div className='rounded-lg border p-3'>
                <p className='text-muted-foreground text-xs'>{t('Updated')}</p>
                <p className='text-lg font-semibold tabular-nums'>
                  {formatNumber(result.updated, locale)}
                </p>
              </div>
              <div className='rounded-lg border p-3'>
                <p className='text-muted-foreground text-xs'>{t('Skipped')}</p>
                <p className='text-lg font-semibold tabular-nums'>
                  {formatNumber(result.skipped, locale)}
                </p>
              </div>
            </div>

            {resultErrors.length > 0 ? (
              <div className='space-y-1.5'>
                <p className='text-sm font-medium'>
                  {t('Errors ({{count}})', { count: resultErrors.length })}
                </p>
                <ul className='max-h-40 space-y-1 overflow-y-auto rounded-lg border p-2'>
                  {resultErrors.map((error) => (
                    <li
                      key={`${error.index}-${error.model_name}-${error.resource_pool}`}
                      className='text-destructive text-xs break-words'
                    >
                      {formatImportError(error)}
                    </li>
                  ))}
                </ul>
              </div>
            ) : (
              <p className='text-muted-foreground text-xs'>
                {t('All items were processed without errors.')}
              </p>
            )}
          </div>
        ) : null}
      </div>
    </Dialog>
  )
}
