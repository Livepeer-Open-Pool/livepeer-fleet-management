import { http } from '@gyral/http';
import { initial, inputsFor, outputsIn, step } from '@gyral/testing';
import type { TestFile } from '@lfm/contracts';
import { describe, expect, it } from 'vitest';
import { FleetTestFiles, type State } from './test-files.ts';

const spec = FleetTestFiles.spec;
const api = 'https://fleet.example.com';
const props = { session: { api, token: 'tok' } };
const requests = (commands: Parameters<typeof inputsFor>[0]) => inputsFor(commands, http);

const speech: TestFile = {
  id: 'sample:speech.wav', name: 'speech.wav', content_type: 'audio/wav', size: 131116, sample: true,
  about: 'A spoken sentence in English, four seconds long', created_at: '',
};
const clip: TestFile = {
  id: `sha256:${'ab'.repeat(32)}`, name: 'clip.mp3', content_type: 'audio/mpeg', size: 2048, sample: false, about: '',
  created_at: '2026-11-07T20:00:00Z',
};

const listed = (): State => step(spec, initial(spec, props).state, { _tag: 'Listed', files: [speech] }, props).state;

describe('the files tests upload', () => {
  it('lists them with the session it was given', () => {
    expect(requests(initial(spec, props).commands)).toEqual([
      expect.objectContaining({ url: `${api}/v1/test-files`, method: 'GET', headers: { Authorization: 'Bearer tok' } }),
    ]);
  });

  it('uploads a file as the form the operator chose it in, and lists the files again', () => {
    const form = new FormData();
    form.set('file', new Blob(['ID3'], { type: 'audio/mpeg' }), 'clip.mp3');
    const uploading = step(spec, listed(), { _tag: 'Upload', data: form }, props);
    expect(uploading.state.busy).toBe(true);
    expect(requests(uploading.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/test-files`, method: 'POST', body: form })]);
    expect(step(spec, uploading.state, { _tag: 'Upload', data: form }, props).commands).toEqual([]);

    const uploaded = step(spec, uploading.state, { _tag: 'Uploaded', file: clip }, props);
    expect(uploaded.state).toMatchObject({ busy: false, error: undefined, notice: `Uploaded clip.mp3 as ${clip.id}.` });
    expect(requests(uploaded.commands)).toEqual([expect.objectContaining({ url: `${api}/v1/test-files`, method: 'GET' })]);
  });

  it('says why fleet control refused a file, and tells the shell when the token is no longer known', () => {
    const uploading = step(spec, listed(), { _tag: 'Upload', data: new FormData() }, props).state;
    const refused = step(spec, uploading, { _tag: 'UploadFailed', reason: 'the file cannot be kept: the file is empty', status: 400 }, props);
    expect(refused.state).toMatchObject({ busy: false, error: 'the file cannot be kept: the file is empty' });
    expect(outputsIn(refused.commands, FleetTestFiles)).toEqual([]);
    const signedOut = step(spec, uploading, { _tag: 'UploadFailed', reason: 'Fleet control does not know this token.', status: 401 }, props);
    expect(outputsIn(signedOut.commands, FleetTestFiles)).toEqual([{ _tag: 'Unauthorized' }]);
  });
});
