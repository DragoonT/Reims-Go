import React, { useEffect, useRef, useState } from 'react'
import { I18nKey, t } from '../../i18n'
import { createKeymapRequests, keymapPresetUpdate, keymapUpdate, type KeymapState } from '../../lib/vmKeymap'
import { Locale, VMKeymapGuestModifier, VMKeymapHostModifier, VMKeymapPreset } from '../../types'
import { PopupSelect, Segmented, SetGroup, SetRow, Switch } from '../../ui/settings'
import { api } from '../../wails'

/** The VM's modifier key mapping, refreshed while shown. */
export function useKeymap(vm: string, running: boolean, shown: boolean) {
  const activeVMNameRef = useRef(vm)
  activeVMNameRef.current = vm
  const [{ keymap, error: keymapErr, busy: keymapBusy }, setKeymapState] = useState<KeymapState>({ keymap: null, error: '', busy: false })
  const [keymapRequests] = useState(() => createKeymapRequests(api, () => activeVMNameRef.current,
    (patch) => setKeymapState((state) => ({ ...state, ...patch }))))

  useEffect(() => {
    setKeymapState(keymapRequests.initial(vm))
  }, [vm, keymapRequests])

  useEffect(() => {
    if (!shown) return
    const { refresh, stop } = keymapRequests.watch(vm)
    void refresh()
    const timer = window.setInterval(refresh, 3000)
    return () => { stop(); window.clearInterval(timer) }
  }, [shown, vm, running, keymapRequests])

  return { keymap, keymapErr, keymapBusy, write: keymapRequests.write }
}

export const KeymapSection: React.FC<{ locale: Locale; vm: string; state: ReturnType<typeof useKeymap> }> = ({ locale, vm, state }) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const { keymap, keymapErr, keymapBusy, write } = state
  return (
    <SetGroup title={tr('keymapGroupTitle')} note={tr('keymapGroupNote')}>
      {keymapErr && <div className="notice notice-error" role="alert">{keymapErr}</div>}
      {keymap && <>
        <SetRow title={tr('keymapPresetTitle')} disabled={keymapBusy}
          desc={keymap.preset === 'off' && !keymap.capture_host_shortcuts ? undefined
            : !keymap.input_service_available ? tr('keymapInputServiceRequired')
            : !keymap.running ? tr('keymapStopped')
            : keymap.needs_guest_tools && !keymap.guest_connected ? tr('keymapWaiting')
            : keymap.needs_guest_tools && (keymap.guest_agent_version ?? 0) < keymap.required_agent_version
              ? tr('keymapUpgrade', { version: keymap.required_agent_version })
              : keymap.needs_guest_tools && !keymap.guest_keymap_active ? tr('keymapPending')
              : tr(keymap.hook_active ? 'keymapRunning' : 'keymapInactive')}
          control={<Segmented<VMKeymapPreset> label={tr('keymapPresetTitle')} value={keymap.preset}
            options={[{ value: 'off', label: tr('keymapPresetOff') }, { value: 'win_to_cmd', label: tr('keymapPresetWinToCmd') }, { value: 'swap_alt_win', label: tr('keymapPresetSwapAltWin') }, { value: 'custom', label: tr('keymapPresetCustom') }]}
            onChange={(preset) => {
              const request = keymapPresetUpdate(keymap, preset)
              if (request) void write(vm, request)
            }} />}
        />
        <SetRow title={tr('keymapCaptureHostShortcutsTitle')} desc={tr('keymapCaptureHostShortcutsDesc')} disabled={keymapBusy}
          control={<Switch label={tr('keymapCaptureHostShortcutsTitle')} checked={keymap.capture_host_shortcuts}
            onChange={(capture_host_shortcuts) => { void write(vm, keymapUpdate(keymap, { capture_host_shortcuts })) }} />}
        />
        {keymap.preset === 'custom' && ([
          ['lwin', 'keymapHostLwin'],
          ['rwin', 'keymapHostRwin'],
          ['lalt', 'keymapHostLalt'],
          ['ralt', 'keymapHostRalt'],
          ['lctrl', 'keymapHostLctrl'],
          ['rctrl', 'keymapHostRctrl'],
          ['capslock', 'keymapHostCapslock'],
        ] as const satisfies readonly (readonly [VMKeymapHostModifier, I18nKey])[]).map(([modifier, label]) => (
          <SetRow key={modifier} title={tr(label)} disabled={keymapBusy}
            control={<PopupSelect<VMKeymapGuestModifier> label={tr(label)} value={keymap.bindings[modifier] ?? 'default'}
              options={[
                { value: 'default', label: tr('keymapGuestDefault') },
                { value: 'lcmd', label: tr('keymapGuestLcmd') },
                { value: 'rcmd', label: tr('keymapGuestRcmd') },
                { value: 'lopt', label: tr('keymapGuestLopt') },
                { value: 'ropt', label: tr('keymapGuestRopt') },
                { value: 'lctrl', label: tr('keymapGuestLctrl') },
                { value: 'rctrl', label: tr('keymapGuestRctrl') },
                { value: 'esc', label: tr('keymapGuestEsc') },
                { value: 'disabled', label: tr('keymapGuestDisabled') },
              ]}
              onChange={(target) => { void write(vm, keymapUpdate(keymap, { bindings: { [modifier]: target } })) }} />}
          />
        ))}
      </>}
    </SetGroup>
  )
}
