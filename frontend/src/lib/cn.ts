import { clsx } from 'clsx';
import type { ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

/** Joins class names and lets the last Tailwind utility win, so callers can override variants. */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
