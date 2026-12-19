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
import { Drag01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Reorder, useDragControls } from 'motion/react'
import {
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
} from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

type Channel = {
  id: number
  name: string
  status: number
  models: string[]
  priority: number
  enabled_groups?: Array<{ id: string; label: string }>
}
type RoutingGroup = {
  id: string
  name: string
  channel_order: number[]
  channel_weights?: Record<number, number>
}
type PricingGroupOption = { id: string; name: string; ratio: number }
type RoutingConfig = {
  pricing_group_order: string[]
  pricing_group_options: PricingGroupOption[]
  groups: RoutingGroup[]
  channels: Channel[]
}
type ApiResponse<T> = { success: boolean; message?: string; data: T }

async function fetchRouting() {
  const response = await api.get<ApiResponse<RoutingConfig>>(
    '/api/intelligent-routing'
  )
  return requireServerSuccess(response.data)
}

async function saveRouting(
  config: Pick<RoutingConfig, 'groups' | 'pricing_group_order'>
) {
  const response = await api.put<ApiResponse<RoutingConfig>>(
    '/api/intelligent-routing',
    config
  )
  return requireServerSuccess(response.data)
}

function moveItem<T>(items: T[], index: number, direction: 'up' | 'down') {
  const destination = direction === 'up' ? index - 1 : index + 1
  if (destination < 0 || destination >= items.length) return items
  const result = [...items]
  ;[result[index], result[destination]] = [result[destination], result[index]]
  return result
}

type ChannelOrderRowProps = {
  id: number
  channel?: Channel
  label: string
  index: number
  count: number
  weight?: number
  onWeightChange: (weight: number | undefined) => void
  onMove: (direction: 'up' | 'down') => void
}

function ChannelOrderRow(props: ChannelOrderRowProps) {
  const { t } = useTranslation()
  const controls = useDragControls()
  const handleKeyDown = (event: KeyboardEvent<HTMLButtonElement>) => {
    if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
      event.preventDefault()
      props.onMove(event.key === 'ArrowUp' ? 'up' : 'down')
    }
  }
  const handlePointerDown = (event: PointerEvent<HTMLButtonElement>) =>
    controls.start(event)

  return (
    <Reorder.Item
      value={props.id}
      dragListener={false}
      dragControls={controls}
      dragMomentum={false}
      className='bg-background flex items-center gap-2 rounded-md border p-2'
    >
      <Button
        type='button'
        variant='ghost'
        size='icon-sm'
        aria-label={t('Drag {{channel}} to reorder', { channel: props.label })}
        onPointerDown={handlePointerDown}
        onKeyDown={handleKeyDown}
      >
        <HugeiconsIcon icon={Drag01Icon} strokeWidth={2} aria-hidden='true' />
      </Button>
      <span className='min-w-0 flex-1 font-medium'>{props.label}</span>
      <span className='flex flex-wrap gap-1'>
        {(props.channel?.enabled_groups ?? []).map((group) => (
          <span key={group.id} className='bg-muted rounded px-2 py-0.5 text-xs'>
            {group.label}
          </span>
        ))}
      </span>
      <Input
        type='number'
        min={0}
        max={10000}
        aria-label={`权重 ${props.label}`}
        placeholder='权重'
        value={props.weight !== undefined ? String(props.weight) : ''}
        onChange={(event) => {
          const raw = event.target.value.trim()
          if (raw === '') {
            props.onWeightChange(undefined)
            return
          }
          const num = Number(raw)
          if (Number.isFinite(num) && num >= 0 && num <= 10000) {
            props.onWeightChange(Math.round(num))
          }
        }}
        className='h-7 w-20 text-right font-mono text-xs'
      />
      <Button
        type='button'
        variant='ghost'
        size='icon-sm'
        disabled={props.index === 0}
        aria-label={t('Move {{channel}} up', { channel: props.label })}
        onClick={() => props.onMove('up')}
      >
        ↑
      </Button>
      <Button
        type='button'
        variant='ghost'
        size='icon-sm'
        disabled={props.index === props.count - 1}
        aria-label={t('Move {{channel}} down', { channel: props.label })}
        onClick={() => props.onMove('down')}
      >
        ↓
      </Button>
    </Reorder.Item>
  )
}

export type IntelligentRoutingSection = 'resource-pools' | 'pricing-groups'

type IntelligentRoutingPageProps = {
  section: IntelligentRoutingSection
}

export function IntelligentRoutingPage(props: IntelligentRoutingPageProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const query = useQuery({
    queryKey: ['intelligent-routing'],
    queryFn: fetchRouting,
  })
  const [config, setConfig] = useState<RoutingConfig | null>(null)
  const savingSection = useRef<'pools' | 'pricing' | null>(null)
  const [poolDrafts, setPoolDrafts] = useState<RoutingGroup[] | null>(null)
  const [pricingDraft, setPricingDraft] = useState<string[] | null>(null)
  const [groupId, setGroupId] = useState('')
  const [groupName, setGroupName] = useState('')
  const [selectedChannels, setSelectedChannels] = useState<number[]>([])
  const [channelSearch, setChannelSearch] = useState('')
  const [deleting, setDeleting] = useState<RoutingGroup | null>(null)
  const mutation = useMutation({
    mutationFn: saveRouting,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['intelligent-routing'] })
      setConfig(null)
      if (savingSection.current === 'pools') setPoolDrafts(null)
      if (savingSection.current === 'pricing') setPricingDraft(null)
    },
    onError: (error) =>
      handleServerError(error, t('Failed to save intelligent routing')),
  })
  const data = config ?? query.data?.data
  const poolGroups = poolDrafts ?? data?.groups ?? []
  const pricingOrder = pricingDraft ?? data?.pricing_group_order ?? []
  const availableChannels = useMemo(() => {
    const queryText = channelSearch.trim().toLowerCase()
    return (data?.channels ?? []).filter((channel) => {
      if (!queryText) return true
      return (
        channel.name.toLowerCase().includes(queryText) ||
        channel.models.some((model) => model.toLowerCase().includes(queryText))
      )
    })
  }, [channelSearch, data?.channels])

  if (query.isLoading) {
    return <LoadingState message={t('Loading intelligent routing...')} />
  }
  if (query.isError || !data) {
    return (
      <ErrorState
        title={t('Failed to load intelligent routing')}
        onRetry={() => void query.refetch()}
      />
    )
  }

  const updatePools = (groups: RoutingGroup[]) => setPoolDrafts(groups)
  const savePools = () => {
    savingSection.current = 'pools'
    mutation.mutate({
      groups: poolGroups,
      pricing_group_order: data.pricing_group_order ?? [],
    })
  }
  const savePricing = () => {
    savingSection.current = 'pricing'
    mutation.mutate({
      groups: data.groups,
      pricing_group_order: pricingOrder,
    })
  }
  const reorderPool = (groupID: string, ids: number[]) =>
    updatePools(
      poolGroups.map((group) =>
        group.id === groupID ? { ...group, channel_order: ids } : group
      )
    )
  const updateChannelWeight = (
    groupID: string,
    channelID: number,
    weight: number | undefined
  ) =>
    updatePools(
      poolGroups.map((group) => {
        if (group.id !== groupID) return group
        const nextWeights: Record<number, number> = {
          ...(group.channel_weights ?? {}),
        }
        if (weight === undefined) {
          delete nextWeights[channelID]
        } else {
          nextWeights[channelID] = weight
        }
        return {
          ...group,
          channel_weights:
            Object.keys(nextWeights).length > 0 ? nextWeights : undefined,
        }
      })
    )
  const persistGroup = () => {
    if (!groupId.trim() || !groupName.trim() || selectedChannels.length === 0) {
      return
    }
    const existing = poolGroups.find((group) => group.id === groupId.trim())
    const keptWeights: Record<number, number> = {}
    if (existing?.channel_weights) {
      for (const chId of selectedChannels) {
        if (existing.channel_weights[chId] !== undefined) {
          keptWeights[chId] = existing.channel_weights[chId]
        }
      }
    }
    const group: RoutingGroup = {
      id: groupId.trim(),
      name: groupName.trim(),
      channel_order: selectedChannels,
      ...(Object.keys(keptWeights).length > 0
        ? { channel_weights: keptWeights }
        : {}),
    }
    updatePools(
      existing
        ? poolGroups.map((item) => (item.id === group.id ? group : item))
        : [...poolGroups, group]
    )
    setGroupId('')
    setGroupName('')
    setSelectedChannels([])
  }
  const removeGroup = () => {
    if (!deleting) return
    updatePools(poolGroups.filter((group) => group.id !== deleting.id))
    setDeleting(null)
  }

  const showPools = props.section === 'resource-pools'
  const showPricing = props.section === 'pricing-groups'
  const sectionTitle = showPools ? t('资源池分组') : t('Pricing group priority')
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{sectionTitle}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='flex flex-col gap-6'>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Groups are resource pools. X-Route-Group is only used by verified Harness callers to select the plan pool; normal calls omit it and use the chat pool. The actual channel pricing information is returned in the response headers.'
            )}
          </p>
          {showPools ? (
            <section className='rounded-lg border p-4'>
              <h2 className='mb-3 font-semibold'>
                {t('Resource pool groups')}
              </h2>
              <div className='grid gap-2 md:grid-cols-4'>
                <Input
                  aria-label={t('Group ID')}
                  placeholder={t('Group ID')}
                  value={groupId}
                  onChange={(event) => setGroupId(event.target.value)}
                />
                <Input
                  aria-label={t('Group name')}
                  placeholder={t('Group name')}
                  value={groupName}
                  onChange={(event) => setGroupName(event.target.value)}
                />
                <Button onClick={persistGroup}>
                  {t('Add or update group')}
                </Button>
              </div>
              <div className='mt-3 space-y-2'>
                <label className='block text-sm'>
                  {t('Search channels')}
                  <Input
                    className='mt-1'
                    value={channelSearch}
                    onChange={(event) => setChannelSearch(event.target.value)}
                  />
                </label>
                <fieldset className='max-h-64 space-y-1 overflow-y-auto rounded-md border p-2'>
                  <legend className='px-1 text-sm'>
                    {t('Channels in group')}
                  </legend>
                  {availableChannels.map((channel) => {
                    const checked = selectedChannels.includes(channel.id)
                    return (
                      <label
                        key={channel.id}
                        className='hover:bg-muted/40 flex cursor-pointer items-start gap-2 rounded px-2 py-1.5 text-sm'
                      >
                        <input
                          type='checkbox'
                          checked={checked}
                          onChange={() =>
                            setSelectedChannels(
                              checked
                                ? selectedChannels.filter(
                                    (id) => id !== channel.id
                                  )
                                : [...selectedChannels, channel.id]
                            )
                          }
                        />
                        <span>
                          <span className='font-medium'>{channel.name}</span>
                          <span className='text-muted-foreground ml-2 text-xs'>
                            {channel.models.join(', ')}
                          </span>
                        </span>
                      </label>
                    )
                  })}
                  {availableChannels.length === 0 ? (
                    <p className='text-muted-foreground p-2 text-sm'>
                      {t('No channels match the search.')}
                    </p>
                  ) : null}
                </fieldset>
                <p className='text-muted-foreground text-xs'>
                  {t('Selected channels')}: {selectedChannels.length}
                </p>
              </div>
              <div className='mt-4 space-y-3'>
                {poolGroups.map((group) => (
                  <article key={group.id} className='rounded-md border p-3'>
                    <div className='flex items-center justify-between gap-3'>
                      <div>
                        <h3 className='font-medium'>
                          {group.name}{' '}
                          <span className='text-muted-foreground'>
                            ({group.id})
                          </span>
                        </h3>
                      </div>
                      <div className='flex gap-2'>
                        <Button
                          variant='outline'
                          onClick={() => {
                            setGroupId(group.id)
                            setGroupName(group.name)
                            setSelectedChannels(group.channel_order)
                          }}
                        >
                          {t('Edit')}
                        </Button>
                        <Button
                          variant='destructive'
                          onClick={() => setDeleting(group)}
                        >
                          {t('Delete')}
                        </Button>
                      </div>
                    </div>
                    <p className='text-muted-foreground mt-2 text-sm'>
                      {t('Models')}:{' '}
                      {[
                        ...new Set(
                          group.channel_order.flatMap(
                            (id) =>
                              data.channels.find((channel) => channel.id === id)
                                ?.models ?? []
                          )
                        ),
                      ].join(', ') || t('No models listed')}
                    </p>
                    <Reorder.Group
                      axis='y'
                      values={group.channel_order}
                      onReorder={(ids) => reorderPool(group.id, ids)}
                      className='mt-2 flex flex-col gap-2'
                    >
                      {group.channel_order.map((id, index) => {
                        const channel = data.channels.find(
                          (item) => item.id === id
                        )
                        const label = channel?.name ?? String(id)
                        return (
                          <ChannelOrderRow
                            key={id}
                            id={id}
                            channel={channel}
                            label={label}
                            index={index}
                            count={group.channel_order.length}
                            weight={group.channel_weights?.[id]}
                            onWeightChange={(w) =>
                              updateChannelWeight(group.id, id, w)
                            }
                            onMove={(direction) =>
                              reorderPool(
                                group.id,
                                moveItem(group.channel_order, index, direction)
                              )
                            }
                          />
                        )
                      })}
                    </Reorder.Group>
                  </article>
                ))}
              </div>
              <div className='mt-4 flex justify-end'>
                <Button onClick={savePools} disabled={mutation.isPending}>
                  {mutation.isPending ? t('Saving...') : t('Save changes')}
                </Button>
              </div>
            </section>
          ) : null}
          {showPricing ? (
            <section className='rounded-lg border p-4'>
              <h2 className='font-semibold'>{t('Pricing group priority')}</h2>
              <p className='text-muted-foreground my-3 text-sm'>
                {t(
                  'Only checked pricing groups participate. Channels without a matching selected group are skipped.'
                )}
              </p>
              <fieldset className='mb-4 space-y-2'>
                <legend className='text-sm font-medium'>
                  {t('Available pricing groups')}
                </legend>
                {(data.pricing_group_options ?? []).map((group) => (
                  <label
                    key={group.id}
                    className='flex items-center gap-2 rounded-md border p-2 text-sm'
                  >
                    <input
                      type='checkbox'
                      checked={pricingOrder.includes(group.id)}
                      onChange={() =>
                        setPricingDraft(
                          pricingOrder.includes(group.id)
                            ? pricingOrder.filter((id) => id !== group.id)
                            : [...pricingOrder, group.id]
                        )
                      }
                    />
                    <span>
                      {group.name} ({group.id})
                    </span>
                    <span className='text-muted-foreground ml-auto text-xs'>
                      {t('Ratio')}: {group.ratio}
                    </span>
                  </label>
                ))}
              </fieldset>
              <h3 className='mb-2 text-sm font-medium'>
                {t('Enabled pricing groups, highest first')}
              </h3>
              <Reorder.Group
                axis='y'
                values={pricingOrder}
                onReorder={setPricingDraft}
                className='flex flex-col gap-2'
              >
                {pricingOrder.map((groupID, index) => {
                  const group = (data.pricing_group_options ?? []).find(
                    (item) => item.id === groupID
                  )
                  return (
                    <Reorder.Item
                      key={groupID}
                      value={groupID}
                      className='flex items-center gap-2 rounded-md border p-2'
                    >
                      <span className='min-w-0 flex-1'>
                        {index + 1}. {group?.name ?? groupID} ({groupID})
                      </span>
                      <Button
                        type='button'
                        variant='ghost'
                        size='icon-sm'
                        disabled={index === 0}
                        aria-label={t('Move pricing group {{group}} up', {
                          group: groupID,
                        })}
                        onClick={() =>
                          setPricingDraft(moveItem(pricingOrder, index, 'up'))
                        }
                      >
                        ↑
                      </Button>
                      <Button
                        type='button'
                        variant='ghost'
                        size='icon-sm'
                        disabled={index === pricingOrder.length - 1}
                        aria-label={t('Move pricing group {{group}} down', {
                          group: groupID,
                        })}
                        onClick={() =>
                          setPricingDraft(moveItem(pricingOrder, index, 'down'))
                        }
                      >
                        ↓
                      </Button>
                    </Reorder.Item>
                  )
                })}
              </Reorder.Group>
              {pricingOrder.length === 0 ? (
                <p className='text-muted-foreground mt-3 text-sm'>
                  {t(
                    'No pricing groups selected: intelligent routing has no eligible channels.'
                  )}
                </p>
              ) : null}
              <div className='mt-4 flex justify-end'>
                <Button onClick={savePricing} disabled={mutation.isPending}>
                  {mutation.isPending ? t('Saving...') : t('Save changes')}
                </Button>
              </div>
            </section>
          ) : null}
          <ConfirmDialog
            open={!!deleting}
            onOpenChange={(open) => !open && setDeleting(null)}
            title={t('Delete resource pool group?')}
            desc={t(
              'This group will be removed from the pending configuration. Save changes to apply it.'
            )}
            destructive
            confirmText={t('Delete')}
            handleConfirm={removeGroup}
          />
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
