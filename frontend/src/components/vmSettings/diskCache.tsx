import React from 'react'
import { I18nKey, t } from '../../i18n'
import { DiskCache, Locale } from '../../types'
import { Segmented, SetRow } from '../../ui/settings'

interface Props {
  locale: Locale
  value: DiskCache
  dirty: boolean
  disabled?: boolean
  reason?: string
  onReset: () => void
  resetLabel: string
  error?: string
  onChange: (cache: DiskCache) => void
}

export const DiskCacheRow: React.FC<Props> = ({ locale, value, dirty, disabled = false, reason, onReset, resetLabel, error, onChange }) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const desc = value === 'writeback'
    ? tr('diskCacheDescWriteback')
    : value === 'none'
      ? tr('diskCacheDescNone')
      : value === 'unsafe'
        ? tr('diskCacheDescUnsafe')
        : tr('diskCacheDescDefault')

  return (
    <SetRow
      field="disk_cache"
      dirty={dirty}
      disabled={disabled}
      reason={reason}
      onReset={onReset}
      resetLabel={resetLabel}
      error={error}
      title={tr('diskCacheTitle')}
      desc={desc}
      control={
        <Segmented
          label={tr('diskCacheTitle')}
          value={value}
          onChange={onChange}
          options={[
            { value: 'default', label: tr('diskCacheOptionDefault') },
            { value: 'writeback', label: tr('diskCacheOptionWriteback') },
            { value: 'none', label: tr('diskCacheOptionNone') },
            { value: 'unsafe', label: tr('diskCacheOptionUnsafe') },
          ]}
        />
      }
    />
  )
}
