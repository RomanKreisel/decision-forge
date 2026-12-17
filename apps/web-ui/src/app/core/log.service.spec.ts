import { describe, expect, it, vi, beforeEach } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { ConsoleLogService, LogLevel, LogService } from './log.service';
import { CLOCK, type Clock } from './clock.token';

describe('ConsoleLogService', () => {
  let service: ConsoleLogService;

  function configureClock(clock: Clock): void {
    TestBed.configureTestingModule({
      providers: [
        { provide: CLOCK, useValue: clock },
        { provide: LogService, useExisting: ConsoleLogService },
      ],
    });
    service = TestBed.inject(ConsoleLogService);
  }

  beforeEach(() => {
    configureClock({
      now: () => new Date('2024-01-01T00:00:00Z'),
      toISOString: () => '2024-01-01T00:00:00.000Z',
      parse: (value: string) => Date.parse(value),
    });
  });

  it('calls console.trace on trace()', () => {
    service.minLevel = LogLevel.TRACE;
    const spy = vi.spyOn(console, 'trace').mockImplementation(() => undefined);
    service.trace('test');
    expect(spy).toHaveBeenCalledWith(expect.any(String), 'test');
    spy.mockRestore();
  });

  it('calls console.debug on debug()', () => {
    service.minLevel = LogLevel.TRACE;
    const spy = vi.spyOn(console, 'debug').mockImplementation(() => undefined);
    service.debug('test');
    expect(spy).toHaveBeenCalledWith(expect.any(String), 'test');
    spy.mockRestore();
  });

  it('calls console.info on info()', () => {
    service.minLevel = LogLevel.TRACE;
    const spy = vi.spyOn(console, 'info').mockImplementation(() => undefined);
    service.info('test');
    expect(spy).toHaveBeenCalledWith(expect.any(String), 'test');
    spy.mockRestore();
  });

  it('calls console.warn on warn()', () => {
    service.minLevel = LogLevel.TRACE;
    const spy = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    service.warn('test');
    expect(spy).toHaveBeenCalledWith(expect.any(String), 'test');
    spy.mockRestore();
  });

  it('calls console.error on error()', () => {
    service.minLevel = LogLevel.TRACE;
    const spy = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    service.error('test');
    expect(spy).toHaveBeenCalledWith(expect.any(String), 'test');
    spy.mockRestore();
  });

  it('passes optional params to console methods', () => {
    service.minLevel = LogLevel.TRACE;
    const spy = vi.spyOn(console, 'info').mockImplementation(() => undefined);
    service.info('count %s', 'three', { extra: true });
    expect(spy).toHaveBeenCalledWith(expect.any(String), 'count %s', 'three', { extra: true });
    spy.mockRestore();
  });

  it('getInstance prefixes messages with context', () => {
    service.minLevel = LogLevel.TRACE;
    const spy = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    const ctx = service.getInstance('my-feature');
    ctx.warn('something happened');
    expect(spy).toHaveBeenCalledWith(expect.any(String), '[my-feature] something happened');
    spy.mockRestore();
  });

  it('getInstance passes optional params through', () => {
    service.minLevel = LogLevel.TRACE;
    const spy = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const ctx = service.getInstance('api');
    ctx.error('request failed', 500, { path: '/users' });
    expect(spy).toHaveBeenCalledWith(expect.any(String), '[api] request failed', 500, { path: '/users' });
    spy.mockRestore();
  });

  it('does not log trace when minLevel is DEBUG', () => {
    const spy = vi.spyOn(console, 'trace').mockImplementation(() => undefined);
    service.trace('should be silent');
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });

  it('does not log debug when minLevel is INFO', () => {
    service.minLevel = LogLevel.INFO;
    const spy = vi.spyOn(console, 'debug').mockImplementation(() => undefined);
    service.debug('should be silent');
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });

  it('does not log info when minLevel is WARN', () => {
    service.minLevel = LogLevel.WARN;
    const spy = vi.spyOn(console, 'info').mockImplementation(() => undefined);
    service.info('should be silent');
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });

  it('does not log warn when minLevel is ERROR', () => {
    service.minLevel = LogLevel.ERROR;
    const spy = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    service.warn('should be silent');
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });

  it('does not log error when minLevel is OFF', () => {
    service.minLevel = LogLevel.OFF;
    const spy = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    service.error('should be silent');
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });

  it('timestamp uses the injected Clock and is an ISO8601 string', () => {
    service.minLevel = LogLevel.TRACE;
    const spy = vi.spyOn(console, 'info').mockImplementation(() => undefined);
    service.info('test');
    const timestamp = spy.mock.calls[0]?.[0];
    expect(timestamp).toBe('2024-01-01T00:00:00.000Z');
    spy.mockRestore();
  });

  it('resolves a single instance across the abstract and impl tokens', () => {
    expect(TestBed.inject(LogService)).toBe(TestBed.inject(ConsoleLogService));
  });
});