import type { Attention } from '../api/types';
import { glyph, word, type Status } from '../term/lens';
import { Badge, GLYPH } from './Badge';

// A turning ring: the working mark, drawn rather than typed, so it is the
// same in every font.
export function WorkingMark() {
  return (
    <svg className="mx-mark mx-mark-working" viewBox="-10 -10 20 20" aria-label="working">
      <circle r="7" fill="none" strokeDasharray="33 11" />
    </svg>
  );
}

// The word of a pane's state, and under a parked pane what waits there.
// A header says it at its end, apart from the mark at its start.
export function LensWord({ status, attention }: { status: Status; attention?: Attention }) {
  if (status === 'quiet') return null;
  return (
    <>
      <span className="mx-word">{word(status, attention?.kind)}</span>
      {status === 'later' && attention && (
        <span className="mx-dim" data-testid="under-later">
          {' '}
          · {GLYPH[attention.kind]} {attention.kind}
        </span>
      )}
    </>
  );
}

// A pane's state as the lens sees it: the badge while it waits for you,
// a turning mark while it works, a check in the ink for a turn that
// ended and was not answered, and the word after it when asked.
export function LensMark({
  status,
  attention,
  withWord = false,
}: {
  status: Status;
  attention?: Attention;
  withWord?: boolean;
}) {
  if (status === 'waiting') {
    return (
      <>
        <Badge attention={attention} />
        {withWord && <LensWord status={status} attention={attention} />}
      </>
    );
  }
  if (status === 'later') {
    return (
      <>
        <Badge attention={attention} later />
        {withWord && <LensWord status={status} attention={attention} />}
      </>
    );
  }
  if (status === 'working') {
    return (
      <>
        <span className="mx-badge mx-working" data-testid="working" title={glyph(status)}>
          <WorkingMark />
        </span>
        {withWord && <LensWord status={status} />}
      </>
    );
  }
  if (status === 'done') {
    return (
      <>
        <span
          className="mx-badge mx-turn"
          data-testid="turn"
          title="its turn ended: it waits for an answer"
        >
          {glyph(status)}
        </span>
        {withWord && <LensWord status={status} />}
      </>
    );
  }
  return <span className="mx-badge-slot" />;
}
