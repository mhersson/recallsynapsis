import { add, period } from './dates.ts'

test('a period is written as one day, within a month and across two', () => {
  expect(period('2026-11-28', '2026-11-28')).toBe('Sat 28 Nov')
  expect(period('2026-11-28', '2026-11-29')).toBe('Sat-Sun 28-29 Nov')
  expect(period('2026-11-30', '2026-12-06')).toBe('Mon-Sun 30 Nov-6 Dec')
  expect(period('2026-12-28', '2027-01-03')).toBe('Mon-Sun 28 Dec-3 Jan')
})

test('dates are counted as plain days, across a month, a year and a change of the clock', () => {
  expect(add('2026-11-30', 1)).toBe('2026-12-01')
  expect(add('2026-12-31', 1)).toBe('2027-01-01')
  expect(add('2026-03-29', -1)).toBe('2026-03-28')
  expect(add('2026-10-25', 1)).toBe('2026-10-26')
})
