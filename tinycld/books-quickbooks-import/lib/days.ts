const DAY_PATTERN = /^(\d{4})-(\d{2})-(\d{2})$/

// A real day as YYYY-MM-DD: the month has the day (no 2026-02-30), and the year is
// 1900 or later, as the Starting date of the spec requires.
export function isRealDay(text: string): boolean {
    const match = DAY_PATTERN.exec(text)
    if (!match) return false
    const [, yearText, monthText, dayText] = match
    const year = Number(yearText)
    const month = Number(monthText)
    const day = Number(dayText)
    if (year < 1900 || month < 1 || month > 12 || day < 1) return false
    // Day 0 of the next month is the last day of this one, in UTC so no time zone moves it.
    const daysInMonth = new Date(Date.UTC(year, month, 0)).getUTCDate()
    return day <= daysInMonth
}
