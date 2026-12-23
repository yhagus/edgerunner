import type { Schemas } from '~/api/api-client'

type RepositoryView = Schemas['TrackedRepositoryView']

/** The generated type does not say which fields are null until there is something to tell. */
export type TrackedRepository = Omit<
  RepositoryView,
  'syncError' | 'lastSyncedAt' | 'lastSyncStartedAt'
> & {
  syncError: RepositoryView['syncError'] | null
  lastSyncedAt: string | null
  lastSyncStartedAt: string | null
}

/** Whether a sync waits or runs, so that the repository is about to change. */
export function isSyncing({ syncStatus }: Pick<TrackedRepository, 'syncStatus'>): boolean {
  return syncStatus === 'queued' || syncStatus === 'syncing'
}

interface SyncProblem {
  title: string
  /** What the user can do about it. */
  advice: string
}

/** Wording for the codes of `syncError`, see api/project/v1/tracked_repository.proto. */
const syncProblems: Record<string, SyncProblem> = {
  AUTHENTICATION_FAILED: {
    title: 'The remote refused access',
    advice:
      'A private repository needs a Git Credential. If one is chosen, its token or key may have expired or may not read this repository: replace the secret under Git Credentials, then sync again.',
  },
  REPOSITORY_NOT_FOUND: {
    title: 'There is no repository at this address',
    advice:
      'Check the remote URL. Many Git hosts also answer this when the Git Credential may not see the repository.',
  },
  REPOSITORY_EMPTY: {
    title: 'The remote repository has no commits yet',
    advice: 'Push a first commit, then sync again.',
  },
  REMOTE_UNREACHABLE: {
    title: 'The remote could not be reached',
    advice:
      'Check the host in the remote URL, and that the network of this platform can reach it. The next scheduled sync tries again.',
  },
  REMOTE_FORBIDDEN: {
    title: 'The remote is on an address that this platform does not connect to',
    advice:
      'Loopback, link-local and cloud metadata addresses are blocked. Use the address that the Git host has on your network.',
  },
  REMOTE_FAILED: {
    title: 'The remote did not answer as a Git server',
    advice:
      'Check that the remote URL is the one to clone from, and not the address of a web page. Otherwise sync again later.',
  },
  CERTIFICATE_UNTRUSTED: {
    title: 'The TLS certificate of the remote is not trusted',
    advice:
      'If your Git host uses a private certificate authority, ask whoever runs this platform to add it to the file named in GIT_CA_FILE.',
  },
  SSH_HOST_KEY_CHANGED: {
    title: 'The SSH host presented another key than before',
    advice:
      'Someone may be intercepting the connection, so nothing was fetched. Ask the operator of the Git host whether its key changed. If it did, delete this Tracked Repository and register it again. A platform with a file of trusted hosts (GIT_SSH_KNOWN_HOSTS) needs the new key there instead.',
  },
  SSH_HOST_UNKNOWN: {
    title: 'The SSH host is not among the trusted hosts',
    advice:
      'Ask whoever runs this platform to add the key of the Git host to the file named in GIT_SSH_KNOWN_HOSTS.',
  },
  TIMED_OUT: {
    title: 'The sync took too long and was stopped',
    advice:
      'Sync again. If a large repository never finishes, ask whoever runs this platform to raise GIT_SYNC_TIMEOUT.',
  },
  INTERNAL: {
    title: 'The sync failed inside the platform',
    advice:
      'Sync again. If it keeps failing, ask whoever runs this platform to look at the server logs.',
  },
}

/** Explains a failed sync. The API's own message covers a code that is new. */
export function describeSyncError({ code, message }: RepositoryView['syncError']): SyncProblem {
  return syncProblems[code] ?? { title: message, advice: 'Sync again, or check the remote URL.' }
}
