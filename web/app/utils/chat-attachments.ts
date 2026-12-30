const textExtension =
  /\.(txt|md|csv|tsv|log|json|xml|ya?ml|html|css|js|ts|sql|py|go|vue|jsx|tsx|java|sh|feature)$/i
const binaryExtension = /\.(png|jpe?g|gif|pdf|docx|xlsx)$/i

export function attachmentProblem(files: File[]): string | undefined {
  if (files.length > 5) return 'Attach up to 5 files.'
  let total = 0
  let text = 0
  for (const file of files) {
    if (!file.size) return `${file.name} is empty.`
    total += file.size
    if (textExtension.test(file.name)) text += file.size
    else if (!binaryExtension.test(file.name))
      return 'Choose a PNG, JPEG, GIF, PDF, DOCX, XLSX or text file such as CSV, JSON or a log.'
  }
  if (total > 2 * 1024 * 1024) return 'Attachments must total 2 MiB or less.'
  if (text > 128 * 1024) return 'Text files must total 128 KiB or less.'
}

export async function encodeAttachment(file: File) {
  const data = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.addEventListener('load', () => {
      const result = String(reader.result)
      resolve(result.slice(result.indexOf(',') + 1))
    })
    reader.addEventListener('error', () => reject(reader.error))
    reader.readAsDataURL(file)
  })
  return { name: file.name, data }
}
