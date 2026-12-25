/** Changes the filters that the address of the page holds, see `queryChanger`. */
export function useQueryChanges() {
  const route = useRoute()
  const router = useRouter()
  return queryChanger(
    () => route.query,
    (query) => router.replace({ query }),
  )
}
