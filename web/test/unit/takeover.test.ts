import { describe, expect, it } from 'vitest'
import { keysymsOf } from '~/utils/takeover'

describe('keysymsOf', () => {
  it('types Latin text, other characters and line breaks', () => {
    expect(keysymsOf('aé')).toEqual([0x61, 0xe9])
    expect(keysymsOf('€😀')).toEqual([0x010020ac, 0x0101f600])
    expect(keysymsOf('1\r\n2\t')).toEqual([0x31, 0xff0d, 0x32, 0xff09])
  })
})
