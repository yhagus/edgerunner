import type { ChatActivityEvent, ChatEvent, ChatTurnEvent } from './chat-event'
import { turnProgress, withActivity } from './chat-turn'
import type { ChatTurn } from './chat-turn'

/**
 * The turns of a Chat Thread, put together from records of the API and live
 * events, which overlap and can overtake each other.
 */
export interface TurnHistory {
  /** Loaded turns, oldest first. */
  turns: readonly ChatTurn[]
  /**
   * Turns whose record has to be loaded, by ID, with the events that cannot be
   * applied before.
   */
  awaited: ReadonlyMap<string, readonly ChatActivityEvent[]>
}

export const emptyHistory: TurnHistory = { turns: [], awaited: new Map() }

/** Adds records that the API returned. They can be older than what is known already. */
export function mergeTurns(history: TurnHistory, records: readonly ChatTurn[]): TurnHistory {
  const byId = new Map(history.turns.map((turn) => [turn.id, turn]))
  const awaited = new Map(history.awaited)
  for (const record of records) {
    const events = awaited.get(record.id) ?? []
    awaited.delete(record.id)
    byId.set(record.id, events.reduce(withNewActivity, newest(byId.get(record.id), record)))
  }
  const turns = [...byId.values()].toSorted((a, b) => a.number - b.number)
  return { turns, awaited }
}

export function removeTurn({ turns, awaited }: TurnHistory, id: string): TurnHistory {
  const others = new Map(awaited)
  others.delete(id)
  return { turns: turns.filter((turn) => turn.id !== id), awaited: others }
}

/** Applies a live event. Afterwards the records of all `awaited` turns have to be loaded. */
export function applyChatEvent(history: TurnHistory, event: ChatEvent): TurnHistory {
  switch (event.type) {
    case 'thread':
    case 'preview':
    case 'takeover':
    case 'deleted':
      return history
    case 'turn':
      return applyStatus(history, event)
    default:
      return applyActivity(history, event)
  }
}

function applyStatus(history: TurnHistory, event: ChatTurnEvent): TurnHistory {
  const { turnId, number, status, waitingForRunnerSince } = event
  const known = history.turns.find(({ id }) => id === turnId)
  if (known && status === 'queued' && waitingForRunnerSince) {
    const turns = history.turns.map((turn) =>
      turn === known ? { ...known, waitingForRunnerSince } : turn,
    )
    return { ...history, turns }
  }
  const isNews = known
    ? turnProgress(status) > turnProgress(known.status)
    : number > (history.turns.at(-1)?.number ?? 0)
  return isNews ? awaitTurn(history, turnId) : history
}

function applyActivity(history: TurnHistory, event: ChatActivityEvent): TurnHistory {
  const { turnId, seq } = event
  const turn = history.turns.find(({ id }) => id === turnId)
  if (!turn) {
    // The start of every new turn is announced. This one is older than the loaded ones.
    return history.awaited.has(turnId) ? awaitTurn(history, turnId, event) : history
  }
  if (seq > turn.itemsSeq + 1) return awaitTurn(history, turnId, event)

  const changed = withNewActivity(turn, event)
  if (changed === turn) return history
  const turns = history.turns.map((other) => (other === turn ? changed : other))
  // The API names the folders only after the event that says the turn runs.
  const lacksFolders = turn.repositories.some(({ folder }) => !folder)
  return lacksFolders ? awaitTurn({ ...history, turns }, turnId) : { ...history, turns }
}

/** Marks a turn whose record has to be loaded, with an event that waits for it. */
export function awaitTurn(
  { turns, awaited }: TurnHistory,
  id: string,
  ...events: ChatActivityEvent[]
): TurnHistory {
  return { turns, awaited: new Map(awaited).set(id, [...(awaited.get(id) ?? []), ...events]) }
}

function withNewActivity(turn: ChatTurn, event: ChatActivityEvent): ChatTurn {
  return event.seq > turn.itemsSeq ? withActivity(turn, event) : turn
}

function newest(known: ChatTurn | undefined, record: ChatTurn): ChatTurn {
  if (!known) return record
  const latest = turnProgress(record.status) < turnProgress(known.status) ? known : record
  const { items, itemsSeq } = record.itemsSeq < known.itemsSeq ? known : record
  // Answers that were on their way when the wait began do not have it.
  const waitingForRunnerSince = latest.waitingForRunnerSince ?? known.waitingForRunnerSince
  return { ...latest, items, itemsSeq, waitingForRunnerSince }
}
