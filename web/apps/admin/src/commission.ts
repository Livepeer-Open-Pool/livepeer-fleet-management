// The commission: the pool holds it as a fraction of a week's pot, such as
// 0.15, with at most 18 decimals; the operator reads and writes it as a
// percentage, such as 15. Both ways are exact: the digits only move.

/** A fraction such as 0.125 as the percentage 12.5. */
export function fractionToPercent(fraction: string): string {
  const digits = (fraction.split('.')[1] ?? '').padEnd(2, '0');
  const whole = digits.slice(0, 2).replace(/^0(?=\d)/, '');
  const rest = digits.slice(2).replace(/0+$/, '');
  return rest === '' ? whole : `${whole}.${rest}`;
}

/** A percentage below 100, such as 12.5, as the fraction 0.125; undefined for anything else. */
export function percentToFraction(percent: string): string | undefined {
  const m = /^(\d{1,2})(?:\.(\d{1,16}))?$/.exec(percent.trim());
  if (m === null) {
    return undefined;
  }
  const digits = `${m[1]!.padStart(2, '0')}${m[2] ?? ''}`.replace(/0+$/, '');
  return digits === '' ? '0' : `0.${digits}`;
}
