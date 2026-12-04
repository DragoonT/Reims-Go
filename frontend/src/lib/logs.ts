import { LogEntry } from '../types'

type LogLevel = 'info' | 'warn' | 'error'

export interface LogLine extends LogEntry {
  id: number
  level: LogLevel
}

const MAX_LOG_LINES = 2000

// Progress no longer reaches the log: the backend turns it into tasks
// (tasks.go, "reims:task"). Levels are still guessed from the text until the
// backend tags them explicitly.
const ERROR_RE = /\b(error|failed|fatal|panic)\b/i
const WARN_RE = /\bwarn(ing)?\b/i

let nextId = 1

function classify(entry: LogEntry): LogLine {
  const ts = typeof entry?.ts === 'string' ? entry.ts : ''
  const source = typeof entry?.source === 'string' ? entry.source : ''
  const line = typeof entry?.line === 'string' ? entry.line : String(entry?.line ?? '')
  const level: LogLevel = ERROR_RE.test(line) ? 'error' : WARN_RE.test(line) ? 'warn' : 'info'
  return { ts, source, line, id: nextId++, level }
}

export function appendLog(prev: LogLine[], entry: LogEntry): LogLine[] {
  const next = [...prev, classify(entry)]
  return next.length > MAX_LOG_LINES ? next.slice(next.length - MAX_LOG_LINES) : next
}
