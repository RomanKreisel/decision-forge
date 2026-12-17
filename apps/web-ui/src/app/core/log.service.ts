/* eslint-disable no-console */
/* eslint-disable @typescript-eslint/no-magic-numbers */

import { Injectable, inject } from '@angular/core';
import { CLOCK } from './clock.token';

export enum LogLevel {
  TRACE = 0,
  DEBUG = 1,
  INFO = 2,
  WARN = 3,
  ERROR = 4,
  OFF = 5,
}

export interface Logger {
  trace(message?: unknown, ...optionalParams: unknown[]): void;
  debug(message?: unknown, ...optionalParams: unknown[]): void;
  info(message?: unknown, ...optionalParams: unknown[]): void;
  warn(message?: unknown, ...optionalParams: unknown[]): void;
  error(message?: unknown, ...optionalParams: unknown[]): void;
}

export abstract class LogService implements Logger {
  abstract trace(message?: unknown, ...optionalParams: unknown[]): void;
  abstract debug(message?: unknown, ...optionalParams: unknown[]): void;
  abstract info(message?: unknown, ...optionalParams: unknown[]): void;
  abstract warn(message?: unknown, ...optionalParams: unknown[]): void;
  abstract error(message?: unknown, ...optionalParams: unknown[]): void;
  abstract getInstance(context: string): Logger;
}

@Injectable({ providedIn: 'root' })
export class ConsoleLogService extends LogService {
  minLevel: LogLevel = LogLevel.DEBUG;

  private readonly clock = inject(CLOCK);

  constructor() {
    super();
  }

  private get timestamp(): string {
    return this.clock.toISOString();
  }

  getInstance(context: string): Logger {
    return {
      trace: (message?: unknown, ...optionalParams: unknown[]) =>
        this.trace(`[${context}] ${String(message)}`, ...optionalParams),
      debug: (message?: unknown, ...optionalParams: unknown[]) =>
        this.debug(`[${context}] ${String(message)}`, ...optionalParams),
      info: (message?: unknown, ...optionalParams: unknown[]) =>
        this.info(`[${context}] ${String(message)}`, ...optionalParams),
      warn: (message?: unknown, ...optionalParams: unknown[]) =>
        this.warn(`[${context}] ${String(message)}`, ...optionalParams),
      error: (message?: unknown, ...optionalParams: unknown[]) =>
        this.error(`[${context}] ${String(message)}`, ...optionalParams),
    };
  }

  trace(message?: unknown, ...optionalParams: unknown[]): void {
    if (this.minLevel <= LogLevel.TRACE) {
      console.trace(this.timestamp, message, ...optionalParams);
    }
  }

  debug(message?: unknown, ...optionalParams: unknown[]): void {
    if (this.minLevel <= LogLevel.DEBUG) {
      console.debug(this.timestamp, message, ...optionalParams);
    }
  }

  info(message?: unknown, ...optionalParams: unknown[]): void {
    if (this.minLevel <= LogLevel.INFO) {
      console.info(this.timestamp, message, ...optionalParams);
    }
  }

  warn(message?: unknown, ...optionalParams: unknown[]): void {
    if (this.minLevel <= LogLevel.WARN) {
      console.warn(this.timestamp, message, ...optionalParams);
    }
  }

  error(message?: unknown, ...optionalParams: unknown[]): void {
    if (this.minLevel <= LogLevel.ERROR) {
      console.error(this.timestamp, message, ...optionalParams);
    }
  }
}