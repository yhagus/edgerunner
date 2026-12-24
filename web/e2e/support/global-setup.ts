import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { request } from '@playwright/test'
import { createAccount, logIn, roleAccounts } from './accounts'
import { removeStartedContainers, startContainer } from './containers'
import { commandEnvironment, startControlPlane } from './control-plane'
import type { Settings } from './control-plane'
import { publishPlatform, redisDatabases, templateDatabase } from './platform'
import { repositoryRoot, run, webDirectory } from './run'
import { recordSampleRun } from './sample-run'

const databaseUser = 'e2e'
const databasePassword = 'e2e-only-database-password'
const unlimited = '1000000/1m'

/** Builds everything at once, then prepares the database that workers clone. */
export default async function globalSetup() {
  const binaryDirectory = mkdtempSync(join(tmpdir(), 'qa-web-agent-e2e-'))
  const cleanUp = () => {
    removeStartedContainers()
    rmSync(binaryDirectory, { recursive: true, force: true })
  }
  // Covers a failed setup and Ctrl+C, when Playwright skips the teardown.
  process.once('exit', cleanUp)

  const sampleRunDirectory = join(binaryDirectory, 'sample-run')
  const [postgres, redis] = await Promise.all([
    startPostgres(),
    startRedis(),
    run('go', ['build', '-o', binaryDirectory, './cmd/...'], { cwd: repositoryRoot }),
    run('bun', ['run', 'build'], { cwd: webDirectory }),
    recordSampleRun(sampleRunDirectory),
  ])
  const settings = baseSettings(postgres.address, redis.address)
  await run('docker', ['exec', postgres.id, 'createdb', '-U', databaseUser, templateDatabase])
  await prepareTemplate(binaryDirectory, { ...settings, DB_NAME: templateDatabase })
  publishPlatform({ binaryDirectory, postgresId: postgres.id, sampleRunDirectory, settings })

  return cleanUp
}

function startPostgres() {
  return startContainer({
    image: 'postgres:16-alpine',
    port: 5432,
    flags: [
      '--env',
      `POSTGRES_USER=${databaseUser}`,
      '--env',
      `POSTGRES_PASSWORD=${databasePassword}`,
    ],
    // The data is thrown away, so nothing has to survive a crash.
    command: ['-c', 'fsync=off', '-c', 'max_connections=300'],
    // Over TCP: the image first runs a private server on the Unix socket.
    readyCheck: ['pg_isready', '-h', '127.0.0.1', '-U', databaseUser],
  })
}

function startRedis() {
  return startContainer({
    image: 'redis:7-alpine',
    port: 6379,
    command: ['redis-server', '--save', '', '--databases', String(redisDatabases)],
    readyCheck: ['redis-cli', 'ping'],
  })
}

/** Mirrors baseEnv in tests/support/platform.go. */
function baseSettings(postgresAddress: string, redisAddress: string): Settings {
  return {
    APP_ENV: 'test',
    HTTP_ADDR: '127.0.0.1:0',
    GRPC_ADDR: '127.0.0.1:0',
    LOG_LEVEL: 'info',
    DB_ADDR: postgresAddress,
    DB_USER: databaseUser,
    DB_PASSWORD: databasePassword,
    DB_SSLMODE: 'disable',
    REDIS_ADDR: redisAddress,
    JWT_SECRET: 'e2e-only-jwt-secret-with-32-characters',
    OUTBOX_ENCRYPTION_KEY: '0b5e8f3d7a1c4926e0d3b6f98a2c5d71e4f7082b3c6d9a0f1e2d4c5b6a798807',
    SECRETS_ENCRYPTION_KEY: 'c2d49be1705f8a3692e7d0c4b5f61a38d9e2074f8c1b6a53e0d7f4928b3a5c16',
    SEED_ADMIN_EMAIL: roleAccounts.admin.email,
    SEED_ADMIN_PASSWORD: roleAccounts.admin.password,
    SMTP_ADDR: '127.0.0.1:1', // Nothing listens: mail stays in the outbox.
    // All tests share one client address.
    THROTTLE_LIMIT: '1000000',
    AUTH_THROTTLE_REGISTER: unlimited,
    AUTH_THROTTLE_LOGIN: unlimited,
    AUTH_THROTTLE_MAIL: unlimited,
    AUTH_THROTTLE_RESET: unlimited,
  }
}

async function prepareTemplate(binaryDirectory: string, settings: Settings) {
  const options = { cwd: repositoryRoot, env: commandEnvironment(settings) }
  await run(join(binaryDirectory, 'migrate'), ['up'], options)
  await run(join(binaryDirectory, 'seed'), [], options)

  const controlPlane = await startControlPlane(binaryDirectory, settings)
  const baseURL = `http://${controlPlane.address}`
  const { accessToken } = await logIn(await request.newContext({ baseURL }), roleAccounts.admin)
  const extraHTTPHeaders = { Authorization: `Bearer ${accessToken}` }
  const adminApi = await request.newContext({ baseURL, extraHTTPHeaders })
  await createAccount(adminApi, roleAccounts.qa_engineer, 'qa_engineer')
  await createAccount(adminApi, roleAccounts.viewer, 'viewer')
  // PostgreSQL refuses to clone a database that has connections.
  await controlPlane.stop()
}
