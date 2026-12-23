import * as v from 'valibot'
import type { Schemas } from '~/api/api-client'

export type EnvironmentSecret = Schemas['EnvironmentSecretView']

// The API's limits, see api/project/v1/environment_secret.proto.
const keyLength = 100
const valueKibibytes = 16

// The API refuses these names for keys, because they change how the test
// process runs or what it reveals. Copied from internal/biz/environment_secret.go
// to explain them up front. The API still checks, so a name missing here only
// gets its explanation later.

/** Key names that are not allowed. */
export const reservedKeyNames: string[] = [
  'PATH HOME USER LOGNAME SHELL HOSTNAME PWD OLDPWD TMPDIR TMP TEMP TERM TZ LANG LANGUAGE',
  'IFS ENV GCONV_PATH GLIBC_TUNABLES LOCPATH NLSPATH HOSTALIASES RES_OPTIONS',
  'HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY SSLKEYLOGFILE DISPLAY WAYLAND_DISPLAY XAUTHORITY',
  'CI DEBUG NO_COLOR FORCE_COLOR INIT_CWD TEST_WORKER_INDEX TEST_PARALLEL_INDEX JEST_WORKER_ID',
  'BASE_URL WEB_BASE_URL API_BASE_URL CLAUDECODE',
].flatMap((names) => names.split(' '))

/** Beginnings of key names that are not allowed. */
export const reservedKeyPrefixes: string[] = [
  'LD_ DYLD_ LC_ MALLOC_ BASH_ XDG_ DBUS_ GTK_ FONTCONFIG_',
  'SSL_ OPENSSL_ NODE_ NPM_ UV_ BABEL_ BROWSERSLIST DOTENV_ DEBUG_',
  'PLAYWRIGHT_ PW_ PWDEBUG PWTEST_ PWMCP_ SELENIUM_ CHROME_ CHROMIUM_',
  'EDGERUNNER_ RUNNER_ ANTHROPIC_ CLAUDE_',
].flatMap((prefixes) => prefixes.split(' '))

function reservedPrefixOf(key: string): string | undefined {
  return reservedKeyPrefixes.find((prefix) => key.startsWith(prefix))
}

function isReserved(key: string): boolean {
  return reservedKeyNames.includes(key) || reservedPrefixOf(key) !== undefined
}

function describeReservedKey(key: string): string {
  const prefix = reservedPrefixOf(key)
  const reason = prefix
    ? `Names starting with ${prefix} belong to the platform or the test process`
    : `The platform or the test process uses ${key} itself`
  return `${reason}. Try QA_${key}`
}

const secretKeySchema = v.pipe(
  v.string(),
  v.trim(),
  v.nonEmpty('Enter a key name'),
  v.regex(/^[A-Z][A-Z0-9_]*$/, 'Use upper-case letters, digits and _, starting with a letter'),
  v.maxLength(keyLength, `Use at most ${keyLength} characters`),
  v.check(
    (key) => !isReserved(key),
    ({ input }) => describeReservedKey(input),
  ),
)

// Not trimmed: the API keeps a value exactly as sent.
const secretValueSchema = v.pipe(
  v.string(),
  v.nonEmpty('Enter a value'),
  v.maxBytes(valueKibibytes * 1024, `Use at most ${valueKibibytes} KiB`),
)

/** Checks a new Environment Secret. */
export const newSecretSchema = v.object({ key: secretKeySchema, value: secretValueSchema })

/** Checks a new value for an Environment Secret whose key stays as it is. */
export const secretRotationSchema = v.object({ key: v.string(), value: secretValueSchema })

export type EnvironmentSecretInput = v.InferOutput<typeof newSecretSchema>
