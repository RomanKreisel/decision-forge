import { describe, expect, it } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { DataRefreshService } from './data-refresh.service';

describe('DataRefreshService', () => {
  function create(): DataRefreshService {
    TestBed.configureTestingModule({});
    return TestBed.inject(DataRefreshService);
  }

  it('starts with zero revisions and no touched ADRs', () => {
    const service = create();
    expect(service.adrRevision()).toBe(0);
    expect(service.corpusRevision()).toBe(0);
    expect(service.changesRevision()).toBe(0);
    expect(service.changedAdrIds().size).toBe(0);
  });

  it('announces an external ADR write with its changed ids and bumps change state', () => {
    const service = create();

    service.notifyAdrWrite(['adr-1', 'adr-2']);

    expect(service.adrRevision()).toBe(1);
    expect(service.changesRevision()).toBe(1);
    expect(service.corpusRevision()).toBe(0);
    expect([...service.changedAdrIds()]).toEqual(['adr-1', 'adr-2']);
  });

  it('replaces the touched ids on each write instead of accumulating them', () => {
    const service = create();

    service.notifyAdrWrite(['adr-1']);
    service.notifyAdrWrite(['adr-2']);

    expect(service.adrRevision()).toBe(2);
    expect([...service.changedAdrIds()]).toEqual(['adr-2']);
  });

  it('bumps only the change revision for journal updates', () => {
    const service = create();

    service.notifyChangesChange();

    expect(service.changesRevision()).toBe(1);
    expect(service.adrRevision()).toBe(0);
    expect(service.corpusRevision()).toBe(0);
  });

  it('bumps only the corpus revision for watcher reports', () => {
    const service = create();

    service.notifyCorpusChange();

    expect(service.corpusRevision()).toBe(1);
    expect(service.adrRevision()).toBe(0);
    expect(service.changesRevision()).toBe(0);
  });
});
