// The files tests upload: the samples fleet control comes with and the files
// the operator uploaded, each with the id a test's form field names it by,
// and a form to upload another. Shown beside the deployments, whose tests
// name them.
import { define, html, nothing, type Command, type TemplateResult } from '@gyral/core';
import { TestFile, TestFileList } from '@lfm/contracts';
import { call, type Session } from './api.ts';
import { emitPage, pageProps, type PageOut, type PageProps } from './page.ts';

export interface State {
  readonly files: readonly TestFile[] | undefined; // undefined until loaded
  readonly listError: string | undefined;
  readonly busy: boolean;
  readonly error: string | undefined;
  /** What the last upload did, for the operator to read. */
  readonly notice: string | undefined;
}

export type Msg =
  | { readonly _tag: 'Listed'; readonly files: readonly TestFile[] }
  | { readonly _tag: 'ListFailed'; readonly reason: string; readonly status: number }
  | { readonly _tag: 'Upload'; readonly data: FormData }
  | { readonly _tag: 'Uploaded'; readonly file: TestFile }
  | { readonly _tag: 'UploadFailed'; readonly reason: string; readonly status: number };

const list = (session: Session): Command<Msg> =>
  call<TestFileList, Msg>(session, 'GET', '/v1/test-files', {
    schema: TestFileList,
    onSuccess: (l) => ({ _tag: 'Listed', files: l.files }),
    onFailure: (reason, status) => ({ _tag: 'ListFailed', reason, status }),
    key: 'test-files',
  });

/** A 401 means fleet control no longer knows the token: the shell signs out. */
const unauthorized = (status: number): Command<Msg>[] => (status === 401 ? [emitPage({ _tag: 'Unauthorized' })] : []);

/** A size as people read it. */
const size = (bytes: number): string =>
  bytes < 1024 ? `${String(bytes)} B` : bytes < 1 << 20 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / (1 << 20)).toFixed(1)} MB`;

export const FleetTestFiles = define<State, Msg, PageProps, PageOut>()('fleet-test-files', {
  shadow: false,
  props: pageProps,
  init: (props) => [{ files: undefined, listError: undefined, busy: false, error: undefined, notice: undefined }, [list(props.session)]],
  intent: {
    // The form's own data, so the file's bytes are sent as they are.
    Upload: ({ formData }) => (formData === undefined ? undefined : { _tag: 'Upload', data: formData }),
  },
  update: {
    Listed: (s, m) => ({ ...s, files: m.files, listError: undefined }),
    ListFailed: (s, m) => [{ ...s, listError: m.reason }, unauthorized(m.status)],
    Upload: (s, m, { props }) =>
      s.busy
        ? s
        : [
            { ...s, busy: true, error: undefined, notice: undefined },
            [
              call<TestFile, Msg>(props.session, 'POST', '/v1/test-files', {
                body: m.data,
                schema: TestFile,
                onSuccess: (file) => ({ _tag: 'Uploaded', file }),
                onFailure: (reason, status) => ({ _tag: 'UploadFailed', reason, status }),
                key: 'upload',
              }),
            ],
          ],
    Uploaded: (s, m, { props }) => [{ ...s, busy: false, notice: `Uploaded ${m.file.name} as ${m.file.id}.` }, [list(props.session)]],
    UploadFailed: (s, m) => [{ ...s, busy: false, error: m.reason }, unauthorized(m.status)],
  },
  view: (s, i) => html`
    <section aria-labelledby="test-files">
      <h2 id="test-files">Files tests upload</h2>
      <p>
        A test of an app that takes files sends a form: give it the body kind <code>form</code>, and each of its
        <code>parts</code> a text <code>value</code> or a file's id as its <code>file</code>.
      </p>
      ${s.listError === undefined ? nothing : html`<p role="alert">${s.listError}</p>`}
      ${s.files === undefined ? html`<p class="muted">Loading the files…</p>` : files(s.files)}
      <form data-intent=${i.Upload} enctype="multipart/form-data">
        <label>
          A file to upload, at most 5 MB
          <input type="file" name="file" required />
        </label>
        <button type="submit" aria-busy=${s.busy} ?disabled=${s.busy}>Upload</button>
      </form>
      ${s.error === undefined ? nothing : html`<p role="alert">${s.error}</p>`}
      ${s.notice === undefined ? nothing : html`<p role="status">${s.notice}</p>`}
    </section>
  `,
});

function files(list: readonly TestFile[]): TemplateResult {
  return html`<table>
    <caption>Files</caption>
    <thead><tr><th scope="col">Name</th><th scope="col">Id</th><th scope="col">Type</th><th scope="col">Size</th><th scope="col">From</th></tr></thead>
    <tbody>
      ${list.map(
        (f) => html`<tr>
          <th scope="row">${f.name}</th>
          <td><code>${f.id}</code></td>
          <td>${f.content_type}</td>
          <td>${size(f.size)}</td>
          <td>${f.sample ? `fleet control: ${f.about}` : `uploaded ${f.created_at.slice(0, 16).replace('T', ' ')} UTC`}</td>
        </tr>`,
      )}
    </tbody>
  </table>`;
}
