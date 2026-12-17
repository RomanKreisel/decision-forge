import { describe, expect, it } from 'vitest';
import { SseParser, decodeChatFrame } from './sse-parser';

describe('SseParser', () => {
  it('parses complete frames in one chunk', () => {
    const parser = new SseParser();
    const frames = parser.push('event: run.started\ndata: {"model":"m"}\n\nevent: message.delta\ndata: {"delta":"hi"}\n\n');
    expect(frames).toEqual([
      { event: 'run.started', data: '{"model":"m"}' },
      { event: 'message.delta', data: '{"delta":"hi"}' },
    ]);
  });

  it('buffers a frame split across chunk boundaries', () => {
    const parser = new SseParser();
    expect(parser.push('event: run.')).toEqual([]);
    expect(parser.push('started\ndata: {"model"')).toEqual([]);
    expect(parser.push(': "m"}\n')).toEqual([]);
    expect(parser.push('\nevent: message.delta\ndata: {"delta":"a"}\n\n')).toEqual([
      { event: 'run.started', data: '{"model": "m"}' },
      { event: 'message.delta', data: '{"delta":"a"}' },
    ]);
  });

  it('buffers the blank terminator split across chunks', () => {
    const parser = new SseParser();
    expect(parser.push('event: run.finished\ndata: {}\n')).toEqual([]);
    expect(parser.push('\nevent: message.delta\ndata: {}\n\n')).toEqual([
      { event: 'run.finished', data: '{}' },
      { event: 'message.delta', data: '{}' },
    ]);
  });

  it('ignores heartbeat comments and keeps the event context', () => {
    const parser = new SseParser();
    const frames = parser.push(': heartbeat\n\nevent: run.started\ndata: {"model":"m"}\n\n');
    expect(frames).toEqual([{ event: 'run.started', data: '{"model":"m"}' }]);
  });

  it('joins multi-line data fields with newlines', () => {
    const parser = new SseParser();
    const frames = parser.push('event: message.delta\ndata: line1\ndata: line2\n\n');
    expect(frames).toEqual([{ event: 'message.delta', data: 'line1\nline2' }]);
  });

  it('tolerates CRLF line endings', () => {
    const parser = new SseParser();
    const frames = parser.push('event: run.error\r\ndata: {"code":"x"}\r\n\r\n');
    expect(frames).toEqual([{ event: 'run.error', data: '{"code":"x"}' }]);
  });

  it('flushes a trailing frame on end()', () => {
    const parser = new SseParser();
    expect(parser.push('event: run.error\ndata: {"code":"cancelled"}\n')).toEqual([]);
    expect(parser.end()).toEqual([{ event: 'run.error', data: '{"code":"cancelled"}' }]);
    expect(parser.end()).toEqual([]);
  });

  it('returns no frame for comment-only input', () => {
    const parser = new SseParser();
    expect(parser.push(': heartbeat\n\n')).toEqual([]);
  });

  it('decodeChatFrame returns null for empty data and invalid JSON', () => {
    expect(decodeChatFrame({ event: 'x', data: '' })).toBeNull();
    expect(decodeChatFrame({ event: 'x', data: '{oops' })).toBeNull();
    expect(decodeChatFrame({ event: 'x', data: '{"a":1}' })).toEqual({ a: 1 });
  });
});
