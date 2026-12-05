import type { VMKeymapPreset, VMKeymapStatus, VMKeymapUpdate } from '../types'
import { createVMSettingRequests } from './vmSettingRequests'

type KeymapAPI = {
  GetVMKeymap(name: string): Promise<VMKeymapStatus>
  SetVMKeymap(name: string, request: VMKeymapUpdate): Promise<VMKeymapStatus>
}

export type KeymapState = { keymap: VMKeymapStatus | null; error: string; busy: boolean }

type KeymapStatusKey =
  | 'keymapInputServiceRequired'
  | 'keymapStopped'
  | 'keymapWaiting'
  | 'keymapUpgrade'
  | 'keymapPending'
  | 'keymapRunning'
  | 'keymapInactive'

type KeymapStatusHint = { key: KeymapStatusKey; vars?: { version: number } }

const ALL_KEYMAP_PRESETS: readonly VMKeymapPreset[] = ['off', 'win_to_cmd', 'swap_alt_win', 'custom']
const MODERN_KEYMAP_PRESETS: readonly VMKeymapPreset[] = ['off', 'swap_alt_win', 'custom']

export function visibleKeymapPresets(preset: VMKeymapPreset, captureSupported: boolean): readonly VMKeymapPreset[] {
  if (!captureSupported && preset !== 'win_to_cmd') return MODERN_KEYMAP_PRESETS
  return ALL_KEYMAP_PRESETS
}

export function keymapStatusHint(keymap: VMKeymapStatus): KeymapStatusHint | null {
  if (keymap.preset === 'off' && !keymap.capture_host_shortcuts) return null
  if (!keymap.input_service_available) return { key: 'keymapInputServiceRequired' }
  if (!keymap.running) return { key: 'keymapStopped' }
  if (keymap.needs_guest_tools && !keymap.guest_connected) return { key: 'keymapWaiting' }
  if (keymap.needs_guest_tools && (keymap.guest_agent_version ?? 0) < keymap.required_agent_version) {
    return { key: 'keymapUpgrade', vars: { version: keymap.required_agent_version } }
  }
  if (keymap.needs_guest_tools && !keymap.guest_keymap_active) return { key: 'keymapPending' }
  return { key: keymap.hook_active ? 'keymapRunning' : 'keymapInactive' }
}

type KeymapRequest = Required<VMKeymapUpdate>

export function keymapUpdate(current: VMKeymapStatus, changes: Partial<KeymapRequest>): KeymapRequest {
  const preset = changes.preset ?? current.preset
  const bindings = preset === current.preset || (preset === 'custom' && current.preset !== 'off')
    ? current.bindings
    : {}
  return {
    preset,
    bindings: changes.bindings ? { ...bindings, ...changes.bindings } : bindings,
    capture_host_shortcuts: changes.capture_host_shortcuts ?? current.capture_host_shortcuts,
  }
}

export function keymapPresetUpdate(current: VMKeymapStatus, preset: VMKeymapPreset): KeymapRequest | undefined {
  if (preset === current.preset) return undefined
  return keymapUpdate(current, { preset })
}

export function createKeymapRequests(api: KeymapAPI, activeVM: () => string, update: (patch: Partial<KeymapState>) => void) {
  const requests = createVMSettingRequests<VMKeymapStatus>(activeVM, ({ value, ...patch }) => {
    update(value === undefined ? patch : { ...patch, keymap: value })
  })

  return {
    initial(name: string): KeymapState {
      return { keymap: null, error: '', busy: requests.isWriting(name) }
    },
    watch(name: string) {
      return requests.watch(name, () => api.GetVMKeymap(name))
    },
    write(name: string, request: VMKeymapUpdate) {
      return requests.write(name, () => api.SetVMKeymap(name, request))
    },
  }
}
