import { Injectable, InjectionToken } from '@angular/core';

export interface Clock {
  now(): Date;
  toISOString(): string;
  parse(value: string): number;
}

export const CLOCK = new InjectionToken<Clock>('Clock');

@Injectable({ providedIn: 'root' })
export class SystemClock implements Clock {
  now(): Date {
    return new Date();
  }

  toISOString(): string {
    return this.now().toISOString();
  }

  parse(value: string): number {
    return Date.parse(value);
  }
}