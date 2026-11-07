/**
 * A decimal amount of US dollars as the pool gives it (usage at the
 * operator's prices), for people: always with cents, and with smaller
 * fractions where there are any. Exact: the digits only move.
 */
export function usd(amount: string): string {
  const m = /^(\d+)(?:\.(\d+))?$/.exec(amount);
  if (m === null) {
    return amount;
  }
  const fraction = (m[2] ?? '').replace(/0+$/, '').padEnd(2, '0');
  return `$${m[1]!}.${fraction}`;
}
