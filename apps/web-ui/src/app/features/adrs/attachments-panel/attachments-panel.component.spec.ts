import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MatDialog } from '@angular/material/dialog';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { of } from 'rxjs';
import { translocoProviders } from '../../../core/transloco.config';
import { AttachmentError, AttachmentService } from '../../../core/attachment.service';
import type { AttachmentInfo } from '../../../core/attachment.service';
import { AttachmentsPanelComponent } from './attachments-panel.component';

function attachment(overrides: Partial<AttachmentInfo> = {}): AttachmentInfo {
  return {
    filename: 'diagram.png',
    path: 'attachments/adr-1/diagram.png',
    size: 42,
    contentType: 'image/png',
    hash: 'abc123',
    inline: true,
    ref: 'adr://adr-1/attachment/diagram.png',
    ...overrides,
  };
}

describe('AttachmentsPanelComponent', () => {
  let list: ReturnType<typeof vi.fn>;
  let upload: ReturnType<typeof vi.fn>;
  let replace: ReturnType<typeof vi.fn>;
  let rename: ReturnType<typeof vi.fn>;
  let remove: ReturnType<typeof vi.fn>;
  let openDialog: ReturnType<typeof vi.fn>;
  let dialogResult: unknown;

  beforeEach(() => {
    list = vi.fn(async () => [attachment(), attachment({ filename: 'notes.txt', inline: false, path: 'attachments/adr-1/notes.txt' })]);
    upload = vi.fn(async () => attachment());
    replace = vi.fn(async () => attachment());
    rename = vi.fn(async () => attachment());
    remove = vi.fn(async () => undefined);
    dialogResult = true;
    openDialog = vi.fn(() => ({ afterClosed: () => of(dialogResult) }));
    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        {
          provide: AttachmentService,
          useValue: { list, upload, replace, rename, delete: remove } as unknown as AttachmentService,
        },
        { provide: MatDialog, useValue: { open: openDialog } as unknown as MatDialog },
      ],
    });
  });

  async function render(uuid = 'adr-1') {
    const fixture = TestBed.createComponent(AttachmentsPanelComponent);
    fixture.componentRef.setInput('adrUuid', uuid);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    return {
      fixture,
      component: fixture.componentInstance,
      element: fixture.nativeElement as HTMLElement,
    };
  }

  it('asks the user to save the ADR first when no id is available', async () => {
    const { element } = await render('');

    expect(element.querySelector('[data-testid="attachments-save-first"]')).toBeTruthy();
    expect((element.querySelector('[data-testid="attachments-upload"]') as HTMLButtonElement).disabled).toBe(true);
    expect(list).not.toHaveBeenCalled();
  });

  it('loads and lists attachments when an ADR id is available', async () => {
    const { element } = await render();

    expect(list).toHaveBeenCalledWith('adr-1');
    expect(element.querySelector('[data-testid="attachment-row-diagram.png"]')?.textContent).toContain('42 B');
    expect(element.querySelector('[data-testid="attachment-row-notes.txt"]')).toBeTruthy();
  });

  it('shows an error when the attachment list cannot be loaded', async () => {
    list.mockRejectedValueOnce(new Error('boom'));
    const { element } = await render();

    expect(element.querySelector('[data-testid="attachments-error"]')?.textContent).toContain(
      'Could not load attachments.',
    );
  });

  it('uploads every selected file, reloads, and notifies the host', async () => {
    const { fixture, component, element } = await render();
    const changed = vi.fn();
    component.changed.subscribe(changed);
    list.mockClear();
    const input = element.querySelector('input[multiple]') as HTMLInputElement;
    const files = [new File(['a'], 'a.png'), new File(['b'], 'b.png')];
    Object.defineProperty(input, 'files', { value: files, configurable: true });

    input.dispatchEvent(new Event('change'));
    await fixture.whenStable();

    expect(upload).toHaveBeenCalledTimes(2);
    expect(upload.mock.calls[0]?.[0]).toBe('adr-1');
    expect(list).toHaveBeenCalledTimes(1);
    expect(changed).toHaveBeenCalledTimes(1);
    expect(input.value).toBe('');
  });

  it('maps upload failures to localized error states', async () => {
    const { fixture, component, element } = await render();
    const input = element.querySelector('input[multiple]') as HTMLInputElement;

    upload.mockRejectedValueOnce(new AttachmentError('too large', 413));
    Object.defineProperty(input, 'files', { value: [new File(['a'], 'a.png')], configurable: true });
    input.dispatchEvent(new Event('change'));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(element.querySelector('[data-testid="attachments-error"]')?.textContent).toContain(
      'larger than the configured limit',
    );

    upload.mockRejectedValueOnce(new AttachmentError('missing', 404));
    input.dispatchEvent(new Event('change'));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(element.querySelector('[data-testid="attachments-error"]')?.textContent).toContain(
      'no longer exists',
    );

    upload.mockRejectedValueOnce(new Error('other'));
    input.dispatchEvent(new Event('change'));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(element.querySelector('[data-testid="attachments-error"]')?.textContent).toContain(
      'operation failed',
    );
    expect(component.busy()).toBe(false);
  });

  it('replaces an attachment with its hash after choosing a file', async () => {
    const { fixture, component } = await render();
    const changed = vi.fn();
    component.changed.subscribe(changed);
    const replaceInput = (
      fixture.nativeElement as HTMLElement
    ).querySelectorAll('input[type="file"]')[1] as HTMLInputElement;
    const click = vi.spyOn(replaceInput, 'click').mockImplementation(() => undefined);
    list.mockClear();

    component.startReplace(attachment());
    expect(click).toHaveBeenCalledTimes(1);

    const file = new File(['new'], 'diagram.png');
    Object.defineProperty(replaceInput, 'files', { value: [file], configurable: true });
    replaceInput.dispatchEvent(new Event('change'));
    await fixture.whenStable();

    expect(replace).toHaveBeenCalledWith('adr-1', 'diagram.png', file, 'abc123');
    expect(list).toHaveBeenCalledTimes(1);
    expect(changed).toHaveBeenCalledTimes(1);
  });

  it('inserts a non-inline attachment as a plain Markdown link', async () => {
    const { component } = await render();
    const emitted = vi.fn();
    component.insertMarkdown.subscribe(emitted);

    await component.insert(attachment({ filename: 'notes.txt', path: 'attachments/adr-1/notes.txt', inline: false }));

    expect(emitted).toHaveBeenCalledWith('[notes.txt](attachments/adr-1/notes.txt)');
    expect(openDialog).not.toHaveBeenCalled();
  });

  it('asks for alt text before inserting an inline attachment and omits the extension as default', async () => {
    const { component } = await render();
    const emitted = vi.fn();
    component.insertMarkdown.subscribe(emitted);
    dialogResult = undefined;

    await component.insert(attachment());
    expect(emitted).not.toHaveBeenCalled();
    expect(openDialog).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        data: expect.objectContaining({ initialValue: 'diagram' }),
      }),
    );

    dialogResult = 'an architecture diagram';
    await component.insert(attachment());

    expect(emitted).toHaveBeenCalledWith('![an architecture diagram](attachments/adr-1/diagram.png)');
  });

  it('renames an attachment through the prompt dialog', async () => {
    const { fixture, component } = await render();
    list.mockClear();
    dialogResult = 'architecture.png';

    await component.rename(attachment());
    await fixture.whenStable();

    expect(rename).toHaveBeenCalledWith('adr-1', 'diagram.png', 'architecture.png');
    expect(list).toHaveBeenCalledTimes(1);
  });

  it('does not rename when the prompt is cancelled or unchanged', async () => {
    const { component } = await render();

    dialogResult = undefined;
    await component.rename(attachment());
    dialogResult = 'diagram.png';
    await component.rename(attachment());

    expect(rename).not.toHaveBeenCalled();
  });

  it('deletes an attachment only after confirmation', async () => {
    const { fixture, component } = await render();
    list.mockClear();
    const changed = vi.fn();
    component.changed.subscribe(changed);

    dialogResult = false;
    await component.remove(attachment());
    expect(remove).not.toHaveBeenCalled();

    dialogResult = true;
    await component.remove(attachment());
    await fixture.whenStable();

    expect(remove).toHaveBeenCalledWith('adr-1', 'diagram.png');
    expect(list).toHaveBeenCalledTimes(1);
    expect(changed).toHaveBeenCalledTimes(1);
  });

  it('shows a failure message when deleting fails', async () => {
    const { fixture, component, element } = await render();
    remove.mockRejectedValueOnce(new AttachmentError('missing', 404));

    await component.remove(attachment());
    fixture.detectChanges();

    expect(element.querySelector('[data-testid="attachments-error"]')?.textContent).toContain(
      'no longer exists',
    );
    expect(component.busy()).toBe(false);
  });
});
