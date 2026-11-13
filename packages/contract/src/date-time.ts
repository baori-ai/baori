const datePattern = /^(\d\d\d\d)-(\d\d)-(\d\d)$/
const timePattern = /^(\d\d):(\d\d):(\d\d(?:\.\d+)?)(?:[zZ]|([+-])(\d\d)(?::?(\d\d))?)$/
const separator = /[tT\s]/
const daysIn = [0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]

const number = (text: string | undefined): number => (text === undefined ? 0 : Number(text))

const isLeapYear = (year: number): boolean =>
  year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0)

function isDate(text: string): boolean {
  const match = datePattern.exec(text)
  if (match === null) return false
  const [year, month, day] = [number(match[1]), number(match[2]), number(match[3])]
  if (month < 1 || month > 12 || day < 1) return false
  const days = month === 2 && isLeapYear(year) ? 29 : (daysIn[month] ?? 0)
  return day <= days
}

function isLeapSecond(hour: number, minute: number, second: number): boolean {
  const utcHour = minute < 0 ? hour - 1 : hour
  return (utcHour === 23 || utcHour === -1) && (minute === 59 || minute === -1) && second < 61
}

function isTime(text: string): boolean {
  const match = timePattern.exec(text)
  if (match === null) return false
  const [hour, minute, second] = [number(match[1]), number(match[2]), number(match[3])]
  const [zoneHour, zoneMinute] = [number(match[5]), number(match[6])]
  if (zoneHour > 23 || zoneMinute > 59) return false
  if (hour <= 23 && minute <= 59 && second < 60) return true
  const sign = match[4] === '-' ? -1 : 1
  return isLeapSecond(hour - zoneHour * sign, minute - zoneMinute * sign, second)
}

export function isDateTime(text: string): boolean {
  const parts = text.split(separator)
  if (parts.length !== 2) return false
  const [date = '', time = ''] = parts
  return isDate(date) && isTime(time)
}
