export default defineAppConfig({
  ui: {
    colors: { primary: 'blue', neutral: 'zinc' },
    table: {
      slots: { th: 'whitespace-nowrap px-3 py-2 text-xs font-medium text-muted', td: 'px-3 py-2' },
    },
  },
})
