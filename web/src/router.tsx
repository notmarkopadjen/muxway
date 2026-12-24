import {
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  redirect,
} from '@tanstack/react-router';
import { api } from './api/client';
import type { Me } from './api/types';
import { Crt } from './shell/Crt';
import { Shell } from './shell/Shell';
import { PanePage } from './pages/Pane';
import { PanesPage } from './pages/Panes';
import { WindowPage } from './pages/Window';
import { SignInPage } from './pages/SignIn';
import { AdminPage } from './pages/Admin';
import { SharePage } from './pages/Share';
import { ConnectPage, pendingConnect } from './pages/Connect';
import { queryClient } from './query';
import { boardPanes, routeFor } from './term/tiles';
import { keys } from './api/queries';

// Signed-in routes ask the hub who we are once per load; a 401 goes to sign-in.
async function requireSession() {
  try {
    await queryClient.fetchQuery({
      queryKey: keys.me,
      queryFn: () => api<Me>('/v1/me'),
      staleTime: 30_000,
    });
  } catch {
    throw redirect({ to: '/signin' });
  }
}

const root = createRootRoute({
  component: () => (
    <Crt>
      <Shell />
    </Crt>
  ),
});
const signIn = createRoute({ getParentRoute: () => root, path: '/signin', component: SignInPage });
const panes = createRoute({
  getParentRoute: () => root,
  path: '/',
  beforeLoad: async () => {
    // Back from signing in on the way to a consent: go on to it.
    const connect = pendingConnect();
    if (connect) throw redirect({ to: '/connect/$id', params: { id: connect } });
    await requireSession();
  },
  component: PanesPage,
});
const pane = createRoute({
  getParentRoute: () => root,
  path: '/p/$',
  beforeLoad: requireSession,
  component: PanePage,
});
const window = createRoute({
  getParentRoute: () => root,
  path: '/w/$host/$session/$window',
  beforeLoad: requireSession,
  component: WindowPage,
});
// Boards are gone: a bookmark of one opens its panes as tiles, once.
const board = createRoute({
  getParentRoute: () => root,
  path: '/b/$name',
  beforeLoad: async ({ params }) => {
    await requireSession();
    const panes = boardPanes(params.name);
    throw panes.length
      ? redirect({ to: '/p/$', params: { _splat: routeFor(panes) } })
      : redirect({ to: '/' });
  },
});
const admin = createRoute({
  getParentRoute: () => root,
  path: '/admin',
  beforeLoad: requireSession,
  component: AdminPage,
});
// A shared pane: its own password, no session.
const share = createRoute({
  getParentRoute: () => root,
  path: '/s/$id',
  component: SharePage,
});
// An assistant's request to read panes: the page asks who is signed in itself.
const connect = createRoute({
  getParentRoute: () => root,
  path: '/connect/$id',
  component: ConnectPage,
});
const notFound = createRoute({
  getParentRoute: () => root,
  path: '$',
  component: () => (
    <div className="mx-empty">
      nothing here. <Outlet />
    </div>
  ),
});

export const router = createRouter({
  routeTree: root.addChildren([
    signIn,
    panes,
    pane,
    window,
    board,
    admin,
    share,
    connect,
    notFound,
  ]),
  // Several panes travel in one splat, comma separated.
  pathParamsAllowedCharacters: [','],
});

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
