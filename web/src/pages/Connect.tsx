import { useParams } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { api, ApiError } from '../api/client';
import { useAuthMethods } from '../api/queries';
import { useSession } from '../auth/session';
import { Box } from '../components/Box';

// The consent page of the hub's MCP door (docs/features/remote-mcp.md): an
// assistant somewhere else asks to read panes, and the person signed in
// picks which of their own read patterns it gets, and on a hub that lets
// this door write, which of their write patterns. The browser comes here
// from the assistant's site, so nothing is known of the session until this
// page, which is the hub's own, asks.

// Where the request waits while the browser is away signing in.
export const CONNECT = 'mx-connect';

export function pendingConnect(): string | null {
  try {
    const id = sessionStorage.getItem(CONNECT);
    sessionStorage.removeItem(CONNECT);
    return id && /^[A-Za-z0-9_-]{16,128}$/.test(id) ? id : null;
  } catch {
    return null;
  }
}

interface Pending {
  client_name: string;
  redirect_host: string;
  read: string[];
  write: string[];
  may_write: boolean;
  days: number;
  expires: number;
}

type State =
  | { kind: 'loading' }
  | { kind: 'ask'; pending: Pending }
  | { kind: 'person' } // signed in with a token, which is not a person
  | { kind: 'gone' }
  | { kind: 'failed' };

export function ConnectPage() {
  const { id } = useParams({ strict: false }) as { id: string };
  const { me, loading, signedIn } = useSession();
  const methods = useAuthMethods();
  const [state, setState] = useState<State>({ kind: 'loading' });
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [typed, setTyped] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (loading || !signedIn) return;
    let live = true;
    api<Pending>(`/oauth/pending?id=${encodeURIComponent(id)}`)
      .then((pending) => live && setState({ kind: 'ask', pending }))
      .catch((err) => {
        if (!live) return;
        const status = err instanceof ApiError ? err.status : 0;
        setState({ kind: status === 403 ? 'person' : status === 404 ? 'gone' : 'failed' });
      });
    return () => {
      live = false;
    };
  }, [id, loading, signedIn, me?.id]);

  const providers = (methods.data?.methods ?? []).filter((m) => m !== 'token');
  const signIn = (
    <>
      {providers.map((name) => {
        const p = methods.data?.[name];
        const label = p && !Array.isArray(p) ? p.label : name;
        return (
          <a
            key={name}
            className="mx-provider"
            href={`/v1/auth/${name}/start`}
            data-testid={`provider-${name}`}
            onClick={() => {
              try {
                sessionStorage.setItem(CONNECT, id);
              } catch {
                /* the request is asked for again from the assistant */
              }
            }}
          >
            {label}
          </a>
        );
      })}
    </>
  );

  const answer = async (allow: boolean) => {
    setBusy(true);
    setError('');
    try {
      const out = await api<{ redirect: string }>('/oauth/consent', {
        method: 'POST',
        body: JSON.stringify({
          id,
          allow,
          read: allow ? [...picked] : [],
          ...(allow && typed.size > 0 ? { write: [...typed] } : {}),
        }),
      });
      window.location.assign(out.redirect);
    } catch (err) {
      const status = err instanceof ApiError ? err.status : 0;
      if (status === 404) setState({ kind: 'gone' });
      else
        setError(status === 403 ? 'the hub refused that choice' : 'the hub could not be reached');
      setBusy(false);
    }
  };

  let body;
  if (loading) body = <div className="mx-dim">…</div>;
  else if (!signedIn)
    body = (
      <>
        <p>An assistant asks to read your panes. Sign in to see who asks and to decide.</p>
        {signIn}
      </>
    );
  else if (state.kind === 'loading') body = <div className="mx-dim">…</div>;
  else if (state.kind === 'person')
    body = (
      <>
        <p data-testid="connect-person">
          This is a person's to decide, and you are signed in with a token. Sign in as yourself:
        </p>
        {signIn}
      </>
    );
  else if (state.kind === 'gone')
    body = (
      <p data-testid="connect-gone">
        This request ran out or was answered already. Start again from the assistant.
      </p>
    );
  else if (state.kind === 'failed')
    body = <div className="mx-error">the hub could not be reached</div>;
  else {
    const { pending } = state;
    const flip = (set: typeof setPicked) => (pattern: string) =>
      set((old) => {
        const next = new Set(old);
        if (next.has(pattern)) next.delete(pattern);
        else next.add(pattern);
        return next;
      });
    const toggle = flip(setPicked);
    const toggleTyped = flip(setTyped);
    const writes = pending.may_write ? (pending.write ?? []) : [];
    const span =
      pending.days >= 365 && pending.days % 365 === 0
        ? pending.days === 365
          ? 'a year'
          : `${pending.days / 365} years`
        : `${pending.days} days`;
    body = (
      <>
        <p>
          <span className="mx-connect-name" data-testid="connect-client">
            {pending.client_name}
          </span>{' '}
          asks to read your panes. It will be sent back to{' '}
          <span className="mx-connect-host" data-testid="connect-host">
            {pending.redirect_host}
          </span>
          ; the name is its own word, the host is the hub's.
        </p>
        <p className="mx-connect-warn" role="note" data-testid="connect-warn">
          ! What it reads leaves this hub. Screens, and answers where a host keeps them, go to the
          assistant's provider and are kept there as it keeps conversations.
        </p>
        <p className="mx-dim">
          {writes.length > 0
            ? 'It can read, and type only where you tick below.'
            : 'It can read and never type.'}{' '}
          The token lasts {span} and is revoked in admin.
        </p>
        <fieldset className="mx-connect-pick">
          <legend>what it may read</legend>
          {pending.read.length === 0 && <div className="mx-dim">you may read nothing here</div>}
          {pending.read.map((pattern) => (
            <label key={pattern}>
              <input
                type="checkbox"
                checked={picked.has(pattern)}
                onChange={() => toggle(pattern)}
                data-testid="connect-pattern"
              />
              {pattern}
            </label>
          ))}
        </fieldset>
        {writes.length > 0 && (
          <>
            <p className="mx-connect-warn" role="note" data-testid="connect-write-warn">
              ! It will be able to type into these panes, which is a shell on their hosts; what it
              reads on any pane can tell it what to type. Tick one host or one session, not
              everything; it types only where it may also read.
            </p>
            <fieldset className="mx-connect-pick" data-testid="connect-write">
              <legend>what it may type into</legend>
              {writes.map((pattern) => (
                <label key={pattern}>
                  <input
                    type="checkbox"
                    checked={typed.has(pattern)}
                    onChange={() => toggleTyped(pattern)}
                    data-testid="connect-write-pattern"
                  />
                  {pattern}
                </label>
              ))}
            </fieldset>
          </>
        )}
        <div className="mx-connect-actions">
          <button
            type="button"
            disabled={busy || picked.size === 0}
            onClick={() => answer(true)}
            data-testid="connect-allow"
          >
            allow
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => answer(false)}
            data-testid="connect-deny"
          >
            deny
          </button>
        </div>
        {error && (
          <div className="mx-error" role="alert">
            {error}
          </div>
        )}
      </>
    );
  }

  return (
    <div className="mx-signin mx-connect">
      <Box title="connect an assistant" testId="connect">
        {body}
      </Box>
    </div>
  );
}
