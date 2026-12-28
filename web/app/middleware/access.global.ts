/** Enforces what each page declares in `definePageMeta`: `permission` or `signedOutOnly`. */
export default defineNuxtRouteMiddleware(async (to) => {
  if (to.meta.public) return
  const { profile, restore } = useSession()
  const { can } = usePermissions()
  try {
    await restore()
  } catch (error) {
    return abortNavigation(createError({ status: 503, cause: error, fatal: true }))
  }

  if (to.meta.signedOutOnly) return profile.value ? navigateTo('/') : undefined
  if (!profile.value) return navigateTo({ path: '/login', query: { redirect: to.fullPath } })
  if (to.meta.permission && !can(to.meta.permission)) {
    return abortNavigation(createError({ status: 403, message: 'No access', fatal: true }))
  }
})
