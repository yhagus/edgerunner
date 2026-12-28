import { sharedPlatform } from './platform'
import { run } from './run'

/** The database of the current Playwright worker, also known as `stack.database`. */
export function workerDatabase(): string {
  return `e2e_${process.env.TEST_WORKER_INDEX}`
}

/**
 * Changes what the API offers no way to change yet, or never will. Returns the
 * command tag of PostgreSQL, such as `UPDATE 1`.
 */
export async function changeDatabase(database: string, statement: string): Promise<string> {
  const { postgresId, settings } = sharedPlatform()
  const psql = ['exec', postgresId, 'psql', '-U', settings.DB_USER ?? '', '-d', database]
  return run('docker', [...psql, '-v', 'ON_ERROR_STOP=1', '-c', statement])
}
