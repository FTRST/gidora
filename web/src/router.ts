import { createRouter, createWebHistory } from 'vue-router'
import AccountPage from './pages/AccountPage.vue'
import PasswordForm from './people/PasswordForm.vue'
import HomePage from './pages/HomePage.vue'
import NotFoundPage from './pages/NotFoundPage.vue'
import SignInPage from './pages/SignInPage.vue'
import { useSessionStore } from './stores/session'

declare module 'vue-router' {
  interface RouteMeta {
    /** Message key of the page's name, for its heading and the browser tab. */
    title: string
    /** Can be opened without signing in. */
    public?: boolean
  }
}

/** Pages in the navigation, in order. */
export const navigation = [
  { path: '/', meta: { title: 'nav.home' }, component: HomePage },
  { path: '/projects', meta: { title: 'nav.projects' }, component: () => import('./projects/ProjectsPage.vue') },
  { path: '/board', meta: { title: 'nav.board' }, component: () => import('./boards/BoardPage.vue') },
  { path: '/backlog', meta: { title: 'nav.backlog' }, component: () => import('./boards/BoardPage.vue') },
  { path: '/search', meta: { title: 'nav.search' }, component: () => import('./search/SearchPage.vue') },
]

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    ...navigation,
    { path: '/people', name: 'people', meta: { title: 'people.title' }, component: () => import('./people/PeoplePage.vue') },
    { path: '/fields', name: 'fields', meta: { title: 'fields.title' }, component: () => import('./fields/FieldsPage.vue') },
    { path: '/fields/:id', name: 'choices', meta: { title: 'fields.choices' }, component: () => import('./fields/ChoicesPage.vue') },
    { path: '/fields/:path(.*)*', name: 'fieldsMissing', meta: { title: 'notFound.title', public: true }, component: NotFoundPage },
    { path: '/password', meta: { title: 'password.set', public: true }, component: PasswordForm, props: { reset: true } },
    { path: '/browse/:key', meta: { title: 'issue.title' }, component: () => import('./issues/IssuePage.vue') },
    { path: '/projects/:key', meta: { title: 'issue.project' }, component: () => import('./projects/ProjectPage.vue') },
    { path: '/account', meta: { title: 'account.title' }, component: AccountPage },
    { path: '/sign-in', meta: { title: 'signIn.title', public: true }, component: SignInPage },
    // For people building pages. Not in the navigation.
    { path: '/components', meta: { title: 'components.title', public: true }, component: () => import('./pages/ComponentsPage.vue') },
    { path: '/:path(.*)*', meta: { title: 'notFound.title' }, component: NotFoundPage },
  ],
  // Choosing something on a page, such as a view, doesn't move it.
  scrollBehavior: (to, from, saved) => saved ?? (to.path === from.path ? false : { top: 0 }),
})

/** The page to open after signing in: the `to` in the address, if it is one of ours. */
export const afterSignIn = (to: unknown) => (typeof to === 'string' && /^\/(?![/\\])/.test(to) ? to : '/')

// This only decides what to show. The server checks every request itself.
router.beforeEach(async (to) => {
  const session = useSessionStore()
  if (session.status === 'unknown') await session.load()
  if (to.name === 'people' && session.status === 'signedIn' && !session.administrator) return '/'
  if ((to.name === 'fields' || to.name === 'choices') && !session.administrator) {
    return { name: 'fieldsMissing', params: { path: to.params.id ?? [] } }
  }
  if (session.status === 'signedOut' && !to.meta.public) return { path: '/sign-in', query: to.fullPath === '/' ? {} : { to: to.fullPath } }
  if (session.status === 'signedIn' && to.path === '/sign-in') return afterSignIn(to.query.to)
})
