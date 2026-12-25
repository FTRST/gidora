import { createRouter, createWebHistory } from 'vue-router'
import HomePage from './pages/HomePage.vue'
import NotFoundPage from './pages/NotFoundPage.vue'
import PlannedPage from './pages/PlannedPage.vue'

declare module 'vue-router' {
  interface RouteMeta {
    /** Message key of the page's name, for its heading and the browser tab. */
    title: string
  }
}

/** Pages in the navigation, in order. Each area replaces its PlannedPage. */
export const navigation = [
  { path: '/', meta: { title: 'nav.home' }, component: HomePage },
  { path: '/projects', meta: { title: 'nav.projects' }, component: PlannedPage }, // P1
  { path: '/board', meta: { title: 'nav.board' }, component: PlannedPage }, // B1
  { path: '/backlog', meta: { title: 'nav.backlog' }, component: PlannedPage }, // B3
  { path: '/search', meta: { title: 'nav.search' }, component: PlannedPage }, // Q3
]

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    ...navigation,
    // For people building pages. Not in the navigation.
    { path: '/components', meta: { title: 'components.title' }, component: () => import('./pages/ComponentsPage.vue') },
    { path: '/:path(.*)*', meta: { title: 'notFound.title' }, component: NotFoundPage },
  ],
  scrollBehavior: (_to, _from, saved) => saved ?? { top: 0 },
})
